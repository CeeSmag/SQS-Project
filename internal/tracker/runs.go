package tracker

import "time"

// TestRun is one execution of a test case. Starting a run copies the test
// case's steps, so later edits to the steps never rewrite past results.
type TestRun struct {
	ID         int64
	ProjectID  int64
	TestCaseID int64
	Seq        int // run number within the test case: 1, 2, ...
	StartedBy  string
	StartedAt  time.Time
}

// RunStep is a copied step of a run and the result QA recorded for it.
type RunStep struct {
	RunID     int64
	Position  int
	Action    string
	Expected  string
	Outcome   StepOutcome
	Note      string     // what QA observed, for example the actual result
	UpdatedBy string     // who last recorded a result; "" until then
	UpdatedAt *time.Time // when a result was last recorded; nil until then
}

// StepResult is what QA records for one step of a run.
type StepResult struct {
	Outcome StepOutcome
	Note    string
}

func (in StepResult) validate() error {
	if in.Outcome == StepUnknown {
		return &ValidationError{Field: "outcome", Reason: ReasonInvalid}
	}
	return checkText("note", in.Note, maxShortRunes, false)
}

// runStatus derives a run's status from its steps (DeriveTestStatus).
func runStatus(steps []RunStep) TestStatus {
	outcomes := make([]StepOutcome, 0, len(steps))
	for _, step := range steps {
		outcomes = append(outcomes, step.Outcome)
	}
	return DeriveTestStatus(outcomes)
}
