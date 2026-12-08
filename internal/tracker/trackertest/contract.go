// Package trackertest holds the behaviour every tracker.Store must share. The
// memory store runs it in every test run and the PostgreSQL store runs it in
// integration tests, so both backends answer the same way.
package trackertest

import (
	"errors"
	"testing"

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
		if _, err := store.CreateProject(ctx, tracker.Project{Name: "Other", CreatedBy: "idp:bob"}); err != nil {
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
		if err := store.UpsertUser(ctx, tracker.User{Key: "idp:ada", Email: "ada@example.edu", Name: "Ada"}); err != nil {
			t.Fatalf("UpsertUser() error = %v", err)
		}
		if err := store.UpsertUser(ctx, tracker.User{Key: "idp:ada", Email: "ada@new.example.edu", Name: "Ada L."}); err != nil {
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
}
