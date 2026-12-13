package handler_test

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

// seedTestCase adds TC-01 "Valid login" linked to REQ-01 with two steps.
func (e *trackerEnv) seedTestCase(projectID, requirementID int64) tracker.TestCase {
	e.t.Helper()
	ctx := e.t.Context()
	qa := tracker.Actor{UserKey: userQA}

	tc, err := e.svc.CreateTestCase(ctx, qa, projectID, tracker.TestCaseInput{
		Title:          "Valid login",
		Description:    "A seeded VibeHub user",
		RequirementIDs: []int64{requirementID},
	})
	e.must(err)
	for _, step := range []tracker.StepInput{
		{Action: "Open the login page", Expected: "The form is shown"},
		{Action: "Submit valid details", Expected: "The project list opens"},
	} {
		e.must(e.svc.AddStep(ctx, qa, projectID, tc.ID, step))
	}
	return tc
}

func TestHandler_TrackerTestCases(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	rec := env.get(userQA, "/tracker/projects/1/tests?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "TC-01", "Valid login", "REQ-01", "Not run", "New test case", `aria-current="true">Test cases`)

	rec = env.get(userAnalyst, "/tracker/projects/1/tests?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "TC-01")
	if strings.Contains(rec.Body.String(), "Create test case") {
		t.Error("analyst sees the new test case form")
	}

	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests?requirement=2&lang=en"), http.StatusOK, "", "No test cases match the filter.")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests?q=valid&lang=en"), http.StatusOK, "", "TC-01")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/tests"), http.StatusNotFound, "")
}

func TestHandler_TrackerCreateTestCase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		user         string
		form         url.Values
		wantStatus   int
		wantLocation string
		wantBody     []string
	}{
		{
			name:         "qa creates linked test case",
			user:         userQA,
			form:         url.Values{"title": {"Valid login"}, "requirements": {"1", "2"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/tests/1",
		},
		{
			name:       "missing title keeps the checked links",
			user:       userQA,
			form:       url.Values{"title": {""}, "requirements": {"2"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   []string{`id="tc-title-error"`, `value="2" checked`},
		},
		{
			name:       "unknown requirement is rejected",
			user:       userQA,
			form:       url.Values{"title": {"X"}, "requirements": {"99"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   []string{`id="tc-requirements-error"`},
		},
		{name: "analyst gets 403", user: userAnalyst, form: url.Values{"title": {"X"}}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			env.seedRequirements(project.ID)

			rec := env.post(tt.user, "/tracker/projects/1/tests?lang=en", tt.form)
			assertResponse(t, rec, tt.wantStatus, tt.wantLocation, tt.wantBody...)
			if tt.wantStatus != http.StatusSeeOther {
				return
			}
			assertResponse(t, env.get(userPM, "/tracker/projects/1/tests/1?lang=en"), http.StatusOK, "", "REQ-01", "REQ-02")
		})
	}
}

func TestHandler_TrackerTestCase(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	rec := env.get(userQA, "/tracker/projects/1/tests/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "TC-01", "Valid login", "A seeded VibeHub user",
		"Open the login page", "The project list opens", "Edit test case", "Create copy", "/steps/2/up", "/steps/1/down")
	if strings.Contains(rec.Body.String(), "/steps/1/up") || strings.Contains(rec.Body.String(), "/steps/2/down") {
		t.Error("first step offers move up or last step offers move down")
	}

	rec = env.get(userAnalyst, "/tracker/projects/1/tests/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "Open the login page")
	if strings.Contains(rec.Body.String(), "Edit test case") || strings.Contains(rec.Body.String(), "/steps/1/delete") {
		t.Error("analyst sees test case edit controls")
	}

	assertResponse(t, env.get(userPM, "/tracker/projects/1/requirements/1?lang=en"), http.StatusOK, "", "Linked test cases", "TC-01")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/tests/1"), http.StatusNotFound, "")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/tests/99"), http.StatusNotFound, "")
}

func TestHandler_TrackerUpdateTestCase(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	form := url.Values{"title": {"Login with SSO"}, "description": {"Fresh browser"}, "requirements": {"3"}}
	assertResponse(t, env.post(userQA, "/tracker/projects/1/tests/1", form), http.StatusSeeOther, "/tracker/projects/1/tests/1")
	assertResponse(t, env.get(userPM, "/tracker/projects/1/tests/1?lang=en"), http.StatusOK, "", "Login with SSO", "Fresh browser", "REQ-03")
	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/tests/1", form), http.StatusForbidden, "")
}

func TestHandler_TrackerArchiveTestCase(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/tests/1/archive", nil), http.StatusForbidden, "")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/tests/1/archive", nil), http.StatusSeeOther, "/tracker/projects/1/tests/1")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests?lang=en"), http.StatusOK, "", "No test cases yet.")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/tests/1/steps", url.Values{"action": {"x"}}), http.StatusConflict, "")
	assertResponse(t, env.post(userQA, "/tracker/projects/1/tests/1/restore", nil), http.StatusSeeOther, "/tracker/projects/1/tests/1")
}

func TestHandler_TrackerCopyTestCase(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	rec := env.post(userQA, "/tracker/projects/1/tests/1/copy", url.Values{"title": {"Valid login (mobile)"}})
	assertResponse(t, rec, http.StatusSeeOther, "/tracker/projects/1/tests/2")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests/2?lang=en"), http.StatusOK, "",
		"TC-02", "Valid login (mobile)", "Submit valid details", "REQ-01")
	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/tests/1/copy", nil), http.StatusForbidden, "")
}

func TestHandler_TrackerAddStep(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	rec := env.post(userQA, "/tracker/projects/1/tests/1/steps", url.Values{"action": {"Sign out"}, "expected": {"Login page"}})
	assertResponse(t, rec, http.StatusSeeOther, "/tracker/projects/1/tests/1#steps")
	assertResponse(t, env.get(userQA, "/tracker/projects/1/tests/1?lang=en"), http.StatusOK, "", "/steps/3/delete", "Login page")

	rec = env.post(userQA, "/tracker/projects/1/tests/1/steps?lang=en", url.Values{"action": {" "}, "expected": {"kept"}})
	assertResponse(t, rec, http.StatusUnprocessableEntity, "", `id="newstep-action-error"`, ">kept</textarea>")
}

func TestHandler_TrackerChangeStep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		path       string
		form       url.Values
		wantStatus int
		wantOrder  []string
	}{
		{
			name:       "edit",
			path:       "/steps/1",
			form:       url.Values{"action": {"Open the SSO page"}},
			wantStatus: http.StatusSeeOther,
			wantOrder:  []string{"Open the SSO page", "Submit valid details"},
		},
		{name: "move down", path: "/steps/1/down", wantStatus: http.StatusSeeOther, wantOrder: []string{"Submit valid details", "Open the login page"}},
		{name: "move up", path: "/steps/2/up", wantStatus: http.StatusSeeOther, wantOrder: []string{"Submit valid details", "Open the login page"}},
		{name: "delete", path: "/steps/1/delete", wantStatus: http.StatusSeeOther, wantOrder: []string{"Submit valid details"}},
		{name: "missing position", path: "/steps/9/delete", wantStatus: http.StatusNotFound},
		{name: "bad position", path: "/steps/zero/delete", wantStatus: http.StatusNotFound},
		{name: "empty edit", path: "/steps/2", form: url.Values{"action": {""}}, wantStatus: http.StatusUnprocessableEntity},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			_, signIn := env.seedRequirements(project.ID)
			env.seedTestCase(project.ID, signIn.ID)

			rec := env.post(userQA, "/tracker/projects/1/tests/1"+tt.path, tt.form)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %.300s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus == http.StatusUnprocessableEntity {
				assertResponse(t, rec, tt.wantStatus, "", `id="step-2-action-error"`, `<details name="step-actions" open>`)
				return
			}
			if tt.wantOrder == nil {
				return
			}
			detail, err := env.svc.TestCase(t.Context(), tracker.Actor{UserKey: userPM}, project.ID, 1)
			env.must(err)
			got := make([]string, 0, len(detail.Steps))
			for _, step := range detail.Steps {
				got = append(got, step.Action)
			}
			if strings.Join(got, "|") != strings.Join(tt.wantOrder, "|") {
				t.Errorf("steps = %v, want %v", got, tt.wantOrder)
			}
		})
	}
}
