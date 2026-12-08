package tracker_test

import (
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestService_Board(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	waiting := f.requirement(epic.ID, "Waiting", tracker.PriorityLow)
	failed := f.requirement(epic.ID, "Failed", tracker.PriorityHigh)
	verified := f.requirement(epic.ID, "Verified", tracker.PriorityMedium)
	outside := f.requirement(epic.ID, "Not planned", tracker.PriorityMedium)
	sprint := f.sprint("Sprint 1")
	for _, r := range []tracker.Requirement{waiting, failed, verified} {
		f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, r.ID))
	}

	failing := f.run(f.testCaseWithSteps("F", 1, failed.ID).ID)
	f.record(failing.ID, 1, tracker.StepFailed)
	passing := f.run(f.testCaseWithSteps("V", 1, verified.ID, outside.ID).ID)
	f.record(passing.ID, 1, tracker.StepPassed)

	board, err := f.svc.Board(ctx, bob, f.project.ID, sprint.ID)
	f.must(err)
	if board.Sprint.ID != sprint.ID || board.Total() != 3 {
		t.Fatalf("Board() = %+v, want the sprint's three requirements", board)
	}
	if board.Waiting[0].ID != waiting.ID || board.Failed[0].ID != failed.ID || board.Verified[0].ID != verified.ID {
		t.Errorf("Board() columns = %+v / %+v / %+v, want one requirement each", board.Waiting, board.Failed, board.Verified)
	}

	_, err = f.svc.Board(ctx, eve, f.project.ID, sprint.ID)
	assertIs(t, err, tracker.ErrNotFound)
	_, err = f.svc.Board(ctx, bob, f.project.ID, sprint.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_CurrentSprint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	if _, ok, err := f.svc.CurrentSprint(ctx, bob, f.project.ID); err != nil || ok {
		t.Fatalf("CurrentSprint(no sprints) ok = %v, err = %v; want false, nil", ok, err)
	}

	first := f.sprint("Sprint 1")
	second := f.sprint("Sprint 2")
	got, ok, err := f.svc.CurrentSprint(ctx, bob, f.project.ID)
	if err != nil || !ok || got.ID != second.ID {
		t.Errorf("CurrentSprint() = %+v, %v, %v; want the newest sprint", got, ok, err)
	}

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintActive))
	got, ok, err = f.svc.CurrentSprint(ctx, bob, f.project.ID)
	if err != nil || !ok || got.ID != first.ID {
		t.Errorf("CurrentSprint() = %+v, %v, %v; want the active sprint", got, ok, err)
	}

	_, _, err = f.svc.CurrentSprint(ctx, eve, f.project.ID)
	assertIs(t, err, tracker.ErrNotFound)
}
