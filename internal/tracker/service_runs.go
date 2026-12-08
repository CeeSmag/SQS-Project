package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// RunSummary is one row of a run history.
type RunSummary struct {
	TestRun
	TestCase TestCase
	Status   TestStatus
	Passed   int
	Failed   int
	NotRun   int
	// IsLatest marks the newest run of its test case: the only one whose
	// results can still change and the one that counts for status.
	IsLatest bool
}

// Code is the run's label, for example "TC-04 #2".
func (r RunSummary) Code() string {
	return fmt.Sprintf("%s #%d", r.TestCase.Code(), r.Seq)
}

// RunDetail is a run with its copied steps and their results.
type RunDetail struct {
	RunSummary
	Steps []RunStep
}

// StartRun starts a new run of a test case, copying its current steps with
// no results yet. Managers and QA may do it. The test case must be active
// and have at least one step (ReasonNoSteps). Earlier runs become history.
func (s *Service) StartRun(ctx context.Context, actor Actor, projectID, testCaseID int64) (TestRun, error) {
	if _, _, err := s.access(ctx, actor, projectID, needRunTests); err != nil {
		return TestRun{}, err
	}
	tc, err := s.findTestCase(ctx, projectID, testCaseID)
	if err != nil {
		return TestRun{}, err
	}
	if tc.IsArchived() {
		return TestRun{}, ErrArchived
	}
	steps, err := s.store.Steps(ctx, testCaseID)
	if err != nil {
		return TestRun{}, fmt.Errorf("listing steps of test case %d: %w", testCaseID, err)
	}
	if len(steps) == 0 {
		return TestRun{}, &ValidationError{Field: "steps", Reason: ReasonNoSteps}
	}

	run, err := s.store.CreateRun(ctx, TestRun{
		ProjectID:  projectID,
		TestCaseID: testCaseID,
		StartedBy:  actor.UserKey,
	}, steps)
	if err != nil {
		return TestRun{}, fmt.Errorf("starting run of test case %d: %w", testCaseID, err)
	}
	return run, nil
}

// Run returns one run with its steps and results.
func (s *Service) Run(ctx context.Context, actor Actor, projectID, runID int64) (RunDetail, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return RunDetail{}, err
	}
	summaries, steps, err := s.runSummaries(ctx, projectID, func(run TestRun) bool { return run.ID == runID })
	if err != nil {
		return RunDetail{}, err
	}
	if len(summaries) == 0 {
		return RunDetail{}, ErrNotFound
	}
	return RunDetail{RunSummary: summaries[0], Steps: steps[runID]}, nil
}

// RecordStepResult records QA's outcome and note for one step of a run. Only
// the latest run of an active test case accepts results (ErrSuperseded,
// ErrArchived otherwise). Managers and QA may do it. Setting a step back to
// not run clears its result.
func (s *Service) RecordStepResult(
	ctx context.Context,
	actor Actor,
	projectID, runID int64,
	position int,
	result StepResult,
) error {
	if _, _, err := s.access(ctx, actor, projectID, needRunTests); err != nil {
		return err
	}
	result.Note = strings.TrimSpace(result.Note)
	if err := result.validate(); err != nil {
		return err
	}

	runs, err := s.store.Runs(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing runs of project %d: %w", projectID, err)
	}
	i := slices.IndexFunc(runs, func(run TestRun) bool { return run.ID == runID })
	if i < 0 {
		return ErrNotFound
	}
	run := runs[i]
	if latestRuns(runs)[run.TestCaseID].ID != run.ID {
		return ErrSuperseded
	}
	tc, err := s.findTestCase(ctx, projectID, run.TestCaseID)
	if err != nil {
		return err
	}
	if tc.IsArchived() {
		return ErrArchived
	}

	if err = s.store.SetStepResult(ctx, runID, position, result, actor.UserKey); err != nil {
		return fmt.Errorf("recording step %d of run %d: %w", position, runID, err)
	}
	return nil
}

// TestCaseRuns lists the runs of a test case, newest first.
func (s *Service) TestCaseRuns(ctx context.Context, actor Actor, projectID, testCaseID int64) ([]RunSummary, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	summaries, _, err := s.runSummaries(ctx, projectID, func(run TestRun) bool { return run.TestCaseID == testCaseID })
	return summaries, err
}

// RequirementRuns lists the runs of every test case linked to a requirement,
// newest first: the requirement's verification history.
func (s *Service) RequirementRuns(ctx context.Context, actor Actor, projectID, requirementID int64) ([]RunSummary, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing links of project %d: %w", projectID, err)
	}
	linked := make(map[int64]bool)
	for _, link := range links {
		if link.RequirementID == requirementID {
			linked[link.TestCaseID] = true
		}
	}
	summaries, _, err := s.runSummaries(ctx, projectID, func(run TestRun) bool { return linked[run.TestCaseID] })
	return summaries, err
}

// runSummaries summarizes the project's runs that keep accepts, newest
// first, and returns their steps by run ID.
func (s *Service) runSummaries(
	ctx context.Context,
	projectID int64,
	keep func(TestRun) bool,
) ([]RunSummary, map[int64][]RunStep, error) {
	runs, err := s.store.Runs(ctx, projectID)
	if err != nil {
		return nil, nil, fmt.Errorf("listing runs of project %d: %w", projectID, err)
	}
	latest := latestRuns(runs)

	kept := make([]TestRun, 0, len(runs))
	ids := make([]int64, 0, len(runs))
	for _, run := range runs {
		if keep(run) {
			kept = append(kept, run)
			ids = append(ids, run.ID)
		}
	}
	if len(kept) == 0 {
		return make([]RunSummary, 0), make(map[int64][]RunStep), nil
	}

	steps, err := s.runStepsByRun(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	cases, err := s.store.TestCases(ctx, projectID)
	if err != nil {
		return nil, nil, fmt.Errorf("listing test cases of project %d: %w", projectID, err)
	}
	byID := make(map[int64]TestCase, len(cases))
	for _, tc := range cases {
		byID[tc.ID] = tc
	}

	summaries := make([]RunSummary, 0, len(kept))
	for _, run := range kept {
		summary := RunSummary{
			TestRun:  run,
			TestCase: byID[run.TestCaseID],
			Status:   runStatus(steps[run.ID]),
			IsLatest: latest[run.TestCaseID].ID == run.ID,
		}
		for _, step := range steps[run.ID] {
			switch step.Outcome {
			case StepPassed:
				summary.Passed++
			case StepFailed:
				summary.Failed++
			default:
				summary.NotRun++
			}
		}
		summaries = append(summaries, summary)
	}
	slices.SortFunc(summaries, func(a, b RunSummary) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID))
	})
	return summaries, steps, nil
}

func (s *Service) runStepsByRun(ctx context.Context, runIDs []int64) (map[int64][]RunStep, error) {
	steps, err := s.store.RunSteps(ctx, runIDs)
	if err != nil {
		return nil, fmt.Errorf("listing run steps: %w", err)
	}
	byRun := make(map[int64][]RunStep, len(runIDs))
	for _, step := range steps {
		byRun[step.RunID] = append(byRun[step.RunID], step)
	}
	return byRun, nil
}

// latestRuns maps each test case to its newest run (highest run number).
func latestRuns(runs []TestRun) map[int64]TestRun {
	latest := make(map[int64]TestRun)
	for _, run := range runs {
		if current, ok := latest[run.TestCaseID]; !ok || run.Seq > current.Seq {
			latest[run.TestCaseID] = run
		}
	}
	return latest
}

func needRunTests(p Permissions) bool { return p.RunTests }
