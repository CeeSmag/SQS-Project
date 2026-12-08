package trackertest

import (
	"errors"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func runContract(t *testing.T, newStore func(t *testing.T) tracker.Store) {
	t.Helper()

	t.Run("run copies steps and numbers runs per test case", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		first := mustTestCase(t, store, project.ID, "Login")
		second := mustTestCase(t, store, project.ID, "Logout")
		steps := []tracker.TestStep{
			{Position: 1, Action: "Open", Expected: "Form"},
			{Position: 2, Action: "Submit"},
		}

		a := mustRun(t, store, project.ID, first.ID, steps)
		b := mustRun(t, store, project.ID, first.ID, steps[:1])
		c := mustRun(t, store, project.ID, second.ID, steps)
		if a.Seq != 1 || b.Seq != 2 || c.Seq != 1 || a.StartedAt.IsZero() || a.StartedBy != "idp:ada" {
			t.Errorf("run seqs = %d, %d, %d (a = %+v); want 1, 2, 1", a.Seq, b.Seq, c.Seq, a)
		}

		runs, err := store.Runs(ctx, project.ID)
		if err != nil || len(runs) != 3 || runs[0].ID != a.ID || runs[2].ID != c.ID {
			t.Errorf("Runs() = %+v, %v; want all three oldest first", runs, err)
		}

		got, err := store.RunSteps(ctx, []int64{c.ID, a.ID})
		if err != nil || len(got) != 4 {
			t.Fatalf("RunSteps() = %+v, %v; want four steps", got, err)
		}
		want := tracker.RunStep{RunID: a.ID, Position: 1, Action: "Open", Expected: "Form", Outcome: tracker.StepNotRun}
		if got[0] != want || got[1].Position != 2 || got[2].RunID != c.ID {
			t.Errorf("RunSteps() = %+v, want a's steps then c's, not run", got)
		}

		none, err := store.RunSteps(ctx, nil)
		if err != nil || none == nil || len(none) != 0 {
			t.Errorf("RunSteps(nil) = %#v, %v; want empty non-nil slice", none, err)
		}
	})

	t.Run("run stays inside the project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		other := mustProject(t, store, "Other")
		tc := mustTestCase(t, store, other.ID, "Theirs")

		_, err := store.CreateRun(ctx, tracker.TestRun{
			ProjectID:  project.ID,
			TestCaseID: tc.ID,
			StartedBy:  "idp:ada",
		}, []tracker.TestStep{{Position: 1, Action: "x"}})
		if !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("CreateRun(foreign test case) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("step result is recorded", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		tc := mustTestCase(t, store, project.ID, "Login")
		run := mustRun(t, store, project.ID, tc.ID, []tracker.TestStep{{Position: 1, Action: "Open"}, {Position: 2, Action: "Submit"}})

		result := tracker.StepResult{Outcome: tracker.StepFailed, Note: "500 error"}
		if err := store.SetStepResult(ctx, run.ID, 2, result, "idp:ada"); err != nil {
			t.Fatalf("SetStepResult() error = %v", err)
		}
		steps, err := store.RunSteps(ctx, []int64{run.ID})
		if err != nil || len(steps) != 2 {
			t.Fatalf("RunSteps() = %+v, %v", steps, err)
		}
		got := steps[1]
		if got.Outcome != tracker.StepFailed || got.Note != "500 error" || got.UpdatedBy != "idp:ada" || got.UpdatedAt == nil {
			t.Errorf("step 2 = %+v, want the failed result with author and time", got)
		}
		if steps[0].Outcome != tracker.StepNotRun || steps[0].UpdatedAt != nil {
			t.Errorf("step 1 = %+v, want untouched", steps[0])
		}

		if err = store.SetStepResult(ctx, run.ID, 3, result, "idp:ada"); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("SetStepResult(missing step) error = %v, want ErrNotFound", err)
		}
	})
}

func mustRun(t *testing.T, store tracker.Store, projectID, testCaseID int64, steps []tracker.TestStep) tracker.TestRun {
	t.Helper()
	run, err := store.CreateRun(t.Context(), tracker.TestRun{
		ProjectID:  projectID,
		TestCaseID: testCaseID,
		StartedBy:  "idp:ada",
	}, steps)
	if err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	return run
}
