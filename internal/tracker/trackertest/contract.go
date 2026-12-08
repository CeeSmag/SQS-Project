// Package trackertest holds the behaviour every tracker.Store must share. The
// memory store runs it in every test run and the PostgreSQL store runs it in
// integration tests, so both backends answer the same way.
package trackertest

import (
	"errors"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// StoreContract runs the shared store behaviour against fresh stores built by
// newStore. Each subtest gets its own store, so they can run in parallel.
func StoreContract(t *testing.T, newStore func(t *testing.T) tracker.Store) {
	t.Helper()

	t.Run("create project makes creator manager", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		if err := store.UpsertUser(ctx, tracker.User{Key: "idp:ada", Email: "ada@example.edu", Name: "Ada"}); err != nil {
			t.Fatalf("UpsertUser() error = %v", err)
		}
		project, err := store.CreateProject(ctx, tracker.Project{Name: "Tracker", Description: "Term project", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}
		if project.ID == 0 || project.CreatedAt.IsZero() {
			t.Fatalf("CreateProject() = %+v, want ID and CreatedAt set", project)
		}

		list, err := store.ProjectsForUser(ctx, "idp:ada")
		if err != nil {
			t.Fatalf("ProjectsForUser() error = %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("ProjectsForUser() returned %d projects, want 1", len(list))
		}
		got := list[0]
		if got.ID != project.ID || got.Name != "Tracker" || got.Description != "Term project" {
			t.Errorf("ProjectsForUser()[0] = %+v, want the created project", got)
		}
		if got.Role != tracker.RoleManager || got.MemberCount != 1 {
			t.Errorf("ProjectsForUser()[0] role=%v members=%d, want manager and 1 member", got.Role, got.MemberCount)
		}
	})

	t.Run("create project without prior login", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project, err := store.CreateProject(ctx, tracker.Project{Name: "Solo", CreatedBy: tracker.LocalUserKey})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}
		_, role, err := store.ProjectMembership(ctx, project.ID, tracker.LocalUserKey)
		if err != nil || role != tracker.RoleManager {
			t.Fatalf("ProjectMembership() role=%v err=%v, want manager", role, err)
		}
	})

	t.Run("membership reports outsiders and missing projects", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project, err := store.CreateProject(ctx, tracker.Project{Name: "Private", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}

		got, role, err := store.ProjectMembership(ctx, project.ID, "idp:eve")
		if err != nil {
			t.Fatalf("ProjectMembership(outsider) error = %v", err)
		}
		if role != tracker.RoleUnknown || got.ID != project.ID {
			t.Errorf("ProjectMembership(outsider) = %+v, %v; want project and RoleUnknown", got, role)
		}

		if _, _, err := store.ProjectMembership(ctx, project.ID+1000, "idp:ada"); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("ProjectMembership(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("project list is per user and newest first", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		first, err := store.CreateProject(ctx, tracker.Project{Name: "First", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject(first) error = %v", err)
		}
		second, err := store.CreateProject(ctx, tracker.Project{Name: "Second", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject(second) error = %v", err)
		}
		if _, err = store.CreateProject(ctx, tracker.Project{Name: "Other", CreatedBy: "idp:bob"}); err != nil {
			t.Fatalf("CreateProject(other) error = %v", err)
		}

		list, err := store.ProjectsForUser(ctx, "idp:ada")
		if err != nil {
			t.Fatalf("ProjectsForUser() error = %v", err)
		}
		if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
			t.Errorf("ProjectsForUser() = %+v, want [Second, First]", list)
		}

		empty, err := store.ProjectsForUser(ctx, "idp:nobody")
		if err != nil {
			t.Fatalf("ProjectsForUser(nobody) error = %v", err)
		}
		if empty == nil || len(empty) != 0 {
			t.Errorf("ProjectsForUser(nobody) = %#v, want empty non-nil slice", empty)
		}
	})

	t.Run("upsert refreshes member display data", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project, err := store.CreateProject(ctx, tracker.Project{Name: "Team", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}
		if err = store.UpsertUser(ctx, tracker.User{Key: "idp:ada", Email: "ada@example.edu", Name: "Ada"}); err != nil {
			t.Fatalf("UpsertUser() error = %v", err)
		}
		if err = store.UpsertUser(ctx, tracker.User{Key: "idp:ada", Email: "ada@new.example.edu", Name: "Ada L."}); err != nil {
			t.Fatalf("UpsertUser(refresh) error = %v", err)
		}

		members, err := store.Members(ctx, project.ID)
		if err != nil {
			t.Fatalf("Members() error = %v", err)
		}
		want := tracker.Member{
			User: tracker.User{Key: "idp:ada", Email: "ada@new.example.edu", Name: "Ada L."},
			Role: tracker.RoleManager,
		}
		if len(members) != 1 || members[0] != want {
			t.Errorf("Members() = %+v, want [%+v]", members, want)
		}
	})

	t.Run("update project saves fields and archive time", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project, err := store.CreateProject(ctx, tracker.Project{Name: "Old", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}
		archivedAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		project.Name, project.Description, project.ArchivedAt = "New", "Updated", &archivedAt
		if err = store.UpdateProject(ctx, project); err != nil {
			t.Fatalf("UpdateProject() error = %v", err)
		}

		got, _, err := store.ProjectMembership(ctx, project.ID, "idp:ada")
		if err != nil {
			t.Fatalf("ProjectMembership() error = %v", err)
		}
		if got.Name != "New" || got.Description != "Updated" || got.ArchivedAt == nil || !got.ArchivedAt.Equal(archivedAt) {
			t.Errorf("project after update = %+v, want new name, description and archive time", got)
		}

		project.ID += 1000
		if err = store.UpdateProject(ctx, project); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("UpdateProject(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("find user by key or email", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		ada := tracker.User{Key: "idp:ada", Email: "Ada@Example.edu", Name: "Ada"}
		if err := store.UpsertUser(ctx, ada); err != nil {
			t.Fatalf("UpsertUser() error = %v", err)
		}

		tests := []struct {
			name    string
			lookup  string
			wantErr error
		}{
			{name: "by key", lookup: "idp:ada"},
			{name: "by email ignoring case", lookup: "ada@example.EDU"},
			{name: "unknown", lookup: "bob@example.edu", wantErr: tracker.ErrNotFound},
			{name: "empty email does not match", lookup: "", wantErr: tracker.ErrNotFound},
		}
		for _, tt := range tests {
			got, err := store.FindUser(ctx, tt.lookup)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("%s: FindUser(%q) error = %v, want %v", tt.name, tt.lookup, err, tt.wantErr)
				}
				continue
			}
			if err != nil || got != ada {
				t.Errorf("%s: FindUser(%q) = %+v, %v; want %+v", tt.name, tt.lookup, got, err, ada)
			}
		}
	})

	t.Run("members can be added, changed and removed", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project, err := store.CreateProject(ctx, tracker.Project{Name: "Team", CreatedBy: "idp:ada"})
		if err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}
		if err = store.UpsertUser(ctx, tracker.User{Key: "idp:bob", Name: "Bob"}); err != nil {
			t.Fatalf("UpsertUser() error = %v", err)
		}

		if err = store.SetMember(ctx, project.ID, "idp:bob", tracker.RoleAnalyst); err != nil {
			t.Fatalf("SetMember(analyst) error = %v", err)
		}
		if err = store.SetMember(ctx, project.ID, "idp:bob", tracker.RoleQA); err != nil {
			t.Fatalf("SetMember(qa) error = %v", err)
		}
		if _, role, _ := store.ProjectMembership(ctx, project.ID, "idp:bob"); role != tracker.RoleQA {
			t.Errorf("role after change = %v, want QA", role)
		}
		if err = store.SetMember(ctx, project.ID, "idp:nobody", tracker.RoleQA); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("SetMember(unknown user) error = %v, want ErrNotFound", err)
		}

		if err = store.RemoveMember(ctx, project.ID, "idp:bob"); err != nil {
			t.Fatalf("RemoveMember() error = %v", err)
		}
		members, err := store.Members(ctx, project.ID)
		if err != nil || len(members) != 1 || members[0].Key != "idp:ada" {
			t.Errorf("Members() after removal = %+v, %v; want only Ada", members, err)
		}
	})

	requirementContract(t, newStore)
	testCaseContract(t, newStore)
	sprintContract(t, newStore)
	runContract(t, newStore)
}
