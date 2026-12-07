package service

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
)

const (
	// SessionCookieName stores the local SSO session indicator when SSO is active.
	SessionCookieName = "vk_session"
)

// AuthService manages optional VibeHub SSO redirects and session checks.
// When either VK_AUTH_URL or VK_AUTH_PATH is absent, authentication is skipped
// so initial deployments work without external SSO wiring.
type AuthService struct {
	cfg config.Auth
}

// NewAuthService constructs an AuthService from the parsed Auth configuration.
func NewAuthService(cfg config.Auth) *AuthService {
	return &AuthService{cfg: cfg}
}

// IsEnabled reports whether both VK_AUTH_URL and VK_AUTH_PATH are configured.
func (a *AuthService) IsEnabled() bool {
	return a.cfg.IsEnabled()
}

// IsAuthenticated reports whether the incoming request carries an authenticated
// SSO identity header or non-empty session cookie.
func (a *AuthService) IsAuthenticated(r *http.Request) bool {
	if !a.cfg.IsEnabled() {
		return true
	}

	if strings.TrimSpace(r.Header.Get("X-Forwarded-User")) != "" {
		return true
	}
	if strings.TrimSpace(r.Header.Get("X-Auth-Request-User")) != "" {
		return true
	}

	cookie, err := r.Cookie(SessionCookieName)
	return err == nil && strings.TrimSpace(cookie.Value) != ""
}

// LoginURL builds the external SSO login redirect URL using VK_AUTH_URL and
// VK_AUTH_PATH with a sanitized relative return target.
func (a *AuthService) LoginURL(next string) string {
	if !a.cfg.IsEnabled() {
		return "/"
	}

	base := strings.TrimRight(a.cfg.URL, "/")
	path := "/" + strings.TrimLeft(a.cfg.Path, "/")
	safeNext := SanitizeNext(next)

	q := url.Values{}
	q.Set("rd", safeNext)
	return base + path + "?" + q.Encode()
}

// ClearSession expires the local session cookie.
func (a *AuthService) ClearSession(w http.ResponseWriter, r *http.Request) {
	isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	// security: Secure follows the request scheme so plain-HTTP local runs can
	// still expire the cookie; HttpOnly and SameSite=Lax are always set.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecure,
	})
}

// SanitizeNext ensures a redirect target is a safe relative local path,
// preventing open redirects to external origins.
func SanitizeNext(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") {
		return "/"
	}
	if strings.HasPrefix(trimmed, "//") || strings.ContainsAny(trimmed, "\\\r\n") {
		return "/"
	}
	return trimmed
}
