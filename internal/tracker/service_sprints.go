package tracker

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
)

// SprintSummary is one row of the sprint list.
type SprintSummary struct {
	Sprint
	RequirementCount int
}

// SprintDetail is a sprint with the requirements planned into it, by code.
type SprintDetail struct {
	Sprint
	Requirements []RequirementItem
}

// Sprints lists the project's sprints by code with their size.
func (s *Service) Sprints(ctx context.Context, actor Actor, projectID int64) ([]SprintSummary, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return nil, err
	}
	sprints, err := s.store.Sprints(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing sprints of project %d: %w", projectID, err)
	}
	items, err := s.store.SprintItems(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing sprint items of project %d: %w", projectID, err)
	}

	counts := make(map[int64]int, len(sprints))
	for _, item := range items {
		counts[item.SprintID]++
	}
	out := make([]SprintSummary, 0, len(sprints))
	for _, sprint := range sprints {
		out = append(out, SprintSummary{Sprint: sprint, RequirementCount: counts[sprint.ID]})
	}
	return out, nil
}

// Sprint returns a sprint with its requirements and their derived status.
func (s *Service) Sprint(ctx context.Context, actor Actor, projectID, sprintID int64) (SprintDetail, error) {
	if _, _, err := s.membership(ctx, actor, projectID); err != nil {
		return SprintDetail{}, err
	}
	sprint, err := s.findSprint(ctx, projectID, sprintID)
	if err != nil {
		return SprintDetail{}, err
	}
	items, err := s.store.SprintItems(ctx, projectID)
	if err != nil {
		return SprintDetail{}, fmt.Errorf("listing sprint items of project %d: %w", projectID, err)
	}
	requirements, err := s.requirementItems(ctx, projectID)
	if err != nil {
		return SprintDetail{}, err
	}

	in := make(map[int64]bool)
	for _, item := range items {
		if item.SprintID == sprintID {
			in[item.RequirementID] = true
		}
	}
	planned := make([]RequirementItem, 0, len(in))
	for _, r := range requirements {
		if in[r.ID] {
			planned = append(planned, r)
		}
	}
	return SprintDetail{Sprint: sprint, Requirements: planned}, nil
}

// CreateSprint opens a planned sprint. Only the manager may do it.
func (s *Service) CreateSprint(ctx context.Context, actor Actor, projectID int64, in SprintInput) (Sprint, error) {
	if _, _, err := s.access(ctx, actor, projectID, needManageSprints); err != nil {
		return Sprint{}, err
	}
	in = in.trimmed()
	if err := in.validate(); err != nil {
		return Sprint{}, err
	}

	sprint, err := s.store.CreateSprint(ctx, Sprint{
		ProjectID: projectID,
		Name:      in.Name,
		Goal:      in.Goal,
		State:     SprintPlanned,
		CreatedBy: actor.UserKey,
	})
	if err != nil {
		return Sprint{}, fmt.Errorf("creating sprint: %w", err)
	}
	return sprint, nil
}

// UpdateSprint changes a sprint's name and goal while it is not closed.
func (s *Service) UpdateSprint(ctx context.Context, actor Actor, projectID, sprintID int64, in SprintInput) error {
	sprint, err := s.sprintForChange(ctx, actor, projectID, sprintID)
	if err != nil {
		return err
	}
	in = in.trimmed()
	if err = in.validate(); err != nil {
		return err
	}

	sprint.Name, sprint.Goal = in.Name, in.Goal
	if err = s.store.UpdateSprint(ctx, sprint); err != nil {
		return fmt.Errorf("updating sprint %d: %w", sprintID, err)
	}
	return nil
}

// SetSprintState moves a sprint forward to state: planned to active, or
// active to closed. Asking for the state the sprint is already in changes
// nothing, so a repeated form post is harmless; any other move gives
// ReasonInvalid, and a closed sprint gives ErrClosed. A project has at most
// one active sprint; starting a second gives ReasonActiveExists.
func (s *Service) SetSprintState(ctx context.Context, actor Actor, projectID, sprintID int64, state SprintState) error {
	if _, _, err := s.access(ctx, actor, projectID, needManageSprints); err != nil {
		return err
	}
	sprint, err := s.findSprint(ctx, projectID, sprintID)
	if err != nil {
		return err
	}
	if sprint.State == state {
		return nil
	}
	if sprint.State == SprintClosed {
		return ErrClosed
	}
	if next, ok := sprint.State.next(); !ok || next != state {
		return &ValidationError{Field: "state", Reason: ReasonInvalid}
	}

	if state == SprintActive {
		sprints, listErr := s.store.Sprints(ctx, projectID)
		if listErr != nil {
			return fmt.Errorf("listing sprints of project %d: %w", projectID, listErr)
		}
		if slices.ContainsFunc(sprints, func(other Sprint) bool { return other.State == SprintActive }) {
			return &ValidationError{Field: "state", Reason: ReasonActiveExists}
		}
	}

	now := s.now().UTC()
	switch state {
	case SprintActive:
		sprint.StartedAt = &now
	case SprintClosed:
		sprint.ClosedAt = &now
	}
	sprint.State = state
	if err = s.store.UpdateSprint(ctx, sprint); err != nil {
		return fmt.Errorf("changing state of sprint %d: %w", sprintID, err)
	}
	return nil
}

// AddToSprint plans an active requirement into a sprint that is not closed.
func (s *Service) AddToSprint(ctx context.Context, actor Actor, projectID, sprintID, requirementID int64) error {
	if _, err := s.sprintForChange(ctx, actor, projectID, sprintID); err != nil {
		return err
	}
	requirements, err := s.store.Requirements(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing requirements of project %d: %w", projectID, err)
	}
	i := slices.IndexFunc(requirements, func(r Requirement) bool { return r.ID == requirementID })
	if i < 0 || requirements[i].IsArchived() {
		return &ValidationError{Field: "requirement", Reason: ReasonInvalid}
	}

	item := SprintItem{SprintID: sprintID, RequirementID: requirementID}
	if err = s.store.AddSprintItem(ctx, projectID, item); err != nil {
		return fmt.Errorf("adding requirement %d to sprint %d: %w", requirementID, sprintID, err)
	}
	return nil
}

// RemoveFromSprint takes a requirement out of a sprint that is not closed.
func (s *Service) RemoveFromSprint(ctx context.Context, actor Actor, projectID, sprintID, requirementID int64) error {
	if _, err := s.sprintForChange(ctx, actor, projectID, sprintID); err != nil {
		return err
	}
	item := SprintItem{SprintID: sprintID, RequirementID: requirementID}
	if err := s.store.RemoveSprintItem(ctx, item); err != nil {
		return fmt.Errorf("removing requirement %d from sprint %d: %w", requirementID, sprintID, err)
	}
	return nil
}

// sprintsOf lists the sprints a requirement is planned into, by code.
func (s *Service) sprintsOf(ctx context.Context, projectID, requirementID int64) ([]Sprint, error) {
	sprints, err := s.store.Sprints(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing sprints of project %d: %w", projectID, err)
	}
	items, err := s.store.SprintItems(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("listing sprint items of project %d: %w", projectID, err)
	}

	out := make([]Sprint, 0)
	for _, sprint := range sprints {
		planned := func(item SprintItem) bool {
			return item.SprintID == sprint.ID && item.RequirementID == requirementID
		}
		if slices.ContainsFunc(items, planned) {
			out = append(out, sprint)
		}
	}
	slices.SortFunc(out, func(a, b Sprint) int { return cmp.Compare(a.Seq, b.Seq) })
	return out, nil
}

func (s *Service) sprintForChange(ctx context.Context, actor Actor, projectID, sprintID int64) (Sprint, error) {
	if _, _, err := s.access(ctx, actor, projectID, needManageSprints); err != nil {
		return Sprint{}, err
	}
	sprint, err := s.findSprint(ctx, projectID, sprintID)
	if err != nil {
		return Sprint{}, err
	}
	if sprint.State == SprintClosed {
		return Sprint{}, ErrClosed
	}
	return sprint, nil
}

func (s *Service) findSprint(ctx context.Context, projectID, sprintID int64) (Sprint, error) {
	sprints, err := s.store.Sprints(ctx, projectID)
	if err != nil {
		return Sprint{}, fmt.Errorf("listing sprints of project %d: %w", projectID, err)
	}
	i := slices.IndexFunc(sprints, func(sprint Sprint) bool { return sprint.ID == sprintID })
	if i < 0 {
		return Sprint{}, ErrNotFound
	}
	return sprints[i], nil
}

func (in SprintInput) trimmed() SprintInput {
	in.Name = strings.TrimSpace(in.Name)
	in.Goal = strings.TrimSpace(in.Goal)
	return in
}

func needManageSprints(p Permissions) bool { return p.ManageSprints }
