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

func TestRole_CodeRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		role tracker.Role
		code string
	}{
		{name: "manager", role: tracker.RoleManager, code: "pm"},
		{name: "analyst", role: tracker.RoleAnalyst, code: "analyst"},
		{name: "qa", role: tracker.RoleQA, code: "qa"},
		{name: "unknown", role: tracker.RoleUnknown, code: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.role.Code(); got != tt.code {
				t.Errorf("Code() = %q, want %q", got, tt.code)
			}
			if got := tracker.ParseRole(tt.code); got != tt.role {
				t.Errorf("ParseRole(%q) = %v, want %v", tt.code, got, tt.role)
			}
		})
	}

	if got := tracker.ParseRole("admin"); got != tracker.RoleUnknown {
		t.Errorf("ParseRole(admin) = %v, want RoleUnknown", got)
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
