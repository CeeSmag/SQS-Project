package server_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/server"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

func buildTestRouter(t *testing.T, authCfg config.Auth) http.Handler {
	t.Helper()

	return buildTestRouterWithLogger(t, authCfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func buildTestRouterWithLogger(t *testing.T, authCfg config.Auth, logger *slog.Logger) http.Handler {
	t.Helper()

	authSvc := service.NewAuthService(authCfg)
	chatSvc := service.NewChatService(config.LLM{}, nil)
	mailSvc := service.NewMailService(config.Mail{})

	h, err := handler.New(handler.Deps{
		Assets: web.Assets,
		Chat:   chatSvc,
		Mail:   mailSvc,
		Auth:   authSvc,
		Logger: logger,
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

func TestServer_ProbesBypassAuthMiddleware(t *testing.T) {
	t.Parallel()

	router := buildTestRouter(t, config.Auth{
		URL:  "https://sso.vibehub.local",
		Path: "/oauth2/start",
	})

	for _, path := range []string{"/healthz", "/readyz"} {
		t.Run("probe "+path, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", path, rec.Code, http.StatusOK)
			}
		})
	}

	t.Run("protected page redirects to login when unauthenticated", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/app", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusFound {
			t.Fatalf("GET /app status = %d, want %d", rec.Code, http.StatusFound)
		}
		if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "/login?") {
			t.Errorf("Location = %q, want prefix /login?", loc)
		}
	})

	t.Run("protected page allows authenticated request", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/app", nil)
		req.Header.Set("X-Forwarded-User", "student@okan.edu.tr")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET /app status = %d, want %d", rec.Code, http.StatusOK)
		}
	})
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
