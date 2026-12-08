package tracker

import (
	"fmt"
	"time"
)

// SprintState is where a sprint is in its life. The zero value
// SprintUnknown is never stored.
type SprintState int

const (
	// SprintUnknown marks an unset or unrecognized state.
	SprintUnknown SprintState = iota
	// SprintPlanned is being filled with requirements.
	SprintPlanned
	// SprintActive is running; a project has at most one active sprint.
	SprintActive
	// SprintClosed is finished and read-only.
	SprintClosed
)

// Code returns the stable storage code of the state, or "" when unknown.
func (s SprintState) Code() string {
	switch s {
	case SprintPlanned:
		return "planned"
	case SprintActive:
		return "active"
	case SprintClosed:
		return "closed"
	default:
		return ""
	}
}

// ParseSprintState converts a storage code back into a SprintState. Unknown
// codes return SprintUnknown.
func ParseSprintState(code string) SprintState {
	switch code {
	case "planned":
		return SprintPlanned
	case "active":
		return SprintActive
	case "closed":
		return SprintClosed
	default:
		return SprintUnknown
	}
}

// next returns the state a sprint moves to from s, and whether it can move.
// Sprints only go forward: planned, active, closed.
func (s SprintState) next() (SprintState, bool) {
	switch s {
	case SprintPlanned:
		return SprintActive, true
	case SprintActive:
		return SprintClosed, true
	default:
		return SprintUnknown, false
	}
}

// Sprint is a time box the manager fills with requirements.
type Sprint struct {
	ID        int64
	ProjectID int64
	Seq       int
	Name      string
	Goal      string
	State     SprintState
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
	StartedAt *time.Time
	ClosedAt  *time.Time
}

// Code is the sprint's per-project label, for example "SP-02".
func (s Sprint) Code() string {
	return fmt.Sprintf("SP-%02d", s.Seq)
}

// SprintItem puts a requirement into a sprint.
type SprintItem struct {
	SprintID      int64
	RequirementID int64
}

// SprintInput holds the editable fields of a sprint.
type SprintInput struct {
	Name string
	Goal string
}

func (in SprintInput) validate() error {
	return firstError(
		checkText("name", in.Name, maxNameRunes, true),
		checkText("goal", in.Goal, maxShortRunes, false),
	)
}
