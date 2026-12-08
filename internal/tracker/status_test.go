package tracker_test

import (
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestDeriveTestStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		steps []tracker.StepOutcome
		want  tracker.TestStatus
	}{
		{name: "no steps is not run", steps: nil, want: tracker.TestNotRun},
		{
			name:  "all steps passed",
			steps: []tracker.StepOutcome{tracker.StepPassed, tracker.StepPassed},
			want:  tracker.TestPassed,
		},
		{
			name:  "one failed step fails the test",
			steps: []tracker.StepOutcome{tracker.StepPassed, tracker.StepFailed, tracker.StepPassed},
			want:  tracker.TestFailed,
		},
		{
			name:  "failure wins over pending steps",
			steps: []tracker.StepOutcome{tracker.StepNotRun, tracker.StepFailed},
			want:  tracker.TestFailed,
		},
		{
			name:  "pending step keeps test not run",
			steps: []tracker.StepOutcome{tracker.StepPassed, tracker.StepNotRun},
			want:  tracker.TestNotRun,
		},
		{
			name:  "unknown outcome is not a pass",
			steps: []tracker.StepOutcome{tracker.StepPassed, tracker.StepUnknown},
			want:  tracker.TestNotRun,
		},
		{
			name:  "single passed step",
			steps: []tracker.StepOutcome{tracker.StepPassed},
			want:  tracker.TestPassed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tracker.DeriveTestStatus(tt.steps); got != tt.want {
				t.Errorf("DeriveTestStatus(%v) = %v, want %v", tt.steps, got, tt.want)
			}
		})
	}
}

func TestDeriveRequirementStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		tests []tracker.TestStatus
		want  tracker.RequirementStatus
	}{
		{name: "no linked tests waits", tests: nil, want: tracker.RequirementWaiting},
		{
			name:  "all tests passed is verified",
			tests: []tracker.TestStatus{tracker.TestPassed, tracker.TestPassed},
			want:  tracker.RequirementVerified,
		},
		{
			name:  "any failed test fails the requirement",
			tests: []tracker.TestStatus{tracker.TestPassed, tracker.TestFailed},
			want:  tracker.RequirementFailed,
		},
		{
			name:  "failure wins over tests not run",
			tests: []tracker.TestStatus{tracker.TestNotRun, tracker.TestFailed},
			want:  tracker.RequirementFailed,
		},
		{
			name:  "some tests not run waits",
			tests: []tracker.TestStatus{tracker.TestPassed, tracker.TestNotRun},
			want:  tracker.RequirementWaiting,
		},
		{
			name:  "unknown status is not a pass",
			tests: []tracker.TestStatus{tracker.TestUnknown},
			want:  tracker.RequirementWaiting,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tracker.DeriveRequirementStatus(tt.tests); got != tt.want {
				t.Errorf("DeriveRequirementStatus(%v) = %v, want %v", tt.tests, got, tt.want)
			}
		})
	}
}

func TestStatusCodes_RoundTrip(t *testing.T) {
	t.Parallel()

	for _, outcome := range []tracker.StepOutcome{tracker.StepNotRun, tracker.StepPassed, tracker.StepFailed} {
		if outcome.Code() == "" || tracker.ParseStepOutcome(outcome.Code()) != outcome {
			t.Errorf("step outcome %d does not round-trip through %q", outcome, outcome.Code())
		}
	}
	for _, status := range tracker.RequirementStatuses() {
		if status.Code() == "" || tracker.ParseRequirementStatus(status.Code()) != status {
			t.Errorf("requirement status %d does not round-trip through %q", status, status.Code())
		}
	}
	for _, status := range []tracker.TestStatus{tracker.TestNotRun, tracker.TestPassed, tracker.TestFailed} {
		if status.Code() == "" {
			t.Errorf("test status %d has no code", status)
		}
	}

	unknown := []string{
		tracker.StepUnknown.Code(),
		tracker.TestUnknown.Code(),
		tracker.RequirementUnknown.Code(),
	}
	for _, code := range unknown {
		if code != "" {
			t.Errorf("unknown status code = %q, want empty", code)
		}
	}
	if tracker.ParseStepOutcome("skipped") != tracker.StepUnknown || tracker.ParseRequirementStatus("done") != tracker.RequirementUnknown {
		t.Error("unknown codes must parse to the Unknown sentinels")
	}
}
