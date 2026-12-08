package trackertest

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func testCaseContract(t *testing.T, newStore func(t *testing.T) tracker.Store) {
	t.Helper()

	t.Run("test case is stored with steps and links", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		epic := mustEpic(t, store, project.ID, "Login")
		r1 := mustRequirement(t, store, project.ID, epic.ID, "Sign in")
		r2 := mustRequirement(t, store, project.ID, epic.ID, "Sign out")

		steps := []tracker.StepInput{
			{Action: "Open the login page", Expected: "Form is shown"},
			{Action: "Submit valid details"},
		}
		tc, err := store.CreateTestCase(ctx, tracker.TestCase{
			ProjectID: project.ID,
			Title:     "Valid login",
			CreatedBy: "idp:ada",
		}, steps, []int64{r1.ID, r2.ID})
		if err != nil {
			t.Fatalf("CreateTestCase() error = %v", err)
		}
		if tc.ID == 0 || tc.Seq != 1 || tc.Code() != "TC-01" || tc.CreatedAt.IsZero() {
			t.Errorf("CreateTestCase() = %+v, want ID, seq 1 and times", tc)
		}

		gotSteps, err := store.Steps(ctx, tc.ID)
		if err != nil {
			t.Fatalf("Steps() error = %v", err)
		}
		want := []tracker.TestStep{
			{Position: 1, Action: "Open the login page", Expected: "Form is shown"},
			{Position: 2, Action: "Submit valid details"},
		}
		if !slices.Equal(gotSteps, want) {
			t.Errorf("Steps() = %+v, want %+v", gotSteps, want)
		}

		links, err := store.Links(ctx, project.ID)
		if err != nil {
			t.Fatalf("Links() error = %v", err)
		}
		wantLinks := []tracker.Link{{TestCaseID: tc.ID, RequirementID: r1.ID}, {TestCaseID: tc.ID, RequirementID: r2.ID}}
		if !slices.Equal(links, wantLinks) {
			t.Errorf("Links() = %+v, want %+v", links, wantLinks)
		}

		list, err := store.TestCases(ctx, project.ID)
		if err != nil || len(list) != 1 || list[0].Title != "Valid login" {
			t.Errorf("TestCases() = %+v, %v; want the created test case", list, err)
		}
	})

	t.Run("test case links stay inside the project", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		first := mustProject(t, store, "First")
		second := mustProject(t, store, "Second")
		foreign := mustRequirement(t, store, second.ID, mustEpic(t, store, second.ID, "Other").ID, "Theirs")

		_, err := store.CreateTestCase(ctx, tracker.TestCase{
			ProjectID: first.ID,
			Title:     "Leaky",
			CreatedBy: "idp:ada",
		}, nil, []int64{foreign.ID})
		if !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("CreateTestCase(foreign link) error = %v, want ErrNotFound", err)
		}
		if list, listErr := store.TestCases(ctx, first.ID); listErr != nil || len(list) != 0 {
			t.Errorf("TestCases() after refused create = %+v, %v; want none", list, listErr)
		}

		tc := mustTestCase(t, store, first.ID, "Own")
		if err = store.UpdateTestCase(ctx, tc, []int64{foreign.ID}); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("UpdateTestCase(foreign link) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("update test case replaces links", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		epic := mustEpic(t, store, project.ID, "Login")
		r1 := mustRequirement(t, store, project.ID, epic.ID, "Sign in")
		r2 := mustRequirement(t, store, project.ID, epic.ID, "Sign out")
		tc, err := store.CreateTestCase(ctx, tracker.TestCase{
			ProjectID: project.ID,
			Title:     "Old",
			CreatedBy: "idp:ada",
		}, nil, []int64{r1.ID})
		if err != nil {
			t.Fatalf("CreateTestCase() error = %v", err)
		}

		archived := time.Now().UTC().Truncate(time.Second)
		tc.Title, tc.Description, tc.ArchivedAt = "New", "Needs a seeded user", &archived
		if err = store.UpdateTestCase(ctx, tc, []int64{r2.ID}); err != nil {
			t.Fatalf("UpdateTestCase() error = %v", err)
		}

		list, err := store.TestCases(ctx, project.ID)
		if err != nil || len(list) != 1 {
			t.Fatalf("TestCases() = %+v, %v", list, err)
		}
		got := list[0]
		if got.Title != "New" || got.Description != "Needs a seeded user" || got.ArchivedAt == nil {
			t.Errorf("TestCases()[0] = %+v, want updated fields", got)
		}
		links, err := store.Links(ctx, project.ID)
		if err != nil || !slices.Equal(links, []tracker.Link{{TestCaseID: tc.ID, RequirementID: r2.ID}}) {
			t.Errorf("Links() = %+v, %v; want only the r2 link", links, err)
		}

		tc.ID += 1000
		if err = store.UpdateTestCase(ctx, tc, nil); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("UpdateTestCase(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("replace steps renumbers them", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		project := mustProject(t, store, "Tracker")
		tc := mustTestCase(t, store, project.ID, "Steps")
		steps := []tracker.StepInput{{Action: "b"}, {Action: "a", Expected: "ok"}}
		if err := store.ReplaceSteps(ctx, tc.ID, steps); err != nil {
			t.Fatalf("ReplaceSteps() error = %v", err)
		}
		got, err := store.Steps(ctx, tc.ID)
		want := []tracker.TestStep{{Position: 1, Action: "b"}, {Position: 2, Action: "a", Expected: "ok"}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("Steps() = %+v, %v; want %+v", got, err, want)
		}

		if err = store.ReplaceSteps(ctx, tc.ID, nil); err != nil {
			t.Fatalf("ReplaceSteps(nil) error = %v", err)
		}
		got, err = store.Steps(ctx, tc.ID)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("Steps() after clearing = %#v, %v; want empty non-nil slice", got, err)
		}

		if err = store.ReplaceSteps(ctx, tc.ID+1000, steps); !errors.Is(err, tracker.ErrNotFound) {
			t.Errorf("ReplaceSteps(missing) error = %v, want ErrNotFound", err)
		}
	})
}

func mustTestCase(t *testing.T, store tracker.Store, projectID int64, title string) tracker.TestCase {
	t.Helper()
	tc, err := store.CreateTestCase(t.Context(), tracker.TestCase{
		ProjectID: projectID,
		Title:     title,
		CreatedBy: "idp:ada",
	}, nil, nil)
	if err != nil {
		t.Fatalf("CreateTestCase(%q) error = %v", title, err)
	}
	return tc
}
