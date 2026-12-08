package memory

import (
	"cmp"
	"context"
	"slices"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// CreateSprint implements tracker.SprintStore.
func (s *Store) CreateSprint(_ context.Context, sprint tracker.Sprint) (tracker.Sprint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[sprint.ProjectID]; !ok {
		return tracker.Sprint{}, tracker.ErrNotFound
	}
	sprint.ID = s.newIDLocked("sprints")
	sprint.Seq = nextSeq(s.sprints, sprint.ProjectID, sprintSeq)
	sprint.CreatedAt = s.now()
	sprint.UpdatedAt = sprint.CreatedAt
	s.sprints[sprint.ID] = sprint
	return sprint, nil
}

// UpdateSprint implements tracker.SprintStore.
func (s *Store) UpdateSprint(_ context.Context, sprint tracker.Sprint) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.sprints[sprint.ID]
	if !ok || stored.ProjectID != sprint.ProjectID {
		return tracker.ErrNotFound
	}
	if sprint.State == tracker.SprintActive {
		for _, other := range s.sprints {
			secondActive := other.ProjectID == sprint.ProjectID && other.ID != sprint.ID &&
				other.State == tracker.SprintActive
			if secondActive {
				return &tracker.ValidationError{Field: "state", Reason: tracker.ReasonActiveExists}
			}
		}
	}

	stored.Name, stored.Goal, stored.State = sprint.Name, sprint.Goal, sprint.State
	stored.StartedAt, stored.ClosedAt = sprint.StartedAt, sprint.ClosedAt
	stored.UpdatedAt = s.now()
	s.sprints[sprint.ID] = stored
	return nil
}

// Sprints implements tracker.SprintStore.
func (s *Store) Sprints(_ context.Context, projectID int64) ([]tracker.Sprint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return inProject(s.sprints, projectID, sprintSeq), nil
}

// SprintItems implements tracker.SprintStore.
func (s *Store) SprintItems(_ context.Context, projectID int64) ([]tracker.SprintItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	items := make([]tracker.SprintItem, 0)
	for item := range s.sprintItems {
		if s.sprints[item.SprintID].ProjectID == projectID {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b tracker.SprintItem) int {
		return cmp.Or(cmp.Compare(a.SprintID, b.SprintID), cmp.Compare(a.RequirementID, b.RequirementID))
	})
	return items, nil
}

// AddSprintItem implements tracker.SprintStore.
func (s *Store) AddSprintItem(_ context.Context, projectID int64, item tracker.SprintItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	sprint, ok := s.sprints[item.SprintID]
	if !ok || sprint.ProjectID != projectID {
		return tracker.ErrNotFound
	}
	if r, found := s.requirements[item.RequirementID]; !found || r.ProjectID != projectID {
		return tracker.ErrNotFound
	}
	s.sprintItems[item] = struct{}{}
	return nil
}

// RemoveSprintItem implements tracker.SprintStore.
func (s *Store) RemoveSprintItem(_ context.Context, item tracker.SprintItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.sprintItems, item)
	return nil
}

func sprintSeq(sprint tracker.Sprint) (int64, int) { return sprint.ProjectID, sprint.Seq }
