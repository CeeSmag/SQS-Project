package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

func TestHandler_TrackerMembers(t *testing.T) {
	t.Parallel()

	const (
		addForm  = `action="/tracker/projects/1/members"`
		roleForm = `action="/tracker/projects/1/members/role"`
	)
	tests := []struct {
		name       string
		user       string
		wantStatus int
		wantBody   []string
		denyBody   []string
	}{
		{
			name:       "manager sees everyone by role with the forms",
			user:       userPM,
			wantStatus: http.StatusOK,
			wantBody: []string{
				"3 people work on &lt;b&gt;Tracker&lt;/b&gt;.",
				"Ada (you)", "ada@example.edu", "The only manager.",
				"Business Analyst", "Writes requirements", "Bob",
				"QA Analyst", "Writes test cases", "carol@example.edu",
				addForm, roleForm, `<span class="side-count">3</span>`,
			},
		},
		{
			name:       "qa sees everyone without the forms",
			user:       userQA,
			wantStatus: http.StatusOK,
			wantBody:   []string{"Ada", "Bob", "Carol (you)", "Project Manager"},
			denyBody:   []string{addForm, roleForm},
		},
		{name: "outsider gets 404", user: userOutside, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			rec := env.get(tt.user, "/tracker/projects/1/members?lang=en")
			assertResponse(t, rec, tt.wantStatus, "", tt.wantBody...)
			for _, deny := range tt.denyBody {
				if strings.Contains(rec.Body.String(), deny) {
					t.Errorf("body unexpectedly contains %q", deny)
				}
			}
		})
	}

	t.Run("a role nobody has is shown as a gap", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, headerAuth{})
		env.seedProject()
		env.must(env.svc.RemoveMember(t.Context(), tracker.Actor{UserKey: userPM}, 1, userQA))

		assertResponse(t, env.get(userPM, "/tracker/projects/1/members?lang=en"), http.StatusOK, "", "Nobody has this role.")
	})
}

func TestHandler_TrackerAddMember(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		form         url.Values
		wantStatus   int
		wantLocation string
		wantBody     string
	}{
		{
			name:         "manager adds by email",
			user:         userPM,
			form:         url.Values{"user": {"EVE@example.edu"}, "role": {"qa"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/members",
		},
		{
			name:       "unknown user is explained",
			user:       userPM,
			form:       url.Values{"user": {"nobody@example.edu"}, "role": {"qa"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "No such user. They must sign in once first.",
		},
		{name: "qa gets 403", user: userQA, form: url.Values{"user": {userOutside}, "role": {"qa"}}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			assertResponse(t, env.post(tt.user, "/tracker/projects/1/members?lang=en", tt.form), tt.wantStatus, tt.wantLocation, tt.wantBody)
			if tt.wantStatus == http.StatusSeeOther {
				assertResponse(t, env.get(userOutside, "/tracker/projects/1?lang=en"), http.StatusOK, "", "Your role: </span>QA Analyst")
			}
		})
	}
}

func TestHandler_TrackerChangeMember(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		target       string
		form         url.Values
		coManager    bool
		wantStatus   int
		wantLocation string
		wantBody     string
	}{
		{
			name:         "role change",
			target:       "/tracker/projects/1/members/role",
			form:         url.Values{"user_key": {userQA}, "role": {"analyst"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/members",
		},
		{
			name:         "removal",
			target:       "/tracker/projects/1/members/remove",
			form:         url.Values{"user_key": {userQA}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/members",
		},
		{
			name:         "a manager who leaves goes home",
			target:       "/tracker/projects/1/members/remove",
			form:         url.Values{"user_key": {userPM}},
			coManager:    true,
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
		},
		{
			name:       "last manager stays",
			target:     "/tracker/projects/1/members/remove?lang=en",
			form:       url.Values{"user_key": {userPM}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "last manager",
		},
		{
			name:       "non-member gets 404",
			target:     "/tracker/projects/1/members/remove",
			form:       url.Values{"user_key": {userOutside}},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()
			if tt.coManager {
				pm := tracker.Actor{UserKey: userPM}
				env.must(env.svc.SetMemberRole(t.Context(), pm, 1, userAnalyst, tracker.RoleManager))
			}

			assertResponse(t, env.post(userPM, tt.target, tt.form), tt.wantStatus, tt.wantLocation, tt.wantBody)
		})
	}
}
