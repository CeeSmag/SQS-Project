package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// seedRequirements adds epic 1 ("Login") with REQ-01 "Sign in" and REQ-02
// "Sign out", and epic 2 ("Reports") with REQ-03 "Export CSV".
func (e *trackerEnv) seedRequirements(projectID int64) (tracker.Epic, tracker.Requirement) {
	e.t.Helper()
	ctx := e.t.Context()
	pm := tracker.Actor{UserKey: userPM}

	login, err := e.svc.CreateEpic(ctx, pm, projectID, tracker.EpicInput{Title: "Login", Priority: tracker.PriorityHigh})
	e.must(err)
	reports, err := e.svc.CreateEpic(ctx, pm, projectID, tracker.EpicInput{Title: "Reports", Priority: tracker.PriorityLow})
	e.must(err)

	signIn, err := e.svc.CreateRequirement(ctx, pm, projectID, tracker.RequirementInput{
		EpicID:             login.ID,
		Title:              "Sign in",
		AcceptanceCriteria: "Given a VibeHub account\nWhen I sign in\nThen I see my projects",
		Priority:           tracker.PriorityCritical,
	})
	e.must(err)
	for _, in := range []tracker.RequirementInput{
		{EpicID: login.ID, Title: "Sign out", Priority: tracker.PriorityLow},
		{EpicID: reports.ID, Title: "Export CSV", Priority: tracker.PriorityMedium},
	} {
		_, err = e.svc.CreateRequirement(ctx, pm, projectID, in)
		e.must(err)
	}
	return login, signIn
}

func TestHandler_TrackerCreateEpic(t *testing.T) {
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
			name:         "manager creates and opens the epic",
			user:         userPM,
			form:         url.Values{"title": {"Login"}, "priority": {"high"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/epics/1",
		},
		{
			name:       "missing title re-opens the form",
			user:       userPM,
			form:       url.Values{"title": {""}, "priority": {"high"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `id="epic-title-error"`,
		},
		{
			name:       "unknown priority is rejected",
			user:       userPM,
			form:       url.Values{"title": {"Login"}, "priority": {"urgent"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "Choose a valid option.",
		},
		{name: "analyst gets 403", user: userAnalyst, form: url.Values{"title": {"X"}, "priority": {"low"}}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			rec := env.post(tt.user, "/tracker/projects/1/epics?lang=en", tt.form)
			assertResponse(t, rec, tt.wantStatus, tt.wantLocation, tt.wantBody)
			if tt.wantStatus == http.StatusUnprocessableEntity && !strings.Contains(rec.Body.String(), `class="disclosure" open`) {
				t.Error("failed epic form is not expanded")
			}
		})
	}
}

func TestHandler_TrackerEpic(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	rec := env.get(userPM, "/tracker/projects/1/epics/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "EP-01", "Login", "REQ-01", "Sign in", "REQ-02", "Edit epic")
	if strings.Contains(rec.Body.String(), "Export CSV") {
		t.Error("epic page lists a requirement of another epic")
	}

	if strings.Contains(env.get(userQA, "/tracker/projects/1/epics/1?lang=en").Body.String(), "Edit epic") {
		t.Error("qa sees the epic edit form")
	}
	assertResponse(t, env.get(userPM, "/tracker/projects/1/epics/99"), http.StatusNotFound, "")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/epics/1"), http.StatusNotFound, "")
}

func TestHandler_TrackerUpdateEpic(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	form := url.Values{"title": {"Sign-in"}, "priority": {"critical"}, "description": {"SSO only"}}
	assertResponse(t, env.post(userPM, "/tracker/projects/1/epics/1", form), http.StatusSeeOther, "/tracker/projects/1/epics/1")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/epics/1?lang=en"), http.StatusOK, "", "Sign-in", "SSO only", "Critical")

	form.Set("title", "")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/epics/1?lang=en", form), http.StatusUnprocessableEntity, "", "This field is required.")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/epics/1", form), http.StatusForbidden, "")
}

func TestHandler_TrackerArchiveEpic(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	assertResponse(t, env.post(userPM, "/tracker/projects/1/epics/2/archive", nil), http.StatusSeeOther, "/tracker/projects/1/epics/2")
	body := env.get(userAnalyst, "/tracker/projects/1/requirements?lang=en").Body.String()
	_, createSelect, _ := strings.Cut(body, `id="req-epic"`)
	createSelect, _, _ = strings.Cut(createSelect, "</select>")
	if createSelect == "" || strings.Contains(createSelect, `value="2"`) {
		t.Errorf("new requirement epic choices = %q, want EP-01 only", createSelect)
	}
	assertResponse(t, env.post(userPM, "/tracker/projects/1/epics/2/restore", nil), http.StatusSeeOther, "/tracker/projects/1/epics/2")
}

func TestHandler_TrackerRequirements(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	tests := []struct {
		name  string
		query string
		want  []string
		deny  []string
	}{
		{name: "all active", query: "", want: []string{"Sign in", "Sign out", "Export CSV"}},
		{name: "by epic", query: "epic=2", want: []string{"Export CSV"}, deny: []string{"Sign out"}},
		{name: "by priority", query: "priority=critical", want: []string{"Sign in"}, deny: []string{"Sign out", "Export CSV"}},
		{name: "by text", query: "q=sign", want: []string{"Sign in", "Sign out"}, deny: []string{"Export CSV"}},
		{name: "by status", query: "status=verified", want: []string{"No requirements match the filter."}, deny: []string{"Sign in"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rec := env.get(userQA, "/tracker/projects/1/requirements?lang=en&"+tt.query)
			assertResponse(t, rec, http.StatusOK, "", tt.want...)
			body := rec.Body.String()
			for _, deny := range tt.deny {
				if strings.Contains(body, deny) {
					t.Errorf("filtered list contains %q", deny)
				}
			}
		})
	}

	t.Run("analyst gets the create form, qa does not", func(t *testing.T) {
		t.Parallel()
		form := `action="/tracker/projects/1/requirements"`
		assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/requirements"), http.StatusOK, "", form)
		if strings.Contains(env.get(userQA, "/tracker/projects/1/requirements").Body.String(), `method="POST" action="/tracker/projects/1/requirements"`) {
			t.Error("qa sees the new requirement form")
		}
	})
}

func TestHandler_TrackerCreateRequirement(t *testing.T) {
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
			name:         "analyst creates",
			user:         userAnalyst,
			form:         url.Values{"epic": {"1"}, "title": {"Reset password"}, "priority": {"medium"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/requirements/4",
		},
		{
			name:       "epic must exist in the project",
			user:       userAnalyst,
			form:       url.Values{"epic": {"99"}, "title": {"X"}, "priority": {"medium"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `id="req-epic-error"`,
		},
		{
			name:       "title is required and input is kept",
			user:       userAnalyst,
			form:       url.Values{"epic": {"1"}, "title": {""}, "acceptance_criteria": {"kept criteria"}, "priority": {"medium"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "kept criteria",
		},
		{name: "qa gets 403", user: userQA, form: url.Values{"epic": {"1"}, "title": {"X"}, "priority": {"low"}}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			env.seedRequirements(project.ID)

			assertResponse(t, env.post(tt.user, "/tracker/projects/1/requirements?lang=en", tt.form), tt.wantStatus, tt.wantLocation, tt.wantBody)
		})
	}
}

func TestHandler_TrackerRequirement(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	rec := env.get(userQA, "/tracker/projects/1/requirements/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "REQ-01", "Sign in", "EP-01 Login", "Waiting for tests", "Given a VibeHub account")
	if strings.Contains(rec.Body.String(), "Edit requirement") {
		t.Error("qa sees the requirement edit form")
	}
	assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/requirements/1?lang=en"), http.StatusOK, "", "Edit requirement")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/requirements/1"), http.StatusNotFound, "")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/requirements/99"), http.StatusNotFound, "")
}

func TestHandler_TrackerUpdateRequirement(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	form := url.Values{"epic": {"2"}, "title": {"Sign in with SSO"}, "acceptance_criteria": {"Under 2 s"}, "priority": {"high"}}
	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/requirements/1", form), http.StatusSeeOther, "/tracker/projects/1/requirements/1")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/requirements/1?lang=en"), http.StatusOK, "", "Sign in with SSO", "EP-02 Reports", "Under 2 s")

	assertResponse(t, env.post(userQA, "/tracker/projects/1/requirements/1", form), http.StatusForbidden, "")
}

func TestHandler_TrackerArchiveRequirement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		wantStatus   int
		wantLocation string
	}{
		{name: "analyst archives", user: userAnalyst, wantStatus: http.StatusSeeOther, wantLocation: "/tracker/projects/1/requirements/1"},
		{name: "manager archives", user: userPM, wantStatus: http.StatusSeeOther, wantLocation: "/tracker/projects/1/requirements/1"},
		{name: "qa gets 403", user: userQA, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			env.seedRequirements(project.ID)

			assertResponse(t, env.post(tt.user, "/tracker/projects/1/requirements/1/archive", nil), tt.wantStatus, tt.wantLocation)
			if tt.wantStatus != http.StatusSeeOther {
				return
			}
			if strings.Contains(env.get(userQA, "/tracker/projects/1/requirements").Body.String(), "Sign in<") {
				t.Error("archived requirement is still listed by default")
			}
			assertResponse(t, env.get(userQA, "/tracker/projects/1/requirements?archived=1&lang=en"), http.StatusOK, "", "Sign in", "Archived")
		})
	}
}
