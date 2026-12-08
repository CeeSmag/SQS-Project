package tracker

import "context"

// UserStore keeps the users who have signed in.
type UserStore interface {
	// UpsertUser inserts the user or refreshes their email and name.
	UpsertUser(ctx context.Context, user User) error
	// FindUser looks a user up by exact user_key or case-insensitive email.
	// It returns ErrNotFound when nobody matches.
	FindUser(ctx context.Context, keyOrEmail string) (User, error)
}

// ProjectStore keeps projects and the memberships that scope access to them.
type ProjectStore interface {
	// CreateProject stores a new project and, in the same transaction, makes
	// project.CreatedBy its manager, creating a bare user row if needed. It
	// returns the project with ID and CreatedAt set.
	CreateProject(ctx context.Context, project Project) (Project, error)
	// UpdateProject saves the name, description and archived time of an
	// existing project. ErrNotFound means no such project.
	UpdateProject(ctx context.Context, project Project) error
	// ProjectsForUser lists the projects the user is a member of, newest first.
	ProjectsForUser(ctx context.Context, userKey string) ([]ProjectSummary, error)
	// ProjectMembership returns the project and the user's role in it. The role
	// is RoleUnknown when the user is not a member; ErrNotFound means no such
	// project.
	ProjectMembership(ctx context.Context, projectID int64, userKey string) (Project, Role, error)
}

// MemberStore keeps project memberships.
type MemberStore interface {
	// Members lists a project's members ordered by role, then name.
	Members(ctx context.Context, projectID int64) ([]Member, error)
	// SetMember adds the user to the project or changes their role. The user
	// must exist.
	SetMember(ctx context.Context, projectID int64, userKey string, role Role) error
	// RemoveMember removes the user from the project; removing a non-member
	// is not an error.
	RemoveMember(ctx context.Context, projectID int64, userKey string) error
}

// EpicStore keeps epics.
type EpicStore interface {
	// CreateEpic stores a new epic with the next per-project sequence number
	// and returns it with ID, Seq, CreatedAt and UpdatedAt set.
	CreateEpic(ctx context.Context, epic Epic) (Epic, error)
	// UpdateEpic saves the title, description, priority and archived time.
	// ErrNotFound means no such epic in that project.
	UpdateEpic(ctx context.Context, epic Epic) error
	// Epics lists every epic of a project, archived ones included, by Seq.
	Epics(ctx context.Context, projectID int64) ([]Epic, error)
}

// RequirementStore keeps functional requirements.
type RequirementStore interface {
	// CreateRequirement stores a new requirement with the next per-project
	// sequence number and returns it with ID, Seq, CreatedAt and UpdatedAt set.
	CreateRequirement(ctx context.Context, requirement Requirement) (Requirement, error)
	// UpdateRequirement saves the epic, text fields, priority and archived
	// time. ErrNotFound means no such requirement in that project.
	UpdateRequirement(ctx context.Context, requirement Requirement) error
	// Requirements lists every requirement of a project, archived ones
	// included, by Seq.
	Requirements(ctx context.Context, projectID int64) ([]Requirement, error)
}

// Store is everything the Service needs from storage.
type Store interface {
	UserStore
	ProjectStore
	MemberStore
	EpicStore
	RequirementStore
}
