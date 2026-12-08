package memory

import (
	"cmp"
	"context"
	"slices"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// CreateRun implements tracker.RunStore.
func (s *Store) CreateRun(_ context.Context, run tracker.TestRun, steps []tracker.TestStep) (tracker.TestRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if tc, ok := s.testCases[run.TestCaseID]; !ok || tc.ProjectID != run.ProjectID {
		return tracker.TestRun{}, tracker.ErrNotFound
	}
	highest := 0
	for _, other := range s.runs {
		if other.TestCaseID == run.TestCaseID {
			highest = max(highest, other.Seq)
		}
	}

	run.ID = s.newIDLocked("test_runs")
	run.Seq = highest + 1
	run.StartedAt = s.now()
	s.runs[run.ID] = run

	copied := make([]tracker.RunStep, 0, len(steps))
	for _, step := range steps {
		copied = append(copied, tracker.RunStep{
			RunID:    run.ID,
			Position: step.Position,
			Action:   step.Action,
			Expected: step.Expected,
			Outcome:  tracker.StepNotRun,
		})
	}
	s.runSteps[run.ID] = copied
	return run, nil
}

// Runs implements tracker.RunStore.
func (s *Store) Runs(_ context.Context, projectID int64) ([]tracker.TestRun, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	runs := make([]tracker.TestRun, 0)
	for _, run := range s.runs {
		if run.ProjectID == projectID {
			runs = append(runs, run)
		}
	}
	slices.SortFunc(runs, func(a, b tracker.TestRun) int { return cmp.Compare(a.ID, b.ID) })
	return runs, nil
}

// RunSteps implements tracker.RunStore.
func (s *Store) RunSteps(_ context.Context, runIDs []int64) ([]tracker.RunStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ids := slices.Clone(runIDs)
	slices.Sort(ids)
	steps := make([]tracker.RunStep, 0)
	for _, id := range slices.Compact(ids) {
		steps = append(steps, s.runSteps[id]...)
	}
	return steps, nil
}

// SetStepResult implements tracker.RunStore.
func (s *Store) SetStepResult(
	_ context.Context,
	runID int64,
	position int,
	result tracker.StepResult,
	userKey string,
) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	steps := s.runSteps[runID]
	i := slices.IndexFunc(steps, func(step tracker.RunStep) bool { return step.Position == position })
	if i < 0 {
		return tracker.ErrNotFound
	}
	now := s.now()
	steps[i].Outcome, steps[i].Note = result.Outcome, result.Note
	steps[i].UpdatedBy, steps[i].UpdatedAt = userKey, &now
	return nil
}
