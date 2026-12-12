package tracker_test

import (
	"testing"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

func TestStatusCounts(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		counts  tracker.StatusCounts
		worst   tracker.RequirementStatus
		percent int // of Verified
	}{
		{name: "empty", counts: tracker.StatusCounts{}, worst: tracker.RequirementWaiting, percent: 0},
		{name: "all verified", counts: tracker.StatusCounts{Verified: 3}, worst: tracker.RequirementVerified, percent: 100},
		{name: "one waiting", counts: tracker.StatusCounts{Verified: 3, Waiting: 1}, worst: tracker.RequirementWaiting, percent: 75},
		{name: "failed wins", counts: tracker.StatusCounts{Verified: 1, Failed: 1, Waiting: 1}, worst: tracker.RequirementFailed, percent: 33},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.counts.Worst(); got != tt.worst {
				t.Errorf("Worst() = %v, want %v", got, tt.worst)
			}
			if got := tt.counts.Percent(tt.counts.Verified); got != tt.percent {
				t.Errorf("Percent(Verified) = %d, want %d", got, tt.percent)
			}
		})
	}
}

func TestService_Dashboard(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ctx := t.Context()

	// Project 1 (Tracker): an active sprint with one requirement of each status.
	epic := f.epic("Login")
	waiting := f.requirement(epic.ID, "Waiting", tracker.PriorityLow)
	failed := f.requirement(epic.ID, "Failed", tracker.PriorityHigh)
	verified := f.requirement(epic.ID, "Verified", tracker.PriorityMedium)
	archived := f.requirement(epic.ID, "Archived", tracker.PriorityMedium)
	f.must(f.svc.SetRequirementArchived(ctx, ada, f.project.ID, archived.ID, true))
	sprint := f.sprint("Sprint 1")
	for _, r := range []tracker.Requirement{waiting, failed, verified} {
		f.must(f.svc.AddToSprint(ctx, ada, f.project.ID, sprint.ID, r.ID))
	}
	f.must(f.svc.SetSprintState(ctx, ada, f.project.ID, sprint.ID, tracker.SprintActive))

	failing := f.run(f.testCaseWithSteps("F", 3, failed.ID).ID)
	f.record(failing.ID, 1, tracker.StepPassed)
	f.record(failing.ID, 2, tracker.StepFailed)
	passing := f.run(f.testCaseWithSteps("V", 1, verified.ID).ID)
	f.record(passing.ID, 1, tracker.StepPassed)
	first := f.project

	// Project 2: one verified requirement, no sprint.
	second := f.otherProject("Clinic")
	done := f.requirement(f.epic("Booking").ID, "Book a slot", tracker.PriorityHigh)
	ok := f.run(f.testCaseWithSteps("Book", 1, done.ID).ID)
	f.record(ok.ID, 1, tracker.StepPassed)

	// Project 3 is archived and project 4 belongs to someone else: neither shows.
	f.otherProject("Old")
	f.must(f.svc.SetProjectArchived(ctx, ada, f.project.ID, true))
	if _, err := f.svc.CreateProject(ctx, eve, tracker.ProjectInput{Name: "Eve's"}); err != nil {
		t.Fatalf("CreateProject(eve) = %v", err)
	}

	d, err := f.svc.Dashboard(ctx, ada)
	f.must(err)

	if want := (tracker.StatusCounts{Verified: 2, Failed: 1, Waiting: 1}); d.Totals != want {
		t.Errorf("Totals = %+v, want %+v", d.Totals, want)
	}
	if d.RunsThisWeek != 3 {
		t.Errorf("RunsThisWeek = %d, want 3", d.RunsThisWeek)
	}

	names := make([]string, 0, len(d.Projects))
	for _, p := range d.Projects {
		names = append(names, p.Name)
	}
	if len(names) != 2 {
		t.Fatalf("Projects = %v, want Tracker and Clinic only", names)
	}

	if len(d.Sprints) != 1 || d.Sprints[0].Sprint.ID != sprint.ID || d.Sprints[0].Project.ID != first.ID {
		t.Fatalf("Sprints = %+v, want the one active sprint", d.Sprints)
	}
	if want := (tracker.StatusCounts{Verified: 1, Failed: 1, Waiting: 1}); d.Sprints[0].Counts != want {
		t.Errorf("sprint counts = %+v, want %+v", d.Sprints[0].Counts, want)
	}

	if len(d.Attention) != 1 {
		t.Fatalf("Attention = %+v, want one failed requirement", d.Attention)
	}
	item := d.Attention[0]
	if item.Requirement.ID != failed.ID || item.Run.ID != failing.ID || item.FailedStep.Position != 2 {
		t.Errorf("Attention[0] = req %d run %d step %d, want req %d run %d step 2",
			item.Requirement.ID, item.Run.ID, item.FailedStep.Position, failed.ID, failing.ID)
	}

	if len(d.RecentRuns) != 3 {
		t.Fatalf("RecentRuns = %d runs, want 3", len(d.RecentRuns))
	}
	newest := d.RecentRuns[0]
	if newest.ID != ok.ID || newest.Project.ID != second.ID || newest.StartedByName != "Carol" {
		t.Errorf("RecentRuns[0] = run %d in project %d by %q, want run %d in %d by Carol",
			newest.ID, newest.Project.ID, newest.StartedByName, ok.ID, second.ID)
	}
}

func TestService_DashboardEmpty(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	d, err := f.svc.Dashboard(t.Context(), eve)
	f.must(err)
	if len(d.Projects) != 0 || len(d.Sprints) != 0 || len(d.Attention) != 0 || len(d.RecentRuns) != 0 {
		t.Errorf("Dashboard(non-member) = %+v, want empty lists", d)
	}
	if d.Projects == nil || d.RecentRuns == nil {
		t.Error("Dashboard() lists are nil, want empty slices")
	}
}

func TestService_DashboardCapsRecentRuns(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	req := f.requirement(f.epic("E").ID, "R", tracker.PriorityLow)
	tc := f.testCaseWithSteps("T", 1, req.ID)
	for range 10 {
		f.run(tc.ID)
	}

	d, err := f.svc.Dashboard(t.Context(), ada)
	f.must(err)
	if len(d.RecentRuns) != 8 || d.RunsThisWeek != 10 {
		t.Fatalf("RecentRuns = %d, RunsThisWeek = %d; want 8 and 10", len(d.RecentRuns), d.RunsThisWeek)
	}
	if d.RecentRuns[0].Seq != 10 {
		t.Errorf("RecentRuns[0].Seq = %d, want the newest run (10)", d.RecentRuns[0].Seq)
	}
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
