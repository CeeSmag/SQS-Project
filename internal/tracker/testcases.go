package tracker

import (
	"fmt"
	"time"
)

// maxSteps bounds the steps of one test case, so a run's result form stays
// usable and a single test cannot grow without limit.
const maxSteps = 50

// TestCase is a test written by QA and linked to the requirements it checks.
type TestCase struct {
	ID          int64
	ProjectID   int64
	Seq         int
	Title       string
	Description string // preconditions and test data
	CreatedBy   string
	CreatedAt   time.Time
	UpdatedAt   time.Time
	ArchivedAt  *time.Time
}

// Code is the test case's per-project label, for example "TC-04".
func (tc TestCase) Code() string {
	return fmt.Sprintf("TC-%02d", tc.Seq)
}

// IsArchived reports whether the test case has been archived.
func (tc TestCase) IsArchived() bool {
	return tc.ArchivedAt != nil
}

// TestStep is one ordered step of a test case. Position starts at 1.
type TestStep struct {
	Position int
	Action   string
	Expected string
}

// Link connects a test case to a requirement it verifies.
type Link struct {
	TestCaseID    int64
	RequirementID int64
}

// TestCaseInput holds the editable fields of a test case. RequirementIDs
// replaces the linked requirements.
type TestCaseInput struct {
	Title          string
	Description    string
	RequirementIDs []int64
}

func (in TestCaseInput) validate() error {
	return firstError(
		checkText("title", in.Title, maxTitleRunes, true),
		checkText("description", in.Description, maxLongRunes, false),
	)
}

// StepInput holds the editable fields of a test step.
type StepInput struct {
	Action   string
	Expected string
}

func (in StepInput) validate() error {
	return firstError(
		checkText("action", in.Action, maxShortRunes, true),
		checkText("expected", in.Expected, maxShortRunes, false),
	)
}
