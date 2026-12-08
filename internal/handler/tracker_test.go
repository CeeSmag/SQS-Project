package handler_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func newTrackerHandler(t *testing.T, auth handler.AuthProvider) (*handler.Handler, *tracker.Service) {
	t.Helper()

	svc := tracker.NewService(memory.New())
	return newTestHandler(t, handler.Deps{Tracker: svc, Auth: auth}), svc
}

func postProjectForm(t *testing.T, h *handler.Handler, form url.Values) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/tracker/projects?lang=en", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.TrackerCreateProject(rec, req)
	return rec
}

func TestHandler_TrackerHome(t *testing.T) {
	t.Parallel()

	t.Run("empty list invites the first project", func(t *testing.T) {
		t.Parallel()
		h, _ := newTrackerHandler(t, nil)

		rec := httptest.NewRecorder()
		h.TrackerHome(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker?lang=en", nil))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{"You have no projects yet", `action="/tracker/projects"`, `aria-current="page">Tracker`} {
			if !strings.Contains(body, want) {
				t.Errorf("/tracker missing %q", want)
			}
		}
	})

	t.Run("lists the local user's projects with role", func(t *testing.T) {
		t.Parallel()
		h, svc := newTrackerHandler(t, nil)
		local := tracker.Actor{UserKey: tracker.LocalUserKey}
		if _, err := svc.CreateProject(t.Context(), local, tracker.ProjectInput{Name: "Term tracker"}); err != nil {
			t.Fatalf("CreateProject() error = %v", err)
		}

		rec := httptest.NewRecorder()
		h.TrackerHome(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker?lang=tr", nil))

		body := rec.Body.String()
		for _, want := range []string{"Term tracker", `href="/tracker/projects/1"`, "Proje Yöneticisi"} {
			if !strings.Contains(body, want) {
				t.Errorf("/tracker missing %q", want)
			}
		}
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
			auth:         &fakeAuth{isEnabled: true, userKey: "idp:ada"},
			form:         url.Values{"name": {"Ada's tracker"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker/projects/1",
			wantCreator:  "idp:ada",
		},
		{
			name:       "missing name re-renders with error",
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
			auth:       &fakeAuth{isEnabled: true},
			form:       url.Values{"name": {"Nobody"}},
			wantStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, svc := newTrackerHandler(t, tt.auth)

			rec := postProjectForm(t, h, tt.form)
			if rec.Code != tt.wantStatus || rec.Header().Get("Location") != tt.wantLocation {
				t.Fatalf("got %d -> %q, want %d -> %q", rec.Code, rec.Header().Get("Location"), tt.wantStatus, tt.wantLocation)
			}
			if tt.wantBody != "" && !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body missing %q", tt.wantBody)
			}
			if tt.wantStatus == http.StatusUnprocessableEntity && !strings.Contains(rec.Body.String(), `aria-invalid="true"`) {
				t.Error("invalid field is not marked aria-invalid")
			}
			if tt.wantCreator != "" {
				projects, err := svc.Projects(t.Context(), tracker.Actor{UserKey: tt.wantCreator})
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
		auth       handler.AuthProvider
		id         string
		wantStatus int
		wantBody   []string
	}{
		{
			name:       "member sees project, role and members",
			id:         "1",
			wantStatus: http.StatusOK,
			wantBody:   []string{"&lt;b&gt;Tracker&lt;/b&gt;", "Your role: Project Manager", `href="/tracker"`, "Local user (login off)"},
		},
		{name: "outsider gets 404", auth: &fakeAuth{isEnabled: true, userKey: "idp:eve"}, id: "1", wantStatus: http.StatusNotFound},
		{name: "missing project gets 404", id: "99", wantStatus: http.StatusNotFound},
		{name: "non-numeric id gets 404", id: "abc", wantStatus: http.StatusNotFound},
		{name: "negative id gets 404", id: "-1", wantStatus: http.StatusNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h, svc := newTrackerHandler(t, tt.auth)
			local := tracker.Actor{UserKey: tracker.LocalUserKey}
			if _, err := svc.CreateProject(t.Context(), local, tracker.ProjectInput{Name: "<b>Tracker</b>"}); err != nil {
				t.Fatalf("CreateProject() error = %v", err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker/projects/"+tt.id+"?lang=en", nil)
			req.SetPathValue("id", tt.id)
			rec := httptest.NewRecorder()
			h.TrackerProject(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			body := rec.Body.String()
			for _, want := range tt.wantBody {
				if !strings.Contains(body, want) {
					t.Errorf("project page missing %q", want)
				}
			}
			if strings.Contains(body, "<b>Tracker</b>") {
				t.Error("project name rendered without HTML escaping")
			}
		})
	}
}
