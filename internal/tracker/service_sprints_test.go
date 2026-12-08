package tracker_test

import (
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestService_Sprints(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityHigh)
	first := f.sprint("Sprint 1")
	f.sprint("Sprint 2")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, first.ID, requirement.ID))

	list, err := f.svc.Sprints(ctx, carol, f.project.ID)
	f.must(err)
	if len(list) != 2 || list[0].Code() != "SP-01" || list[0].RequirementCount != 1 || list[1].RequirementCount != 0 {
		t.Errorf("Sprints() = %+v, want SP-01 with one requirement and an empty SP-02", list)
	}
	_, err = f.svc.Sprints(ctx, eve, f.project.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_Sprint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	in := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	f.requirement(epic.ID, "Sign out", tracker.PriorityLow)
	sprint := f.sprint("Sprint 1")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, in.ID))

	detail, err := f.svc.Sprint(ctx, bob, f.project.ID, sprint.ID)
	f.must(err)
	if len(detail.Requirements) != 1 || detail.Requirements[0].ID != in.ID || detail.Requirements[0].Status != tracker.RequirementWaiting {
		t.Errorf("Sprint() = %+v, want only the planned requirement, waiting", detail)
	}
	_, err = f.svc.Sprint(ctx, bob, f.project.ID, sprint.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_CreateSprint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		input      tracker.SprintInput
		wantErr    error
		wantReason string
	}{
		{name: "manager creates planned sprint", actor: ada, input: tracker.SprintInput{Name: " Sprint 1 ", Goal: " Login "}},
		{name: "analyst is forbidden", actor: bob, input: tracker.SprintInput{Name: "x"}, wantErr: tracker.ErrForbidden},
		{name: "qa is forbidden", actor: carol, input: tracker.SprintInput{Name: "x"}, wantErr: tracker.ErrForbidden},
		{name: "requires a name", actor: ada, input: tracker.SprintInput{Name: " "}, wantReason: tracker.ReasonRequired},
		{
			name:       "limits goal length",
			actor:      ada,
			input:      tracker.SprintInput{Name: "x", Goal: strings.Repeat("a", 2001)},
			wantReason: tracker.ReasonTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)

			sprint, err := f.svc.CreateSprint(t.Context(), tt.actor, f.project.ID, tt.input)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			if sprint.Name != "Sprint 1" || sprint.Goal != "Login" || sprint.State != tracker.SprintPlanned || sprint.Code() != "SP-01" {
				t.Errorf("CreateSprint() = %+v, want trimmed planned SP-01", sprint)
			}
		})
	}
}

func TestService_UpdateSprint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	sprint := f.sprint("Sprint 1")
	f.must(f.svc.UpdateSprint(ctx, ada, f.project.ID, sprint.ID, tracker.SprintInput{Name: "Renamed", Goal: "Ship"}))
	detail, err := f.svc.Sprint(ctx, ada, f.project.ID, sprint.ID)
	f.must(err)
	if detail.Name != "Renamed" || detail.Goal != "Ship" {
		t.Errorf("Sprint() = %+v, want renamed", detail.Sprint)
	}

	assertIs(t, f.svc.UpdateSprint(ctx, bob, f.project.ID, sprint.ID, tracker.SprintInput{Name: "x"}), tracker.ErrForbidden)
	assertValidation(t, f.svc.UpdateSprint(ctx, ada, f.project.ID, sprint.ID, tracker.SprintInput{}), tracker.ReasonRequired)

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintActive))
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintClosed))
	assertIs(t, f.svc.UpdateSprint(ctx, ada, f.project.ID, sprint.ID, tracker.SprintInput{Name: "x"}), tracker.ErrClosed)
}

func TestService_SetSprintState(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	first := f.sprint("Sprint 1")
	second := f.sprint("Sprint 2")

	assertValidation(t, f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintClosed), tracker.ReasonInvalid)
	assertValidation(t, f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintUnknown), tracker.ReasonInvalid)

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintActive))
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintActive))
	detail, err := f.svc.Sprint(ctx, ada, f.project.ID, first.ID)
	f.must(err)
	if detail.State != tracker.SprintActive || detail.StartedAt == nil || detail.ClosedAt != nil {
		t.Errorf("after start = %+v, want active with a start time", detail.Sprint)
	}

	assertValidation(t, f.svc.SetSprintState(ctx, ada, f.project.ID, second.ID, tracker.SprintActive), tracker.ReasonActiveExists)
	assertIs(t, f.svc.SetSprintState(ctx, carol, f.project.ID, first.ID, tracker.SprintClosed), tracker.ErrForbidden)
	assertIs(t, f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID+1000, tracker.SprintClosed), tracker.ErrNotFound)

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintClosed))
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintClosed))
	detail, err = f.svc.Sprint(ctx, ada, f.project.ID, first.ID)
	f.must(err)
	if detail.State != tracker.SprintClosed || detail.ClosedAt == nil {
		t.Errorf("after close = %+v, want closed with a close time", detail.Sprint)
	}
	assertIs(t, f.svc.SetSprintState(ctx, ada, f.project.ID, first.ID, tracker.SprintActive), tracker.ErrClosed)

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, second.ID, tracker.SprintActive))
}

func TestService_AddToSprint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	active := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	archived := f.requirement(epic.ID, "Old", tracker.PriorityLow)
	f.must(f.svc.SetRequirementArchived(ctx, ada, f.project.ID, archived.ID, true))
	sprint := f.sprint("Sprint 1")

	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, active.ID))
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, active.ID))
	assertValidation(t, f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, archived.ID), tracker.ReasonInvalid)
	assertValidation(t, f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, 9999), tracker.ReasonInvalid)
	assertIs(t, f.svc.AddToSprint(ctx, bob, f.project.ID, sprint.ID, active.ID), tracker.ErrForbidden)
	assertIs(t, f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID+1000, active.ID), tracker.ErrNotFound)

	detail, err := f.svc.Sprint(ctx, ada, f.project.ID, sprint.ID)
	f.must(err)
	if len(detail.Requirements) != 1 {
		t.Errorf("Sprint().Requirements = %+v, want one", detail.Requirements)
	}

	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintActive))
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintClosed))
	assertIs(t, f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, active.ID), tracker.ErrClosed)
}

func TestService_RemoveFromSprint(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityHigh)
	sprint := f.sprint("Sprint 1")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, requirement.ID))

	assertIs(t, f.svc.RemoveFromSprint(ctx, carol, f.project.ID, sprint.ID, requirement.ID), tracker.ErrForbidden)
	f.must(f.svc.RemoveFromSprint(ctx, ada, f.project.ID, sprint.ID, requirement.ID))
	f.must(f.svc.RemoveFromSprint(ctx, ada, f.project.ID, sprint.ID, requirement.ID))

	detail, err := f.svc.Sprint(ctx, ada, f.project.ID, sprint.ID)
	f.must(err)
	if len(detail.Requirements) != 0 {
		t.Errorf("Sprint().Requirements = %+v, want none", detail.Requirements)
	}
}

func (f *fixture) sprint(name string) tracker.Sprint {
	f.t.Helper()
	sprint, err := f.svc.CreateSprint(f.t.Context(), ada, f.project.ID, tracker.SprintInput{Name: name})
	f.must(err)
	return sprint
}
