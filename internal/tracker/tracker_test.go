package tracker_test

import (
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestRole_CodeRoundTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		role tracker.Role
		code string
	}{
		{name: "manager", role: tracker.RoleManager, code: "pm"},
		{name: "analyst", role: tracker.RoleAnalyst, code: "analyst"},
		{name: "qa", role: tracker.RoleQA, code: "qa"},
		{name: "unknown", role: tracker.RoleUnknown, code: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.role.Code(); got != tt.code {
				t.Errorf("Code() = %q, want %q", got, tt.code)
			}
			if got := tracker.ParseRole(tt.code); got != tt.role {
				t.Errorf("ParseRole(%q) = %v, want %v", tt.code, got, tt.role)
			}
		})
	}

	if got := tracker.ParseRole("admin"); got != tracker.RoleUnknown {
		t.Errorf("ParseRole(admin) = %v, want RoleUnknown", got)
	}
}

func TestRole_Permissions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		role tracker.Role
		want tracker.Permissions
	}{
		{
			name: "manager may do everything",
			role: tracker.RoleManager,
			want: tracker.Permissions{
				ManageProject:    true,
				ManageEpics:      true,
				EditRequirements: true,
				EditTests:        true,
				ManageSprints:    true,
				RunTests:         true,
			},
		},
		{name: "analyst edits requirements", role: tracker.RoleAnalyst, want: tracker.Permissions{EditRequirements: true}},
		{name: "qa edits and runs tests", role: tracker.RoleQA, want: tracker.Permissions{EditTests: true, RunTests: true}},
		{name: "non-member may do nothing", role: tracker.RoleUnknown, want: tracker.Permissions{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.role.Permissions(); got != tt.want {
				t.Errorf("Permissions() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestPriority_CodeRoundTrip(t *testing.T) {
	t.Parallel()

	for _, p := range tracker.Priorities() {
		t.Run(p.Code(), func(t *testing.T) {
			t.Parallel()
			if p.Code() == "" || tracker.ParsePriority(p.Code()) != p {
				t.Errorf("priority %d does not round-trip through %q", p, p.Code())
			}
		})
	}
	if got := tracker.ParsePriority("urgent"); got != tracker.PriorityUnknown {
		t.Errorf("ParsePriority(urgent) = %v, want PriorityUnknown", got)
	}
}

func TestCodes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "epic", got: tracker.Epic{Seq: 3}.Code(), want: "EP-03"},
		{name: "requirement", got: tracker.Requirement{Seq: 12}.Code(), want: "REQ-12"},
		{name: "requirement past 99", got: tracker.Requirement{Seq: 105}.Code(), want: "REQ-105"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.got != tt.want {
				t.Errorf("Code() = %q, want %q", tt.got, tt.want)
			}
		})
	}
}
