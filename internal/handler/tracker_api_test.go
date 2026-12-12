package handler_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

func TestHandler_APIRequirements(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	env.seedRequirements(project.ID)

	rec := env.get(userQA, "/api/v1/projects/1/requirements?epic=1")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("got %d %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"))
	}

	var body struct {
		Requirements []struct {
			Code     string `json:"code"`
			Title    string `json:"title"`
			Priority string `json:"priority"`
			Status   string `json:"status"`
			Epic     struct {
				Code string `json:"code"`
			} `json:"epic"`
		} `json:"requirements"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if len(body.Requirements) != 2 {
		t.Fatalf("got %d requirements, want 2 in epic 1", len(body.Requirements))
	}
	first := body.Requirements[0]
	if first.Code != "REQ-01" || first.Title != "Sign in" || first.Priority != "critical" ||
		first.Status != "waiting" || first.Epic.Code != "EP-01" {
		t.Errorf("first requirement = %+v", first)
	}

	empty := env.get(userQA, "/api/v1/projects/1/requirements?status=failed")
	if empty.Code != http.StatusOK || empty.Body.String() != "{\"requirements\":[]}\n" {
		t.Errorf("empty list = %d %q, want [] not null", empty.Code, empty.Body.String())
	}
}

func TestHandler_APIArchiveRequirement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		user       string
		target     string
		wantStatus int
		wantError  string
	}{
		{name: "analyst archives", user: userAnalyst, target: "/api/v1/projects/1/requirements/1", wantStatus: http.StatusNoContent},
		{name: "qa gets 403", user: userQA, target: "/api/v1/projects/1/requirements/1", wantStatus: http.StatusForbidden, wantError: "forbidden"},
		{name: "outsider gets 404", user: userOutside, target: "/api/v1/projects/1/requirements/1", wantStatus: http.StatusNotFound, wantError: "not_found"},
		{name: "unknown requirement gets 404", user: userPM, target: "/api/v1/projects/1/requirements/99", wantStatus: http.StatusNotFound, wantError: "not_found"},
		{name: "no session gets 401", target: "/api/v1/projects/1/requirements/1", wantStatus: http.StatusUnauthorized, wantError: "unauthorized"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			env.seedRequirements(project.ID)

			rec := env.do(http.MethodDelete, tt.user, tt.target, nil)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantError == "" {
				return
			}
			var body struct {
				Error   string `json:"error"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != tt.wantError || body.Message == "" {
				t.Errorf("error body = %s (%v), want error %q with a message", rec.Body.String(), err, tt.wantError)
			}
		})
	}
}

// TestHandler_APIUsesAccountSignIn guards the JSON API's actor with built-in
// accounts: a signed-in account acts as itself, never as the local user who
// owns data from runs with sign-in off.
func TestHandler_APIUsesAccountSignIn(t *testing.T) {
	t.Parallel()

	store := memory.New()
	accounts, err := account.NewService(store, account.Options{HashIterations: 1000})
	if err != nil {
		t.Fatalf("account.NewService() error = %v", err)
	}
	svc := tracker.NewService(store)
	h := newTestHandler(t, handler.Deps{
		Accounts: service.NewPasswordAuth(accounts, nil),
		Tracker:  svc,
	})
	mux := http.NewServeMux()
	h.RegisterTrackerRoutes(mux)

	localProject, err := svc.CreateProject(t.Context(), tracker.Actor{UserKey: tracker.LocalUserKey},
		tracker.ProjectInput{Name: "Left from sign-in off"})
	if err != nil {
		t.Fatalf("CreateProject(local) error = %v", err)
	}
	cookie := accountCookie(t, h, "ada@example.edu")
	created := postForm(t, mux.ServeHTTP, "/tracker/projects", url.Values{"name": {"Mine"}}, cookie)
	if created.Code != http.StatusSeeOther {
		t.Fatalf("POST /tracker/projects = %d, want 303", created.Code)
	}
	own := strings.TrimPrefix(created.Header().Get("Location"), "/tracker/projects/")

	tests := []struct {
		name       string
		target     string
		cookie     *http.Cookie
		wantStatus int
	}{
		{name: "own project", target: "/api/v1/projects/" + own + "/requirements", cookie: cookie, wantStatus: http.StatusOK},
		{name: "local user's project stays hidden", target: fmt.Sprintf("/api/v1/projects/%d/requirements", localProject.ID),
			cookie: cookie, wantStatus: http.StatusNotFound},
		{name: "no session", target: "/api/v1/projects/" + own + "/requirements", wantStatus: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var cookies []*http.Cookie
			if tt.cookie != nil {
				cookies = append(cookies, tt.cookie)
			}
			if rec := get(t, mux.ServeHTTP, tt.target, cookies...); rec.Code != tt.wantStatus {
				t.Errorf("GET %s = %d, want %d; body %s", tt.target, rec.Code, tt.wantStatus, rec.Body.String())
			}
		})
	}
}
