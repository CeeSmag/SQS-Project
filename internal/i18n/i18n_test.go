package i18n_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
)

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want i18n.Lang
	}{
		{name: "turkish lowercase", raw: "tr", want: i18n.LangTR},
		{name: "english uppercase with spaces", raw: " EN ", want: i18n.LangEN},
		{name: "unsupported code", raw: "de", want: i18n.LangUnknown},
		{name: "empty string", raw: "", want: i18n.LangUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Parse(tt.raw); got != tt.want {
				t.Errorf("Parse(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		target        string
		cookieVal     string
		wantLang      i18n.Lang
		wantFromQuery bool
	}{
		{
			name:          "defaults to turkish when unset",
			target:        "/",
			wantLang:      i18n.LangTR,
			wantFromQuery: false,
		},
		{
			name:          "query param switches to english",
			target:        "/?lang=en",
			wantLang:      i18n.LangEN,
			wantFromQuery: true,
		},
		{
			name:          "query param overrides cookie",
			target:        "/?lang=tr",
			cookieVal:     "en",
			wantLang:      i18n.LangTR,
			wantFromQuery: true,
		},
		{
			name:          "cookie persists english selection",
			target:        "/app",
			cookieVal:     "en",
			wantLang:      i18n.LangEN,
			wantFromQuery: false,
		},
		{
			name:          "invalid query param falls back to cookie",
			target:        "/?lang=fr",
			cookieVal:     "en",
			wantLang:      i18n.LangEN,
			wantFromQuery: false,
		},
		{
			name:          "invalid query and cookie fall back to turkish",
			target:        "/?lang=invalid",
			cookieVal:     "bad",
			wantLang:      i18n.LangTR,
			wantFromQuery: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tt.target, nil)
			if tt.cookieVal != "" {
				req.AddCookie(&http.Cookie{
					Name:  i18n.CookieName,
					Value: tt.cookieVal,
				})
			}

			gotLang, gotFromQuery := i18n.Resolve(req)
			if gotLang != tt.wantLang {
				t.Errorf("Resolve() lang = %v, want %v", gotLang, tt.wantLang)
			}
			if gotFromQuery != tt.wantFromQuery {
				t.Errorf("Resolve() fromQuery = %v, want %v", gotFromQuery, tt.wantFromQuery)
			}
		})
	}
}

func TestSetCookie(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/?lang=en", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()

	i18n.SetCookie(rec, req, i18n.LangEN)

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != i18n.CookieName || c.Value != "en" {
		t.Errorf("cookie = %s=%s, want %s=en", c.Name, c.Value, i18n.CookieName)
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie security attributes = HttpOnly:%v Secure:%v SameSite:%v", c.HttpOnly, c.Secure, c.SameSite)
	}
}

func TestGet(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.LangUnknown, i18n.LangTR, i18n.LangEN} {
		bundle := i18n.Get(lang)
		if bundle.FooterDisclaimer != i18n.DisclaimerText {
			t.Errorf("lang %v FooterDisclaimer = %q, want %q", lang, bundle.FooterDisclaimer, i18n.DisclaimerText)
		}
		if bundle.ChatNotConfigured != "AI not configured" {
			t.Errorf("lang %v ChatNotConfigured = %q, want %q", lang, bundle.ChatNotConfigured, "AI not configured")
		}
		if len(bundle.ConsoleLines) == 0 {
			t.Errorf("lang %v ConsoleLines is empty", lang)
		}
	}
}
