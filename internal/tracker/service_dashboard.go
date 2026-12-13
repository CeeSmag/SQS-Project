package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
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

// Add counts one requirement with the given status; anything that is neither
// verified nor failed counts as waiting.
func (c *StatusCounts) Add(status RequirementStatus) {
	switch status {
	case RequirementVerified:
		c.Verified++
	case RequirementFailed:
		c.Failed++
	default:
		c.Waiting++
	}
}

// NextStepKind says what would move a requirement closer to verified.
type NextStepKind int

const (
	// NextUnknown marks an unset kind.
	NextUnknown NextStepKind = iota
	// NextFixFailure means the latest run of a linked test failed.
	NextFixFailure
	// NextWriteTest means no active test case is linked yet.
	NextWriteTest
	// NextRunTest means a linked test case has never been run.
	NextRunTest
	// NextFinishRun means a run was started but has steps without a result.
	NextFinishRun
)

// Code returns the stable code of the kind ("failed", "write_test",
// "run_test", "finish_run"), or "" when unknown.
func (k NextStepKind) Code() string {
	switch k {
	case NextFixFailure:
		return "failed"
	case NextWriteTest:
		return "write_test"
	case NextRunTest:
		return "run_test"
	case NextFinishRun:
		return "finish_run"
	default:
		return ""
	}
}

// NextStep is one open requirement and what it is waiting for.
type NextStep struct {
	Kind        NextStepKind
	Requirement Requirement
	// TestCase is the linked test that blocks the requirement; zero for
	// NextWriteTest.
	TestCase TestCase
	// Run is the failed or unfinished run; zero for the other kinds.
	Run RunSummary
	// FailedStep is the first failed step of Run; only for NextFixFailure.
	FailedStep RunStep
}

// ProjectBrief answers the first questions about a project: what it is, how
// it stands, who works on it and what to do next.
type ProjectBrief struct {
	ProjectSummary
	// Counts covers active requirements only.
	Counts  StatusCounts
	Members []Member
	// ActiveSprint is the running sprint, nil when none is.
	ActiveSprint *Sprint
	// NextSteps holds every requirement that is not verified, failures
	// first and then by priority.
	NextSteps []NextStep
}

// Dashboard returns a brief of every active project the actor belongs to,
// the ones with failures first. Archived projects, requirements and test
// cases are left out. Status follows the same rules as the requirement lists
// and the board.
func (s *Service) Dashboard(ctx context.Context, actor Actor) ([]ProjectBrief, error) {
	projects, err := s.store.ProjectsForUser(ctx, actor.UserKey)
	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}

	briefs := make([]ProjectBrief, 0, len(projects))
	for _, project := range projects {
		if project.IsArchived() {
			continue
		}
		brief, err := s.projectBrief(ctx, project)
		if err != nil {
			return nil, err
		}
		briefs = append(briefs, brief)
	}
	slices.SortStableFunc(briefs, func(a, b ProjectBrief) int {
		return cmp.Compare(urgency(a.Counts), urgency(b.Counts))
	})
	return briefs, nil
}

// ProjectBrief returns the brief of one project, archived or not. Unknown
// projects and non-members get ErrNotFound.
func (s *Service) ProjectBrief(ctx context.Context, actor Actor, projectID int64) (ProjectBrief, error) {
	project, role, err := s.membership(ctx, actor, projectID)
	if err != nil {
		return ProjectBrief{}, err
	}
	return s.projectBrief(ctx, ProjectSummary{Project: project, Role: role})
}

func (s *Service) projectBrief(ctx context.Context, project ProjectSummary) (ProjectBrief, error) {
	members, err := s.store.Members(ctx, project.ID)
	if err != nil {
		return ProjectBrief{}, fmt.Errorf("listing members of project %d: %w", project.ID, err)
	}
	items, err := s.requirementItems(ctx, project.ID)
	if err != nil {
		return ProjectBrief{}, err
	}
	sprints, err := s.store.Sprints(ctx, project.ID)
	if err != nil {
		return ProjectBrief{}, fmt.Errorf("listing sprints of project %d: %w", project.ID, err)
	}

	project.MemberCount = len(members)
	brief := ProjectBrief{ProjectSummary: project, Members: members}
	open := make([]Requirement, 0, len(items))
	for _, item := range items {
		if item.IsArchived() {
			continue
		}
		brief.Counts.Add(item.Status)
		if item.Status != RequirementVerified {
			open = append(open, item.Requirement)
		}
	}
	if i := slices.IndexFunc(sprints, func(sp Sprint) bool { return sp.State == SprintActive }); i >= 0 {
		brief.ActiveSprint = &sprints[i]
	}
	brief.NextSteps, err = s.nextSteps(ctx, project.ID, open)
	if err != nil {
		return ProjectBrief{}, err
	}
	return brief, nil
}

// nextSteps finds what each open requirement waits for.
func (s *Service) nextSteps(ctx context.Context, projectID int64, open []Requirement) ([]NextStep, error) {
	next := make([]NextStep, 0, len(open))
	if len(open) == 0 {
		return next, nil
	}

	cases, err := s.store.TestCases(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing test cases of project %d: %w", projectID, err)
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing links of project %d: %w", projectID, err)
	}
	runs, steps, err := s.runSummaries(ctx, projectID, func(TestRun) bool { return true })
	if err != nil {
		return nil, err
	}

	latest := make(map[int64]RunSummary)
	for _, run := range runs {
		if run.IsLatest {
			latest[run.TestCaseID] = run
		}
	}
	// Cases come ordered by code, so each requirement gets its tests in order.
	linked := make(map[int64][]TestCase)
	for _, tc := range cases {
		if tc.IsArchived() {
			continue
		}
		for _, link := range links {
			if link.TestCaseID == tc.ID {
				linked[link.RequirementID] = append(linked[link.RequirementID], tc)
			}
		}
	}

	for _, requirement := range open {
		step := blockingTest(linked[requirement.ID], latest)
		step.Requirement = requirement
		if step.Kind == NextFixFailure {
			step.FailedStep = firstFailedStep(steps[step.Run.ID])
		}
		next = append(next, step)
	}
	slices.SortStableFunc(next, func(a, b NextStep) int {
		return cmp.Or(
			compareFirst(a.Kind == NextFixFailure, b.Kind == NextFixFailure),
			cmp.Compare(b.Requirement.Priority, a.Requirement.Priority),
		)
	})
	return next, nil
}

// blockingTest picks the test that keeps a requirement from being verified:
// the most recent failure, or else the first test without a complete result.
func blockingTest(tests []TestCase, latest map[int64]RunSummary) NextStep {
	step := NextStep{Kind: NextWriteTest}
	for _, tc := range tests {
		run, hasRun := latest[tc.ID]
		isPassed := hasRun && run.Status == TestPassed
		switch {
		case hasRun && run.Status == TestFailed:
			if step.Kind != NextFixFailure || run.StartedAt.After(step.Run.StartedAt) {
				step = NextStep{Kind: NextFixFailure, TestCase: tc, Run: run}
			}
		case isPassed || step.Kind != NextWriteTest:
			// Already explained by another test, or not what blocks it.
		case hasRun:
			step = NextStep{Kind: NextFinishRun, TestCase: tc, Run: run}
		default:
			step = NextStep{Kind: NextRunTest, TestCase: tc}
		}
	}
	return step
}

func firstFailedStep(steps []RunStep) RunStep {
	i := slices.IndexFunc(steps, func(step RunStep) bool { return step.Outcome == StepFailed })
	if i < 0 {
		return RunStep{}
	}
	return steps[i]
}

// urgency orders projects: failed, then open, then verified.
func urgency(c StatusCounts) int {
	switch c.Worst() {
	case RequirementFailed:
		return 0
	case RequirementVerified:
		return 2
	default:
		return 1
	}
}

// compareFirst orders the one that is true first.
func compareFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}
