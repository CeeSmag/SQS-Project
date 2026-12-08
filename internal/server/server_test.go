package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/server"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

func buildTestRouter(t *testing.T, authCfg config.Auth) http.Handler {
	t.Helper()

	return buildTestRouterWithLogger(t, authCfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func buildTestRouterWithLogger(t *testing.T, authCfg config.Auth, logger *slog.Logger) http.Handler {
	t.Helper()

	authSvc := service.NewAuthService(authCfg, nil)
	chatSvc := service.NewChatService(config.LLM{}, nil)
	mailSvc := service.NewMailService(config.Mail{}, nil)

	h, err := handler.New(handler.Deps{
		Assets:  web.Assets,
		Chat:    chatSvc,
		Mail:    mailSvc,
		Auth:    authSvc,
		Tracker: tracker.NewService(memory.New()),
		Logger:  logger,
	})
	if err != nil {
		t.Fatalf("handler.New() unexpected error = %v", err)
	}

	router, err := server.NewHandler(server.Options{
		Addr:    ":8080",
		Assets:  web.Assets,
		Handler: h,
		Auth:    authSvc,
		Logger:  logger,
	})
	if err != nil {
		t.Fatalf("server.NewHandler() unexpected error = %v", err)
	}
	return router
}

// testSessionSecret is built at run time rather than written as a literal so
// source credential scanners do not mistake the fixture for a real key.
var testSessionSecret = strings.Repeat("s", config.MinSessionSecretBytes)

func ssoConfig() config.Auth {
	return config.Auth{
		URL:           "https://sso.vibehub.local",
		Path:          "proj-1/web",
		AppURL:        "https://showcase.example",
		SessionSecret: testSessionSecret,
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// signedSession logs in through a second AuthService that shares the router's
// SESSION_SECRET (as another replica would) against a fake login proxy.
func signedSession(t *testing.T) *http.Cookie {
	t.Helper()

	proxy := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"user_key":"idp-1:alice"}`)),
			Request:    r,
		}, nil
	})}
	svc := service.NewAuthService(ssoConfig(), proxy)

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, service.CallbackPath, nil)
	if _, err := svc.CompleteLogin(t.Context(), rec, req, "abc"); err != nil {
		t.Fatalf("CompleteLogin() unexpected error = %v", err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == service.SessionCookieName {
			return c
		}
	}
	t.Fatal("no session cookie issued")
	return nil
}

func TestServer_ProbesBypassAuthMiddleware(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, ssoConfig())
	session := signedSession(t)

	tests := []struct {
		name         string
		path         string
		accept       string
		cookie       *http.Cookie
		header       map[string]string
		wantStatus   int
		wantLocation string
	}{
		{name: "liveness probe needs no session", path: "/healthz", wantStatus: http.StatusOK},
		{name: "readiness probe needs no session", path: "/readyz", wantStatus: http.StatusOK},
		{name: "static assets need no session", path: "/static/css/main.css", wantStatus: http.StatusOK},
		{
			name:         "page load without session goes to login",
			path:         "/app",
			accept:       "text/html,application/xhtml+xml",
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Fapp",
		},
		{
			name:       "non-page request without session gets 401",
			path:       "/app",
			accept:     "application/json",
			wantStatus: http.StatusUnauthorized,
		},
		{
			name:         "made-up session cookie is not accepted",
			path:         "/app",
			accept:       "text/html",
			cookie:       &http.Cookie{Name: service.SessionCookieName, Value: "active-session"},
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Fapp",
		},
		{
			name:         "forwarded user header is not trusted",
			path:         "/app",
			accept:       "text/html",
			header:       map[string]string{"X-Forwarded-User": "student@okan.edu.tr"},
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Fapp",
		},
		{
			name:         "login callback is reachable without a session",
			path:         "/auth/callback?next=/app",
			accept:       "text/html",
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Fapp",
		},
		{
			name:       "signed session reaches the page",
			path:       "/app",
			accept:     "text/html",
			cookie:     session,
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			if tt.accept != "" {
				req.Header.Set("Accept", tt.accept)
			}
			if tt.cookie != nil {
				req.AddCookie(tt.cookie)
			}
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("GET %s status = %d, want %d", tt.path, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
		})
	}
}

// TestServer_LoginReturnRoutesAreServed keeps service.SanitizeNext's allowlist
// in step with the router: every page a login may return to must be served.
func TestServer_LoginReturnRoutesAreServed(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, ssoConfig())
	session := signedSession(t)

	tests := []struct {
		name string
		path string
	}{
		{name: "home", path: "/"},
		{name: "chat", path: "/chat"},
		{name: "mail", path: "/mail"},
		{name: "app", path: "/app"},
		{name: "tracker", path: "/tracker"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := service.SanitizeNext(tt.path); got != tt.path {
				t.Fatalf("SanitizeNext(%q) = %q, want the route kept", tt.path, got)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.path, nil)
			req.Header.Set("Accept", "text/html")
			req.AddCookie(session)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s status = %d, want %d", tt.path, rec.Code, http.StatusOK)
			}
		})
	}
}

func TestServer_TrackerFormsRejectCrossSitePosts(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, config.Auth{})

	tests := []struct {
		name       string
		header     map[string]string
		wantStatus int
	}{
		{name: "same-origin browser post is accepted", header: map[string]string{"Sec-Fetch-Site": "same-origin"}, wantStatus: http.StatusSeeOther},
		{name: "non-browser client without fetch metadata is accepted", wantStatus: http.StatusSeeOther},
		{name: "cross-site browser post is rejected", header: map[string]string{"Sec-Fetch-Site": "cross-site"}, wantStatus: http.StatusForbidden},
		{name: "foreign origin is rejected", header: map[string]string{"Origin": "https://evil.example"}, wantStatus: http.StatusForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			form := url.Values{"name": {"CSRF check"}}
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/tracker/projects", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("POST /tracker/projects status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestServer_TrackerRequiresLogin(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, ssoConfig())
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/login?next=%2Ftracker" {
		t.Errorf("GET /tracker without session = %d -> %q, want 302 -> /login?next=%%2Ftracker", rec.Code, rec.Header().Get("Location"))
	}
}

func TestServer_TrackerAPI(t *testing.T) {
	t.Parallel()

	t.Run("api without session answers 401", func(t *testing.T) {
		t.Parallel()
		router := buildTestRouter(t, ssoConfig())

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/projects/1/requirements", nil)
		req.Header.Set("Accept", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})

	tests := []struct {
		name       string
		header     map[string]string
		wantStatus int
	}{
		// Project 1 does not exist yet, so an accepted request reaches the
		// handler and answers 404; a rejected one stops at 403.
		{name: "api client delete reaches the handler", wantStatus: http.StatusNotFound},
		{name: "cross-site browser delete is rejected", header: map[string]string{"Sec-Fetch-Site": "cross-site"}, wantStatus: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			router := buildTestRouter(t, config.Auth{})

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/v1/projects/1/requirements/1", nil)
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.wantStatus {
				t.Errorf("DELETE status = %d, want %d", rec.Code, tt.wantStatus)
			}
		})
	}
}

func TestServer_SecurityHeadersAndSelfHostedAssets(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, config.Auth{})

	t.Run("security headers are set on html responses", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'self'") {
			t.Errorf("CSP = %q, want default-src 'self'", csp)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", rec.Header().Get("X-Content-Type-Options"))
		}
		if rec.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("X-Frame-Options = %q, want DENY", rec.Header().Get("X-Frame-Options"))
		}
	})

	t.Run("self-hosted assets serve cleanly and css hides secondary nav at 1200px", func(t *testing.T) {
		t.Parallel()

		assets := []string{
			"/static/css/main.css",
			"/static/js/console.js",
			"/static/img/okan-logo-tr.svg",
			"/static/img/pcb-hero.svg",
			"/static/fonts/red-hat-display-latin-wght-normal.woff2",
			"/static/fonts/red-hat-text-latin-wght-normal.woff2",
		}
		for _, path := range assets {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("GET %s status = %d, want %d", path, rec.Code, http.StatusOK)
			}
			if path == "/static/css/main.css" {
				css := rec.Body.String()
				if !strings.Contains(css, "@media (max-width: 1200px)") {
					t.Errorf("main.css missing 1200px responsive breakpoint")
				}
				if strings.Contains(css, "fonts.googleapis.com") || strings.Contains(css, "cdn.") {
					t.Errorf("main.css must not reference external CDNs")
				}
			}
		}
	})
}

func TestServer_RequestLogStripsLineBreaksFromPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		target   string
		wantPath string
	}{
		{
			name:     "plain path is logged unchanged",
			target:   "/healthz",
			wantPath: "/healthz",
		},
		{
			name:     "encoded line feed cannot forge a log line",
			target:   "/x%0A%7B%22msg%22:%22forged%22%7D",
			wantPath: `/x{"msg":"forged"}`,
		},
		{
			name:     "encoded carriage return and line feed are removed",
			target:   "/a%0D%0Ab",
			wantPath: "/ab",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := &pathRecorder{}
			router := buildTestRouterWithLogger(t, config.Auth{}, slog.New(rec))

			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(
				t.Context(),
				http.MethodGet,
				tt.target,
				nil,
			))

			paths := rec.loggedPaths()
			if len(paths) != 1 {
				t.Fatalf("logged %d request paths, want 1: %q", len(paths), paths)
			}
			if paths[0] != tt.wantPath {
				t.Errorf("logged path = %q, want %q", paths[0], tt.wantPath)
			}
		})
	}
}

// pathRecorder is a slog.Handler that keeps the "path" attribute of every
// record, so tests can assert exactly what the request logger emitted.
type pathRecorder struct {
	mu    sync.Mutex
	paths []string
}

var _ slog.Handler = (*pathRecorder)(nil)

func (p *pathRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (p *pathRecorder) Handle(_ context.Context, r slog.Record) error {
	r.Attrs(func(a slog.Attr) bool {
		if a.Key == "path" {
			p.mu.Lock()
			p.paths = append(p.paths, a.Value.String())
			p.mu.Unlock()
		}
		return true
	})
	return nil
}

func (p *pathRecorder) WithAttrs([]slog.Attr) slog.Handler { return p }

func (p *pathRecorder) WithGroup(string) slog.Handler { return p }

func (p *pathRecorder) loggedPaths() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.paths)
}
