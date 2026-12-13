package handler_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ceesmag/sqs-project/internal/handler"
	"github.com/ceesmag/sqs-project/internal/service"
	"github.com/ceesmag/sqs-project/internal/store/memory"
	"github.com/ceesmag/sqs-project/internal/tracker"
)

const testUserHeader = "X-Test-User"

// Members of the project built by seedProject.
const (
	userPM      = "idp:ada"
	userAnalyst = "idp:bob"
	userQA      = "idp:carol"
	userOutside = "idp:eve"
)

// headerAuth is login-on auth whose signed-in user comes from a request
// header, so one handler can serve requests from several members.
type headerAuth struct{}

func (headerAuth) IsEnabled() bool { return true }
func (headerAuth) IsAuthenticated(r *http.Request) bool {
	return r.Header.Get(testUserHeader) != ""
}
func (headerAuth) UserKey(r *http.Request) (string, bool) {
	key := r.Header.Get(testUserHeader)
	return key, key != ""
}
func (headerAuth) LoginURL(*http.Request, string) string { return "/login" }
func (headerAuth) LogoutURL(*http.Request) string        { return "/" }
func (headerAuth) CompleteLogin(context.Context, http.ResponseWriter, *http.Request, string) (service.Identity, error) {
	return service.Identity{}, nil
}
func (headerAuth) ClearSession(http.ResponseWriter, *http.Request) {}

// trackerEnv serves the tracker routes over a fresh memory store.
type trackerEnv struct {
	t   *testing.T
	svc *tracker.Service
	mux *http.ServeMux
}

func newTrackerEnv(t *testing.T, auth handler.AuthProvider) *trackerEnv {
	t.Helper()

	svc := tracker.NewService(memory.New())
	h := newTestHandler(t, handler.Deps{Tracker: svc, Auth: auth})
	mux := http.NewServeMux()
	h.RegisterTrackerRoutes(mux)
	mux.HandleFunc("GET /", h.Dashboard)
	return &trackerEnv{t: t, svc: svc, mux: mux}
}

func (e *trackerEnv) get(user, target string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodGet, user, target, nil)
}

func (e *trackerEnv) post(user, target string, form url.Values) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(http.MethodPost, user, target, strings.NewReader(form.Encode()))
}

func (e *trackerEnv) do(method, user, target string, body io.Reader) *httptest.ResponseRecorder {
	e.t.Helper()

	req := httptest.NewRequestWithContext(e.t.Context(), method, target, body)
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if user != "" {
		req.Header.Set(testUserHeader, user)
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

// seedProject creates project 1 managed by userPM with userAnalyst and
// userQA as members.
func (e *trackerEnv) seedProject() tracker.Project {
	e.t.Helper()
	ctx := e.t.Context()

	for _, user := range []tracker.User{
		{Key: userPM, Email: "ada@example.edu", Name: "Ada"},
		{Key: userAnalyst, Email: "bob@example.edu", Name: "Bob"},
		{Key: userQA, Email: "carol@example.edu", Name: "Carol"},
		{Key: userOutside, Email: "eve@example.edu", Name: "Eve"},
	} {
		e.must(e.svc.RecordLogin(ctx, user))
	}
	pm := tracker.Actor{UserKey: userPM}
	project, err := e.svc.CreateProject(ctx, pm, tracker.ProjectInput{Name: "<b>Tracker</b>", Description: "CENG413"})
	e.must(err)
	e.must(e.svc.AddMember(ctx, pm, project.ID, userAnalyst, tracker.RoleAnalyst))
	e.must(e.svc.AddMember(ctx, pm, project.ID, userQA, tracker.RoleQA))
	return project
}

func (e *trackerEnv) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatalf("setup error = %v", err)
	}
}

func assertResponse(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantLocation string, wantBody ...string) {
	t.Helper()

	if rec.Code != wantStatus || rec.Header().Get("Location") != wantLocation {
		t.Fatalf("got %d -> %q, want %d -> %q; body: %.300s",
			rec.Code, rec.Header().Get("Location"), wantStatus, wantLocation, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range wantBody {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestHandler_TrackerHome(t *testing.T) {
	t.Parallel()

	t.Run("empty list invites the first project", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, nil)

		rec := env.get("", "/tracker?lang=en")
		assertResponse(t, rec, http.StatusOK, "", "You have no projects yet", `action="/tracker/projects"`, `href="/tracker" aria-current="page"><span class="side-text">All projects</span>`)
	})

	t.Run("new project link opens the form", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, headerAuth{})
		env.seedProject()

		const openForm = "<details open>"
		assertResponse(t, env.get(userPM, "/tracker?new=1"), http.StatusOK, "", openForm)
		if strings.Contains(env.get(userPM, "/tracker").Body.String(), openForm) {
			t.Error("the form is open without being asked for")
		}
	})

	t.Run("lists the user's projects with role", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, headerAuth{})
		env.seedProject()

		rec := env.get(userQA, "/tracker?lang=tr")
		assertResponse(t, rec, http.StatusOK, "", "&lt;b&gt;Tracker&lt;/b&gt;", `href="/tracker/projects/1"`, "QA Analisti")
	})

	t.Run("tracker off answers 404", func(t *testing.T) {
		t.Parallel()
		h := newTestHandler(t, handler.Deps{})

		rec := httptest.NewRecorder()
		h.TrackerHome(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})
}

func TestHandler_TrackerCreateProject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		auth         handler.AuthProvider
		user         string
		form         url.Values
		wantStatus   int
		wantLocation string
		wantBody     string
		wantCreator  string
	}{
		{
			name:         "local user creates and is redirected",
			form:         url.Values{"name": {"Tracker"}, "description": {"CENG413"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1",
			wantCreator:  tracker.LocalUserKey,
		},
		{
			name:         "signed-in user becomes the creator",
			auth:         headerAuth{},
			user:         userPM,
			form:         url.Values{"name": {"Ada's tracker"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1",
			wantCreator:  userPM,
		},
		{
			name:       "missing name re-renders with error and keeps input",
			form:       url.Values{"name": {"  "}, "description": {"kept text"}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "This field is required.",
		},
		{
			name:       "too long name re-renders with error",
			form:       url.Values{"name": {strings.Repeat("x", 121)}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   "This field is too long.",
		},
		{
			name:       "sso on without user answers 401",
			auth:       headerAuth{},
			form:       url.Values{"name": {"Nobody"}},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, tt.auth)

			rec := env.post(tt.user, "/tracker/projects?lang=en", tt.form)
			assertResponse(t, rec, tt.wantStatus, tt.wantLocation, tt.wantBody)
			if tt.wantStatus == http.StatusUnprocessableEntity {
				body := rec.Body.String()
				if !strings.Contains(body, `aria-invalid="true"`) {
					t.Error("invalid field is not marked aria-invalid")
				}
				if desc := tt.form.Get("description"); desc != "" && !strings.Contains(body, desc) {
					t.Error("re-rendered form lost the description")
				}
			}
			if tt.wantCreator != "" {
				projects, err := env.svc.Projects(t.Context(), tracker.Actor{UserKey: tt.wantCreator})
				if err != nil || len(projects) != 1 || projects[0].Role != tracker.RoleManager {
					t.Errorf("creator projects = %+v, %v; want one managed project", projects, err)
				}
			}
		})
	}
}

func TestHandler_TrackerProject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		user       string
		target     string
		wantStatus int
		wantBody   []string
		denyBody   []string
	}{
		{
			name:       "manager sees status, members and the epic form",
			user:       userPM,
			target:     "/tracker/projects/1?lang=en",
			wantStatus: http.StatusOK,
			wantBody: []string{
				"&lt;b&gt;Tracker&lt;/b&gt;",
				"Your role: </span>Project Manager",
				"Not started: no requirements yet",
				"3 members",
				"Ada (you)",
				"Manage members",
				`action="/tracker/projects/1/epics"`,
				`href="/tracker/projects/1/settings"`,
			},
		},
		{
			name:       "qa reads without management forms",
			user:       userQA,
			target:     "/tracker/projects/1?lang=en",
			wantStatus: http.StatusOK,
			wantBody:   []string{"Your role: </span>QA Analyst", "No epics yet", "See members and roles"},
			denyBody:   []string{`action="/tracker/projects/1/epics"`, `href="/tracker/projects/1/settings"`},
		},
		{name: "outsider gets 404", user: userOutside, target: "/tracker/projects/1", wantStatus: http.StatusNotFound},
		{name: "missing project gets 404", user: userPM, target: "/tracker/projects/99", wantStatus: http.StatusNotFound},
		{name: "non-numeric id gets 404", user: userPM, target: "/tracker/projects/abc", wantStatus: http.StatusNotFound},
		{name: "negative id gets 404", user: userPM, target: "/tracker/projects/-1", wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			rec := env.get(tt.user, tt.target)
			assertResponse(t, rec, tt.wantStatus, "", tt.wantBody...)
			body := rec.Body.String()
			for _, deny := range tt.denyBody {
				if strings.Contains(body, deny) {
					t.Errorf("body unexpectedly contains %q", deny)
				}
			}
			if strings.Contains(body, "<b>Tracker</b>") {
				t.Error("project name rendered without HTML escaping")
			}
		})
	}

	t.Run("local user is labelled when login is off", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, nil)
		_, err := env.svc.CreateProject(t.Context(), tracker.Actor{UserKey: tracker.LocalUserKey}, tracker.ProjectInput{Name: "Solo"})
		env.must(err)

		assertResponse(t, env.get("", "/tracker/projects/1?lang=en"), http.StatusOK, "", "Local user (login off)")
	})
}

// TestHandler_TrackerProjectNextSteps follows one requirement from "no test"
// to "run it" and checks that only the roles that can act get the button.
func TestHandler_TrackerProjectNextSteps(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)
	const page = "/tracker/projects/1?lang=en"

	const writeTest = `href="/tracker/projects/1/tests?new=1&amp;requirement=1"`
	assertResponse(t, env.get(userQA, page), http.StatusOK, "", "Has no test case yet", writeTest)
	if strings.Contains(env.get(userAnalyst, page).Body.String(), writeTest) {
		t.Error("an analyst is offered a test they may not write")
	}

	ctx, qa := t.Context(), tracker.Actor{UserKey: userQA}
	tc, err := env.svc.CreateTestCase(ctx, qa, project.ID, tracker.TestCaseInput{Title: "Valid login", RequirementIDs: []int64{1}})
	env.must(err)
	assertResponse(t, env.get(userQA, page), http.StatusOK, "", "Test not run yet: TC-01 Valid login", `href="/tracker/projects/1/tests/1"`)

	env.must(env.svc.AddStep(ctx, qa, project.ID, tc.ID, tracker.StepInput{Action: "Sign in"}))
	run, err := env.svc.StartRun(ctx, qa, project.ID, tc.ID)
	env.must(err)
	assertResponse(t, env.get(userQA, page), http.StatusOK, "", "Test run not finished: TC-01 #1 Valid login", `href="/tracker/projects/1/runs/1"`)

	env.must(env.svc.RecordStepResult(ctx, qa, project.ID, run.ID, 1, tracker.StepResult{Outcome: tracker.StepFailed}))
	assertResponse(t, env.get(userAnalyst, page), http.StatusOK, "", "Failed at step 1: Sign in", "See the run")
}

func TestHandler_TrackerSettings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		user       string
		wantStatus int
		wantBody   []string
	}{
		{
			name:       "manager edits and archives",
			user:       userPM,
			wantStatus: http.StatusOK,
			wantBody:   []string{"Project settings", `value="&lt;b&gt;Tracker&lt;/b&gt;"`, `action="/tracker/projects/1/archive"`},
		},
		{name: "qa gets 403", user: userQA, wantStatus: http.StatusForbidden},
		{name: "outsider gets 404", user: userOutside, wantStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			assertResponse(t, env.get(tt.user, "/tracker/projects/1/settings?lang=en"), tt.wantStatus, "", tt.wantBody...)
		})
	}

	t.Run("an archived project can only be restored", func(t *testing.T) {
		t.Parallel()
		env := newTrackerEnv(t, headerAuth{})
		env.seedProject()
		env.must(env.svc.SetProjectArchived(t.Context(), tracker.Actor{UserKey: userPM}, 1, true))

		rec := env.get(userPM, "/tracker/projects/1/settings?lang=en")
		assertResponse(t, rec, http.StatusOK, "", `action="/tracker/projects/1/restore"`)
		if strings.Contains(rec.Body.String(), `id="settings-name"`) {
			t.Error("an archived project still offers the edit form")
		}
	})
}

func TestHandler_TrackerUpdateProject(t *testing.T) {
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
			name:         "manager renames",
			user:         userPM,
			form:         url.Values{"name": {"Renamed"}, "description": {"New"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1/settings",
		},
		{
			name:       "empty name shows the error in settings",
			user:       userPM,
			form:       url.Values{"name": {""}},
			wantStatus: http.StatusUnprocessableEntity,
			wantBody:   `id="settings-name-error"`,
		},
		{name: "analyst gets 403", user: userAnalyst, form: url.Values{"name": {"X"}}, wantStatus: http.StatusForbidden},
		{name: "outsider gets 404", user: userOutside, form: url.Values{"name": {"X"}}, wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			assertResponse(t, env.post(tt.user, "/tracker/projects/1?lang=en", tt.form), tt.wantStatus, tt.wantLocation, tt.wantBody)
		})
	}
}

func TestHandler_TrackerArchiveProject(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	env.seedProject()

	assertResponse(t, env.post(userAnalyst, "/tracker/projects/1/archive", nil), http.StatusForbidden, "")
	assertResponse(t, env.post(userPM, "/tracker/projects/1/archive", nil), http.StatusSeeOther, "/tracker/projects/1")

	rec := env.get(userQA, "/tracker/projects/1?lang=en")
	assertResponse(t, rec, http.StatusOK, "", "This project is archived")
	assertResponse(t, env.post(userPM, "/tracker/projects/1", url.Values{"name": {"X"}}), http.StatusConflict, "")

	assertResponse(t, env.post(userPM, "/tracker/projects/1/restore", nil), http.StatusSeeOther, "/tracker/projects/1")
	if strings.Contains(env.get(userQA, "/tracker/projects/1?lang=en").Body.String(), "This project is archived") {
		t.Error("restored project still shows the archived note")
	}
}

func TestHandler_TrackerErrorPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		method     string
		path       string
		wantStatus int
		wantBody   []string
	}{
		{
			name:       "missing record leads back to the project list",
			method:     http.MethodGet,
			path:       "/requirements/99",
			wantStatus: http.StatusNotFound,
			wantBody:   []string{"Not found, or you do not have access.", `href="/tracker"`, "Back to projects"},
		},
		{
			name:       "forbidden action leads back to the project",
			method:     http.MethodPost,
			path:       "/archive",
			wantStatus: http.StatusForbidden,
			wantBody:   []string{"Your role does not allow this action.", `href="/tracker/projects/1"`, "Back to the project"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			env.seedProject()

			rec := env.do(tt.method, userQA, "/tracker/projects/1"+tt.path+"?lang=en", strings.NewReader(""))
			assertResponse(t, rec, tt.wantStatus, "", tt.wantBody...)
			if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q, want an html page", got)
			}
		})
	}
}

// TestHandler_TrackerItemNavigation checks that a record page says where it
// is: its own title as the heading, a breadcrumb through its list, and its
// project highlighted in the sidebar.
func TestHandler_TrackerItemNavigation(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	rec := env.get(userPM, "/tracker/projects/1/requirements/1?lang=en")
	assertResponse(
		t,
		rec,
		http.StatusOK,
		"",
		`<h1 class="item-title">Sign in</h1>`,
		`<li><a href="/tracker/projects/1/requirements">Requirements</a></li>`,
		`<span aria-current="page">REQ-01</span>`,
		`href="/tracker/projects/1" aria-current="true"`,
	)
	if got := strings.Count(rec.Body.String(), "<h1"); got != 1 {
		t.Errorf("page has %d h1 headings, want 1", got)
	}
}
