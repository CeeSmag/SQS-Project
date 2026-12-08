package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// RequirementFilter narrows the requirement list. Zero values mean "any".
type RequirementFilter struct {
	EpicID          int64
	Priority        Priority
	Status          RequirementStatus
	Query           string // matched against code and title, case-insensitively
	IncludeArchived bool
}

// RequirementItem is one row of the requirement list.
type RequirementItem struct {
	Requirement
	Epic      Epic
	Status    RequirementStatus
	TestCount int
}

// RequirementDetail is one requirement with its epic, derived status, the
// test cases linked to it and the sprints it is planned into.
type RequirementDetail struct {
	RequirementItem
	Tests   []TestCaseItem
	Sprints []Sprint
}

// Epics lists the project's epics by code, archived ones included.
func (s *Service) Epics(ctx context.Context, actor Actor, projectID int64) ([]Epic, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	epics, err := s.store.Epics(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing epics of project %d: %w", projectID, err)
	}
	return epics, nil
}

// Epic returns one epic of the project.
func (s *Service) Epic(ctx context.Context, actor Actor, projectID, epicID int64) (Epic, error) {
	epics, err := s.Epics(ctx, actor, projectID)
	if err != nil {
		return Epic{}, err
	}
	return findEpic(epics, epicID)
}

// CreateEpic adds an epic to the project. Only the manager may do it.
func (s *Service) CreateEpic(ctx context.Context, actor Actor, projectID int64, in EpicInput) (Epic, error) {
	if _, _, err := s.access(ctx, actor, projectID, needManageEpics); err != nil {
		return Epic{}, err
	}
	in = in.trimmed()
	if err := in.validate(); err != nil {
		return Epic{}, err
	}

	epic, err := s.store.CreateEpic(ctx, Epic{
		ProjectID:   projectID,
		Title:       in.Title,
		Description: in.Description,
		Priority:    in.Priority,
		CreatedBy:   actor.UserKey,
	})
	if err != nil {
		return Epic{}, fmt.Errorf("creating epic: %w", err)
	}
	return epic, nil
}

// UpdateEpic changes an epic's title, description and priority. Archived
// epics must be restored first.
func (s *Service) UpdateEpic(ctx context.Context, actor Actor, projectID, epicID int64, in EpicInput) error {
	epic, err := s.epicForChange(ctx, actor, projectID, epicID)
	if err != nil {
		return err
	}
	if epic.IsArchived() {
		return ErrArchived
	}
	in = in.trimmed()
	if err = in.validate(); err != nil {
		return err
	}

	epic.Title, epic.Description, epic.Priority = in.Title, in.Description, in.Priority
	if err = s.store.UpdateEpic(ctx, epic); err != nil {
		return fmt.Errorf("updating epic %d: %w", epicID, err)
	}
	return nil
}

// SetEpicArchived archives or restores an epic. Requirements under an
// archived epic stay as they are, but no new ones can be added to it.
func (s *Service) SetEpicArchived(ctx context.Context, actor Actor, projectID, epicID int64, archived bool) error {
	epic, err := s.epicForChange(ctx, actor, projectID, epicID)
	if err != nil {
		return err
	}
	if epic.IsArchived() == archived {
		return nil
	}

	epic.ArchivedAt = s.archivedAt(archived)
	if err = s.store.UpdateEpic(ctx, epic); err != nil {
		return fmt.Errorf("archiving epic %d: %w", epicID, err)
	}
	return nil
}

// Requirements lists the project's requirements that match filter, by code.
func (s *Service) Requirements(
	ctx context.Context,
	actor Actor,
	projectID int64,
	filter RequirementFilter,
) ([]RequirementItem, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	items, err := s.requirementItems(ctx, projectID)
	if err != nil {
		return nil, err
	}

	query := strings.ToLower(strings.TrimSpace(filter.Query))
	matched := make([]RequirementItem, 0, len(items))
	for _, item := range items {
		if filter.matches(item, query) {
			matched = append(matched, item)
		}
	}
	return matched, nil
}

// Requirement returns one requirement with its epic and status.
func (s *Service) Requirement(ctx context.Context, actor Actor, projectID, requirementID int64) (RequirementDetail, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return RequirementDetail{}, err
	}
	items, err := s.requirementItems(ctx, projectID)
	if err != nil {
		return RequirementDetail{}, err
	}

	i := slices.IndexFunc(items, func(item RequirementItem) bool { return item.ID == requirementID })
	if i < 0 {
		return RequirementDetail{}, ErrNotFound
	}

	tests, err := s.testCaseItems(ctx, projectID)
	if err != nil {
		return RequirementDetail{}, err
	}
	linked := make([]TestCaseItem, 0)
	for _, tc := range tests {
		if slices.ContainsFunc(tc.Requirements, func(r Requirement) bool { return r.ID == requirementID }) {
			linked = append(linked, tc)
		}
	}
	sprints, err := s.sprintsOf(ctx, projectID, requirementID)
	if err != nil {
		return RequirementDetail{}, err
	}
	return RequirementDetail{RequirementItem: items[i], Tests: linked, Sprints: sprints}, nil
}

// CreateRequirement writes a requirement under an active epic of the project.
// Managers and analysts may do it.
func (s *Service) CreateRequirement(
	ctx context.Context,
	actor Actor,
	projectID int64,
	in RequirementInput,
) (Requirement, error) {
	if _, _, err := s.access(ctx, actor, projectID, needEditRequirements); err != nil {
		return Requirement{}, err
	}
	in = in.trimmed()
	if err := s.validateRequirement(ctx, projectID, in, 0); err != nil {
		return Requirement{}, err
	}

	requirement, err := s.store.CreateRequirement(ctx, Requirement{
		ProjectID:          projectID,
		EpicID:             in.EpicID,
		Title:              in.Title,
		Description:        in.Description,
		AcceptanceCriteria: in.AcceptanceCriteria,
		Priority:           in.Priority,
		CreatedBy:          actor.UserKey,
	})
	if err != nil {
		return Requirement{}, fmt.Errorf("creating requirement: %w", err)
	}
	return requirement, nil
}

// UpdateRequirement changes a requirement's epic, text and priority. Archived
// requirements must be restored first.
func (s *Service) UpdateRequirement(
	ctx context.Context,
	actor Actor,
	projectID, requirementID int64,
	in RequirementInput,
) error {
	requirement, err := s.requirementForChange(ctx, actor, projectID, requirementID)
	if err != nil {
		return err
	}
	if requirement.IsArchived() {
		return ErrArchived
	}
	in = in.trimmed()
	if err = s.validateRequirement(ctx, projectID, in, requirement.EpicID); err != nil {
		return err
	}

	requirement.EpicID = in.EpicID
	requirement.Title = in.Title
	requirement.Description = in.Description
	requirement.AcceptanceCriteria = in.AcceptanceCriteria
	requirement.Priority = in.Priority
	if err = s.store.UpdateRequirement(ctx, requirement); err != nil {
		return fmt.Errorf("updating requirement %d: %w", requirementID, err)
	}
	return nil
}

// SetRequirementArchived archives or restores a requirement. Managers and
// analysts may do it; QA gets ErrForbidden.
func (s *Service) SetRequirementArchived(
	ctx context.Context,
	actor Actor,
	projectID, requirementID int64,
	archived bool,
) error {
	requirement, err := s.requirementForChange(ctx, actor, projectID, requirementID)
	if err != nil {
		return err
	}
	if requirement.IsArchived() == archived {
		return nil
	}

	requirement.ArchivedAt = s.archivedAt(archived)
	if err = s.store.UpdateRequirement(ctx, requirement); err != nil {
		return fmt.Errorf("archiving requirement %d: %w", requirementID, err)
	}
	return nil
}

// requirementItems joins every requirement of the project with its epic and
// derived status, ordered by code.
func (s *Service) requirementItems(ctx context.Context, projectID int64) ([]RequirementItem, error) {
	requirements, err := s.store.Requirements(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing requirements of project %d: %w", projectID, err)
	}
	epics, err := s.store.Epics(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing epics of project %d: %w", projectID, err)
	}
	states, err := s.requirementStates(ctx, projectID)
	if err != nil {
		return nil, err
	}

	items := make([]RequirementItem, 0, len(requirements))
	for _, requirement := range requirements {
		epic, err := findEpic(epics, requirement.EpicID)
		if err != nil {
			return nil, fmt.Errorf("requirement %d has no epic %d: %w", requirement.ID, requirement.EpicID, err)
		}
		state, tested := states[requirement.ID]
		if !tested {
			state.Status = RequirementWaiting
		}
		items = append(items, RequirementItem{
			Requirement: requirement,
			Epic:        epic,
			Status:      state.Status,
			TestCount:   state.TestCount,
		})
	}
	slices.SortFunc(items, func(a, b RequirementItem) int { return cmp.Compare(a.Seq, b.Seq) })
	return items, nil
}

// validateRequirement checks the fields and that the epic belongs to the
// project. A new requirement needs an active epic; an existing one may keep
// its current (possibly archived) epic.
func (s *Service) validateRequirement(ctx context.Context, projectID int64, in RequirementInput, currentEpicID int64) error {
	if err := in.validate(); err != nil {
		return err
	}
	epics, err := s.store.Epics(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing epics of project %d: %w", projectID, err)
	}
	epic, err := findEpic(epics, in.EpicID)
	if err != nil || (epic.IsArchived() && epic.ID != currentEpicID) {
		return &ValidationError{Field: "epic", Reason: ReasonInvalid}
	}
	return nil
}

func (s *Service) epicForChange(ctx context.Context, actor Actor, projectID, epicID int64) (Epic, error) {
	if _, _, err := s.access(ctx, actor, projectID, needManageEpics); err != nil {
		return Epic{}, err
	}
	epics, err := s.store.Epics(ctx, projectID)
	if err != nil {
		return Epic{}, fmt.Errorf("listing epics of project %d: %w", projectID, err)
	}
	return findEpic(epics, epicID)
}

func (s *Service) requirementForChange(ctx context.Context, actor Actor, projectID, requirementID int64) (Requirement, error) {
	if _, _, err := s.access(ctx, actor, projectID, needEditRequirements); err != nil {
		return Requirement{}, err
	}
	requirements, err := s.store.Requirements(ctx, projectID)
	if err != nil {
		return Requirement{}, fmt.Errorf("listing requirements of project %d: %w", projectID, err)
	}
	i := slices.IndexFunc(requirements, func(r Requirement) bool { return r.ID == requirementID })
	if i < 0 {
		return Requirement{}, ErrNotFound
	}
	return requirements[i], nil
}

func (f RequirementFilter) matches(item RequirementItem, query string) bool {
	switch {
	case item.IsArchived() && !f.IncludeArchived:
		return false
	case f.EpicID != 0 && item.EpicID != f.EpicID:
		return false
	case f.Priority != PriorityUnknown && item.Priority != f.Priority:
		return false
	case f.Status != RequirementUnknown && item.Status != f.Status:
		return false
	case query == "":
		return true
	default:
		return strings.Contains(strings.ToLower(item.Code()+" "+item.Title), query)
	}
}

func (in EpicInput) trimmed() EpicInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	return in
}

func (in RequirementInput) trimmed() RequirementInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.AcceptanceCriteria = strings.TrimSpace(in.AcceptanceCriteria)
	return in
}

func findEpic(epics []Epic, epicID int64) (Epic, error) {
	i := slices.IndexFunc(epics, func(e Epic) bool { return e.ID == epicID })
	if i < 0 {
		return Epic{}, ErrNotFound
	}
	return epics[i], nil
}
