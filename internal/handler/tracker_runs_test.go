package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestHandler_TrackerStartRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		path         string
		wantStatus   int
		wantLocation string
		wantBody     string
	}{
		{name: "qa starts a run", user: userQA, path: "/tests/1/runs", wantStatus: http.StatusSeeOther, wantLocation: "/tracker/projects/1/runs/1"},
		{name: "manager starts a run", user: userPM, path: "/tests/1/runs", wantStatus: http.StatusSeeOther, wantLocation: "/tracker/projects/1/runs/1"},
		{name: "analyst gets 403", user: userAnalyst, path: "/tests/1/runs", wantStatus: http.StatusForbidden},
		{
			name:       "test without steps",
			user:       userQA,
			path:       "/tests/2/runs?lang=en",
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "Add at least one step before running the test.",
		},
		{name: "unknown test", user: userQA, path: "/tests/9/runs", wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			_, signIn := env.seedRequirements(project.ID)
			env.seedTestCase(project.ID, signIn.ID)
			env.post(userQA, "/tracker/projects/1/tests", url.Values{"title": {"No steps"}})

			assertResponse(t, env.post(tt.user, "/tracker/projects/1"+tt.path, nil), tt.wantStatus, tt.wantLocation, tt.wantBody)
		})
	}
}

func TestHandler_TrackerRun(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)
	env.post(userQA, "/tracker/projects/1/tests/1/runs", nil)

	rec := env.get(userQA, "/tracker/projects/1/runs/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "TC-01 #1", "Open the login page", "Latest run", "Save result",
		`name="outcome" value="failed"`, "Started by: Carol")

	rec = env.get(userAnalyst, "/tracker/projects/1/runs/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "TC-01 #1")
	if strings.Contains(rec.Body.String(), "Save result") {
		t.Error("analyst sees the result form")
	}

	env.post(userQA, "/tracker/projects/1/tests/1/runs", nil)
	rec = env.get(userQA, "/tracker/projects/1/runs/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "This run is history")
	if strings.Contains(rec.Body.String(), "Save result") {
		t.Error("superseded run offers the result form")
	}

	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests/1?lang=en"), http.StatusOK, "", "Run history", "TC-01 #2", "TC-01 #1")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/runs/1"), http.StatusNotFound, "")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/runs/99"), http.StatusNotFound, "")
}

func TestHandler_TrackerRecordStep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		path         string
		form         url.Values
		wantStatus   int
		wantLocation string
		wantBody     []string
	}{
		{
			name:         "qa fails a step",
			user:         userQA,
			path:         "/runs/2/steps/2",
			form:         url.Values{"outcome": {"failed"}, "note": {"Spinner never stops"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/runs/2#step-2",
		},
		{
			name:       "unknown outcome keeps the note",
			user:       userQA,
			path:       "/runs/2/steps/1?lang=en",
			form:       url.Values{"outcome": {"maybe"}, "note": {"kept note"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   []string{`id="result-1-outcome-error"`, ">kept note</textarea>"},
		},
		{
			name:       "superseded run",
			user:       userQA,
			path:       "/runs/1/steps/1?lang=en",
			form:       url.Values{"outcome": {"passed"}},
			wantStatus: http.StatusConflict,
			wantBody:   []string{"A newer run of this test exists"},
		},
		{name: "analyst gets 403", user: userAnalyst, path: "/runs/2/steps/1", form: url.Values{"outcome": {"passed"}}, wantStatus: http.StatusForbidden},
		{name: "missing step", user: userQA, path: "/runs/2/steps/7", form: url.Values{"outcome": {"passed"}}, wantStatus: http.StatusNotFound},
		{name: "bad position", user: userQA, path: "/runs/2/steps/x", form: url.Values{"outcome": {"passed"}}, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			_, signIn := env.seedRequirements(project.ID)
			env.seedTestCase(project.ID, signIn.ID)
			env.post(userQA, "/tracker/projects/1/tests/1/runs", nil)
			env.post(userQA, "/tracker/projects/1/tests/1/runs", nil)

			rec := env.post(tt.user, "/tracker/projects/1"+tt.path, tt.form)
			assertResponse(t, rec, tt.wantStatus, tt.wantLocation, tt.wantBody...)
			if tt.wantStatus != http.StatusSeeOther {
				return
			}
			assertResponse(t, env.get(userPM, "/tracker/projects/1/runs/2?lang=en"), http.StatusOK, "",
				"Spinner never stops", "Recorded by: Carol", `class="test-status test-failed">Failed`)
		})
	}
}

func TestHandler_TrackerRun_localUser(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, nil) // login off: everyone is the local user

	for _, step := range []struct {
		path string
		form url.Values
	}{
		{"/tracker/projects", url.Values{"name": {"Solo"}}},
		{"/tracker/projects/1/tests", url.Values{"title": {"Smoke"}}},
		{"/tracker/projects/1/tests/1/steps", url.Values{"action": {"Open"}}},
		{"/tracker/projects/1/tests/1/runs", nil},
		{"/tracker/projects/1/runs/1/steps/1", url.Values{"outcome": {"passed"}}},
	} {
		if rec := env.post("", step.path, step.form); rec.Code != http.StatusSeeOther {
			t.Fatalf("POST %s = %d, want 303", step.path, rec.Code)
		}
	}

	rec := env.get("", "/tracker/projects/1/runs/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "Started by: Local user (login off)", "Recorded by: Local user (login off)")
}
