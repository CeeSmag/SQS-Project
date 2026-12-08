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
	"time"
	"unicode/utf8"
)

const (
	// LocalUserKey identifies the single user who acts when VibeHub login is
	// off (local runs). It cannot clash with a real VibeHub user_key, which
	// always carries an identity provider prefix.
	LocalUserKey = "local"

	maxProjectNameRunes        = 120
	maxProjectDescriptionRunes = 2000
)

var (
	// ErrNotFound means the record does not exist or the actor is not a
	// member of its project; the two are not told apart so project names
	// do not leak to outsiders.
	ErrNotFound = errors.New("tracker: not found")
	// ErrForbidden means the actor is a project member but their role does
	// not allow the action. HTTP handlers answer 403.
	ErrForbidden = errors.New("tracker: forbidden")
)

// Validation failure reasons carried by ValidationError.
const (
	ReasonRequired = "required"
	ReasonTooLong  = "too_long"
)

// ValidationError reports one invalid input field. Reason is a stable code
// (ReasonRequired, ReasonTooLong) that handlers translate for the user.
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
	switch {
	case in.Name == "":
		return &ValidationError{Field: "name", Reason: ReasonRequired}
	case utf8.RuneCountInString(in.Name) > maxProjectNameRunes:
		return &ValidationError{Field: "name", Reason: ReasonTooLong}
	case utf8.RuneCountInString(in.Description) > maxProjectDescriptionRunes:
		return &ValidationError{Field: "description", Reason: ReasonTooLong}
	default:
		return nil
	}
}
