package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const (
	// uniqueViolation is the PostgreSQL SQLSTATE for a duplicate key.
	uniqueViolation = "23505"
	// oneActiveIndex is the partial unique index allowing one active sprint
	// per project.
	oneActiveIndex = "sprints_one_active_idx"

	sprintColumns = `id, project_id, seq, name, goal, state, created_by, created_at, updated_at,
		started_at, closed_at`
)

// CreateSprint implements tracker.SprintStore.
func (s *Store) CreateSprint(ctx context.Context, sprint tracker.Sprint) (tracker.Sprint, error) {
	const query = `INSERT INTO sprints (project_id, seq, name, goal, state, created_by)
		VALUES ($1, (SELECT coalesce(max(seq), 0) + 1 FROM sprints WHERE project_id = $1), $2, $3, $4, $5)
		RETURNING id, seq, created_at, updated_at`

	err := s.inProjectTx(ctx, sprint.ProjectID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, query,
			sprint.ProjectID, sprint.Name, sprint.Goal, sprint.State.Code(), sprint.CreatedBy,
		).Scan(&sprint.ID, &sprint.Seq, &sprint.CreatedAt, &sprint.UpdatedAt)
	})
	if err != nil {
		return tracker.Sprint{}, fmt.Errorf("creating sprint: %w", err)
	}
	return sprint, nil
}

// UpdateSprint implements tracker.SprintStore.
func (s *Store) UpdateSprint(ctx context.Context, sprint tracker.Sprint) error {
	const query = `UPDATE sprints
		SET name = $3, goal = $4, state = $5, started_at = $6, closed_at = $7, updated_at = now()
		WHERE id = $1 AND project_id = $2`

	tag, err := s.pool.Exec(ctx, query,
		sprint.ID,
		sprint.ProjectID,
		sprint.Name,
		sprint.Goal,
		sprint.State.Code(),
		sprint.StartedAt,
		sprint.ClosedAt,
	)
	if err != nil {
		if isUniqueViolation(err, oneActiveIndex) {
			return &tracker.ValidationError{Field: "state", Reason: tracker.ReasonActiveExists}
		}
		return fmt.Errorf("updating sprint %d: %w", sprint.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return tracker.ErrNotFound
	}
	return nil
}

// Sprints implements tracker.SprintStore.
func (s *Store) Sprints(ctx context.Context, projectID int64) ([]tracker.Sprint, error) {
	const query = `SELECT ` + sprintColumns + ` FROM sprints WHERE project_id = $1 ORDER BY seq`
	return collect(ctx, s, query, scanSprint, projectID)
}

// SprintItems implements tracker.SprintStore.
func (s *Store) SprintItems(ctx context.Context, projectID int64) ([]tracker.SprintItem, error) {
	const query = `SELECT sprint_id, requirement_id FROM sprint_requirements
		WHERE project_id = $1 ORDER BY sprint_id, requirement_id`
	return collect(ctx, s, query, func(row pgx.Row) (tracker.SprintItem, error) {
		var item tracker.SprintItem
		err := row.Scan(&item.SprintID, &item.RequirementID)
		return item, err
	}, projectID)
}

// AddSprintItem implements tracker.SprintStore.
func (s *Store) AddSprintItem(ctx context.Context, projectID int64, item tracker.SprintItem) error {
	const query = `INSERT INTO sprint_requirements (project_id, sprint_id, requirement_id)
		VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`

	if _, err := s.pool.Exec(ctx, query, projectID, item.SprintID, item.RequirementID); err != nil {
		if isForeignKeyViolation(err) {
			return tracker.ErrNotFound
		}
		return fmt.Errorf("adding requirement %d to sprint %d: %w", item.RequirementID, item.SprintID, err)
	}
	return nil
}

// RemoveSprintItem implements tracker.SprintStore.
func (s *Store) RemoveSprintItem(ctx context.Context, item tracker.SprintItem) error {
	const query = `DELETE FROM sprint_requirements WHERE sprint_id = $1 AND requirement_id = $2`
	if _, err := s.pool.Exec(ctx, query, item.SprintID, item.RequirementID); err != nil {
		return fmt.Errorf("removing requirement %d from sprint %d: %w", item.RequirementID, item.SprintID, err)
	}
	return nil
}

func scanSprint(row pgx.Row) (tracker.Sprint, error) {
	var (
		sprint tracker.Sprint
		state  string
	)
	err := row.Scan(
		&sprint.ID,
		&sprint.ProjectID,
		&sprint.Seq,
		&sprint.Name,
		&sprint.Goal,
		&state,
		&sprint.CreatedBy,
		&sprint.CreatedAt,
		&sprint.UpdatedAt,
		&sprint.StartedAt,
		&sprint.ClosedAt,
	)
	sprint.State = tracker.ParseSprintState(state)
	return sprint, err
}

func isUniqueViolation(err error, constraint string) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == uniqueViolation && pgErr.ConstraintName == constraint
}
