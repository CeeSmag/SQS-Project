package tracker

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Service applies the tracker's role and validation rules on top of a Store.
// Every method takes the acting user so permission checks live in one place
// and HTML and JSON handlers enforce exactly the same rules.
type Service struct {
	store Store
	now   func() time.Time
}

// NewService returns a Service backed by store.
func NewService(store Store) *Service {
	return &Service{store: store, now: time.Now}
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

// User returns the actor's own user record, for showing their name.
// ErrNotFound means the actor has no user row yet.
func (s *Service) User(ctx context.Context, actor Actor) (User, error) {
	user, err := s.store.FindUser(ctx, actor.UserKey)
	if err != nil {
		return User{}, fmt.Errorf("finding user: %w", err)
	}
	return user, nil
}

// CreateProject validates the input and creates a project with the actor as
// its manager. Any signed-in user may create a project.
func (s *Service) CreateProject(ctx context.Context, actor Actor, in ProjectInput) (Project, error) {
	in = in.trimmed()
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

// UpdateProject changes the project's name and description. Only the manager
// may do it, and not while the project is archived.
func (s *Service) UpdateProject(ctx context.Context, actor Actor, projectID int64, in ProjectInput) error {
	project, _, err := s.access(ctx, actor, projectID, needManageProject)
	if err != nil {
		return err
	}
	in = in.trimmed()
	if err = in.validate(); err != nil {
		return err
	}

	project.Name, project.Description = in.Name, in.Description
	if err = s.store.UpdateProject(ctx, project); err != nil {
		return fmt.Errorf("updating project %d: %w", projectID, err)
	}
	return nil
}

// SetProjectArchived archives or restores a project. An archived project
// stays readable but every change is refused with ErrArchived until the
// manager restores it.
func (s *Service) SetProjectArchived(ctx context.Context, actor Actor, projectID int64, archived bool) error {
	project, role, err := s.membership(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !role.Permissions().ManageProject {
		return ErrForbidden
	}
	if project.IsArchived() == archived {
		return nil
	}

	project.ArchivedAt = s.archivedAt(archived)
	if err = s.store.UpdateProject(ctx, project); err != nil {
		return fmt.Errorf("archiving project %d: %w", projectID, err)
	}
	return nil
}

// AddMember gives a user who has signed in at least once a role in the
// project, or changes the role of an existing member. The user is looked up
// by user_key or email; unknown users fail with ReasonUnknownUser.
func (s *Service) AddMember(ctx context.Context, actor Actor, projectID int64, keyOrEmail string, role Role) error {
	if _, _, err := s.access(ctx, actor, projectID, needManageProject); err != nil {
		return err
	}
	keyOrEmail = strings.TrimSpace(keyOrEmail)
	if keyOrEmail == "" {
		return &ValidationError{Field: "user", Reason: ReasonRequired}
	}
	if role.Code() == "" {
		return &ValidationError{Field: "role", Reason: ReasonInvalid}
	}

	user, err := s.store.FindUser(ctx, keyOrEmail)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return &ValidationError{Field: "user", Reason: ReasonUnknownUser}
		}
		return fmt.Errorf("finding user: %w", err)
	}
	return s.changeMember(ctx, projectID, user.Key, role)
}

// SetMemberRole changes an existing member's role. The last manager cannot be
// demoted, so every project keeps someone who can manage it.
func (s *Service) SetMemberRole(ctx context.Context, actor Actor, projectID int64, userKey string, role Role) error {
	if _, _, err := s.access(ctx, actor, projectID, needManageProject); err != nil {
		return err
	}
	if role.Code() == "" {
		return &ValidationError{Field: "role", Reason: ReasonInvalid}
	}
	return s.changeMember(ctx, projectID, userKey, role)
}

// RemoveMember takes a member out of the project. The last manager cannot be
// removed.
func (s *Service) RemoveMember(ctx context.Context, actor Actor, projectID int64, userKey string) error {
	if _, _, err := s.access(ctx, actor, projectID, needManageProject); err != nil {
		return err
	}
	return s.changeMember(ctx, projectID, userKey, RoleUnknown)
}

// changeMember sets userKey's role, or removes them when role is RoleUnknown.
// The user must already be a member unless a role is being granted.
func (s *Service) changeMember(ctx context.Context, projectID int64, userKey string, role Role) error {
	members, err := s.store.Members(ctx, projectID)
	if err != nil {
		return fmt.Errorf("listing members of project %d: %w", projectID, err)
	}

	current, managers := RoleUnknown, 0
	for _, m := range members {
		if m.Role == RoleManager {
			managers++
		}
		if m.Key == userKey {
			current = m.Role
		}
	}

	if current == RoleUnknown && role == RoleUnknown {
		return ErrNotFound
	}
	if current == RoleManager && role != RoleManager && managers == 1 {
		return &ValidationError{Field: "role", Reason: ReasonLastManager}
	}

	if role == RoleUnknown {
		err = s.store.RemoveMember(ctx, projectID, userKey)
	} else {
		err = s.store.SetMember(ctx, projectID, userKey, role)
	}
	if err != nil {
		return fmt.Errorf("changing member of project %d: %w", projectID, err)
	}
	return nil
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

// access is membership for a change: the actor's role must pass need, and the
// project must not be archived.
func (s *Service) access(
	ctx context.Context,
	actor Actor,
	projectID int64,
	need func(Permissions) bool,
) (Project, Role, error) {
	project, role, err := s.membership(ctx, actor, projectID)
	if err != nil {
		return Project{}, RoleUnknown, err
	}
	if !need(role.Permissions()) {
		return Project{}, RoleUnknown, ErrForbidden
	}
	if project.IsArchived() {
		return Project{}, RoleUnknown, ErrArchived
	}
	return project, role, nil
}

// archivedAt returns the archive time to store: now when archiving, nil when
// restoring.
func (s *Service) archivedAt(archived bool) *time.Time {
	if !archived {
		return nil
	}
	now := s.now().UTC()
	return &now
}

func (in ProjectInput) trimmed() ProjectInput {
	return ProjectInput{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
	}
}

func needManageProject(p Permissions) bool    { return p.ManageProject }
func needManageEpics(p Permissions) bool      { return p.ManageEpics }
func needEditRequirements(p Permissions) bool { return p.EditRequirements }
