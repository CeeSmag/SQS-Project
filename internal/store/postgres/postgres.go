// Package postgres is the tracker.Store and account.Store backed by the
// VibeHub PostgreSQL component (DATABASE_URL). Open waits for the database, applies the embedded
// migrations under an advisory lock, and returns a pooled store that is safe
// to share between requests and replicas.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const (
	maxConns        = 10
	maxConnLifetime = 30 * time.Minute
	maxConnIdleTime = 5 * time.Minute
	healthCheck     = time.Minute

	// startupTimeout bounds how long Open waits for a database that is still
	// starting (for example right after the component is linked).
	startupTimeout = 60 * time.Second
	retryInterval  = 2 * time.Second
)

// ErrInvalidURL means DATABASE_URL could not be parsed. The URL itself is never
// put in the error because it carries the database password.
var ErrInvalidURL = errors.New("postgres: invalid DATABASE_URL")

var _ tracker.Store = (*Store)(nil)

// Store implements tracker.Store with a pgx connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to databaseURL, waits up to a minute for the server to accept
// connections, and applies pending migrations. Callers must Close the store.
func Open(ctx context.Context, databaseURL string, logger *slog.Logger) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, ErrInvalidURL
	}
	cfg.MaxConns = maxConns
	cfg.MaxConnLifetime = maxConnLifetime
	cfg.MaxConnIdleTime = maxConnIdleTime
	cfg.HealthCheckPeriod = healthCheck

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating connection pool: %w", err)
	}

	if err = waitForDatabase(ctx, pool, logger); err != nil {
		pool.Close()
		return nil, err
	}

	applied, err := migrate(ctx, pool)
	if err != nil {
		pool.Close()
		return nil, err
	}
	logger.InfoContext(ctx, "database ready", "migrations_applied", applied)

	return &Store{pool: pool}, nil
}

// Close releases every pooled connection.
func (s *Store) Close() {
	s.pool.Close()
}

// Ping reports whether the database answers; /readyz uses it.
func (s *Store) Ping(ctx context.Context) error {
	if err := s.pool.Ping(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}
	return nil
}

// UpsertUser implements tracker.UserStore.
func (s *Store) UpsertUser(ctx context.Context, user tracker.User) error {
	const query = `INSERT INTO users (user_key, email, name) VALUES ($1, $2, $3)
		ON CONFLICT (user_key) DO UPDATE
		SET email = EXCLUDED.email, name = EXCLUDED.name, updated_at = now()`
	if _, err := s.pool.Exec(ctx, query, user.Key, user.Email, user.Name); err != nil {
		return fmt.Errorf("upserting user: %w", err)
	}
	return nil
}

// FindUser implements tracker.UserStore.
func (s *Store) FindUser(ctx context.Context, keyOrEmail string) (tracker.User, error) {
	// An exact key wins over an email match; duplicate emails resolve to the
	// smallest key so the answer is stable.
	const query = `SELECT user_key, email, name FROM users
		WHERE user_key = $1 OR (email <> '' AND lower(email) = lower($1))
		ORDER BY user_key = $1 DESC, user_key
		LIMIT 1`

	var user tracker.User
	err := s.pool.QueryRow(ctx, query, keyOrEmail).Scan(&user.Key, &user.Email, &user.Name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return tracker.User{}, tracker.ErrNotFound
		}
		return tracker.User{}, fmt.Errorf("querying user: %w", err)
	}
	return user, nil
}

// CreateProject implements tracker.ProjectStore.
func (s *Store) CreateProject(ctx context.Context, project tracker.Project) (tracker.Project, error) {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			"INSERT INTO users (user_key) VALUES ($1) ON CONFLICT (user_key) DO NOTHING",
			project.CreatedBy,
		); err != nil {
			return fmt.Errorf("ensuring creator: %w", err)
		}

		if err := tx.QueryRow(ctx,
			`INSERT INTO projects (name, description, created_by) VALUES ($1, $2, $3)
			RETURNING id, created_at`,
			project.Name, project.Description, project.CreatedBy,
		).Scan(&project.ID, &project.CreatedAt); err != nil {
			return fmt.Errorf("inserting project: %w", err)
		}

		if _, err := tx.Exec(ctx,
			"INSERT INTO project_members (project_id, user_key, role) VALUES ($1, $2, $3)",
			project.ID, project.CreatedBy, tracker.RoleManager.Code(),
		); err != nil {
			return fmt.Errorf("adding creator as manager: %w", err)
		}
		return nil
	})
	if err != nil {
		return tracker.Project{}, fmt.Errorf("creating project: %w", err)
	}
	return project, nil
}

// UpdateProject implements tracker.ProjectStore.
func (s *Store) UpdateProject(ctx context.Context, project tracker.Project) error {
	const query = `UPDATE projects SET name = $2, description = $3, archived_at = $4 WHERE id = $1`
	tag, err := s.pool.Exec(ctx, query, project.ID, project.Name, project.Description, project.ArchivedAt)
	if err != nil {
		return fmt.Errorf("updating project %d: %w", project.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return tracker.ErrNotFound
	}
	return nil
}

// ProjectsForUser implements tracker.ProjectStore.
func (s *Store) ProjectsForUser(ctx context.Context, userKey string) ([]tracker.ProjectSummary, error) {
	const query = `SELECT p.id, p.name, p.description, p.created_by, p.created_at, p.archived_at, m.role,
			(SELECT count(*) FROM project_members c WHERE c.project_id = p.id)
		FROM project_members m
		JOIN projects p ON p.id = m.project_id
		WHERE m.user_key = $1
		ORDER BY p.created_at DESC, p.id DESC`

	rows, err := s.pool.Query(ctx, query, userKey)
	if err != nil {
		return nil, fmt.Errorf("querying projects: %w", err)
	}
	defer rows.Close()

	summaries := make([]tracker.ProjectSummary, 0)
	for rows.Next() {
		var (
			summary tracker.ProjectSummary
			role    string
		)
		if err := rows.Scan(
			&summary.ID,
			&summary.Name,
			&summary.Description,
			&summary.CreatedBy,
			&summary.CreatedAt,
			&summary.ArchivedAt,
			&role,
			&summary.MemberCount,
		); err != nil {
			return nil, fmt.Errorf("scanning project: %w", err)
		}
		summary.Role = tracker.ParseRole(role)
		summaries = append(summaries, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating projects: %w", err)
	}
	return summaries, nil
}

// ProjectMembership implements tracker.ProjectStore.
func (s *Store) ProjectMembership(
	ctx context.Context,
	projectID int64,
	userKey string,
) (tracker.Project, tracker.Role, error) {
	const query = `SELECT p.id, p.name, p.description, p.created_by, p.created_at, p.archived_at,
			coalesce(m.role, '')
		FROM projects p
		LEFT JOIN project_members m ON m.project_id = p.id AND m.user_key = $2
		WHERE p.id = $1`

	var (
		project tracker.Project
		role    string
	)
	err := s.pool.QueryRow(ctx, query, projectID, userKey).Scan(
		&project.ID,
		&project.Name,
		&project.Description,
		&project.CreatedBy,
		&project.CreatedAt,
		&project.ArchivedAt,
		&role,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return tracker.Project{}, tracker.RoleUnknown, tracker.ErrNotFound
		}
		return tracker.Project{}, tracker.RoleUnknown, fmt.Errorf("querying project %d: %w", projectID, err)
	}
	return project, tracker.ParseRole(role), nil
}

// Members implements tracker.MemberStore.
func (s *Store) Members(ctx context.Context, projectID int64) ([]tracker.Member, error) {
	const query = `SELECT u.user_key, u.email, u.name, m.role
		FROM project_members m
		JOIN users u ON u.user_key = m.user_key
		WHERE m.project_id = $1
		ORDER BY CASE m.role WHEN 'pm' THEN 1 WHEN 'analyst' THEN 2 ELSE 3 END, u.name, u.user_key`

	rows, err := s.pool.Query(ctx, query, projectID)
	if err != nil {
		return nil, fmt.Errorf("querying members: %w", err)
	}
	defer rows.Close()

	members := make([]tracker.Member, 0)
	for rows.Next() {
		var (
			member tracker.Member
			role   string
		)
		if err := rows.Scan(&member.Key, &member.Email, &member.Name, &role); err != nil {
			return nil, fmt.Errorf("scanning member: %w", err)
		}
		member.Role = tracker.ParseRole(role)
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating members: %w", err)
	}
	return members, nil
}

// SetMember implements tracker.MemberStore.
func (s *Store) SetMember(ctx context.Context, projectID int64, userKey string, role tracker.Role) error {
	const query = `INSERT INTO project_members (project_id, user_key, role) VALUES ($1, $2, $3)
		ON CONFLICT (project_id, user_key) DO UPDATE SET role = EXCLUDED.role`
	if _, err := s.pool.Exec(ctx, query, projectID, userKey, role.Code()); err != nil {
		if isForeignKeyViolation(err) {
			return tracker.ErrNotFound
		}
		return fmt.Errorf("setting member of project %d: %w", projectID, err)
	}
	return nil
}

// RemoveMember implements tracker.MemberStore.
func (s *Store) RemoveMember(ctx context.Context, projectID int64, userKey string) error {
	const query = `DELETE FROM project_members WHERE project_id = $1 AND user_key = $2`
	if _, err := s.pool.Exec(ctx, query, projectID, userKey); err != nil {
		return fmt.Errorf("removing member of project %d: %w", projectID, err)
	}
	return nil
}

// waitForDatabase pings until the server answers, ctx ends, or startupTimeout
// passes. The first failure is logged once so a slow start is visible.
func waitForDatabase(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) error {
	waitCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	ticker := time.NewTicker(retryInterval)
	defer ticker.Stop()

	logged := false
	for {
		err := pool.Ping(waitCtx)
		if err == nil {
			return nil
		}
		if !logged {
			logger.WarnContext(ctx, "database not reachable yet, retrying", "err", err)
			logged = true
		}

		select {
		case <-waitCtx.Done():
			return fmt.Errorf("waiting for database: %w", errors.Join(waitCtx.Err(), err))
		case <-ticker.C:
		}
	}
}
