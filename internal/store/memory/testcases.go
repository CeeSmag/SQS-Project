package memory

import (
	"cmp"
	"context"
	"slices"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// CreateTestCase implements tracker.TestCaseStore.
func (s *Store) CreateTestCase(
	_ context.Context,
	tc tracker.TestCase,
	steps []tracker.StepInput,
	requirementIDs []int64,
) (tracker.TestCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[tc.ProjectID]; !ok {
		return tracker.TestCase{}, tracker.ErrNotFound
	}
	if !s.requirementsInProjectLocked(tc.ProjectID, requirementIDs) {
		return tracker.TestCase{}, tracker.ErrNotFound
	}

	tc.ID = s.newIDLocked("test_cases")
	tc.Seq = nextSeq(s.testCases, tc.ProjectID, testCaseSeq)
	tc.CreatedAt = s.now()
	tc.UpdatedAt = tc.CreatedAt
	s.testCases[tc.ID] = tc
	s.steps[tc.ID] = numbered(steps)
	for _, id := range requirementIDs {
		s.links[tracker.Link{TestCaseID: tc.ID, RequirementID: id}] = struct{}{}
	}
	return tc, nil
}

// UpdateTestCase implements tracker.TestCaseStore.
func (s *Store) UpdateTestCase(_ context.Context, tc tracker.TestCase, requirementIDs []int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.testCases[tc.ID]
	if !ok || stored.ProjectID != tc.ProjectID {
		return tracker.ErrNotFound
	}
	if !s.requirementsInProjectLocked(tc.ProjectID, requirementIDs) {
		return tracker.ErrNotFound
	}

	stored.Title, stored.Description, stored.ArchivedAt = tc.Title, tc.Description, tc.ArchivedAt
	stored.UpdatedAt = s.now()
	s.testCases[tc.ID] = stored
	for link := range s.links {
		if link.TestCaseID == tc.ID {
			delete(s.links, link)
		}
	}
	for _, id := range requirementIDs {
		s.links[tracker.Link{TestCaseID: tc.ID, RequirementID: id}] = struct{}{}
	}
	return nil
}

// TestCases implements tracker.TestCaseStore.
func (s *Store) TestCases(_ context.Context, projectID int64) ([]tracker.TestCase, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return inProject(s.testCases, projectID, testCaseSeq), nil
}

// Links implements tracker.TestCaseStore.
func (s *Store) Links(_ context.Context, projectID int64) ([]tracker.Link, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	links := make([]tracker.Link, 0)
	for link := range s.links {
		if s.testCases[link.TestCaseID].ProjectID == projectID {
			links = append(links, link)
		}
	}
	slices.SortFunc(links, func(a, b tracker.Link) int {
		return cmp.Or(cmp.Compare(a.TestCaseID, b.TestCaseID), cmp.Compare(a.RequirementID, b.RequirementID))
	})
	return links, nil
}

// Steps implements tracker.TestCaseStore.
func (s *Store) Steps(_ context.Context, testCaseID int64) ([]tracker.TestStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append(make([]tracker.TestStep, 0, len(s.steps[testCaseID])), s.steps[testCaseID]...), nil
}

// ReplaceSteps implements tracker.TestCaseStore.
func (s *Store) ReplaceSteps(_ context.Context, testCaseID int64, steps []tracker.StepInput) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tc, ok := s.testCases[testCaseID]
	if !ok {
		return tracker.ErrNotFound
	}
	s.steps[testCaseID] = numbered(steps)
	tc.UpdatedAt = s.now()
	s.testCases[testCaseID] = tc
	return nil
}

func (s *Store) requirementsInProjectLocked(projectID int64, ids []int64) bool {
	for _, id := range ids {
		if r, ok := s.requirements[id]; !ok || r.ProjectID != projectID {
			return false
		}
	}
	return true
}

func testCaseSeq(tc tracker.TestCase) (int64, int) { return tc.ProjectID, tc.Seq }

// numbered turns step inputs into steps at positions 1..n.
func numbered(steps []tracker.StepInput) []tracker.TestStep {
	out := make([]tracker.TestStep, 0, len(steps))
	for i, step := range steps {
		out = append(out, tracker.TestStep{Position: i + 1, Action: step.Action, Expected: step.Expected})
	}
	return out
}
