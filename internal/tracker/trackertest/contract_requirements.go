package trackertest

import (
	"errors"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func requirementContract(t *testing.T, newStore func(t *testing.T) tracker.Store) {
	t.Helper()

	t.Run("epics are numbered per project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		first := mustProject(t, store, "First")
		second := mustProject(t, store, "Second")

		a := mustEpic(t, store, first.ID, "Login")
		b := mustEpic(t, store, first.ID, "Reports")
		c := mustEpic(t, store, second.ID, "Other")
		if a.Seq != 1 || b.Seq != 2 || c.Seq != 1 {
			t.Errorf("epic seqs = %d, %d, %d; want 1, 2, 1", a.Seq, b.Seq, c.Seq)
		}
		if a.ID == 0 || a.CreatedAt.IsZero() || a.UpdatedAt.IsZero() || a.Code() != "EP-01" {
			t.Errorf("CreateEpic() = %+v, want ID, times and code EP-01", a)
		}

		if _, err := store.CreateEpic(ctx, tracker.Epic{
			ProjectID: first.ID + 1000,
			Title:     "Lost",
			Priority:  tracker.PriorityLow,
			CreatedBy: "idp:ada",
		}); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("CreateEpic(missing project) error = %v, want ErrNotFound", err)
		}

		epics, err := store.Epics(ctx, first.ID)
		if err != nil || len(epics) != 2 || epics[0].ID != a.ID || epics[1].ID != b.ID {
			t.Errorf("Epics(first) = %+v, %v; want [Login, Reports]", epics, err)
		}
	})

	t.Run("update epic saves fields within its project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		other := mustProject(t, store, "Other")
		epic := mustEpic(t, store, project.ID, "Login")

		archivedAt := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		epic.Title, epic.Description, epic.Priority, epic.ArchivedAt = "Sign-in", "SSO", tracker.PriorityCritical, &archivedAt
		if err := store.UpdateEpic(ctx, epic); err != nil {
			t.Fatalf("UpdateEpic() error = %v", err)
		}
		epics, err := store.Epics(ctx, project.ID)
		if err != nil || len(epics) != 1 {
			t.Fatalf("Epics() = %+v, %v", epics, err)
		}
		got := epics[0]
		if got.Title != "Sign-in" || got.Description != "SSO" || got.Priority != tracker.PriorityCritical ||
			got.ArchivedAt == nil || got.Seq != epic.Seq {
			t.Errorf("epic after update = %+v, want new fields, same seq", got)
		}

		epic.ProjectID = other.ID
		if err = store.UpdateEpic(ctx, epic); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("UpdateEpic(other project) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("requirements stay inside their project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		other := mustProject(t, store, "Other")
		login := mustEpic(t, store, project.ID, "Login")
		reports := mustEpic(t, store, project.ID, "Reports")
		foreign := mustEpic(t, store, other.ID, "Foreign")

		first := mustRequirement(t, store, project.ID, login.ID, "Sign in")
		second := mustRequirement(t, store, project.ID, login.ID, "Sign out")
		if first.Seq != 1 || second.Seq != 2 || second.Code() != "REQ-02" {
			t.Errorf("requirement seqs = %d, %d (%s); want 1, 2 (REQ-02)", first.Seq, second.Seq, second.Code())
		}

		if _, err := store.CreateRequirement(ctx, tracker.Requirement{
			ProjectID: project.ID,
			EpicID:    foreign.ID,
			Title:     "Leak",
			Priority:  tracker.PriorityLow,
			CreatedBy: "idp:ada",
		}); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("CreateRequirement(foreign epic) error = %v, want ErrNotFound", err)
		}

		first.EpicID = reports.ID
		first.Title, first.AcceptanceCriteria, first.Priority = "Sign in fast", "Under 2 s", tracker.PriorityHigh
		if err := store.UpdateRequirement(ctx, first); err != nil {
			t.Fatalf("UpdateRequirement() error = %v", err)
		}
		first.EpicID = foreign.ID
		if err := store.UpdateRequirement(ctx, first); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("UpdateRequirement(foreign epic) error = %v, want ErrNotFound", err)
		}

		requirements, err := store.Requirements(ctx, project.ID)
		if err != nil || len(requirements) != 2 {
			t.Fatalf("Requirements() = %+v, %v; want two", requirements, err)
		}
		got := requirements[0]
		if got.ID != first.ID || got.EpicID != reports.ID || got.Title != "Sign in fast" ||
			got.AcceptanceCriteria != "Under 2 s" || got.Priority != tracker.PriorityHigh {
			t.Errorf("Requirements()[0] = %+v, want the updated requirement", got)
		}

		empty, err := store.Requirements(ctx, other.ID)
		if err != nil || empty == nil || len(empty) != 0 {
			t.Errorf("Requirements(other) = %#v, %v; want empty non-nil slice", empty, err)
		}
	})
}

func mustProject(t *testing.T, store tracker.Store, name string) tracker.Project {
	t.Helper()
	project, err := store.CreateProject(t.Context(), tracker.Project{Name: name, CreatedBy: "idp:ada"})
	if err != nil {
		t.Fatalf("CreateProject(%q) error = %v", name, err)
	}
	return project
}

func mustEpic(t *testing.T, store tracker.Store, projectID int64, title string) tracker.Epic {
	t.Helper()
	epic, err := store.CreateEpic(t.Context(), tracker.Epic{
		ProjectID: projectID,
		Title:     title,
		Priority:  tracker.PriorityMedium,
		CreatedBy: "idp:ada",
	})
	if err != nil {
		t.Fatalf("CreateEpic(%q) error = %v", title, err)
	}
	return epic
}

func mustRequirement(t *testing.T, store tracker.Store, projectID, epicID int64, title string) tracker.Requirement {
	t.Helper()
	requirement, err := store.CreateRequirement(t.Context(), tracker.Requirement{
		ProjectID: projectID,
		EpicID:    epicID,
		Title:     title,
		Priority:  tracker.PriorityMedium,
		CreatedBy: "idp:ada",
	})
	if err != nil {
		t.Fatalf("CreateRequirement(%q) error = %v", title, err)
	}
	return requirement
}
