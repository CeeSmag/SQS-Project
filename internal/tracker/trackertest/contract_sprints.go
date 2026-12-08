package trackertest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func sprintContract(t *testing.T, newStore func(t *testing.T) tracker.Store) {
	t.Helper()

	t.Run("sprints are numbered per project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		first := mustProject(t, store, "First")
		second := mustProject(t, store, "Second")
		a := mustSprint(t, store, first.ID, "Sprint 1")
		b := mustSprint(t, store, first.ID, "Sprint 2")
		c := mustSprint(t, store, second.ID, "Other")
		if a.Seq != 1 || b.Seq != 2 || c.Seq != 1 || a.Code() != "SP-01" {
			t.Errorf("sprint seqs = %d, %d, %d; want 1, 2, 1", a.Seq, b.Seq, c.Seq)
		}

		list, err := store.Sprints(ctx, first.ID)
		if err != nil || len(list) != 2 || list[0].ID != a.ID || list[0].State != tracker.SprintPlanned {
			t.Errorf("Sprints() = %+v, %v; want both planned sprints by seq", list, err)
		}
		if _, err = store.CreateSprint(ctx, tracker.Sprint{
			ProjectID: first.ID + 1000,
			Name:      "Lost",
			State:     tracker.SprintPlanned,
			CreatedBy: "idp:ada",
		}); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("CreateSprint(missing project) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("one active sprint per project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		other := mustProject(t, store, "Other")
		a := mustSprint(t, store, project.ID, "Sprint 1")
		b := mustSprint(t, store, project.ID, "Sprint 2")
		c := mustSprint(t, store, other.ID, "Theirs")

		started := time.Now().UTC().Truncate(time.Second)
		a.State, a.StartedAt, a.Goal = tracker.SprintActive, &started, "Ship login"
		if err := store.UpdateSprint(ctx, a); err != nil {
			t.Fatalf("UpdateSprint(start a) error = %v", err)
		}
		c.State, c.StartedAt = tracker.SprintActive, &started
		if err := store.UpdateSprint(ctx, c); err != nil {
			t.Errorf("UpdateSprint(start other project) error = %v, want nil", err)
		}

		b.State, b.StartedAt = tracker.SprintActive, &started
		err := store.UpdateSprint(ctx, b)
		if verr, ok := errors.AsType[*tracker.ValidationError](err); !ok || verr.Reason != tracker.ReasonActiveExists {
			t.Errorf("UpdateSprint(second active) error = %v, want ReasonActiveExists", err)
		}

		list, err := store.Sprints(ctx, project.ID)
		if err != nil || len(list) != 2 {
			t.Fatalf("Sprints() = %+v, %v", list, err)
		}
		if list[0].State != tracker.SprintActive || list[0].StartedAt == nil || list[0].Goal != "Ship login" {
			t.Errorf("Sprints()[0] = %+v, want the started sprint", list[0])
		}
		if list[1].State != tracker.SprintPlanned {
			t.Errorf("Sprints()[1].State = %v, want planned", list[1].State)
		}
	})

	t.Run("sprint items stay inside the project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		other := mustProject(t, store, "Other")
		epic := mustEpic(t, store, project.ID, "Login")
		r := mustRequirement(t, store, project.ID, epic.ID, "Sign in")
		foreign := mustRequirement(t, store, other.ID, mustEpic(t, store, other.ID, "X").ID, "Theirs")
		sprint := mustSprint(t, store, project.ID, "Sprint 1")

		item := tracker.SprintItem{SprintID: sprint.ID, RequirementID: r.ID}
		for range 2 {
			if err := store.AddSprintItem(ctx, project.ID, item); err != nil {
				t.Fatalf("AddSprintItem() error = %v", err)
			}
		}
		items, err := store.SprintItems(ctx, project.ID)
		if err != nil || !slices.Equal(items, []tracker.SprintItem{item}) {
			t.Errorf("SprintItems() = %+v, %v; want one item", items, err)
		}

		bad := tracker.SprintItem{SprintID: sprint.ID, RequirementID: foreign.ID}
		if err = store.AddSprintItem(ctx, project.ID, bad); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("AddSprintItem(foreign requirement) error = %v, want ErrNotFound", err)
		}

		if err = store.RemoveSprintItem(ctx, item); err != nil {
			t.Fatalf("RemoveSprintItem() error = %v", err)
		}
		if err = store.RemoveSprintItem(ctx, item); err != nil {
			t.Errorf("RemoveSprintItem(again) error = %v, want nil", err)
		}
		items, err = store.SprintItems(ctx, project.ID)
		if err != nil || items == nil || len(items) != 0 {
			t.Errorf("SprintItems() after remove = %#v, %v; want empty non-nil slice", items, err)
		}
	})
}

func mustSprint(t *testing.T, store tracker.Store, projectID int64, name string) tracker.Sprint {
	t.Helper()
	sprint, err := store.CreateSprint(t.Context(), tracker.Sprint{
		ProjectID: projectID,
		Name:      name,
		State:     tracker.SprintPlanned,
		CreatedBy: "idp:ada",
	})
	if err != nil {
		t.Fatalf("CreateSprint(%q) error = %v", name, err)
	}
	return sprint
}
