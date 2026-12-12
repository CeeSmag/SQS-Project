package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"
)

const (
	// dashboardListLimit caps the attention and recent-run lists.
	dashboardListLimit = 8
	// dashboardWeek is the window counted as "this week".
	dashboardWeek = 7 * 24 * time.Hour
)

// StatusCounts counts requirements by derived status.
type StatusCounts struct {
	Verified int
	Failed   int
	Waiting  int
}

// Total is the number of requirements counted.
func (c StatusCounts) Total() int { return c.Verified + c.Failed + c.Waiting }

// Worst is the most urgent status counted: failed, then waiting, then
// verified. With nothing counted it is waiting.
func (c StatusCounts) Worst() RequirementStatus {
	switch {
	case c.Failed > 0:
		return RequirementFailed
	case c.Waiting > 0 || c.Total() == 0:
		return RequirementWaiting
	default:
		return RequirementVerified
	}
}

// Percent returns n as a whole percentage of the total, 0 when empty.
func (c StatusCounts) Percent(n int) int {
	if c.Total() == 0 {
		return 0
	}
	return n * 100 / c.Total()
}

func (c *StatusCounts) add(status RequirementStatus) {
	switch status {
	case RequirementVerified:
		c.Verified++
	case RequirementFailed:
		c.Failed++
	default:
		c.Waiting++
	}
}

// Dashboard summarizes every active project the actor belongs to.
type Dashboard struct {
	Totals       StatusCounts
	RunsThisWeek int
	Projects     []DashboardProject
	// Sprints are the active sprints, at most one per project.
	Sprints []DashboardSprint
	// Attention lists failed requirements with the test step that failed.
	Attention []AttentionItem
	// RecentRuns are the newest runs across projects.
	RecentRuns []DashboardRun
}

// DashboardProject is one project with its requirement counts.
type DashboardProject struct {
	ProjectSummary
	Counts StatusCounts
}

// DashboardSprint is an active sprint with its requirement counts.
type DashboardSprint struct {
	Project Project
	Sprint  Sprint
	Counts  StatusCounts
}

// AttentionItem is a failed requirement and the latest run that failed it.
type AttentionItem struct {
	Project     Project
	Requirement Requirement
	Run         RunSummary
	// FailedStep is the first failed step of that run.
	FailedStep RunStep
}

// DashboardRun is a run with the project it belongs to and who started it.
type DashboardRun struct {
	Project RunProject
	RunSummary
	StartedByName string
}

// RunProject names the project of a run.
type RunProject struct {
	ID   int64
	Name string
}

// Dashboard summarizes the actor's active projects: requirement counts,
// active sprints, failed requirements and recent runs. Archived projects,
// requirements and test cases are left out. Status follows the same rules as
// the requirement lists and the board.
func (s *Service) Dashboard(ctx context.Context, actor Actor) (Dashboard, error) {
	projects, err := s.store.ProjectsForUser(ctx, actor.UserKey)
	if err != nil {
		return Dashboard{}, fmt.Errorf("listing projects: %w", err)
	}

	d := Dashboard{
		Projects:   make([]DashboardProject, 0, len(projects)),
		Sprints:    make([]DashboardSprint, 0),
		Attention:  make([]AttentionItem, 0),
		RecentRuns: make([]DashboardRun, 0),
	}
	weekAgo := s.now().Add(-dashboardWeek)
	for _, project := range projects {
		if project.IsArchived() {
			continue
		}
		if err := s.addProjectToDashboard(ctx, &d, project, weekAgo); err != nil {
			return Dashboard{}, err
		}
	}

	slices.SortFunc(d.Attention, func(a, b AttentionItem) int {
		return cmp.Or(b.Run.StartedAt.Compare(a.Run.StartedAt), cmp.Compare(b.Run.ID, a.Run.ID))
	})
	slices.SortFunc(d.RecentRuns, func(a, b DashboardRun) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID))
	})
	d.Attention = d.Attention[:min(len(d.Attention), dashboardListLimit)]
	d.RecentRuns = d.RecentRuns[:min(len(d.RecentRuns), dashboardListLimit)]
	return d, nil
}

// addProjectToDashboard adds one project's counts, active sprint, failed
// requirements and runs to d.
func (s *Service) addProjectToDashboard(ctx context.Context, d *Dashboard, project ProjectSummary, weekAgo time.Time) error {
	items, err := s.requirementItems(ctx, project.ID)
	if err != nil {
		return err
	}
	runs, steps, err := s.runSummaries(ctx, project.ID, func(TestRun) bool { return true })
	if err != nil {
		return err
	}
	links, err := s.store.Links(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("listing links of project %d: %w", project.ID, err)
	}
	members, err := s.store.Members(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("listing members of project %d: %w", project.ID, err)
	}

	status := make(map[int64]RequirementStatus, len(items))
	entry := DashboardProject{ProjectSummary: project}
	for _, item := range items {
		if item.IsArchived() {
			continue
		}
		status[item.ID] = item.Status
		entry.Counts.add(item.Status)
	}
	d.Projects = append(d.Projects, entry)
	d.Totals.Verified += entry.Counts.Verified
	d.Totals.Failed += entry.Counts.Failed
	d.Totals.Waiting += entry.Counts.Waiting

	if err := s.addActiveSprint(ctx, d, project.Project, status); err != nil {
		return err
	}
	d.Attention = append(d.Attention, attentionItems(project.Project, items, links, runs, steps)...)

	names := make(map[string]string, len(members))
	for _, m := range members {
		names[m.Key] = m.Name
	}
	for _, run := range runs {
		if !run.StartedAt.Before(weekAgo) {
			d.RunsThisWeek++
		}
		d.RecentRuns = append(d.RecentRuns, DashboardRun{
			Project:       RunProject{ID: project.ID, Name: project.Name},
			RunSummary:    run,
			StartedByName: names[run.StartedBy],
		})
	}
	return nil
}

// addActiveSprint adds the project's active sprint, if any, counting its
// active requirements by status.
func (s *Service) addActiveSprint(
	ctx context.Context,
	d *Dashboard,
	project Project,
	status map[int64]RequirementStatus,
) error {
	sprints, err := s.store.Sprints(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("listing sprints of project %d: %w", project.ID, err)
	}
	i := slices.IndexFunc(sprints, func(sp Sprint) bool { return sp.State == SprintActive })
	if i < 0 {
		return nil
	}
	sprintItems, err := s.store.SprintItems(ctx, project.ID)
	if err != nil {
		return fmt.Errorf("listing sprint items of project %d: %w", project.ID, err)
	}
	entry := DashboardSprint{Project: project, Sprint: sprints[i]}
	for _, item := range sprintItems {
		if st, ok := status[item.RequirementID]; ok && item.SprintID == entry.Sprint.ID {
			entry.Counts.add(st)
		}
	}
	d.Sprints = append(d.Sprints, entry)
	return nil
}

// attentionItems pairs each failed active requirement with the latest failed
// run of an active test case linked to it, and that run's first failed step.
func attentionItems(
	project Project,
	items []RequirementItem,
	links []Link,
	runs []RunSummary,
	steps map[int64][]RunStep,
) []AttentionItem {
	failedRun := make(map[int64]RunSummary)
	for _, run := range runs {
		if run.IsLatest && run.Status == TestFailed && !run.TestCase.IsArchived() {
			failedRun[run.TestCaseID] = run
		}
	}

	out := make([]AttentionItem, 0)
	for _, item := range items {
		if item.IsArchived() || item.Status != RequirementFailed {
			continue
		}
		var found AttentionItem
		for _, link := range links {
			run, ok := failedRun[link.TestCaseID]
			if link.RequirementID != item.ID || !ok {
				continue
			}
			if found.Run.ID == 0 || run.StartedAt.After(found.Run.StartedAt) {
				found = AttentionItem{Project: project, Requirement: item.Requirement, Run: run}
			}
		}
		if found.Run.ID == 0 {
			continue
		}
		for _, step := range steps[found.Run.ID] {
			if step.Outcome == StepFailed {
				found.FailedStep = step
				break
			}
		}
		out = append(out, found)
	}
	return out
}
