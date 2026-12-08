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
// its latest run. Test runs arrive in milestone 4; until then no test has
// run.
func (s *Service) latestTestStatuses(context.Context, int64) (map[int64]TestStatus, error) {
	return make(map[int64]TestStatus), nil
}
