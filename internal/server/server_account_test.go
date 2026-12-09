package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/server"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

// buildPasswordRouter wires the router the way main does for AUTH_MODE
// password: one memory store behind both the tracker and the accounts.
func buildPasswordRouter(t *testing.T) http.Handler {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := memory.New()
	accounts, err := account.NewService(store, account.Options{HashIterations: 1000})
	if err != nil {
		t.Fatalf("account.NewService() error = %v", err)
	}
	password := service.NewPasswordAuth(accounts, logger)

	h, err := handler.New(handler.Deps{
		Assets:   web.Assets,
		Accounts: password,
		Tracker:  tracker.NewService(store),
		Logger:   logger,
	})
	if err != nil {
		t.Fatalf("handler.New() error = %v", err)
	}
	router, err := server.NewHandler(server.Options{
		Addr:    ":8080",
		Assets:  web.Assets,
		Handler: h,
		Auth:    password,
		Logger:  logger,
	})
	if err != nil {
		t.Fatalf("server.NewHandler() error = %v", err)
	}
	return router
}

type browserRequest struct {
	method string
	target string
	form   url.Values
	cookie *http.Cookie
	header map[string]string
}

func serve(t *testing.T, router http.Handler, br browserRequest) *httptest.ResponseRecorder {
	t.Helper()
	var body io.Reader
	if br.form != nil {
		body = strings.NewReader(br.form.Encode())
	}
	req := httptest.NewRequestWithContext(t.Context(), br.method, br.target, body)
	req.Header.Set("Accept", "text/html")
	if br.form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range br.header {
		req.Header.Set(k, v)
	}
	if br.cookie != nil {
		req.AddCookie(br.cookie)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func signUpThroughRouter(t *testing.T, router http.Handler, name, email string) *http.Cookie {
	t.Helper()
	rec := serve(t, router, browserRequest{
		method: http.MethodPost,
		target: "/signup",
		form:   url.Values{"name": {name}, "email": {email}, "password": {"correct horse"}},
		header: map[string]string{"Sec-Fetch-Site": "same-origin"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /signup = %d, want 303", rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == service.AccountCookieName {
			return c
		}
	}
	t.Fatal("POST /signup set no session cookie")
	return nil
}

func TestServer_PasswordModeProbesAndRedirects(t *testing.T) {
	t.Parallel()

	router := buildPasswordRouter(t)
	forged := &http.Cookie{Name: service.AccountCookieName, Value: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}

	tests := []struct {
		name         string
		req          browserRequest
		wantStatus   int
		wantLocation string
	}{
		{name: "liveness without session", req: browserRequest{method: http.MethodGet, target: "/healthz"}, wantStatus: http.StatusOK},
		{name: "readiness without session", req: browserRequest{method: http.MethodGet, target: "/readyz"}, wantStatus: http.StatusOK},
		{name: "sign-in form is public", req: browserRequest{method: http.MethodGet, target: "/login"}, wantStatus: http.StatusOK},
		{name: "sign-up form is public", req: browserRequest{method: http.MethodGet, target: "/signup"}, wantStatus: http.StatusOK},
		{
			name:         "tracker without session goes to sign-in",
			req:          browserRequest{method: http.MethodGet, target: "/tracker"},
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Ftracker",
		},
		{
			name:         "forged session cookie is refused",
			req:          browserRequest{method: http.MethodGet, target: "/tracker", cookie: forged},
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Ftracker",
		},
		{
			name:         "identity header is ignored",
			req:          browserRequest{method: http.MethodGet, target: "/tracker", header: map[string]string{"X-User-Key": "acct-forged"}},
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Ftracker",
		},
		{
			name:       "cross-site sign-in post is rejected",
			req:        browserRequest{method: http.MethodPost, target: "/login", form: url.Values{"email": {"a@example.edu"}}, header: map[string]string{"Sec-Fetch-Site": "cross-site"}},
			wantStatus: http.StatusForbidden,
		},
		{
			name:       "cross-site sign-up post is rejected",
			req:        browserRequest{method: http.MethodPost, target: "/signup", form: url.Values{"email": {"a@example.edu"}}, header: map[string]string{"Origin": "https://evil.example"}},
			wantStatus: http.StatusForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := serve(t, router, tt.req)
			if rec.Code != tt.wantStatus {
				t.Fatalf("%s %s = %d, want %d", tt.req.method, tt.req.target, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
		})
	}
}

func TestServer_PasswordModeAPIWithoutSession(t *testing.T) {
	t.Parallel()

	router := buildPasswordRouter(t)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/projects/1/requirements", nil)
	req.Header.Set("Accept", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("GET /api/v1/... without session = %d, want 401", rec.Code)
	}
}

// TestServer_PasswordModeAccountsAreSeparate walks the demo path: two people
// sign up, one creates a project, and only that person sees it until they add
// the other by email.
func TestServer_PasswordModeAccountsAreSeparate(t *testing.T) {
	t.Parallel()

	router := buildPasswordRouter(t)
	ada := signUpThroughRouter(t, router, "Ada Lovelace", "ada@example.edu")
	grace := signUpThroughRouter(t, router, "Grace Hopper", "grace@example.edu")
	sameOrigin := map[string]string{"Sec-Fetch-Site": "same-origin"}

	rec := serve(t, router, browserRequest{
		method: http.MethodPost,
		target: "/tracker/projects",
		form:   url.Values{"name": {"Ada's tracker"}},
		cookie: ada,
		header: sameOrigin,
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST /tracker/projects = %d, want 303", rec.Code)
	}
	project := rec.Header().Get("Location")

	if body := serve(t, router, browserRequest{method: http.MethodGet, target: "/tracker", cookie: ada}).Body.String(); !strings.Contains(body, "Ada&#39;s tracker") {
		t.Error("creator does not see their project")
	}
	if body := serve(t, router, browserRequest{method: http.MethodGet, target: "/tracker", cookie: grace}).Body.String(); strings.Contains(body, "Ada&#39;s tracker") {
		t.Error("another account sees a project it is not a member of")
	}

	rec = serve(t, router, browserRequest{
		method: http.MethodPost,
		target: project + "/members",
		form:   url.Values{"user": {"GRACE@example.edu"}, "role": {"qa"}},
		cookie: ada,
		header: sameOrigin,
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s/members = %d, want 303", project, rec.Code)
	}
	if body := serve(t, router, browserRequest{method: http.MethodGet, target: "/tracker", cookie: grace}).Body.String(); !strings.Contains(body, "Ada&#39;s tracker") {
		t.Error("added member does not see the project")
	}

	// After signing out, Ada's old cookie no longer opens the tracker.
	serve(t, router, browserRequest{method: http.MethodPost, target: "/logout", cookie: ada, header: sameOrigin})
	if rec := serve(t, router, browserRequest{method: http.MethodGet, target: "/tracker", cookie: ada}); rec.Code != http.StatusFound {
		t.Errorf("GET /tracker after sign-out = %d, want 302 to sign-in", rec.Code)
	}
}
