// Package tracker holds the requirements, sprint and test tracker domain: its
// types, the role rules that decide who may change what, and the status rules
// that turn step results into test, requirement and sprint status.
//
// The package has no HTTP or SQL code. Storage is reached through the small
// interfaces declared in store.go and implemented by internal/store/memory and
// internal/store/postgres.
package tracker

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf8"
)

const (
	// LocalUserKey identifies the single user who acts when VibeHub login is
	// off (local runs). It cannot clash with a real VibeHub user_key, which
	// always carries an identity provider prefix.
	LocalUserKey = "local"

	// Text limits, counted in characters (runes), shared by the store schema.
	maxNameRunes  = 120  // project name, epic title, sprint name
	maxTitleRunes = 200  // requirement and test case titles
	maxShortRunes = 2000 // descriptions, sprint goals, step text, result notes
	maxLongRunes  = 4000 // requirement description and acceptance criteria
)

var (
	// ErrNotFound means the record does not exist or the actor is not a
	// member of its project; the two are not told apart so project names
	// do not leak to outsiders.
	ErrNotFound = errors.New("tracker: not found")
	// ErrForbidden means the actor is a project member but their role does
	// not allow the action. HTTP handlers answer 403.
	ErrForbidden = errors.New("tracker: forbidden")
	// ErrArchived means the project or record is archived and read-only until
	// a manager restores it. HTTP handlers answer 409.
	ErrArchived = errors.New("tracker: archived")
	// ErrClosed means the sprint is closed and can no longer change. HTTP
	// handlers answer 409.
	ErrClosed = errors.New("tracker: sprint closed")
	// ErrSuperseded means a newer run of the same test case exists, so this
	// run is history and its results can no longer change. HTTP handlers
	// answer 409.
	ErrSuperseded = errors.New("tracker: run superseded")
)

// Validation failure reasons carried by ValidationError.
const (
	ReasonRequired     = "required"
	ReasonTooLong      = "too_long"
	ReasonInvalid      = "invalid"
	ReasonUnknownUser  = "unknown_user"
	ReasonLastManager  = "last_manager"
	ReasonTooMany      = "too_many"
	ReasonActiveExists = "active_exists"
	ReasonNoSteps      = "no_steps"
)

// ValidationError reports one invalid input field. Reason is a stable code
// (ReasonRequired, ReasonTooLong, ...) that handlers translate for the user.
type ValidationError struct {
	Field  string
	Reason string
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	return "tracker: invalid " + e.Field + ": " + e.Reason
}

// Role is a user's role inside one project. The zero value RoleUnknown means
// "not a member".
type Role int

const (
	// RoleUnknown means no role (not a member, or an unrecognized value).
	RoleUnknown Role = iota
	// RoleManager creates the project, enters epics and runs sprints.
	RoleManager
	// RoleAnalyst writes functional requirements and acceptance criteria.
	RoleAnalyst
	// RoleQA writes test cases and records test results.
	RoleQA
)

// Roles lists the assignable roles in display order.
func Roles() []Role {
	return []Role{RoleManager, RoleAnalyst, RoleQA}
}

// Code returns the stable storage code of the role ("pm", "analyst", "qa"),
// or "" for RoleUnknown.
func (r Role) Code() string {
	switch r {
	case RoleManager:
		return "pm"
	case RoleAnalyst:
		return "analyst"
	case RoleQA:
		return "qa"
	default:
		return ""
	}
}

// ParseRole converts a storage code back into a Role. Unknown codes return
// RoleUnknown.
func ParseRole(code string) Role {
	switch code {
	case "pm":
		return RoleManager
	case "analyst":
		return RoleAnalyst
	case "qa":
		return RoleQA
	default:
		return RoleUnknown
	}
}

// Permissions lists what a role may change in a project. Every member may
// read everything in it.
type Permissions struct {
	// ManageProject covers editing, archiving and restoring the project and
	// managing its members.
	ManageProject bool
	// ManageEpics covers creating, editing and archiving epics.
	ManageEpics bool
	// EditRequirements covers creating, editing and archiving requirements.
	EditRequirements bool
	// EditTests covers test cases, their steps, links and copies.
	EditTests bool
	// ManageSprints covers sprints, their states and their requirements.
	ManageSprints bool
	// RunTests covers starting test runs and recording step results.
	RunTests bool
}

// Permissions returns the role's permission set. The manager may do
// everything so a single person can run a whole project; the analyst owns
// requirements; QA owns test cases and runs and cannot archive requirements.
func (r Role) Permissions() Permissions {
	switch r {
	case RoleManager:
		return Permissions{
			ManageProject:    true,
			ManageEpics:      true,
			EditRequirements: true,
			EditTests:        true,
			ManageSprints:    true,
			RunTests:         true,
		}
	case RoleAnalyst:
		return Permissions{EditRequirements: true}
	case RoleQA:
		return Permissions{EditTests: true, RunTests: true}
	default:
		return Permissions{}
	}
}

// Priority ranks epics and requirements. The zero value PriorityUnknown is
// never stored.
type Priority int

const (
	// PriorityUnknown marks an unset or unrecognized priority.
	PriorityUnknown Priority = iota
	// PriorityLow can wait for a later sprint.
	PriorityLow
	// PriorityMedium is the default.
	PriorityMedium
	// PriorityHigh should be planned soon.
	PriorityHigh
	// PriorityCritical blocks the release.
	PriorityCritical
)

// Priorities lists the valid priorities, highest first.
func Priorities() []Priority {
	return []Priority{PriorityCritical, PriorityHigh, PriorityMedium, PriorityLow}
}

// Code returns the stable storage code of the priority, or "" when unknown.
func (p Priority) Code() string {
	switch p {
	case PriorityLow:
		return "low"
	case PriorityMedium:
		return "medium"
	case PriorityHigh:
		return "high"
	case PriorityCritical:
		return "critical"
	default:
		return ""
	}
}

// ParsePriority converts a storage code back into a Priority. Unknown codes
// return PriorityUnknown.
func ParsePriority(code string) Priority {
	switch code {
	case "low":
		return PriorityLow
	case "medium":
		return PriorityMedium
	case "high":
		return PriorityHigh
	case "critical":
		return PriorityCritical
	default:
		return PriorityUnknown
	}
}

// Actor is the signed-in user performing an action. UserKey is the VibeHub
// user_key, or LocalUserKey when login is off.
type Actor struct {
	UserKey string
}

// User is a person known to the tracker. Key is the VibeHub user_key, the only
// stable identifier; Email and Name are display data refreshed at each login.
type User struct {
	Key   string
	Email string
	Name  string
}

// Project is the top-level container for epics, requirements, tests and sprints.
type Project struct {
	ID          int64
	Name        string
	Description string
	CreatedBy   string
	CreatedAt   time.Time
	ArchivedAt  *time.Time
}

// IsArchived reports whether the project has been archived.
func (p Project) IsArchived() bool {
	return p.ArchivedAt != nil
}

// ProjectSummary is one row of the actor's project list.
type ProjectSummary struct {
	Project
	Role        Role
	MemberCount int
}

// Member is a user's membership in a project.
type Member struct {
	User
	Role Role
}

// ProjectDetail is a project as seen by one of its members.
type ProjectDetail struct {
	Project
	Role    Role
	Members []Member
}

// ProjectInput holds the editable fields of a project.
type ProjectInput struct {
	Name        string
	Description string
}

func (in ProjectInput) validate() error {
	return firstError(
		checkText("name", in.Name, maxNameRunes, true),
		checkText("description", in.Description, maxShortRunes, false),
	)
}

// Epic is a main requirement entered by the manager; functional requirements
// are written under it.
type Epic struct {
	ID          int64
	ProjectID   int64
	Seq         int
	Title       string
	Description string
	Priority    Priority
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ArchivedAt  *time.Time
}

// Code is the epic's per-project label, for example "EP-03".
func (e Epic) Code() string {
	return fmt.Sprintf("EP-%02d", e.Seq)
}

// IsArchived reports whether the epic has been archived.
func (e Epic) IsArchived() bool {
	return e.ArchivedAt != nil
}

// EpicInput holds the editable fields of an epic.
type EpicInput struct {
	Title       string
	Description string
	Priority    Priority
}

func (in EpicInput) validate() error {
	return firstError(
		checkText("title", in.Title, maxNameRunes, true),
		checkText("description", in.Description, maxShortRunes, false),
		checkPriority(in.Priority),
	)
}

// Requirement is a functional requirement written under an epic.
type Requirement struct {
	ID                 int64
	ProjectID          int64
	EpicID             int64
	Seq                int
	Title              string
	Description        string
	AcceptanceCriteria string
	Priority           Priority
	CreatedBy          string
	CreatedAt          time.Time
	UpdatedAt          time.Time
	ArchivedAt         *time.Time
}

// Code is the requirement's per-project label, for example "REQ-07".
func (r Requirement) Code() string {
	return fmt.Sprintf("REQ-%02d", r.Seq)
}

// IsArchived reports whether the requirement has been archived.
func (r Requirement) IsArchived() bool {
	return r.ArchivedAt != nil
}

// RequirementInput holds the editable fields of a requirement.
type RequirementInput struct {
	EpicID             int64
	Title              string
	Description        string
	AcceptanceCriteria string
	Priority           Priority
}

func (in RequirementInput) validate() error {
	if in.EpicID <= 0 {
		return &ValidationError{Field: "epic", Reason: ReasonRequired}
	}
	return firstError(
		checkText("title", in.Title, maxTitleRunes, true),
		checkText("description", in.Description, maxLongRunes, false),
		checkText("acceptance_criteria", in.AcceptanceCriteria, maxLongRunes, false),
		checkPriority(in.Priority),
	)
}

func checkText(field, value string, maxRunes int, required bool) error {
	switch {
	case required && value == "":
		return &ValidationError{Field: field, Reason: ReasonRequired}
	case utf8.RuneCountInString(value) > maxRunes:
		return &ValidationError{Field: field, Reason: ReasonTooLong}
	default:
		return nil
	}
}

func checkPriority(p Priority) error {
	if p.Code() == "" {
		return &ValidationError{Field: "priority", Reason: ReasonInvalid}
	}
	return nil
}

// firstError returns the first non-nil error, so a form reports its fields in
// order. It returns untyped nil when all checks pass.
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
