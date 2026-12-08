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

// TestCaseStore keeps test cases, their ordered steps and their links to
// requirements.
type TestCaseStore interface {
	// CreateTestCase stores a new test case with the next per-project
	// sequence number, its steps and its requirement links in one
	// transaction. Steps are stored in slice order, positions 1..n. A link to
	// a requirement of another project gives ErrNotFound.
	CreateTestCase(ctx context.Context, tc TestCase, steps []StepInput, requirementIDs []int64) (TestCase, error)
	// UpdateTestCase saves the title, description and archived time and
	// replaces the requirement links in one transaction.
	UpdateTestCase(ctx context.Context, tc TestCase, requirementIDs []int64) error
	// TestCases lists every test case of a project, archived ones included,
	// by Seq.
	TestCases(ctx context.Context, projectID int64) ([]TestCase, error)
	// Links lists every test case to requirement link of a project.
	Links(ctx context.Context, projectID int64) ([]Link, error)
	// Steps lists a test case's steps by position.
	Steps(ctx context.Context, testCaseID int64) ([]TestStep, error)
	// ReplaceSteps stores steps as the test case's steps, positions 1..n in
	// slice order, and bumps the test case's UpdatedAt.
	ReplaceSteps(ctx context.Context, testCaseID int64, steps []StepInput) error
}

// SprintStore keeps sprints and the requirements planned into them.
type SprintStore interface {
	// CreateSprint stores a new planned sprint with the next per-project
	// sequence number.
	CreateSprint(ctx context.Context, sprint Sprint) (Sprint, error)
	// UpdateSprint saves the name, goal, state and state times. A second
	// active sprint in the project gives a ValidationError with
	// ReasonActiveExists.
	UpdateSprint(ctx context.Context, sprint Sprint) error
	// Sprints lists every sprint of a project by Seq.
	Sprints(ctx context.Context, projectID int64) ([]Sprint, error)
	// SprintItems lists which requirements are in which sprint for a project.
	SprintItems(ctx context.Context, projectID int64) ([]SprintItem, error)
	// AddSprintItem puts a requirement into a sprint; adding it twice is not
	// an error. Sprint and requirement must belong to projectID.
	AddSprintItem(ctx context.Context, projectID int64, item SprintItem) error
	// RemoveSprintItem takes a requirement out of a sprint; removing a
	// missing item is not an error.
	RemoveSprintItem(ctx context.Context, item SprintItem) error
}

// RunStore keeps test runs and their step results.
type RunStore interface {
	// CreateRun stores a run of a test case with the next run number of
	// that test case and a copy of steps, all not run. It returns the run
	// with ID, Seq and StartedAt set. A test case of another project gives
	// ErrNotFound.
	CreateRun(ctx context.Context, run TestRun, steps []TestStep) (TestRun, error)
	// Runs lists every run of a project, oldest first.
	Runs(ctx context.Context, projectID int64) ([]TestRun, error)
	// RunSteps lists the steps of the given runs, by run then position.
	RunSteps(ctx context.Context, runIDs []int64) ([]RunStep, error)
	// SetStepResult records the outcome and note of one step of a run.
	// ErrNotFound means no such run step.
	SetStepResult(ctx context.Context, runID int64, position int, result StepResult, userKey string) error
}

// Store is everything the Service needs from storage.
type Store interface {
	UserStore
	ProjectStore
	MemberStore
	EpicStore
	RequirementStore
	TestCaseStore
	SprintStore
	RunStore
}
