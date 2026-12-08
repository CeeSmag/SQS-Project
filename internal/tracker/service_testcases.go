package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// TestCaseFilter narrows the test case list. Zero values mean "any".
type TestCaseFilter struct {
	RequirementID   int64
	Query           string // matched against code and title, case-insensitively
	IncludeArchived bool
}

// TestCaseItem is one row of the test case list.
type TestCaseItem struct {
	TestCase
	Requirements []Requirement // linked requirements, by code
	StepCount    int
	Status       TestStatus // status of the latest run
}

// TestCaseDetail is a test case with its ordered steps.
type TestCaseDetail struct {
	TestCaseItem
	Steps []TestStep
}

// TestCases lists the project's test cases that match filter, by code.
func (s *Service) TestCases(ctx context.Context, actor Actor, projectID int64, filter TestCaseFilter) ([]TestCaseItem, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	items, err := s.testCaseItems(ctx, projectID)
	if err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]TestCaseItem, 0, len(items))
	for _, item := range items {
		if filter.matches(item, query) {
			matched = append(matched, item)
		}
	}
	return matched, nil
}

// TestCase returns one test case with its links and steps.
func (s *Service) TestCase(ctx context.Context, actor Actor, projectID, testCaseID int64) (TestCaseDetail, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return TestCaseDetail{}, err
	}
	items, err := s.testCaseItems(ctx, projectID)
	if err != nil {
		return TestCaseDetail{}, err
	}
	i := slices.IndexFunc(items, func(item TestCaseItem) bool { return item.ID == testCaseID })
	if i < 0 {
		return TestCaseDetail{}, ErrNotFound
	}

	steps, err := s.store.Steps(ctx, testCaseID)
	if err != nil {
		return TestCaseDetail{}, fmt.Errorf("listing steps of test case %d: %w", testCaseID, err)
	}
	return TestCaseDetail{TestCaseItem: items[i], Steps: steps}, nil
}

// CreateTestCase writes a test case linked to active requirements of the
// project. Managers and QA may do it.
func (s *Service) CreateTestCase(ctx context.Context, actor Actor, projectID int64, in TestCaseInput) (TestCase, error) {
	if _, _, err := s.access(ctx, actor, projectID, needEditTests); err != nil {
		return TestCase{}, err
	}
	in = in.trimmed()
	if err := in.validate(); err != nil {
		return TestCase{}, err
	}
	if err := s.checkLinks(ctx, projectID, in.RequirementIDs, nil); err != nil {
		return TestCase{}, err
	}

	tc, err := s.store.CreateTestCase(ctx, TestCase{
		ProjectID:   projectID,
		Title:       in.Title,
		Description: in.Description,
		CreatedBy:   actor.UserKey,
	}, nil, in.RequirementIDs)
	if err != nil {
		return TestCase{}, fmt.Errorf("creating test case: %w", err)
	}
	return tc, nil
}

// UpdateTestCase changes a test case's title, description and linked
// requirements. Links to requirements archived since they were made may be
// kept; new links need active requirements.
func (s *Service) UpdateTestCase(ctx context.Context, actor Actor, projectID, testCaseID int64, in TestCaseInput) error {
	tc, err := s.testCaseForChange(ctx, actor, projectID, testCaseID)
	if err != nil {
		return err
	}
	in = in.trimmed()
	if err = in.validate(); err != nil {
		return err
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing links of project %d: %w", projectID, err)
	}
	if err = s.checkLinks(ctx, projectID, in.RequirementIDs, linkedRequirements(links, testCaseID)); err != nil {
		return err
	}

	tc.Title, tc.Description = in.Title, in.Description
	if err = s.store.UpdateTestCase(ctx, tc, in.RequirementIDs); err != nil {
		return fmt.Errorf("updating test case %d: %w", testCaseID, err)
	}
	return nil
}

// SetTestCaseArchived archives or restores a test case. An archived test
// case no longer counts toward its requirements' status.
func (s *Service) SetTestCaseArchived(ctx context.Context, actor Actor, projectID, testCaseID int64, archived bool) error {
	if _, _, err := s.access(ctx, actor, projectID, needEditTests); err != nil {
		return err
	}
	tc, err := s.findTestCase(ctx, projectID, testCaseID)
	if err != nil {
		return err
	}
	if tc.IsArchived() == archived {
		return nil
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing links of project %d: %w", projectID, err)
	}

	tc.ArchivedAt = s.archivedAt(archived)
	if err = s.store.UpdateTestCase(ctx, tc, linkedRequirements(links, testCaseID)); err != nil {
		return fmt.Errorf("archiving test case %d: %w", testCaseID, err)
	}
	return nil
}

// CopyTestCase duplicates a test case with its steps and links under a new
// code. title names the copy; it is cut to the title limit.
func (s *Service) CopyTestCase(ctx context.Context, actor Actor, projectID, testCaseID int64, title string) (TestCase, error) {
	if _, _, err := s.access(ctx, actor, projectID, needEditTests); err != nil {
		return TestCase{}, err
	}
	source, err := s.findTestCase(ctx, projectID, testCaseID)
	if err != nil {
		return TestCase{}, err
	}
	steps, err := s.store.Steps(ctx, testCaseID)
	if err != nil {
		return TestCase{}, fmt.Errorf("listing steps of test case %d: %w", testCaseID, err)
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return TestCase{}, fmt.Errorf("listing links of project %d: %w", projectID, err)
	}

	title = truncateRunes(strings.TrimSpace(title), maxTitleRunes)
	if title == "" {
		title = source.Title
	}
	inputs := make([]StepInput, 0, len(steps))
	for _, step := range steps {
		inputs = append(inputs, StepInput{Action: step.Action, Expected: step.Expected})
	}

	tc, err := s.store.CreateTestCase(ctx, TestCase{
		ProjectID:   projectID,
		Title:       title,
		Description: source.Description,
		CreatedBy:   actor.UserKey,
	}, inputs, linkedRequirements(links, testCaseID))
	if err != nil {
		return TestCase{}, fmt.Errorf("copying test case %d: %w", testCaseID, err)
	}
	return tc, nil
}

// AddStep appends a step to a test case.
func (s *Service) AddStep(ctx context.Context, actor Actor, projectID, testCaseID int64, in StepInput) error {
	return s.editSteps(ctx, actor, projectID, testCaseID, func(steps []StepInput) ([]StepInput, error) {
		in = in.trimmed()
		if err := in.validate(); err != nil {
			return nil, err
		}
		if len(steps) >= maxSteps {
			return nil, &ValidationError{Field: "action", Reason: ReasonTooMany}
		}
		return append(steps, in), nil
	})
}

// UpdateStep changes the step at position (1-based).
func (s *Service) UpdateStep(ctx context.Context, actor Actor, projectID, testCaseID int64, position int, in StepInput) error {
	return s.editSteps(ctx, actor, projectID, testCaseID, func(steps []StepInput) ([]StepInput, error) {
		if position < 1 || position > len(steps) {
			return nil, ErrNotFound
		}
		in = in.trimmed()
		if err := in.validate(); err != nil {
			return nil, err
		}
		steps[position-1] = in
		return steps, nil
	})
}

// DeleteStep removes the step at position; later steps move up.
func (s *Service) DeleteStep(ctx context.Context, actor Actor, projectID, testCaseID int64, position int) error {
	return s.editSteps(ctx, actor, projectID, testCaseID, func(steps []StepInput) ([]StepInput, error) {
		if position < 1 || position > len(steps) {
			return nil, ErrNotFound
		}
		return slices.Delete(steps, position-1, position), nil
	})
}

// MoveStep swaps the step at position with the one above (up) or below it.
// Moving the first step up or the last step down changes nothing.
func (s *Service) MoveStep(ctx context.Context, actor Actor, projectID, testCaseID int64, position int, up bool) error {
	return s.editSteps(ctx, actor, projectID, testCaseID, func(steps []StepInput) ([]StepInput, error) {
		if position < 1 || position > len(steps) {
			return nil, ErrNotFound
		}
		other := position + 1
		if up {
			other = position - 1
		}
		if other >= 1 && other <= len(steps) {
			steps[position-1], steps[other-1] = steps[other-1], steps[position-1]
		}
		return steps, nil
	})
}

// editSteps loads a test case's steps, applies edit and stores the result.
func (s *Service) editSteps(
	ctx context.Context,
	actor Actor,
	projectID, testCaseID int64,
	edit func([]StepInput) ([]StepInput, error),
) error {
	if _, err := s.testCaseForChange(ctx, actor, projectID, testCaseID); err != nil {
		return err
	}
	steps, err := s.store.Steps(ctx, testCaseID)
	if err != nil {
		return fmt.Errorf("listing steps of test case %d: %w", testCaseID, err)
	}

	inputs := make([]StepInput, 0, len(steps)+1)
	for _, step := range steps {
		inputs = append(inputs, StepInput{Action: step.Action, Expected: step.Expected})
	}
	inputs, err = edit(inputs)
	if err != nil {
		return err
	}
	if err = s.store.ReplaceSteps(ctx, testCaseID, inputs); err != nil {
		return fmt.Errorf("saving steps of test case %d: %w", testCaseID, err)
	}
	return nil
}

// testCaseItems joins every test case of the project with its linked
// requirements and step count, ordered by code.
func (s *Service) testCaseItems(ctx context.Context, projectID int64) ([]TestCaseItem, error) {
	cases, err := s.store.TestCases(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing test cases of project %d: %w", projectID, err)
	}
	links, err := s.store.Links(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing links of project %d: %w", projectID, err)
	}
	requirements, err := s.store.Requirements(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing requirements of project %d: %w", projectID, err)
	}
	statuses, err := s.latestTestStatuses(ctx, projectID)
	if err != nil {
		return nil, err
	}

	byID := make(map[int64]Requirement, len(requirements))
	for _, r := range requirements {
		byID[r.ID] = r
	}

	items := make([]TestCaseItem, 0, len(cases))
	for _, tc := range cases {
		steps, stepErr := s.store.Steps(ctx, tc.ID)
		if stepErr != nil {
			return nil, fmt.Errorf("listing steps of test case %d: %w", tc.ID, stepErr)
		}
		linked := make([]Requirement, 0)
		for _, id := range linkedRequirements(links, tc.ID) {
			if r, ok := byID[id]; ok {
				linked = append(linked, r)
			}
		}
		slices.SortFunc(linked, func(a, b Requirement) int { return cmp.Compare(a.Seq, b.Seq) })

		items = append(items, TestCaseItem{
			TestCase:     tc,
			Requirements: linked,
			StepCount:    len(steps),
			Status:       cmp.Or(statuses[tc.ID], TestNotRun),
		})
	}
	slices.SortFunc(items, func(a, b TestCaseItem) int { return cmp.Compare(a.Seq, b.Seq) })
	return items, nil
}

// checkLinks requires every id to be a requirement of the project that is
// either active or already linked (kept).
func (s *Service) checkLinks(ctx context.Context, projectID int64, ids, kept []int64) error {
	if len(ids) == 0 {
		return nil
	}
	requirements, err := s.store.Requirements(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing requirements of project %d: %w", projectID, err)
	}
	for _, id := range ids {
		i := slices.IndexFunc(requirements, func(r Requirement) bool { return r.ID == id })
		if i < 0 || (requirements[i].IsArchived() && !slices.Contains(kept, id)) {
			return &ValidationError{Field: "requirements", Reason: ReasonInvalid}
		}
	}
	return nil
}

func (s *Service) testCaseForChange(ctx context.Context, actor Actor, projectID, testCaseID int64) (TestCase, error) {
	if _, _, err := s.access(ctx, actor, projectID, needEditTests); err != nil {
		return TestCase{}, err
	}
	tc, err := s.findTestCase(ctx, projectID, testCaseID)
	if err != nil {
		return TestCase{}, err
	}
	if tc.IsArchived() {
		return TestCase{}, ErrArchived
	}
	return tc, nil
}

func (s *Service) findTestCase(ctx context.Context, projectID, testCaseID int64) (TestCase, error) {
	cases, err := s.store.TestCases(ctx, projectID)
	if err != nil {
		return TestCase{}, fmt.Errorf("listing test cases of project %d: %w", projectID, err)
	}
	i := slices.IndexFunc(cases, func(tc TestCase) bool { return tc.ID == testCaseID })
	if i < 0 {
		return TestCase{}, ErrNotFound
	}
	return cases[i], nil
}

func (f TestCaseFilter) matches(item TestCaseItem, query string) bool {
	linked := func(r Requirement) bool { return r.ID == f.RequirementID }
	switch {
	case item.IsArchived() && !f.IncludeArchived:
		return false
	case f.RequirementID != 0 && !slices.ContainsFunc(item.Requirements, linked):
		return false
	case query == "":
		return true
	default:
		return strings.Contains(strings.ToLower(item.Code()+" "+item.Title), query)
	}
}

func (in TestCaseInput) trimmed() TestCaseInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	ids := slices.Clone(in.RequirementIDs)
	slices.Sort(ids)
	in.RequirementIDs = slices.Compact(ids)
	return in
}

func (in StepInput) trimmed() StepInput {
	in.Action = strings.TrimSpace(in.Action)
	in.Expected = strings.TrimSpace(in.Expected)
	return in
}

// linkedRequirements returns the requirement ids linked to a test case,
// sorted, as a new non-nil slice.
func linkedRequirements(links []Link, testCaseID int64) []int64 {
	ids := make([]int64, 0)
	for _, link := range links {
		if link.TestCaseID == testCaseID {
			ids = append(ids, link.RequirementID)
		}
	}
	slices.Sort(ids)
	return ids
}

func truncateRunes(s string, limit int) string {
	if utf8.RuneCountInString(s) <= limit {
		return s
	}
	return string([]rune(s)[:limit])
}

func needEditTests(p Permissions) bool { return p.EditTests }
