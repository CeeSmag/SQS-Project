package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// foreignKeyViolation is the PostgreSQL SQLSTATE for a broken reference.
const foreignKeyViolation = "23503"

const (
	epicColumns = `id, project_id, seq, title, description, priority, created_by, created_at, updated_at,
		archived_at`
	requirementColumns = `id, project_id, epic_id, seq, title, description, acceptance_criteria, priority,
		created_by, created_at, updated_at, archived_at`
)

// CreateEpic implements tracker.EpicStore.
func (s *Store) CreateEpic(ctx context.Context, epic tracker.Epic) (tracker.Epic, error) {
	const query = `INSERT INTO epics (project_id, seq, title, description, priority, created_by)
		VALUES ($1, (SELECT coalesce(max(seq), 0) + 1 FROM epics WHERE project_id = $1), $2, $3, $4, $5)
		RETURNING id, seq, created_at, updated_at`

	err := s.inProjectTx(ctx, epic.ProjectID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, query,
			epic.ProjectID, epic.Title, epic.Description, epic.Priority.Code(), epic.CreatedBy,
		).Scan(&epic.ID, &epic.Seq, &epic.CreatedAt, &epic.UpdatedAt)
	})
	if err != nil {
		return tracker.Epic{}, fmt.Errorf("creating epic: %w", err)
	}
	return epic, nil
}

// UpdateEpic implements tracker.EpicStore.
func (s *Store) UpdateEpic(ctx context.Context, epic tracker.Epic) error {
	const query = `UPDATE epics
		SET title = $3, description = $4, priority = $5, archived_at = $6, updated_at = now()
		WHERE id = $1 AND project_id = $2`

	tag, err := s.pool.Exec(ctx, query,
		epic.ID, epic.ProjectID, epic.Title, epic.Description, epic.Priority.Code(), epic.ArchivedAt,
	)
	if err != nil {
		return fmt.Errorf("updating epic %d: %w", epic.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return tracker.ErrNotFound
	}
	return nil
}

// Epics implements tracker.EpicStore.
func (s *Store) Epics(ctx context.Context, projectID int64) ([]tracker.Epic, error) {
	const query = `SELECT ` + epicColumns + ` FROM epics WHERE project_id = $1 ORDER BY seq`
	return collect(ctx, s, query, scanEpic, projectID)
}

// CreateRequirement implements tracker.RequirementStore.
func (s *Store) CreateRequirement(ctx context.Context, requirement tracker.Requirement) (tracker.Requirement, error) {
	const query = `INSERT INTO requirements
			(project_id, epic_id, seq, title, description, acceptance_criteria, priority, created_by)
		VALUES ($1, $2, (SELECT coalesce(max(seq), 0) + 1 FROM requirements WHERE project_id = $1),
			$3, $4, $5, $6, $7)
		RETURNING id, seq, created_at, updated_at`

	err := s.inProjectTx(ctx, requirement.ProjectID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, query,
			requirement.ProjectID,
			requirement.EpicID,
			requirement.Title,
			requirement.Description,
			requirement.AcceptanceCriteria,
			requirement.Priority.Code(),
			requirement.CreatedBy,
		).Scan(&requirement.ID, &requirement.Seq, &requirement.CreatedAt, &requirement.UpdatedAt)
	})
	if err != nil {
		return tracker.Requirement{}, fmt.Errorf("creating requirement: %w", err)
	}
	return requirement, nil
}

// UpdateRequirement implements tracker.RequirementStore.
func (s *Store) UpdateRequirement(ctx context.Context, requirement tracker.Requirement) error {
	const query = `UPDATE requirements
		SET epic_id = $3, title = $4, description = $5, acceptance_criteria = $6, priority = $7,
			archived_at = $8, updated_at = now()
		WHERE id = $1 AND project_id = $2`

	tag, err := s.pool.Exec(ctx, query,
		requirement.ID,
		requirement.ProjectID,
		requirement.EpicID,
		requirement.Title,
		requirement.Description,
		requirement.AcceptanceCriteria,
		requirement.Priority.Code(),
		requirement.ArchivedAt,
	)
	if err != nil {
		if isForeignKeyViolation(err) {
			return tracker.ErrNotFound
		}
		return fmt.Errorf("updating requirement %d: %w", requirement.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return tracker.ErrNotFound
	}
	return nil
}

// Requirements implements tracker.RequirementStore.
func (s *Store) Requirements(ctx context.Context, projectID int64) ([]tracker.Requirement, error) {
	const query = `SELECT ` + requirementColumns + ` FROM requirements WHERE project_id = $1 ORDER BY seq`
	return collect(ctx, s, query, scanRequirement, projectID)
}

// inProjectTx runs fn in a transaction that first locks the project row, so
// per-project sequence numbers are handed out one at a time. A missing
// project or a reference into another project gives tracker.ErrNotFound.
func (s *Store) inProjectTx(ctx context.Context, projectID int64, fn func(pgx.Tx) error) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var locked int64
		if err := tx.QueryRow(ctx, "SELECT id FROM projects WHERE id = $1 FOR UPDATE", projectID).
			Scan(&locked); err != nil {
			return err
		}
		return fn(tx)
	})
	if errors.Is(err, pgx.ErrNoRows) || isForeignKeyViolation(err) {
		return tracker.ErrNotFound
	}
	return err
}

// collect runs a query and scans every row with scan into a non-nil slice.
func collect[T any](
	ctx context.Context,
	s *Store,
	query string,
	scan func(pgx.Row) (T, error),
	args ...any,
) ([]T, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying: %w", err)
	}
	defer rows.Close()

	out := make([]T, 0)
	for rows.Next() {
		record, scanErr := scan(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scanning: %w", scanErr)
		}
		out = append(out, record)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating: %w", err)
	}
	return out, nil
}

func scanEpic(row pgx.Row) (tracker.Epic, error) {
	var (
		epic     tracker.Epic
		priority string
	)
	err := row.Scan(
		&epic.ID,
		&epic.ProjectID,
		&epic.Seq,
		&epic.Title,
		&epic.Description,
		&priority,
		&epic.CreatedBy,
		&epic.CreatedAt,
		&epic.UpdatedAt,
		&epic.ArchivedAt,
	)
	epic.Priority = tracker.ParsePriority(priority)
	return epic, err
}

func scanRequirement(row pgx.Row) (tracker.Requirement, error) {
	var (
		requirement tracker.Requirement
		priority    string
	)
	err := row.Scan(
		&requirement.ID,
		&requirement.ProjectID,
		&requirement.EpicID,
		&requirement.Seq,
		&requirement.Title,
		&requirement.Description,
		&requirement.AcceptanceCriteria,
		&priority,
		&requirement.CreatedBy,
		&requirement.CreatedAt,
		&requirement.UpdatedAt,
		&requirement.ArchivedAt,
	)
	requirement.Priority = tracker.ParsePriority(priority)
	return requirement, err
}

func isForeignKeyViolation(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == foreignKeyViolation
}
