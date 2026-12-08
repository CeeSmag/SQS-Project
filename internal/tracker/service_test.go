package tracker_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

var (
	ada = tracker.Actor{UserKey: "idp:ada"}
	eve = tracker.Actor{UserKey: "idp:eve"}
)

func TestService_RecordLogin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		user       tracker.User
		wantReason string
	}{
		{name: "stores a user", user: tracker.User{Key: "idp:ada", Email: "ada@example.edu", Name: "Ada"}},
		{name: "rejects empty key", user: tracker.User{Key: "  ", Email: "x@example.edu"}, wantReason: tracker.ReasonRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := tracker.NewService(memory.New())

			err := svc.RecordLogin(t.Context(), tt.user)
			assertValidation(t, err, tt.wantReason)
		})
	}
}

func TestService_CreateProject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		input      tracker.ProjectInput
		wantReason string
		wantName   string
	}{
		{name: "trims and creates", input: tracker.ProjectInput{Name: "  Tracker  ", Description: " Term "}, wantName: "Tracker"},
		{name: "requires a name", input: tracker.ProjectInput{Name: "   "}, wantReason: tracker.ReasonRequired},
		{name: "limits name length", input: tracker.ProjectInput{Name: strings.Repeat("ş", 121)}, wantReason: tracker.ReasonTooLong},
		{name: "accepts name at limit", input: tracker.ProjectInput{Name: strings.Repeat("ş", 120)}, wantName: strings.Repeat("ş", 120)},
		{
			name:       "limits description length",
			input:      tracker.ProjectInput{Name: "Tracker", Description: strings.Repeat("a", 2001)},
			wantReason: tracker.ReasonTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			svc := tracker.NewService(memory.New())

			project, err := svc.CreateProject(t.Context(), ada, tt.input)
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			if project.Name != tt.wantName || project.CreatedBy != ada.UserKey {
				t.Errorf("CreateProject() = %+v, want name %q created by %q", project, tt.wantName, ada.UserKey)
			}
		})
	}
}

func TestService_Projects(t *testing.T) {
	t.Parallel()
	svc := tracker.NewService(memory.New())
	ctx := t.Context()

	if _, err := svc.CreateProject(ctx, ada, tracker.ProjectInput{Name: "Ada's"}); err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}

	mine, err := svc.Projects(ctx, ada)
	if err != nil || len(mine) != 1 || mine[0].Role != tracker.RoleManager {
		t.Fatalf("Projects(ada) = %+v, %v; want one managed project", mine, err)
	}

	theirs, err := svc.Projects(ctx, eve)
	if err != nil || len(theirs) != 0 {
		t.Errorf("Projects(eve) = %+v, %v; want none", theirs, err)
	}
}

func TestService_Project(t *testing.T) {
	t.Parallel()
	svc := tracker.NewService(memory.New())
	ctx := t.Context()

	if err := svc.RecordLogin(ctx, tracker.User{Key: ada.UserKey, Email: "ada@example.edu", Name: "Ada"}); err != nil {
		t.Fatalf("RecordLogin() error = %v", err)
	}
	project, err := svc.CreateProject(ctx, ada, tracker.ProjectInput{Name: "Tracker"})
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}

	tests := []struct {
		name      string
		actor     tracker.Actor
		projectID int64
		wantErr   error
	}{
		{name: "member sees project and members", actor: ada, projectID: project.ID},
		{name: "outsider gets not found", actor: eve, projectID: project.ID, wantErr: tracker.ErrNotFound},
		{name: "missing project gets not found", actor: ada, projectID: project.ID + 99, wantErr: tracker.ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			detail, err := svc.Project(t.Context(), tt.actor, tt.projectID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Project() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Project() error = %v", err)
			}
			if detail.Role != tracker.RoleManager || len(detail.Members) != 1 || detail.Members[0].Email != "ada@example.edu" {
				t.Errorf("Project() = %+v, want Ada as the only manager", detail)
			}
		})
	}
}

func TestService_UpdateProject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		input      tracker.ProjectInput
		archived   bool
		wantErr    error
		wantReason string
	}{
		{name: "manager renames", actor: ada, input: tracker.ProjectInput{Name: " Renamed ", Description: "New"}},
		{name: "analyst is forbidden", actor: bob, input: tracker.ProjectInput{Name: "X"}, wantErr: tracker.ErrForbidden},
		{name: "outsider gets not found", actor: eve, input: tracker.ProjectInput{Name: "X"}, wantErr: tracker.ErrNotFound},
		{name: "name is required", actor: ada, input: tracker.ProjectInput{Name: " "}, wantReason: tracker.ReasonRequired},
		{name: "archived is read-only", actor: ada, input: tracker.ProjectInput{Name: "X"}, archived: true, wantErr: tracker.ErrArchived},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tt.archived {
				f.must(f.svc.SetProjectArchived(t.Context(), ada, f.project.ID, true))
			}

			err := f.svc.UpdateProject(t.Context(), tt.actor, f.project.ID, tt.input)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			detail, err := f.svc.Project(t.Context(), ada, f.project.ID)
			if err != nil || detail.Name != "Renamed" || detail.Description != "New" {
				t.Errorf("Project() = %+v, %v; want renamed project", detail.Project, err)
			}
		})
	}
}

func TestService_SetProjectArchived(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	assertIs(t, f.svc.SetProjectArchived(ctx, bob, f.project.ID, true), tracker.ErrForbidden)
	f.must(f.svc.SetProjectArchived(ctx, ada, f.project.ID, true))
	f.must(f.svc.SetProjectArchived(ctx, ada, f.project.ID, true)) // archiving twice is a no-op

	detail, err := f.svc.Project(ctx, bob, f.project.ID)
	if err != nil || !detail.IsArchived() {
		t.Fatalf("Project() = %+v, %v; want readable archived project", detail.Project, err)
	}
	_, err = f.svc.CreateEpic(ctx, ada, f.project.ID, tracker.EpicInput{Title: "Late", Priority: tracker.PriorityLow})
	assertIs(t, err, tracker.ErrArchived)

	f.must(f.svc.SetProjectArchived(ctx, ada, f.project.ID, false))
	if _, err = f.svc.CreateEpic(ctx, ada, f.project.ID, tracker.EpicInput{Title: "Back", Priority: tracker.PriorityLow}); err != nil {
		t.Errorf("CreateEpic() after restore error = %v", err)
	}
}

func TestService_AddMember(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		lookup     string
		role       tracker.Role
		wantErr    error
		wantReason string
	}{
		{name: "manager adds by email", actor: ada, lookup: " QA@example.edu ", role: tracker.RoleQA},
		{name: "manager adds by key", actor: ada, lookup: qa.UserKey, role: tracker.RoleAnalyst},
		{name: "unknown user", actor: ada, lookup: "nobody@example.edu", role: tracker.RoleQA, wantReason: tracker.ReasonUnknownUser},
		{name: "user is required", actor: ada, lookup: " ", role: tracker.RoleQA, wantReason: tracker.ReasonRequired},
		{name: "role must be valid", actor: ada, lookup: qa.UserKey, role: tracker.RoleUnknown, wantReason: tracker.ReasonInvalid},
		{name: "analyst is forbidden", actor: bob, lookup: qa.UserKey, role: tracker.RoleQA, wantErr: tracker.ErrForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.must(f.svc.RecordLogin(t.Context(), tracker.User{Key: qa.UserKey, Email: "qa@example.edu"}))

			err := f.svc.AddMember(t.Context(), tt.actor, f.project.ID, tt.lookup, tt.role)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			if got := f.role(qa); got != tt.role {
				t.Errorf("role after AddMember = %v, want %v", got, tt.role)
			}
		})
	}
}

func TestService_SetMemberRole(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	f.must(f.svc.SetMemberRole(ctx, ada, f.project.ID, bob.UserKey, tracker.RoleQA))
	if got := f.role(bob); got != tracker.RoleQA {
		t.Errorf("bob's role = %v, want QA", got)
	}
	assertValidation(t, f.svc.SetMemberRole(ctx, ada, f.project.ID, ada.UserKey, tracker.RoleAnalyst), tracker.ReasonLastManager)
	assertIs(t, f.svc.SetMemberRole(ctx, bob, f.project.ID, bob.UserKey, tracker.RoleManager), tracker.ErrForbidden)

	// With a second manager the first may step down.
	f.must(f.svc.SetMemberRole(ctx, ada, f.project.ID, bob.UserKey, tracker.RoleManager))
	f.must(f.svc.SetMemberRole(ctx, ada, f.project.ID, ada.UserKey, tracker.RoleAnalyst))
}

func TestService_RemoveMember(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	assertValidation(t, f.svc.RemoveMember(ctx, ada, f.project.ID, ada.UserKey), tracker.ReasonLastManager)
	assertIs(t, f.svc.RemoveMember(ctx, ada, f.project.ID, "idp:nobody"), tracker.ErrNotFound)
	f.must(f.svc.RemoveMember(ctx, ada, f.project.ID, bob.UserKey))
	if _, err := f.svc.Project(ctx, bob, f.project.ID); !errors.Is(err, tracker.ErrNotFound) {
		t.Errorf("Project(removed member) error = %v, want ErrNotFound", err)
	}
}

// fixture is a project managed by ada with bob as analyst and carol as QA.
type fixture struct {
	t       *testing.T
	svc     *tracker.Service
	project tracker.Project
}

var (
	bob   = tracker.Actor{UserKey: "idp:bob"}
	carol = tracker.Actor{UserKey: "idp:carol"}
	qa    = tracker.Actor{UserKey: "idp:qa"}
)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{t: t, svc: tracker.NewService(memory.New())}
	ctx := t.Context()

	for _, user := range []tracker.User{
		{Key: ada.UserKey, Email: "ada@example.edu", Name: "Ada"},
		{Key: bob.UserKey, Email: "bob@example.edu", Name: "Bob"},
		{Key: carol.UserKey, Email: "carol@example.edu", Name: "Carol"},
	} {
		f.must(f.svc.RecordLogin(ctx, user))
	}

	project, err := f.svc.CreateProject(ctx, ada, tracker.ProjectInput{Name: "Tracker"})
	f.must(err)
	f.project = project
	f.must(f.svc.AddMember(ctx, ada, project.ID, bob.UserKey, tracker.RoleAnalyst))
	f.must(f.svc.AddMember(ctx, ada, project.ID, carol.UserKey, tracker.RoleQA))
	return f
}

func (f *fixture) must(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatalf("setup error = %v", err)
	}
}

func (f *fixture) role(actor tracker.Actor) tracker.Role {
	f.t.Helper()
	detail, err := f.svc.Project(f.t.Context(), ada, f.project.ID)
	f.must(err)
	for _, m := range detail.Members {
		if m.Key == actor.UserKey {
			return m.Role
		}
	}
	return tracker.RoleUnknown
}

func assertIs(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func assertValidation(t *testing.T, err error, wantReason string) {
	t.Helper()

	if wantReason == "" {
		if err != nil {
			t.Fatalf("unexpected error = %v", err)
		}
		return
	}
	verr, ok := errors.AsType[*tracker.ValidationError](err)
	if !ok {
		t.Fatalf("error = %v, want *ValidationError", err)
	}
	if verr.Reason != wantReason {
		t.Errorf("ValidationError.Reason = %q, want %q", verr.Reason, wantReason)
	}
}
