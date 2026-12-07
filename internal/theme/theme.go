// Package theme resolves the visitor's color-scheme preference (light or
// dark) from a query parameter or cookie. When neither is set the site
// follows the operating system's prefers-color-scheme setting, so the
// server only renders an explicit theme after the visitor has chosen one.
package theme

import (
	"net/http"
	"strings"
)

const (
	// CookieName is the HTTP cookie key used to persist the chosen theme.
	CookieName = "theme"
	// QueryParam is the URL query parameter used to switch themes.
	QueryParam = "theme"
)

// Mode identifies a color scheme. Zero is ModeUnknown, which means "no
// explicit choice": the page then follows the system preference.
type Mode int

const (
	// ModeUnknown represents an unset or unrecognized theme value.
	ModeUnknown Mode = iota
	// ModeLight forces the light color scheme.
	ModeLight
	// ModeDark forces the dark color scheme.
	ModeDark
)

// Code returns "light" or "dark", or an empty string for ModeUnknown so
// templates can omit the data-theme attribute entirely.
func (m Mode) Code() string {
	switch m {
	case ModeLight:
		return "light"
	case ModeDark:
		return "dark"
	default:
		return ""
	}
}

// Parse converts a theme code into a Mode. Unknown values return ModeUnknown.
func Parse(raw string) Mode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "light":
		return ModeLight
	case "dark":
		return ModeDark
	default:
		return ModeUnknown
	}
}

// Resolve determines the requested theme from the query parameter first,
// then the theme cookie. It returns ModeUnknown when neither holds a valid
// value. The boolean reports whether the mode came from the query parameter
// so the caller can persist it in a cookie.
func Resolve(r *http.Request) (Mode, bool) {
	if q := Parse(r.URL.Query().Get(QueryParam)); q != ModeUnknown {
		return q, true
	}

	if cookie, err := r.Cookie(CookieName); err == nil {
		return Parse(cookie.Value), false
	}

	return ModeUnknown, false
}

// SetCookie persists the chosen theme in a SameSite=Lax HTTP cookie. It
// ignores ModeUnknown so an invalid query never overwrites a valid choice.
func SetCookie(w http.ResponseWriter, r *http.Request, mode Mode) {
	if mode == ModeUnknown {
		return
	}

	isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	// security: a non-sensitive preference; Secure follows the request scheme
	// so plain-HTTP local runs still persist it.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     CookieName,
		Value:    mode.Code(),
		Path:     "/",
		MaxAge:   60 * 60 * 24 * 365,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecure,
	})
}
