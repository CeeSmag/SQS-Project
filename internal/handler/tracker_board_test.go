package handler_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type boardJSON struct {
	Sprint struct {
		Code  string `json:"code"`
		State string `json:"state"`
	} `json:"sprint"`
	Columns []struct {
		Status       string `json:"status"`
		Label        string `json:"label"`
		Requirements []struct {
			Code          string `json:"code"`
			Title         string `json:"title"`
			PriorityLabel string `json:"priority_label"`
			TestCount     int    `json:"test_count"`
		} `json:"requirements"`
	} `json:"columns"`
	Total int `json:"total"`
}

func TestHandler_TrackerProjectBoard(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	assertResponse(t, env.get(userQA, "/tracker/projects/1/board?lang=en"), http.StatusOK, "", "Create a sprint to see the board.",
		`aria-current="true">Board`)

	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 2"}})
	env.post(userPM, "/tracker/projects/1/sprints/1/start", nil)
	env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}})

	rec := env.get(userQA, "/tracker/projects/1/board?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "SP-01", "Sprint 1", "Waiting for tests", "REQ-01", "Other sprints", "SP-02",
		`data-board-src="/api/v1/projects/1/sprints/1/board"`, "/static/js/board.js")
	assertResponse(t, env.get(userOutside, "/tracker/projects/1/board"), http.StatusNotFound, "")
}

func TestHandler_TrackerBoard(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})

	assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/sprints/1/board?lang=en"), http.StatusOK, "", "Sprint board", "No requirements in this column.")

	// REQ-01 gets one linked test, REQ-02 none: the count label follows the number.
	env.seedTestCase(project.ID, 1)
	env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}})
	env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"2"}})
	assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/sprints/1/board?lang=en"), http.StatusOK, "",
		`data-test-label="tests"`, `data-test-label-one="test"`, ">1 test<", ">0 tests<")
	assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/sprints/1/board?lang=tr"), http.StatusOK, "", ">1 test<", ">0 test<")
	assertResponse(t, env.get(userAnalyst, "/tracker/projects/1/sprints/9/board"), http.StatusNotFound, "")
}

func TestHandler_APIBoard(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	env.post(userPM, "/tracker/projects/1/sprints", url.Values{"name": {"Sprint 1"}})
	env.post(userPM, "/tracker/projects/1/sprints/1/requirements", url.Values{"requirement": {"1"}})

	rec := env.get(userQA, "/api/v1/projects/1/sprints/1/board?lang=en")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET board = %d %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"))
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	var board boardJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
		t.Fatalf("decoding board: %v", err)
	}
	if board.Sprint.Code != "SP-01" || board.Total != 1 || len(board.Columns) != 3 {
		t.Fatalf("board = %+v, want SP-01 with three columns and one requirement", board)
	}
	waiting := board.Columns[0]
	if waiting.Status != "waiting" || waiting.Label != "Waiting for tests" || len(waiting.Requirements) != 1 {
		t.Errorf("first column = %+v, want waiting with REQ-01", waiting)
	}
	if req := waiting.Requirements[0]; req.Code != "REQ-01" || req.PriorityLabel != "Critical" {
		t.Errorf("card = %+v, want REQ-01 critical", req)
	}
	if board.Columns[1].Requirements == nil || board.Columns[2].Requirements == nil {
		t.Error("empty columns encode as null, want []")
	}

	assertResponse(t, env.get(userOutside, "/api/v1/projects/1/sprints/1/board"), http.StatusNotFound, "", `"error":"not_found"`)
	assertResponse(t, env.get("", "/api/v1/projects/1/sprints/1/board"), http.StatusUnauthorized, "", `"error":"unauthorized"`)
}

// TestHandler_trackerDemoPath runs the brief's demo: create a project, write
// a requirement and a test, put it in a sprint, run the test, fail one step,
// and watch the board change.
func TestHandler_trackerDemoPath(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	env.seedProject() // users and roles; the demo builds its own project

	steps := []struct {
		user         string
		path         string
		form         url.Values
		wantLocation string
	}{
		{userPM, "/tracker/projects", url.Values{"name": {"Demo"}}, "/tracker/projects/2"},
		{userPM, "/tracker/projects/2/members", url.Values{"user": {"carol@example.edu"}, "role": {"qa"}}, "/tracker/projects/2#members"},
		{userPM, "/tracker/projects/2/epics", url.Values{"title": {"Login"}, "priority": {"high"}}, "/tracker/projects/2/epics/1"},
		{userPM, "/tracker/projects/2/requirements", url.Values{"epic": {"1"}, "title": {"Sign in"}, "priority": {"high"}},
			"/tracker/projects/2/requirements/1"},
		{userQA, "/tracker/projects/2/tests", url.Values{"title": {"Valid login"}, "requirements": {"1"}}, "/tracker/projects/2/tests/1"},
		{userQA, "/tracker/projects/2/tests/1/steps", url.Values{"action": {"Open the login page"}}, "/tracker/projects/2/tests/1#steps"},
		{userQA, "/tracker/projects/2/tests/1/steps", url.Values{"action": {"Submit valid details"}}, "/tracker/projects/2/tests/1#steps"},
		{userPM, "/tracker/projects/2/sprints", url.Values{"name": {"Sprint 1"}}, "/tracker/projects/2/sprints/1"},
		{userPM, "/tracker/projects/2/sprints/1/requirements", url.Values{"requirement": {"1"}}, "/tracker/projects/2/sprints/1"},
		{userPM, "/tracker/projects/2/sprints/1/start", nil, "/tracker/projects/2/sprints/1"},
		{userQA, "/tracker/projects/2/tests/1/runs", nil, "/tracker/projects/2/runs/1"},
		{userQA, "/tracker/projects/2/runs/1/steps/1", url.Values{"outcome": {"passed"}}, "/tracker/projects/2/runs/1#step-1"},
	}
	for _, step := range steps {
		assertResponse(t, env.post(step.user, step.path, step.form), http.StatusSeeOther, step.wantLocation)
	}

	column := func() string {
		t.Helper()
		var board boardJSON
		rec := env.get(userPM, "/api/v1/projects/2/sprints/1/board")
		if err := json.Unmarshal(rec.Body.Bytes(), &board); err != nil {
			t.Fatalf("decoding board: %v", err)
		}
		for _, c := range board.Columns {
			if len(c.Requirements) > 0 {
				return c.Status
			}
		}
		return ""
	}
	if got := column(); got != "waiting" {
		t.Fatalf("after one passed step REQ-01 is in %q, want waiting", got)
	}

	assertResponse(t, env.post(userQA, "/tracker/projects/2/runs/1/steps/2", url.Values{"outcome": {"failed"}, "note": {"Error 500"}}),
		http.StatusSeeOther, "/tracker/projects/2/runs/1#step-2")
	if got := column(); got != "failed" {
		t.Errorf("after a failed step REQ-01 is in %q, want failed", got)
	}
	assertResponse(t, env.get(userPM, "/tracker/projects/2/requirements/1?lang=en"), http.StatusOK, "",
		`class="req-status req-failed">Failed`, "Verification history", "TC-01 #1")

	env.post(userQA, "/tracker/projects/2/tests/1/runs", nil)
	for _, position := range []string{"1", "2"} {
		env.post(userQA, "/tracker/projects/2/runs/2/steps/"+position, url.Values{"outcome": {"passed"}})
	}
	if got := column(); got != "verified" {
		t.Errorf("after a passing re-run REQ-01 is in %q, want verified", got)
	}
}
