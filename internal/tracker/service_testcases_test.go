package tracker_test

import (
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestService_TestCases(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	signIn := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	signOut := f.requirement(epic.ID, "Sign out", tracker.PriorityLow)
	valid := f.testCase("Valid login", signIn.ID)
	f.testCase("Logout button", signOut.ID)
	old := f.testCase("Old smoke test")
	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, old.ID, true))

	tests := []struct {
		name   string
		actor  tracker.Actor
		filter tracker.TestCaseFilter
		want   []string
	}{
		{name: "active by code", actor: bob, want: []string{"TC-01", "TC-02"}},
		{name: "with archived", actor: ada, filter: tracker.TestCaseFilter{IncludeArchived: true}, want: []string{"TC-01", "TC-02", "TC-03"}},
		{name: "by requirement", actor: carol, filter: tracker.TestCaseFilter{RequirementID: signIn.ID}, want: []string{"TC-01"}},
		{name: "by query on title", actor: carol, filter: tracker.TestCaseFilter{Query: " LOGOUT "}, want: []string{"TC-02"}},
		{name: "by query on code", actor: carol, filter: tracker.TestCaseFilter{Query: "tc-01"}, want: []string{"TC-01"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			items, err := f.svc.TestCases(t.Context(), tt.actor, f.project.ID, tt.filter)
			if err != nil {
				t.Fatalf("TestCases() error = %v", err)
			}
			got := make([]string, 0, len(items))
			for _, item := range items {
				got = append(got, item.Code())
			}
			if strings.Join(got, ",") != strings.Join(tt.want, ",") {
				t.Errorf("TestCases() codes = %v, want %v", got, tt.want)
			}
		})
	}

	items, err := f.svc.TestCases(ctx, ada, f.project.ID, tracker.TestCaseFilter{RequirementID: signIn.ID})
	f.must(err)
	if items[0].ID != valid.ID || items[0].Status != tracker.TestNotRun || len(items[0].Requirements) != 1 {
		t.Errorf("TestCases()[0] = %+v, want not run with one linked requirement", items[0])
	}
	if _, err = f.svc.TestCases(ctx, eve, f.project.ID, tracker.TestCaseFilter{}); err == nil {
		t.Error("TestCases(outsider) error = nil, want ErrNotFound")
	}
}

func TestService_TestCase(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	tc := f.testCase("Valid login")
	f.must(f.svc.AddStep(ctx, carol, f.project.ID, tc.ID, tracker.StepInput{Action: "Open login", Expected: "Form shown"}))

	detail, err := f.svc.TestCase(ctx, bob, f.project.ID, tc.ID)
	if err != nil {
		t.Fatalf("TestCase() error = %v", err)
	}
	if detail.StepCount != 1 || len(detail.Steps) != 1 || detail.Steps[0].Expected != "Form shown" {
		t.Errorf("TestCase() = %+v, want one step", detail)
	}
	_, err = f.svc.TestCase(ctx, bob, f.project.ID, tc.ID+1000)
	assertIs(t, err, tracker.ErrNotFound)
	_, err = f.svc.TestCase(ctx, eve, f.project.ID, tc.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

func TestService_CreateTestCase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		actor      tracker.Actor
		input      func(f *fixture) tracker.TestCaseInput
		wantErr    error
		wantReason string
		wantLinks  int
	}{
		{
			name:      "qa creates with deduplicated links",
			actor:     carol,
			input:     func(f *fixture) tracker.TestCaseInput { return f.linkedInput(" Valid login ", 2) },
			wantLinks: 1,
		},
		{name: "manager creates", actor: ada, input: func(*fixture) tracker.TestCaseInput { return tracker.TestCaseInput{Title: "Smoke"} }},
		{
			name:    "analyst is forbidden",
			actor:   bob,
			input:   func(*fixture) tracker.TestCaseInput { return tracker.TestCaseInput{Title: "Smoke"} },
			wantErr: tracker.ErrForbidden,
		},
		{
			name:    "outsider sees nothing",
			actor:   eve,
			input:   func(*fixture) tracker.TestCaseInput { return tracker.TestCaseInput{Title: "Smoke"} },
			wantErr: tracker.ErrNotFound,
		},
		{
			name:       "requires a title",
			actor:      carol,
			input:      func(*fixture) tracker.TestCaseInput { return tracker.TestCaseInput{Title: " "} },
			wantReason: tracker.ReasonRequired,
		},
		{
			name:       "limits title length",
			actor:      carol,
			input:      func(*fixture) tracker.TestCaseInput { return tracker.TestCaseInput{Title: strings.Repeat("a", 201)} },
			wantReason: tracker.ReasonTooLong,
		},
		{
			name:  "refuses unknown requirement",
			actor: carol,
			input: func(*fixture) tracker.TestCaseInput {
				return tracker.TestCaseInput{Title: "Smoke", RequirementIDs: []int64{9999}}
			},
			wantReason: tracker.ReasonInvalid,
		},
		{
			name:  "refuses archived requirement",
			actor: carol,
			input: func(f *fixture) tracker.TestCaseInput {
				in := f.linkedInput("Smoke", 1)
				f.must(f.svc.SetRequirementArchived(f.t.Context(), ada, f.project.ID, in.RequirementIDs[0], true))
				return in
			},
			wantReason: tracker.ReasonInvalid,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)

			tc, err := f.svc.CreateTestCase(t.Context(), tt.actor, f.project.ID, tt.input(f))
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
				return
			}
			assertValidation(t, err, tt.wantReason)
			if tt.wantReason != "" {
				return
			}
			detail, err := f.svc.TestCase(t.Context(), ada, f.project.ID, tc.ID)
			f.must(err)
			if detail.Code() != "TC-01" || strings.TrimSpace(detail.Title) != detail.Title || len(detail.Requirements) != tt.wantLinks {
				t.Errorf("TestCase() = %+v, want TC-01 with %d links", detail, tt.wantLinks)
			}
		})
	}
}

func TestService_UpdateTestCase(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	epic := f.epic("Login")
	kept := f.requirement(epic.ID, "Sign in", tracker.PriorityHigh)
	added := f.requirement(epic.ID, "Sign out", tracker.PriorityLow)
	tc := f.testCase("Old", kept.ID)
	f.must(f.svc.SetRequirementArchived(ctx, ada, f.project.ID, kept.ID, true))

	in := tracker.TestCaseInput{Title: "New", Description: "Seeded user", RequirementIDs: []int64{kept.ID, added.ID}}
	f.must(f.svc.UpdateTestCase(ctx, carol, f.project.ID, tc.ID, in))
	detail, err := f.svc.TestCase(ctx, ada, f.project.ID, tc.ID)
	f.must(err)
	if detail.Title != "New" || detail.Description != "Seeded user" || len(detail.Requirements) != 2 {
		t.Errorf("TestCase() = %+v, want new title and both links", detail)
	}

	assertIs(t, f.svc.UpdateTestCase(ctx, bob, f.project.ID, tc.ID, in), tracker.ErrForbidden)
	assertValidation(t, f.svc.UpdateTestCase(ctx, carol, f.project.ID, tc.ID, tracker.TestCaseInput{}), tracker.ReasonRequired)

	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, tc.ID, true))
	assertIs(t, f.svc.UpdateTestCase(ctx, carol, f.project.ID, tc.ID, in), tracker.ErrArchived)
}

func TestService_SetTestCaseArchived(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityHigh)
	tc := f.testCase("Valid login", requirement.ID)

	assertIs(t, f.svc.SetTestCaseArchived(ctx, bob, f.project.ID, tc.ID, true), tracker.ErrForbidden)
	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, tc.ID, true))
	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, tc.ID, true))

	detail, err := f.svc.TestCase(ctx, ada, f.project.ID, tc.ID)
	f.must(err)
	if !detail.IsArchived() || len(detail.Requirements) != 1 {
		t.Errorf("TestCase() = %+v, want archived with its link kept", detail)
	}
	got, err := f.svc.Requirement(ctx, ada, f.project.ID, requirement.ID)
	f.must(err)
	if got.TestCount != 0 {
		t.Errorf("Requirement().TestCount = %d, want 0 after archiving its only test", got.TestCount)
	}

	f.must(f.svc.SetTestCaseArchived(ctx, ada, f.project.ID, tc.ID, false))
	assertIs(t, f.svc.SetTestCaseArchived(ctx, ada, f.project.ID, tc.ID+1000, true), tracker.ErrNotFound)
}

func TestService_CopyTestCase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		title     string
		wantTitle string
	}{
		{name: "named copy", title: "  Valid login (admin) ", wantTitle: "Valid login (admin)"},
		{name: "empty title keeps source title", title: " ", wantTitle: "Valid login"},
		{name: "long title is cut", title: strings.Repeat("ç", 250), wantTitle: strings.Repeat("ç", 200)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			ctx := t.Context()

			requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityHigh)
			source := f.testCase("Valid login", requirement.ID)
			f.must(f.svc.AddStep(ctx, carol, f.project.ID, source.ID, tracker.StepInput{Action: "Open", Expected: "Shown"}))
			f.must(f.svc.AddStep(ctx, carol, f.project.ID, source.ID, tracker.StepInput{Action: "Submit"}))

			copied, err := f.svc.CopyTestCase(ctx, carol, f.project.ID, source.ID, tt.title)
			f.must(err)
			detail, err := f.svc.TestCase(ctx, ada, f.project.ID, copied.ID)
			f.must(err)
			if detail.Code() != "TC-02" || detail.Title != tt.wantTitle {
				t.Errorf("copy = %s %q, want TC-02 %q", detail.Code(), detail.Title, tt.wantTitle)
			}
			if len(detail.Steps) != 2 || detail.Steps[1].Action != "Submit" || len(detail.Requirements) != 1 {
				t.Errorf("copy = %+v, want both steps and the link", detail)
			}
		})
	}

	f := newFixture(t)
	source := f.testCase("Valid login")
	_, err := f.svc.CopyTestCase(t.Context(), bob, f.project.ID, source.ID, "x")
	assertIs(t, err, tracker.ErrForbidden)
}

func TestService_Steps(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		edit       func(f *fixture, tcID int64) error
		wantErr    error
		wantReason string
		want       string
	}{
		{
			name: "add appends",
			edit: func(f *fixture, id int64) error {
				return f.svc.AddStep(f.t.Context(), carol, f.project.ID, id, tracker.StepInput{Action: " d "})
			},
			want: "a,b,c,d",
		},
		{
			name: "add requires an action",
			edit: func(f *fixture, id int64) error {
				return f.svc.AddStep(f.t.Context(), carol, f.project.ID, id, tracker.StepInput{Expected: "x"})
			},
			wantReason: tracker.ReasonRequired,
			want:       "a,b,c",
		},
		{
			name: "update changes one step",
			edit: func(f *fixture, id int64) error {
				return f.svc.UpdateStep(f.t.Context(), carol, f.project.ID, id, 2, tracker.StepInput{Action: "B"})
			},
			want: "a,B,c",
		},
		{
			name: "update of missing position",
			edit: func(f *fixture, id int64) error {
				return f.svc.UpdateStep(f.t.Context(), carol, f.project.ID, id, 4, tracker.StepInput{Action: "x"})
			},
			wantErr: tracker.ErrNotFound,
			want:    "a,b,c",
		},
		{
			name: "delete renumbers",
			edit: func(f *fixture, id int64) error { return f.svc.DeleteStep(f.t.Context(), carol, f.project.ID, id, 1) },
			want: "b,c",
		},
		{
			name: "move up swaps",
			edit: func(f *fixture, id int64) error {
				return f.svc.MoveStep(f.t.Context(), carol, f.project.ID, id, 3, true)
			},
			want: "a,c,b",
		},
		{
			name: "move down swaps",
			edit: func(f *fixture, id int64) error {
				return f.svc.MoveStep(f.t.Context(), carol, f.project.ID, id, 1, false)
			},
			want: "b,a,c",
		},
		{
			name: "move first up changes nothing",
			edit: func(f *fixture, id int64) error {
				return f.svc.MoveStep(f.t.Context(), carol, f.project.ID, id, 1, true)
			},
			want: "a,b,c",
		},
		{
			name: "analyst is forbidden",
			edit: func(f *fixture, id int64) error {
				return f.svc.AddStep(f.t.Context(), bob, f.project.ID, id, tracker.StepInput{Action: "x"})
			},
			wantErr: tracker.ErrForbidden,
			want:    "a,b,c",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			ctx := t.Context()
			tc := f.testCase("Steps")
			for _, action := range []string{"a", "b", "c"} {
				f.must(f.svc.AddStep(ctx, carol, f.project.ID, tc.ID, tracker.StepInput{Action: action}))
			}

			err := tt.edit(f, tc.ID)
			if tt.wantErr != nil {
				assertIs(t, err, tt.wantErr)
			} else {
				assertValidation(t, err, tt.wantReason)
			}

			detail, err := f.svc.TestCase(ctx, ada, f.project.ID, tc.ID)
			f.must(err)
			got := make([]string, 0, len(detail.Steps))
			for i, step := range detail.Steps {
				if step.Position != i+1 {
					t.Errorf("step %d has position %d", i, step.Position)
				}
				got = append(got, step.Action)
			}
			if strings.Join(got, ",") != tt.want {
				t.Errorf("steps = %v, want %s", got, tt.want)
			}
		})
	}
}

func TestService_AddStep_limit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	tc := f.testCase("Long")
	for range 50 {
		f.must(f.svc.AddStep(ctx, carol, f.project.ID, tc.ID, tracker.StepInput{Action: "step"}))
	}
	err := f.svc.AddStep(ctx, carol, f.project.ID, tc.ID, tracker.StepInput{Action: "one too many"})
	assertValidation(t, err, tracker.ReasonTooMany)
}

func (f *fixture) testCase(title string, requirementIDs ...int64) tracker.TestCase {
	f.t.Helper()
	tc, err := f.svc.CreateTestCase(f.t.Context(), carol, f.project.ID, tracker.TestCaseInput{
		Title:          title,
		RequirementIDs: requirementIDs,
	})
	f.must(err)
	return tc
}

// linkedInput returns a test case input linked to a new requirement, listed
// times times.
func (f *fixture) linkedInput(title string, times int) tracker.TestCaseInput {
	f.t.Helper()
	requirement := f.requirement(f.epic("Login").ID, "Sign in", tracker.PriorityHigh)
	ids := make([]int64, 0, times)
	for range times {
		ids = append(ids, requirement.ID)
	}
	return tracker.TestCaseInput{Title: title, RequirementIDs: ids}
}
