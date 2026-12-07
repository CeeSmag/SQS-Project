package theme_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/theme"
)

func TestMode_Code(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mode theme.Mode
		want string
	}{
		{name: "light", mode: theme.ModeLight, want: "light"},
		{name: "dark", mode: theme.ModeDark, want: "dark"},
		{name: "unknown renders empty", mode: theme.ModeUnknown, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.mode.Code(); got != tt.want {
				t.Errorf("Code() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want theme.Mode
	}{
		{name: "light lowercase", raw: "light", want: theme.ModeLight},
		{name: "dark uppercase with spaces", raw: " DARK ", want: theme.ModeDark},
		{name: "unsupported value", raw: "sepia", want: theme.ModeUnknown},
		{name: "markup is rejected", raw: `dark"><script>`, want: theme.ModeUnknown},
		{name: "empty string", raw: "", want: theme.ModeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := theme.Parse(tt.raw); got != tt.want {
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
		wantMode      theme.Mode
		wantFromQuery bool
	}{
		{
			name:     "follows the system when unset",
			target:   "/",
			wantMode: theme.ModeUnknown,
		},
		{
			name:          "query param selects dark",
			target:        "/?theme=dark",
			wantMode:      theme.ModeDark,
			wantFromQuery: true,
		},
		{
			name:          "query param overrides cookie",
			target:        "/?theme=light",
			cookieVal:     "dark",
			wantMode:      theme.ModeLight,
			wantFromQuery: true,
		},
		{
			name:      "cookie persists choice",
			target:    "/chat",
			cookieVal: "dark",
			wantMode:  theme.ModeDark,
		},
		{
			name:      "invalid query falls back to cookie",
			target:    "/?theme=sepia",
			cookieVal: "light",
			wantMode:  theme.ModeLight,
		},
		{
			name:      "invalid cookie follows the system",
			target:    "/",
			cookieVal: "sepia",
			wantMode:  theme.ModeUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, http.NoBody)
			if tt.cookieVal != "" {
				req.AddCookie(&http.Cookie{Name: theme.CookieName, Value: tt.cookieVal})
			}

			gotMode, gotFromQuery := theme.Resolve(req)
			if gotMode != tt.wantMode || gotFromQuery != tt.wantFromQuery {
				t.Errorf("Resolve() = (%v, %v), want (%v, %v)", gotMode, gotFromQuery, tt.wantMode, tt.wantFromQuery)
			}
		})
	}
}

func TestSetCookie(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		mode       theme.Mode
		forwarded  string
		wantCookie bool
		wantSecure bool
	}{
		{name: "dark over plain http", mode: theme.ModeDark, wantCookie: true},
		{name: "light behind https proxy", mode: theme.ModeLight, forwarded: "https", wantCookie: true, wantSecure: true},
		{name: "unknown writes nothing", mode: theme.ModeUnknown},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
			if tt.forwarded != "" {
				req.Header.Set("X-Forwarded-Proto", tt.forwarded)
			}
			rec := httptest.NewRecorder()
			theme.SetCookie(rec, req, tt.mode)

			cookies := rec.Result().Cookies()
			if !tt.wantCookie {
				if len(cookies) != 0 {
					t.Fatalf("got %d cookies, want none", len(cookies))
				}
				return
			}
			if len(cookies) != 1 {
				t.Fatalf("got %d cookies, want 1", len(cookies))
			}
			c := cookies[0]
			if c.Name != theme.CookieName || c.Value != tt.mode.Code() {
				t.Errorf("cookie = %s=%s, want %s=%s", c.Name, c.Value, theme.CookieName, tt.mode.Code())
			}
			if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
				t.Errorf("cookie attributes = HttpOnly:%v SameSite:%v Path:%q", c.HttpOnly, c.SameSite, c.Path)
			}
			if c.Secure != tt.wantSecure {
				t.Errorf("Secure = %v, want %v", c.Secure, tt.wantSecure)
			}
		})
	}
}
