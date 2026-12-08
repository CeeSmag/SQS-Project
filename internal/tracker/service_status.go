package tracker

import (
	"context"
	"fmt"
)

// requirementState is a requirement's derived status and how many active
// test cases are linked to it.
type requirementState struct {
	Status    RequirementStatus
	TestCount int
}

// requirementStates derives every requirement's status from the latest
// status of each active test case linked to it (DeriveRequirementStatus).
// Requirements without linked tests are waiting.
func (s *Service) requirementStates(ctx context.Context, projectID int64) (map[int64]requirementState, error) {
	cases, err := s.store.TestCases(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing test cases of project %d: %w", projectID, err)
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing links of project %d: %w", projectID, err)
	}
	latest, err := s.latestTestStatuses(ctx, projectID)
	if err != nil {
		return nil, err
	}

	active := make(map[int64]bool, len(cases))
	for _, tc := range cases {
		active[tc.ID] = !tc.IsArchived()
	}

	tests := make(map[int64][]TestStatus)
	for _, link := range links {
		if !active[link.TestCaseID] {
			continue
		}
		status, ran := latest[link.TestCaseID]
		if !ran {
			status = TestNotRun
		}
		tests[link.RequirementID] = append(tests[link.RequirementID], status)
	}

	states := make(map[int64]requirementState, len(tests))
	for requirementID, statuses := range tests {
		states[requirementID] = requirementState{
			Status:    DeriveRequirementStatus(statuses),
			TestCount: len(statuses),
		}
	}
	return states, nil
}

// latestTestStatuses maps each test case that has been run to the status of
// its latest run.
func (s *Service) latestTestStatuses(ctx context.Context, projectID int64) (map[int64]TestStatus, error) {
	runs, err := s.store.Runs(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing runs of project %d: %w", projectID, err)
	}
	latest := latestRuns(runs)
	ids := make([]int64, 0, len(latest))
	for _, run := range latest {
		ids = append(ids, run.ID)
	}
	if len(ids) == 0 {
		return make(map[int64]TestStatus), nil
	}

	steps, err := s.runStepsByRun(ctx, ids)
	if err != nil {
		return nil, err
	}
	statuses := make(map[int64]TestStatus, len(latest))
	for testCaseID, run := range latest {
		statuses[testCaseID] = runStatus(steps[run.ID])
	}
	return statuses, nil
}
