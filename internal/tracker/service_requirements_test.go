package tracker_test

import (
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestService_Epics(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	f.epic("Login")

	epics, err := f.svc.Epics(ctx, carol, f.project.ID)
	if err != nil || len(epics) != 1 || epics[0].Code() != "EP-01" {
		t.Errorf("Epics(qa) = %+v, %v; want one epic EP-01", epics, err)
	}
	_, err = f.svc.Epics(ctx, eve, f.project.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_Epic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	epic := f.epic("Login")

	got, err := f.svc.Epic(t.Context(), bob, f.project.ID, epic.ID)
	if err != nil || got.Title != "Login" {
		t.Errorf("Epic() = %+v, %v; want Login", got, err)
	}
	_, err = f.svc.Epic(t.Context(), bob, f.project.ID, epic.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_CreateEpic(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		input      tracker.EpicInput
		wantErr    error
		wantReason string
	}{
		{name: "manager creates", actor: ada, input: tracker.EpicInput{Title: " Login ", Priority: tracker.PriorityHigh}},
		{name: "analyst is forbidden", actor: bob, input: tracker.EpicInput{Title: "X", Priority: tracker.PriorityLow}, wantErr: tracker.ErrForbidden},
		{name: "qa is forbidden", actor: carol, input: tracker.EpicInput{Title: "X", Priority: tracker.PriorityLow}, wantErr: tracker.ErrForbidden},
		{name: "title is required", actor: ada, input: tracker.EpicInput{Priority: tracker.PriorityLow}, wantReason: tracker.ReasonRequired},
		{name: "priority is required", actor: ada, input: tracker.EpicInput{Title: "X"}, wantReason: tracker.ReasonInvalid},
		{
			name:       "title has a limit",
			actor:      ada,
			input:      tracker.EpicInput{Title: strings.Repeat("e", 121), Priority: tracker.PriorityLow},
			wantReason: tracker.ReasonTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)

			epic, err := f.svc.CreateEpic(t.Context(), tt.actor, f.project.ID, tt.input)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason == "" && (epic.Title != "Login" || epic.Seq != 1 || epic.CreatedBy != ada.UserKey) {
				t.Errorf("CreateEpic() = %+v, want trimmed EP-01 by ada", epic)
			}
		})
	}
}

func TestService_UpdateEpic(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	epic := f.epic("Login")

	f.must(f.svc.UpdateEpic(ctx, ada, f.project.ID, epic.ID, tracker.EpicInput{
		Title:       "Sign-in",
		Description: "SSO",
		Priority:    tracker.PriorityCritical,
	}))
	got, err := f.svc.Epic(ctx, ada, f.project.ID, epic.ID)
	if err != nil || got.Title != "Sign-in" || got.Priority != tracker.PriorityCritical {
		t.Errorf("epic after update = %+v, %v", got, err)
	}

	input := tracker.EpicInput{Title: "X", Priority: tracker.PriorityLow}
	assertIs(t, f.svc.UpdateEpic(ctx, bob, f.project.ID, epic.ID, input), tracker.ErrForbidden)
	assertIs(t, f.svc.UpdateEpic(ctx, ada, f.project.ID, epic.ID+1000, input), tracker.ErrNotFound)

	f.must(f.svc.SetEpicArchived(ctx, ada, f.project.ID, epic.ID, true))
	assertIs(t, f.svc.UpdateEpic(ctx, ada, f.project.ID, epic.ID, input), tracker.ErrArchived)
}

func TestService_SetEpicArchived(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	epic := f.epic("Login")

	assertIs(t, f.svc.SetEpicArchived(ctx, bob, f.project.ID, epic.ID, true), tracker.ErrForbidden)
	f.must(f.svc.SetEpicArchived(ctx, ada, f.project.ID, epic.ID, true))

	_, err := f.svc.CreateRequirement(ctx, bob, f.project.ID, tracker.RequirementInput{
		EpicID:   epic.ID,
		Title:    "Under archived epic",
		Priority: tracker.PriorityLow,
	})
	assertValidation(t, err, tracker.ReasonInvalid)

	f.must(f.svc.SetEpicArchived(ctx, ada, f.project.ID, epic.ID, false))
	got, err := f.svc.Epic(ctx, ada, f.project.ID, epic.ID)
	if err != nil || got.IsArchived() {
		t.Errorf("epic after restore = %+v, %v; want active", got, err)
	}
}

func TestService_Requirements(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	login := f.epic("Login")
	reports := f.epic("Reports")

	signIn := f.requirement(login.ID, "Sign in", tracker.PriorityHigh)
	f.requirement(login.ID, "Sign out", tracker.PriorityLow)
	export := f.requirement(reports.ID, "Export CSV", tracker.PriorityHigh)
	f.must(f.svc.SetRequirementArchived(ctx, bob, f.project.ID, export.ID, true))

	tests := []struct {
		name   string
		filter tracker.RequirementFilter
		want   []string
	}{
		{name: "active by default", want: []string{"REQ-01", "REQ-02"}},
		{name: "archived on request", filter: tracker.RequirementFilter{IncludeArchived: true}, want: []string{"REQ-01", "REQ-02", "REQ-03"}},
		{name: "by epic", filter: tracker.RequirementFilter{EpicID: reports.ID, IncludeArchived: true}, want: []string{"REQ-03"}},
		{name: "by priority", filter: tracker.RequirementFilter{Priority: tracker.PriorityHigh}, want: []string{"REQ-01"}},
		{name: "by text ignoring case", filter: tracker.RequirementFilter{Query: " SIGN "}, want: []string{"REQ-01", "REQ-02"}},
		{name: "by code", filter: tracker.RequirementFilter{Query: "req-02"}, want: []string{"REQ-02"}},
		{name: "by status", filter: tracker.RequirementFilter{Status: tracker.RequirementWaiting}, want: []string{"REQ-01", "REQ-02"}},
		{name: "no match", filter: tracker.RequirementFilter{Status: tracker.RequirementVerified}, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			items, err := f.svc.Requirements(t.Context(), carol, f.project.ID, tt.filter)
			if err != nil {
				t.Fatalf("Requirements() error = %v", err)
			}
			got := make([]string, 0, len(items))
			for _, item := range items {
				got = append(got, item.Code())
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("Requirements() = %v, want %v", got, tt.want)
			}
		})
	}

	detail, err := f.svc.Requirement(ctx, carol, f.project.ID, signIn.ID)
	if err != nil || detail.Epic.ID != login.ID || detail.Status != tracker.RequirementWaiting {
		t.Errorf("Requirement() = %+v, %v; want Login epic and waiting status", detail, err)
	}
	_, err = f.svc.Requirement(ctx, eve, f.project.ID, signIn.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_Requirement(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	requirement := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	other := f.requirement(epic.ID, "Sign out", tracker.PriorityLow)
	linked := f.testCase("Valid login", requirement.ID)
	f.testCase("Logout", other.ID)
	sprint := f.sprint("Sprint 1")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, requirement.ID))

	detail, err := f.svc.Requirement(ctx, carol, f.project.ID, requirement.ID)
	f.must(err)
	if detail.Epic.ID != epic.ID || detail.Status != tracker.RequirementWaiting || detail.TestCount != 1 {
		t.Errorf("Requirement() = %+v, want waiting with one test", detail.RequirementItem)
	}
	if len(detail.Tests) != 1 || detail.Tests[0].ID != linked.ID {
		t.Errorf("Requirement().Tests = %+v, want the linked test case", detail.Tests)
	}
	if len(detail.Sprints) != 1 || detail.Sprints[0].ID != sprint.ID {
		t.Errorf("Requirement().Sprints = %+v, want the sprint", detail.Sprints)
	}

	_, err = f.svc.Requirement(ctx, eve, f.project.ID, requirement.ID)
	assertIs(t, err, tracker.ErrNotFound)
	_, err = f.svc.Requirement(ctx, ada, f.project.ID, requirement.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_CreateRequirement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		input      func(epicID, otherEpicID int64) tracker.RequirementInput
		wantErr    error
		wantReason string
	}{
		{
			name:  "analyst creates",
			actor: bob,
			input: func(epicID, _ int64) tracker.RequirementInput {
				return tracker.RequirementInput{EpicID: epicID, Title: " Sign in ", AcceptanceCriteria: "Given…", Priority: tracker.PriorityHigh}
			},
		},
		{
			name:  "qa is forbidden",
			actor: carol,
			input: func(epicID, _ int64) tracker.RequirementInput {
				return tracker.RequirementInput{EpicID: epicID, Title: "X", Priority: tracker.PriorityLow}
			},
			wantErr: tracker.ErrForbidden,
		},
		{
			name:  "epic is required",
			actor: bob,
			input: func(int64, int64) tracker.RequirementInput {
				return tracker.RequirementInput{Title: "X", Priority: tracker.PriorityLow}
			},
			wantReason: tracker.ReasonRequired,
		},
		{
			name:  "epic of another project is invalid",
			actor: bob,
			input: func(_, otherEpicID int64) tracker.RequirementInput {
				return tracker.RequirementInput{EpicID: otherEpicID, Title: "X", Priority: tracker.PriorityLow}
			},
			wantReason: tracker.ReasonInvalid,
		},
		{
			name:  "acceptance criteria has a limit",
			actor: bob,
			input: func(epicID, _ int64) tracker.RequirementInput {
				return tracker.RequirementInput{EpicID: epicID, Title: "X", AcceptanceCriteria: strings.Repeat("a", 4001), Priority: tracker.PriorityLow}
			},
			wantReason: tracker.ReasonTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			epic := f.epic("Login")
			other, err := f.svc.CreateProject(t.Context(), ada, tracker.ProjectInput{Name: "Other"})
			f.must(err)
			otherEpic, err := f.svc.CreateEpic(t.Context(), ada, other.ID, tracker.EpicInput{Title: "Foreign", Priority: tracker.PriorityLow})
			f.must(err)

			requirement, err := f.svc.CreateRequirement(t.Context(), tt.actor, f.project.ID, tt.input(epic.ID, otherEpic.ID))
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason == "" && (requirement.Title != "Sign in" || requirement.Code() != "REQ-01") {
				t.Errorf("CreateRequirement() = %+v, want trimmed REQ-01", requirement)
			}
		})
	}
}

func TestService_UpdateRequirement(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	login := f.epic("Login")
	reports := f.epic("Reports")
	requirement := f.requirement(login.ID, "Sign in", tracker.PriorityLow)

	f.must(f.svc.UpdateRequirement(ctx, bob, f.project.ID, requirement.ID, tracker.RequirementInput{
		EpicID:             reports.ID,
		Title:              "Sign in quickly",
		AcceptanceCriteria: "Within 2 s",
		Priority:           tracker.PriorityCritical,
	}))
	detail, err := f.svc.Requirement(ctx, bob, f.project.ID, requirement.ID)
	if err != nil || detail.EpicID != reports.ID || detail.AcceptanceCriteria != "Within 2 s" {
		t.Errorf("requirement after update = %+v, %v", detail.Requirement, err)
	}

	// The current epic may be archived; the requirement can still be edited.
	f.must(f.svc.SetEpicArchived(ctx, ada, f.project.ID, reports.ID, true))
	input := tracker.RequirementInput{EpicID: reports.ID, Title: "Kept", Priority: tracker.PriorityLow}
	f.must(f.svc.UpdateRequirement(ctx, bob, f.project.ID, requirement.ID, input))

	assertIs(t, f.svc.UpdateRequirement(ctx, carol, f.project.ID, requirement.ID, input), tracker.ErrForbidden)
	assertIs(t, f.svc.UpdateRequirement(ctx, bob, f.project.ID, requirement.ID+1000, input), tracker.ErrNotFound)

	f.must(f.svc.SetRequirementArchived(ctx, bob, f.project.ID, requirement.ID, true))
	assertIs(t, f.svc.UpdateRequirement(ctx, bob, f.project.ID, requirement.ID, input), tracker.ErrArchived)
}

func TestService_SetRequirementArchived(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		actor   tracker.Actor
		wantErr error
	}{
		{name: "manager archives", actor: ada},
		{name: "analyst archives", actor: bob},
		{name: "qa cannot archive", actor: carol, wantErr: tracker.ErrForbidden},
		{name: "outsider gets not found", actor: eve, wantErr: tracker.ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityLow)

			err := f.svc.SetRequirementArchived(t.Context(), tt.actor, f.project.ID, requirement.ID, true)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			f.must(err)
			detail, err := f.svc.Requirement(t.Context(), ada, f.project.ID, requirement.ID)
			if err != nil || !detail.IsArchived() {
				t.Errorf("requirement = %+v, %v; want archived", detail.Requirement, err)
			}
		})
	}
}

func (f *fixture) epic(title string) tracker.Epic {
	f.t.Helper()
	epic, err := f.svc.CreateEpic(f.t.Context(), ada, f.project.ID, tracker.EpicInput{Title: title, Priority: tracker.PriorityMedium})
	f.must(err)
	return epic
}

func (f *fixture) requirement(epicID int64, title string, priority tracker.Priority) tracker.Requirement {
	f.t.Helper()
	requirement, err := f.svc.CreateRequirement(f.t.Context(), bob, f.project.ID, tracker.RequirementInput{
		EpicID:   epicID,
		Title:    title,
		Priority: priority,
	})
	f.must(err)
	return requirement
}
