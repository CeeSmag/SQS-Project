package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestHandler_TrackerSprints(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	env.seedProject()

	assertResponse(t, env.get(userPM, "/tracker/projects/1/sprints?lang=en"), http.StatusOK, "", "No sprints yet.", "Create sprint")
	rec := env.get(userQA, "/tracker/projects/1/sprints?lang=en")
	assertResponse(t, rec, http.StatusOK, "", `aria-current="true">Sprints`)
	if strings.Contains(rec.Body.String(), "Create sprint") {
		t.Error("qa sees the new sprint form")
	}
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/sprints"), http.StatusNotFound, "")
}

func TestHandler_TrackerCreateSprint(t *testing.T) {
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
			name:         "manager creates and opens the sprint",
			user:         userPM,
			form:         url.Values{"name": {"Sprint 1"}, "goal": {"Login"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/sprints/1",
		},
		{name: "missing name", user: userPM, form: url.Values{"goal": {"kept goal"}}, wantStatus: http.StatusUnprocessableEntity, wantBody: "kept goal"},
		{name: "analyst gets 403", user: userAnalyst, form: url.Values{"name": {"X"}}, wantStatus: http.StatusForbidden},
		{name: "qa gets 403", user: userQA, form: url.Values{"name": {"X"}}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			assertResponse(t, env.post(tt.user, "/tracker/projects/1/sprints?lang=en", tt.form), tt.wantStatus, tt.wantLocation, tt.wantBody)
		})
	}
}

func TestHandler_TrackerSprint(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}, "goal": {"Ship login"}}),
		http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}}),
		http.StatusSeeOther, "/tracker/projects/1/sprints/1")

	rec := env.get(userPM, "/tracker/projects/1/sprints/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "SP-01", "Ship login", "Planned", "REQ-01", "Start sprint", "/requirements/1/remove")
	if strings.Contains(rec.Body.String(), `<option value="1">`) {
		t.Error("requirement already in the sprint is offered again")
	}

	rec = env.get(userQA, "/tracker/projects/1/sprints/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "REQ-01")
	if strings.Contains(rec.Body.String(), "Start sprint") || strings.Contains(rec.Body.String(), "/remove") {
		t.Error("qa sees sprint controls")
	}

	assertResponse(t, env.get(userPM, "/tracker/projects/1/requirements/1?lang=en"), http.StatusOK, "", "SP-01")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/sprints/9"), http.StatusNotFound, "")
}

func TestHandler_TrackerUpdateSprint(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	env.seedProject()
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})

	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1", url.Values{"name": {"Sprint A"}, "goal": {"Reports"}}),
		http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/sprints/1?lang=en"), http.StatusOK, "", "Sprint A", "Reports")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/sprints/1", url.Values{"name": {"X"}}), http.StatusForbidden, "")
}

func TestHandler_TrackerSprintState(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 2"}})

	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/close?lang=en", nil), http.StatusUnprocessableEntity, "", "Choose a valid option.")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/start", nil), http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/start", nil), http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/sprints/1?lang=en"), http.StatusOK, "", "Active", "Close sprint", "Started")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/2/start?lang=en", nil), http.StatusUnprocessableEntity, "",
		"already has an active sprint")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/sprints/1/close", nil), http.StatusForbidden, "")

	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/close", nil), http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/sprints/1?lang=en"), http.StatusOK, "", "Closed", "This sprint is closed")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}}),
		http.StatusConflict, "")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1", url.Values{"name": {"X"}}), http.StatusConflict, "")
}

func TestHandler_TrackerAddToSprint(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})

	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"2"}}),
		http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/requirements?lang=en", url.Values{"requirement": {"99"}}),
		http.StatusUnprocessableEntity, "", `id="scope-requirement-error"`)
	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}}),
		http.StatusForbidden, "")
}

func TestHandler_TrackerRemoveFromSprint(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})
	env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}})

	assertResponse(t, env.post(userQA, "/tracker/projects/1/sprints/1/requirements/1/remove", nil), http.StatusForbidden, "")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/sprints/1/requirements/1/remove", nil),
		http.StatusSeeOther, "/tracker/projects/1/sprints/1")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/sprints/1?lang=en"), http.StatusOK, "", "No requirements in this sprint yet.")
}
