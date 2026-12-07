package service_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

func TestAuthService_DisabledByDefault(t *testing.T) {
	t.Parallel()

	svc := service.NewAuthService(config.Auth{})
	if svc.IsEnabled() {
		t.Fatal("IsEnabled() = true, want false")
	}

	req := httptest.NewRequest(http.MethodGet, "/app", nil)
	if !svc.IsAuthenticated(req) {
		t.Error("IsAuthenticated() = false when auth is disabled, want true")
	}
	if got := svc.LoginURL("/app"); got != "/" {
		t.Errorf("LoginURL() = %q, want %q", got, "/")
	}
}

func TestAuthService_Enabled(t *testing.T) {
	t.Parallel()

	svc := service.NewAuthService(config.Auth{
		URL:  "https://sso.vibehub.local/",
		Path: "oauth2/start",
	})

	if !svc.IsEnabled() {
		t.Fatal("IsEnabled() = false, want true")
	}

	unauthReq := httptest.NewRequest(http.MethodGet, "/app", nil)
	if svc.IsAuthenticated(unauthReq) {
		t.Error("IsAuthenticated() = true without credentials, want false")
	}

	headerReq := httptest.NewRequest(http.MethodGet, "/app", nil)
	headerReq.Header.Set("X-Forwarded-User", "student@okan.edu.tr")
	if !svc.IsAuthenticated(headerReq) {
		t.Error("IsAuthenticated() = false with X-Forwarded-User, want true")
	}

	cookieReq := httptest.NewRequest(http.MethodGet, "/app", nil)
	cookieReq.AddCookie(&http.Cookie{
		Name:  service.SessionCookieName,
		Value: "active-session",
	})
	if !svc.IsAuthenticated(cookieReq) {
		t.Error("IsAuthenticated() = false with session cookie, want true")
	}

	wantURL := "https://sso.vibehub.local/oauth2/start?rd=%2Fapp"
	if got := svc.LoginURL("/app"); got != wantURL {
		t.Errorf("LoginURL(/app) = %q, want %q", got, wantURL)
	}
}

func TestSanitizeNext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "valid local path", raw: "/app", want: "/app"},
		{name: "valid path with query", raw: "/chat?lang=en", want: "/chat?lang=en"},
		{name: "empty defaults to root", raw: "", want: "/"},
		{name: "blocks absolute external url", raw: "https://evil.example/phish", want: "/"},
		{name: "blocks protocol-relative url", raw: "//evil.example", want: "/"},
		{name: "blocks backslash bypass", raw: `/\evil.example`, want: "/"},
		{name: "blocks crlf injection", raw: "/app\r\nSet-Cookie: a=b", want: "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := service.SanitizeNext(tt.raw); got != tt.want {
				t.Errorf("SanitizeNext(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}
