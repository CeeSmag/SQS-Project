package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// CreateRun implements tracker.RunStore.
func (s *Store) CreateRun(ctx context.Context, run tracker.TestRun, steps []tracker.TestStep) (tracker.TestRun, error) {
	const insertRun = `INSERT INTO test_runs (project_id, test_case_id, seq, started_by)
		VALUES ($1, $2, (SELECT coalesce(max(seq), 0) + 1 FROM test_runs WHERE test_case_id = $2), $3)
		RETURNING id, seq, started_at`
	const insertSteps = `INSERT INTO run_steps (run_id, position, action, expected)
		SELECT $1, step.position, step.action, step.expected
		FROM unnest($2::integer[], $3::text[], $4::text[]) AS step (position, action, expected)`

	positions := make([]int, 0, len(steps))
	actions := make([]string, 0, len(steps))
	expected := make([]string, 0, len(steps))
	for _, step := range steps {
		positions = append(positions, step.Position)
		actions = append(actions, step.Action)
		expected = append(expected, step.Expected)
	}

	// The project row lock in inProjectTx also serializes run numbers.
	err := s.inProjectTx(ctx, run.ProjectID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, insertRun, run.ProjectID, run.TestCaseID, run.StartedBy).
			Scan(&run.ID, &run.Seq, &run.StartedAt)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, insertSteps, run.ID, positions, actions, expected)
		return err
	})
	if err != nil {
		return tracker.TestRun{}, fmt.Errorf("creating run: %w", err)
	}
	return run, nil
}

// Runs implements tracker.RunStore.
func (s *Store) Runs(ctx context.Context, projectID int64) ([]tracker.TestRun, error) {
	const query = `SELECT id, project_id, test_case_id, seq, started_by, started_at
		FROM test_runs WHERE project_id = $1 ORDER BY id`
	return collect(ctx, s, query, func(row pgx.Row) (tracker.TestRun, error) {
		var run tracker.TestRun
		err := row.Scan(&run.ID, &run.ProjectID, &run.TestCaseID, &run.Seq, &run.StartedBy, &run.StartedAt)
		return run, err
	}, projectID)
}

// RunSteps implements tracker.RunStore.
func (s *Store) RunSteps(ctx context.Context, runIDs []int64) ([]tracker.RunStep, error) {
	if len(runIDs) == 0 {
		return make([]tracker.RunStep, 0), nil
	}
	const query = `SELECT run_id, position, action, expected, outcome, note, coalesce(updated_by, ''), updated_at
		FROM run_steps WHERE run_id = ANY($1) ORDER BY run_id, position`
	return collect(ctx, s, query, scanRunStep, runIDs)
}

// SetStepResult implements tracker.RunStore.
func (s *Store) SetStepResult(
	ctx context.Context,
	runID int64,
	position int,
	result tracker.StepResult,
	userKey string,
) error {
	const query = `UPDATE run_steps SET outcome = $3, note = $4, updated_by = $5, updated_at = now()
		WHERE run_id = $1 AND position = $2`

	tag, err := s.pool.Exec(ctx, query, runID, position, result.Outcome.Code(), result.Note, userKey)
	if err != nil {
		return fmt.Errorf("recording step %d of run %d: %w", position, runID, err)
	}
	if tag.RowsAffected() == 0 {
		return tracker.ErrNotFound
	}
	return nil
}

func scanRunStep(row pgx.Row) (tracker.RunStep, error) {
	var (
		step    tracker.RunStep
		outcome string
	)
	err := row.Scan(
		&step.RunID,
		&step.Position,
		&step.Action,
		&step.Expected,
		&outcome,
		&step.Note,
		&step.UpdatedBy,
		&step.UpdatedAt,
	)
	step.Outcome = tracker.ParseStepOutcome(outcome)
	return step, err
}
