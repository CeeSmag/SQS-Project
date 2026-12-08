package tracker

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Service applies the tracker's role and validation rules on top of a Store.
// Every method takes the acting user so permission checks live in one place
// and HTML and JSON handlers enforce exactly the same rules.
type Service struct {
	store Store
}

// NewService returns a Service backed by store.
func NewService(store Store) *Service {
	return &Service{store: store}
}

// RecordLogin stores or refreshes a user after a VibeHub login so other
// members can find them by email when assigning roles.
func (s *Service) RecordLogin(ctx context.Context, user User) error {
	user.Key = strings.TrimSpace(user.Key)
	if user.Key == "" {
		return &ValidationError{Field: "user_key", Reason: ReasonRequired}
	}
	user.Email = strings.TrimSpace(user.Email)
	user.Name = strings.TrimSpace(user.Name)

	if err := s.store.UpsertUser(ctx, user); err != nil {
		return fmt.Errorf("recording login: %w", err)
	}
	return nil
}

// Projects lists the projects the actor belongs to.
func (s *Service) Projects(ctx context.Context, actor Actor) ([]ProjectSummary, error) {
	projects, err := s.store.ProjectsForUser(ctx, actor.UserKey)
	if err != nil {
		return nil, fmt.Errorf("listing projects: %w", err)
	}
	return projects, nil
}

// CreateProject validates the input and creates a project with the actor as
// its manager. Any signed-in user may create a project.
func (s *Service) CreateProject(ctx context.Context, actor Actor, in ProjectInput) (Project, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if err := in.validate(); err != nil {
		return Project{}, err
	}

	project, err := s.store.CreateProject(ctx, Project{
		Name:        in.Name,
		Description: in.Description,
		CreatedBy:   actor.UserKey,
	})
	if err != nil {
		return Project{}, fmt.Errorf("creating project: %w", err)
	}
	return project, nil
}

// Project returns a project with its members. Non-members get ErrNotFound.
func (s *Service) Project(ctx context.Context, actor Actor, projectID int64) (ProjectDetail, error) {
	project, role, err := s.membership(ctx, actor, projectID)
	if err != nil {
		return ProjectDetail{}, err
	}

	members, err := s.store.Members(ctx, projectID)
	if err != nil {
		return ProjectDetail{}, fmt.Errorf("listing members of project %d: %w", projectID, err)
	}

	return ProjectDetail{
		Project: project,
		Role:    role,
		Members: members,
	}, nil
}

// membership loads the project and the actor's role, mapping "not a member"
// to ErrNotFound.
func (s *Service) membership(ctx context.Context, actor Actor, projectID int64) (Project, Role, error) {
	project, role, err := s.store.ProjectMembership(ctx, projectID, actor.UserKey)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Project{}, RoleUnknown, ErrNotFound
		}
		return Project{}, RoleUnknown, fmt.Errorf("loading project %d: %w", projectID, err)
	}
	if role == RoleUnknown {
		return Project{}, RoleUnknown, ErrNotFound
	}
	return project, role, nil
}
