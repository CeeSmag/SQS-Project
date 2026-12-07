package server_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/server"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

func buildTestRouter(t *testing.T, authCfg config.Auth) http.Handler {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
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
