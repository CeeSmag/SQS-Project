package tracker_test

import (
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestService_StartRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		steps      int
		archived   bool
		wantErr    error
		wantReason string
	}{
		{name: "qa starts a run", actor: carol, steps: 2},
		{name: "manager starts a run", actor: ada, steps: 1},
		{name: "analyst is forbidden", actor: bob, steps: 1, wantErr: tracker.ErrForbidden},
		{name: "outsider sees nothing", actor: eve, steps: 1, wantErr: tracker.ErrNotFound},
		{name: "needs a step", actor: carol, wantReason: tracker.ReasonNoSteps},
		{name: "archived test cannot run", actor: carol, steps: 1, archived: true, wantErr: tracker.ErrArchived},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tc := f.testCaseWithSteps("Login", tt.steps)
			if tt.archived {
				f.must(f.svc.SetTestCaseArchived(t.Context(), carol, f.project.ID, tc.ID, true))
			}

			run, err := f.svc.StartRun(t.Context(), tt.actor, f.project.ID, tc.ID)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			detail, err := f.svc.Run(t.Context(), bob, f.project.ID, run.ID)
			f.must(err)
			if detail.Code() != "TC-01 #1" || len(detail.Steps) != tt.steps || detail.Status != tracker.TestNotRun || !detail.IsLatest {
				t.Errorf("Run() = %+v, want TC-01 #1, %d steps not run", detail, tt.steps)
			}
		})
	}
}

func TestService_Run(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	tc := f.testCaseWithSteps("Login", 2)
	first := f.run(tc.ID)
	// Editing the test case after a run must not change the run's copy.
	f.must(f.svc.UpdateStep(ctx, carol, f.project.ID, tc.ID, 1, tracker.StepInput{Action: "Changed"}))
	second := f.run(tc.ID)

	old, err := f.svc.Run(ctx, bob, f.project.ID, first.ID)
	f.must(err)
	if old.IsLatest || old.Steps[0].Action != "step 1" {
		t.Errorf("first run = %+v, want history with the original step", old)
	}
	latest, err := f.svc.Run(ctx, bob, f.project.ID, second.ID)
	f.must(err)
	if !latest.IsLatest || latest.Seq != 2 || latest.Steps[0].Action != "Changed" {
		t.Errorf("second run = %+v, want latest #2 with the edited step", latest)
	}

	_, err = f.svc.Run(ctx, bob, f.project.ID, second.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
	_, err = f.svc.Run(ctx, eve, f.project.ID, second.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_RecordStepResult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		position   int
		result     tracker.StepResult
		wantErr    error
		wantReason string
		wantStatus tracker.TestStatus
	}{
		{
			name:       "qa fails a step",
			actor:      carol,
			position:   2,
			result:     tracker.StepResult{Outcome: tracker.StepFailed, Note: "  500 error  "},
			wantStatus: tracker.TestFailed,
		},
		{
			name:       "one pass leaves the run not run",
			actor:      ada,
			position:   1,
			result:     tracker.StepResult{Outcome: tracker.StepPassed},
			wantStatus: tracker.TestNotRun,
		},
		{name: "analyst is forbidden", actor: bob, position: 1, result: tracker.StepResult{Outcome: tracker.StepPassed}, wantErr: tracker.ErrForbidden},
		{name: "unknown outcome", actor: carol, position: 1, result: tracker.StepResult{}, wantReason: tracker.ReasonInvalid},
		{
			name:       "long note",
			actor:      carol,
			position:   1,
			result:     tracker.StepResult{Outcome: tracker.StepPassed, Note: strings.Repeat("a", 2001)},
			wantReason: tracker.ReasonTooLong,
		},
		{name: "missing step", actor: carol, position: 9, result: tracker.StepResult{Outcome: tracker.StepPassed}, wantErr: tracker.ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			run := f.run(f.testCaseWithSteps("Login", 2).ID)

			err := f.svc.RecordStepResult(t.Context(), tt.actor, f.project.ID, run.ID, tt.position, tt.result)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			detail, err := f.svc.Run(t.Context(), ada, f.project.ID, run.ID)
			f.must(err)
			step := detail.Steps[tt.position-1]
			if detail.Status != tt.wantStatus || step.Outcome != tt.result.Outcome || step.Note != strings.TrimSpace(tt.result.Note) {
				t.Errorf("run = %+v, step = %+v; want status %v", detail.RunSummary, step, tt.wantStatus)
			}
			if step.UpdatedBy != tt.actor.UserKey || step.UpdatedAt == nil {
				t.Errorf("step = %+v, want recorded by %s", step, tt.actor.UserKey)
			}
		})
	}
}

func TestService_RecordStepResult_onlyLatestRun(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	tc := f.testCaseWithSteps("Login", 1)
	old := f.run(tc.ID)
	f.run(tc.ID)
	passed := tracker.StepResult{Outcome: tracker.StepPassed}

	assertIs(t, f.svc.RecordStepResult(ctx, carol, f.project.ID, old.ID, 1, passed), tracker.ErrSuperseded)

	latest := f.run(tc.ID)
	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, tc.ID, true))
	assertIs(t, f.svc.RecordStepResult(ctx, carol, f.project.ID, latest.ID, 1, passed), tracker.ErrArchived)
}

func TestService_TestCaseRuns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	tc := f.testCaseWithSteps("Login", 2)
	other := f.testCaseWithSteps("Logout", 1)
	first := f.run(tc.ID)
	f.record(first.ID, 1, tracker.StepPassed)
	f.record(first.ID, 2, tracker.StepFailed)
	second := f.run(tc.ID)
	f.record(second.ID, 1, tracker.StepPassed)
	f.record(second.ID, 2, tracker.StepPassed)
	f.run(other.ID)

	runs, err := f.svc.TestCaseRuns(ctx, bob, f.project.ID, tc.ID)
	f.must(err)
	if len(runs) != 2 || runs[0].ID != second.ID || runs[1].ID != first.ID {
		t.Fatalf("TestCaseRuns() = %+v, want the two runs newest first", runs)
	}
	if runs[0].Status != tracker.TestPassed || !runs[0].IsLatest || runs[0].Passed != 2 {
		t.Errorf("latest run = %+v, want passed with 2 passed steps", runs[0])
	}
	if runs[1].Status != tracker.TestFailed || runs[1].IsLatest || runs[1].Failed != 1 || runs[1].Passed != 1 {
		t.Errorf("first run = %+v, want failed history", runs[1])
	}

	items, err := f.svc.TestCases(ctx, ada, f.project.ID, tracker.TestCaseFilter{})
	f.must(err)
	if items[0].Status != tracker.TestPassed || items[1].Status != tracker.TestNotRun {
		t.Errorf("TestCases() statuses = %v, %v; want passed, not run", items[0].Status, items[1].Status)
	}

	empty, err := f.svc.TestCaseRuns(ctx, bob, f.project.ID, tc.ID+1000)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("TestCaseRuns(no runs) = %#v, %v; want empty non-nil slice", empty, err)
	}
}

func TestService_RequirementRuns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	requirement := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	other := f.requirement(epic.ID, "Sign out", tracker.PriorityLow)
	linked := f.testCaseWithSteps("Valid login", 1, requirement.ID)
	unlinked := f.testCaseWithSteps("Logout", 1, other.ID)
	run := f.run(linked.ID)
	f.run(unlinked.ID)

	runs, err := f.svc.RequirementRuns(ctx, bob, f.project.ID, requirement.ID)
	f.must(err)
	if len(runs) != 1 || runs[0].ID != run.ID || runs[0].TestCase.ID != linked.ID {
		t.Errorf("RequirementRuns() = %+v, want only the linked test's run", runs)
	}
	_, err = f.svc.RequirementRuns(ctx, eve, f.project.ID, requirement.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

// TestService_derivedStatus walks the course rules end to end: a result QA
// records changes the test case, the requirement and the board at once.
func TestService_derivedStatus(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	requirement := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	a := f.testCaseWithSteps("Valid login", 2, requirement.ID)
	b := f.testCaseWithSteps("Wrong password", 1, requirement.ID)
	sprint := f.sprint("Sprint 1")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, requirement.ID))

	status := func() tracker.RequirementStatus {
		t.Helper()
		detail, err := f.svc.Requirement(ctx, ada, f.project.ID, requirement.ID)
		f.must(err)
		return detail.Status
	}

	if got := status(); got != tracker.RequirementWaiting {
		t.Fatalf("before any run status = %v, want waiting", got)
	}

	runA := f.run(a.ID)
	f.record(runA.ID, 1, tracker.StepPassed)
	f.record(runA.ID, 2, tracker.StepPassed)
	if got := status(); got != tracker.RequirementWaiting {
		t.Errorf("one of two tests passed: status = %v, want waiting", got)
	}

	runB := f.run(b.ID)
	f.record(runB.ID, 1, tracker.StepFailed)
	if got := status(); got != tracker.RequirementFailed {
		t.Errorf("a test failed: status = %v, want failed", got)
	}
	board, err := f.svc.Board(ctx, carol, f.project.ID, sprint.ID)
	f.must(err)
	if len(board.Failed) != 1 || len(board.Waiting) != 0 || board.Total() != 1 {
		t.Errorf("board = %+v, want the requirement in failed", board)
	}

	rerun := f.run(b.ID)
	if got := status(); got != tracker.RequirementWaiting {
		t.Errorf("new run not done yet: status = %v, want waiting", got)
	}
	f.record(rerun.ID, 1, tracker.StepPassed)
	if got := status(); got != tracker.RequirementVerified {
		t.Errorf("all tests passed: status = %v, want verified", got)
	}
	board, err = f.svc.Board(ctx, carol, f.project.ID, sprint.ID)
	f.must(err)
	if len(board.Verified) != 1 {
		t.Errorf("board = %+v, want the requirement verified", board)
	}

	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, b.ID, true))
	f.record(f.run(a.ID).ID, 1, tracker.StepFailed)
	if got := status(); got != tracker.RequirementFailed {
		t.Errorf("latest run of a failed: status = %v, want failed", got)
	}
}

// testCaseWithSteps creates a test case with steps "step 1".."step n".
func (f *fixture) testCaseWithSteps(title string, steps int, requirementIDs ...int64) tracker.TestCase {
	f.t.Helper()
	tc := f.testCase(title, requirementIDs...)
	for i := range steps {
		f.must(f.svc.AddStep(f.t.Context(), carol, f.project.ID, tc.ID, tracker.StepInput{Action: "step " + string(rune('1'+i))}))
	}
	return tc
}

func (f *fixture) run(testCaseID int64) tracker.TestRun {
	f.t.Helper()
	run, err := f.svc.StartRun(f.t.Context(), carol, f.project.ID, testCaseID)
	f.must(err)
	return run
}

func (f *fixture) record(runID int64, position int, outcome tracker.StepOutcome) {
	f.t.Helper()
	f.must(f.svc.RecordStepResult(f.t.Context(), carol, f.project.ID, runID, position, tracker.StepResult{Outcome: outcome}))
}
