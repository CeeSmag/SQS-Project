package tracker

// StepOutcome is the result QA records for one test step during a run. The
// zero value StepUnknown never counts as a recorded result.
type StepOutcome int

const (
	// StepUnknown marks an unset or unrecognized outcome.
	StepUnknown StepOutcome = iota
	// StepNotRun means the step has not been executed in this run yet.
	StepNotRun
	// StepPassed means the step behaved as expected.
	StepPassed
	// StepFailed means the step did not behave as expected.
	StepFailed
)

// TestStatus is the status of one test run, derived from its step outcomes.
type TestStatus int

const (
	// TestUnknown marks an unset or unrecognized status.
	TestUnknown TestStatus = iota
	// TestNotRun means the test has no complete result yet.
	TestNotRun
	// TestPassed means every step passed.
	TestPassed
	// TestFailed means at least one step failed.
	TestFailed
)

// RequirementStatus is the verification status of a requirement, derived from
// the latest status of each test case linked to it.
type RequirementStatus int

const (
	// RequirementUnknown marks an unset or unrecognized status.
	RequirementUnknown RequirementStatus = iota
	// RequirementWaiting means some linked tests have not run (or none exist).
	RequirementWaiting
	// RequirementVerified means every linked test passed.
	RequirementVerified
	// RequirementFailed means at least one linked test failed.
	RequirementFailed
)

// DeriveTestStatus applies the course rules to one run: any failed step fails
// the test; the test passes only when it has steps and all of them passed;
// anything else (no steps, or a step not run yet) leaves it not run. A failure
// wins even when other steps are still pending, so QA sees it immediately.
func DeriveTestStatus(steps []StepOutcome) TestStatus {
	if len(steps) == 0 {
		return TestNotRun
	}

	allPassed := true
	for _, step := range steps {
		switch step {
		case StepFailed:
			return TestFailed
		case StepPassed:
		default:
			allPassed = false
		}
	}

	if allPassed {
		return TestPassed
	}
	return TestNotRun
}

// DeriveRequirementStatus applies the course rules to the latest status of
// each linked test: any failed test fails the requirement; it is verified only
// when it has tests and all of them passed; otherwise it waits for tests.
func DeriveRequirementStatus(tests []TestStatus) RequirementStatus {
	if len(tests) == 0 {
		return RequirementWaiting
	}

	allPassed := true
	for _, test := range tests {
		switch test {
		case TestFailed:
			return RequirementFailed
		case TestPassed:
		default:
			allPassed = false
		}
	}

	if allPassed {
		return RequirementVerified
	}
	return RequirementWaiting
}
