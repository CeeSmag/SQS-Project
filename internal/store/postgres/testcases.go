package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const testCaseColumns = `id, project_id, seq, title, description, created_by, created_at, updated_at, archived_at`

// CreateTestCase implements tracker.TestCaseStore.
func (s *Store) CreateTestCase(
	ctx context.Context,
	tc tracker.TestCase,
	steps []tracker.StepInput,
	requirementIDs []int64,
) (tracker.TestCase, error) {
	const query = `INSERT INTO test_cases (project_id, seq, title, description, created_by)
		VALUES ($1, (SELECT coalesce(max(seq), 0) + 1 FROM test_cases WHERE project_id = $1), $2, $3, $4)
		RETURNING id, seq, created_at, updated_at`

	err := s.inProjectTx(ctx, tc.ProjectID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, query, tc.ProjectID, tc.Title, tc.Description, tc.CreatedBy).
			Scan(&tc.ID, &tc.Seq, &tc.CreatedAt, &tc.UpdatedAt)
		if err != nil {
			return err
		}
		if err = insertSteps(ctx, tx, tc.ID, steps); err != nil {
			return err
		}
		return insertLinks(ctx, tx, tc.ProjectID, tc.ID, requirementIDs)
	})
	if err != nil {
		return tracker.TestCase{}, fmt.Errorf("creating test case: %w", err)
	}
	return tc, nil
}

// UpdateTestCase implements tracker.TestCaseStore.
func (s *Store) UpdateTestCase(ctx context.Context, tc tracker.TestCase, requirementIDs []int64) error {
	const update = `UPDATE test_cases
		SET title = $3, description = $4, archived_at = $5, updated_at = now()
		WHERE id = $1 AND project_id = $2`

	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, update, tc.ID, tc.ProjectID, tc.Title, tc.Description, tc.ArchivedAt)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tracker.ErrNotFound
		}
		if _, err = tx.Exec(ctx, `DELETE FROM test_case_requirements WHERE test_case_id = $1`, tc.ID); err != nil {
			return err
		}
		return insertLinks(ctx, tx, tc.ProjectID, tc.ID, requirementIDs)
	})
	switch {
	case errors.Is(err, tracker.ErrNotFound), isForeignKeyViolation(err):
		return tracker.ErrNotFound
	case err != nil:
		return fmt.Errorf("updating test case %d: %w", tc.ID, err)
	default:
		return nil
	}
}

// TestCases implements tracker.TestCaseStore.
func (s *Store) TestCases(ctx context.Context, projectID int64) ([]tracker.TestCase, error) {
	const query = `SELECT ` + testCaseColumns + ` FROM test_cases WHERE project_id = $1 ORDER BY seq`
	return collect(ctx, s, query, scanTestCase, projectID)
}

// Links implements tracker.TestCaseStore.
func (s *Store) Links(ctx context.Context, projectID int64) ([]tracker.Link, error) {
	const query = `SELECT test_case_id, requirement_id FROM test_case_requirements
		WHERE project_id = $1 ORDER BY test_case_id, requirement_id`
	return collect(ctx, s, query, func(row pgx.Row) (tracker.Link, error) {
		var link tracker.Link
		err := row.Scan(&link.TestCaseID, &link.RequirementID)
		return link, err
	}, projectID)
}

// Steps implements tracker.TestCaseStore.
func (s *Store) Steps(ctx context.Context, testCaseID int64) ([]tracker.TestStep, error) {
	const query = `SELECT position, action, expected FROM test_steps WHERE test_case_id = $1 ORDER BY position`
	return collect(ctx, s, query, func(row pgx.Row) (tracker.TestStep, error) {
		var step tracker.TestStep
		err := row.Scan(&step.Position, &step.Action, &step.Expected)
		return step, err
	}, testCaseID)
}

// ReplaceSteps implements tracker.TestCaseStore.
func (s *Store) ReplaceSteps(ctx context.Context, testCaseID int64, steps []tracker.StepInput) error {
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// Updating the row first also locks it, so concurrent edits of one
		// test case's steps run one after the other.
		tag, err := tx.Exec(ctx, `UPDATE test_cases SET updated_at = now() WHERE id = $1`, testCaseID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return tracker.ErrNotFound
		}
		if _, err = tx.Exec(ctx, `DELETE FROM test_steps WHERE test_case_id = $1`, testCaseID); err != nil {
			return err
		}
		return insertSteps(ctx, tx, testCaseID, steps)
	})
	switch {
	case errors.Is(err, tracker.ErrNotFound):
		return tracker.ErrNotFound
	case err != nil:
		return fmt.Errorf("replacing steps of test case %d: %w", testCaseID, err)
	default:
		return nil
	}
}

// insertSteps stores steps at positions 1..n in slice order.
func insertSteps(ctx context.Context, tx pgx.Tx, testCaseID int64, steps []tracker.StepInput) error {
	if len(steps) == 0 {
		return nil
	}
	const query = `INSERT INTO test_steps (test_case_id, position, action, expected)
		SELECT $1, step.position::integer, step.action, step.expected
		FROM unnest($2::text[], $3::text[]) WITH ORDINALITY AS step (action, expected, position)`

	actions := make([]string, 0, len(steps))
	expected := make([]string, 0, len(steps))
	for _, step := range steps {
		actions = append(actions, step.Action)
		expected = append(expected, step.Expected)
	}
	_, err := tx.Exec(ctx, query, testCaseID, actions, expected)
	return err
}

// insertLinks links the test case to each requirement. The composite foreign
// key refuses a requirement of another project.
func insertLinks(ctx context.Context, tx pgx.Tx, projectID, testCaseID int64, requirementIDs []int64) error {
	if len(requirementIDs) == 0 {
		return nil
	}
	const query = `INSERT INTO test_case_requirements (project_id, test_case_id, requirement_id)
		SELECT $1, $2, unnest($3::bigint[])`
	_, err := tx.Exec(ctx, query, projectID, testCaseID, requirementIDs)
	return err
}

func scanTestCase(row pgx.Row) (tracker.TestCase, error) {
	var tc tracker.TestCase
	err := row.Scan(
		&tc.ID,
		&tc.ProjectID,
		&tc.Seq,
		&tc.Title,
		&tc.Description,
		&tc.CreatedBy,
		&tc.CreatedAt,
		&tc.UpdatedAt,
		&tc.ArchivedAt,
	)
	return tc, err
}
