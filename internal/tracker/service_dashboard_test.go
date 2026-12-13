package tracker_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

func TestStatusCounts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		counts tracker.StatusCounts
		worst  tracker.RequirementStatus
		total  int
	}{
		{name: "empty", counts: tracker.StatusCounts{}, worst: tracker.RequirementWaiting},
		{name: "all verified", counts: tracker.StatusCounts{Verified: 3}, worst: tracker.RequirementVerified, total: 3},
		{name: "one waiting", counts: tracker.StatusCounts{Verified: 3, Waiting: 1}, worst: tracker.RequirementWaiting, total: 4},
		{name: "failed wins", counts: tracker.StatusCounts{Verified: 1, Failed: 1, Waiting: 1}, worst: tracker.RequirementFailed, total: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.counts.Worst(); got != tt.worst {
				t.Errorf("Worst() = %v, want %v", got, tt.worst)
			}
			if got := tt.counts.Total(); got != tt.total {
				t.Errorf("Total() = %d, want %d", got, tt.total)
			}
		})
	}
}

func TestNextStepKind_Code(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		kind tracker.NextStepKind
		want string
	}{
		{name: "unknown", kind: tracker.NextUnknown, want: ""},
		{name: "failure", kind: tracker.NextFixFailure, want: "failed"},
		{name: "no test", kind: tracker.NextWriteTest, want: "write_test"},
		{name: "not run", kind: tracker.NextRunTest, want: "run_test"},
		{name: "unfinished run", kind: tracker.NextFinishRun, want: "finish_run"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.kind.Code(); got != tt.want {
				t.Errorf("Code() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestService_Dashboard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	// Project 1 (Tracker): an active sprint and one failed requirement.
	failed := f.requirement(f.epic("Login").ID, "Failed", tracker.PriorityHigh)
	sprint := f.sprint("Sprint 1")
	f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, failed.ID))
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintActive))
	f.record(f.run(f.testCaseWithSteps("F", 2, failed.ID).ID).ID, 1, tracker.StepFailed)
	first := f.project

	// Project 2: everything is verified, no sprint.
	second := f.otherProject("Clinic")
	done := f.requirement(f.epic("Booking").ID, "Book a slot", tracker.PriorityHigh)
	f.record(f.run(f.testCaseWithSteps("Book", 1, done.ID).ID).ID, 1, tracker.StepPassed)

	// Project 3 has nothing yet, project 4 is archived and project 5 belongs
	// to someone else.
	third := f.otherProject("Empty")
	f.otherProject("Old")
	f.must(f.svc.SetProjectArchived(ctx, ada, f.project.ID, true))
	if _, err := f.svc.CreateProject(ctx, eve, tracker.ProjectInput{Name: "Eve's"}); err != nil {
		t.Fatalf("CreateProject(eve) = %v", err)
	}

	briefs, err := f.svc.Dashboard(ctx, ada)
	f.must(err)

	ids := make([]int64, 0, len(briefs))
	for _, b := range briefs {
		ids = append(ids, b.ID)
	}
	if want := []int64{first.ID, third.ID, second.ID}; !slices.Equal(ids, want) {
		t.Fatalf("projects = %v, want %v: failed, then open, then verified", ids, want)
	}

	got := briefs[0]
	if want := (tracker.StatusCounts{Failed: 1}); got.Counts != want {
		t.Errorf("Counts = %+v, want %+v", got.Counts, want)
	}
	if got.ActiveSprint == nil || got.ActiveSprint.ID != sprint.ID {
		t.Errorf("ActiveSprint = %+v, want %q", got.ActiveSprint, sprint.Name)
	}
	if briefs[2].ActiveSprint != nil {
		t.Errorf("ActiveSprint = %+v, want none in the project without sprints", briefs[2].ActiveSprint)
	}

	members := make(map[string]tracker.Role, len(got.Members))
	for _, m := range got.Members {
		members[m.Name] = m.Role
	}
	wantMembers := map[string]tracker.Role{"Ada": tracker.RoleManager, "Bob": tracker.RoleAnalyst, "Carol": tracker.RoleQA}
	if !maps.Equal(members, wantMembers) || got.MemberCount != len(wantMembers) {
		t.Errorf("members = %v (count %d), want %v", members, got.MemberCount, wantMembers)
	}
	if got.Role != tracker.RoleManager {
		t.Errorf("Role = %v, want the actor's role", got.Role)
	}
}

func TestService_DashboardEmpty(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	briefs, err := f.svc.Dashboard(t.Context(), eve)
	f.must(err)
	if briefs == nil || len(briefs) != 0 {
		t.Errorf("Dashboard(non-member) = %+v, want an empty list", briefs)
	}
}

// TestService_ProjectBrief covers the next step of every open requirement.
func TestService_ProjectBrief(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()
	epic := f.epic("Login")

	noTest := f.requirement(epic.ID, "No test", tracker.PriorityLow)
	notRun := f.requirement(epic.ID, "Not run", tracker.PriorityCritical)
	unfinished := f.requirement(epic.ID, "Unfinished", tracker.PriorityMedium)
	failed := f.requirement(epic.ID, "Failed", tracker.PriorityLow)
	verified := f.requirement(epic.ID, "Verified", tracker.PriorityCritical)
	archived := f.requirement(epic.ID, "Archived", tracker.PriorityCritical)
	f.must(f.svc.SetRequirementArchived(ctx, ada, f.project.ID, archived.ID, true))

	// An archived test case does not count as a test.
	old := f.testCaseWithSteps("Old", 1, noTest.ID)
	f.must(f.svc.SetTestCaseArchived(ctx, carol, f.project.ID, old.ID, true))

	passing := f.testCaseWithSteps("Passes", 1, verified.ID, notRun.ID, failed.ID)
	f.record(f.run(passing.ID).ID, 1, tracker.StepPassed)
	pending := f.testCaseWithSteps("Pending", 1, notRun.ID, failed.ID)
	half := f.testCaseWithSteps("Half", 2, unfinished.ID)
	halfRun := f.run(half.ID)
	f.record(halfRun.ID, 1, tracker.StepPassed)
	failing := f.testCaseWithSteps("Fails", 3, failed.ID)
	f.record(f.run(failing.ID).ID, 1, tracker.StepFailed) // superseded below
	failingRun := f.run(failing.ID)
	f.record(failingRun.ID, 1, tracker.StepPassed)
	f.record(failingRun.ID, 2, tracker.StepFailed)

	brief, err := f.svc.ProjectBrief(ctx, carol, f.project.ID)
	f.must(err)

	if want := (tracker.StatusCounts{Verified: 1, Failed: 1, Waiting: 3}); brief.Counts != want {
		t.Errorf("Counts = %+v, want %+v", brief.Counts, want)
	}
	type step struct {
		kind                           tracker.NextStepKind
		requirement, test, run, failed int64
	}
	got := make([]step, 0, len(brief.NextSteps))
	for _, s := range brief.NextSteps {
		got = append(got, step{s.Kind, s.Requirement.ID, s.TestCase.ID, s.Run.ID, int64(s.FailedStep.Position)})
	}
	want := []step{
		{tracker.NextFixFailure, failed.ID, failing.ID, failingRun.ID, 2},
		{tracker.NextRunTest, notRun.ID, pending.ID, 0, 0},
		{tracker.NextFinishRun, unfinished.ID, half.ID, halfRun.ID, 0},
		{tracker.NextWriteTest, noTest.ID, 0, 0, 0},
	}
	if !slices.Equal(got, want) {
		t.Errorf("NextSteps =\n%+v, want failures first, then by priority\n%+v", got, want)
	}

	_, err = f.svc.ProjectBrief(ctx, eve, f.project.ID)
	assertIs(t, err, tracker.ErrNotFound)
}

// otherProject creates a project managed by ada, with bob as analyst and
// carol as QA, and makes it the fixture's current project.
func (f *fixture) otherProject(name string) tracker.Project {
	f.t.Helper()
	ctx := f.t.Context()
	project, err := f.svc.CreateProject(ctx, ada, tracker.ProjectInput{Name: name})
	f.must(err)
	f.must(f.svc.AddMember(ctx, ada, project.ID, bob.UserKey, tracker.RoleAnalyst))
	f.must(f.svc.AddMember(ctx, ada, project.ID, carol.UserKey, tracker.RoleQA))
	f.project = project
	return project
}
