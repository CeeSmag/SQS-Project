package tracker

import "context"

// UserStore keeps the users who have signed in.
type UserStore interface {
	// UpsertUser inserts the user or refreshes their email and name.
	UpsertUser(ctx context.Context, user User) error
}

// ProjectStore keeps projects and the memberships that scope access to them.
type ProjectStore interface {
	// CreateProject stores a new project and, in the same transaction, makes
	// project.CreatedBy its manager, creating a bare user row if needed. It
	// returns the project with ID and CreatedAt set.
	CreateProject(ctx context.Context, project Project) (Project, error)
	// ProjectsForUser lists the projects the user is a member of, newest first.
	ProjectsForUser(ctx context.Context, userKey string) ([]ProjectSummary, error)
	// ProjectMembership returns the project and the user's role in it. The role
	// is RoleUnknown when the user is not a member; ErrNotFound means no such
	// project.
	ProjectMembership(ctx context.Context, projectID int64, userKey string) (Project, Role, error)
}

// MemberStore lists project memberships.
type MemberStore interface {
	// Members lists a project's members ordered by role, then name.
	Members(ctx context.Context, projectID int64) ([]Member, error)
}

// Store is everything the Service needs from storage.
type Store interface {
	UserStore
	ProjectStore
	MemberStore
}
