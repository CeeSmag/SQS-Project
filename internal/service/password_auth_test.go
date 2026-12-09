package service_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
)

const testPassword = "correct horse"

func newPasswordAuth(t *testing.T) *service.PasswordAuth {
	t.Helper()
	accounts, err := account.NewService(memory.New(), account.Options{HashIterations: 1000})
	if err != nil {
		t.Fatalf("account.NewService() error = %v", err)
	}
	return service.NewPasswordAuth(accounts, nil)
}

// sessionCookie signs a new account up through p and returns its cookie.
func sessionCookie(t *testing.T, p *service.PasswordAuth, email string) *http.Cookie {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/signup", nil)
	if err := p.SignUp(rec, req, account.SignUpInput{Name: "Ada", Email: email, Password: testPassword}); err != nil {
		t.Fatalf("SignUp() error = %v", err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == service.AccountCookieName {
			return c
		}
	}
	t.Fatal("SignUp() set no session cookie")
	return nil
}

func TestPasswordAuth_SignUp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		proto      string
		wantSecure bool
	}{
		{name: "plain http", proto: "", wantSecure: false},
		{name: "behind https proxy", proto: "https", wantSecure: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newPasswordAuth(t)
			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/signup", nil)
			if tt.proto != "" {
				req.Header.Set("X-Forwarded-Proto", tt.proto)
			}
			if err := p.SignUp(rec, req, account.SignUpInput{Name: "Ada", Email: "ada@example.edu", Password: testPassword}); err != nil {
				t.Fatalf("SignUp() error = %v", err)
			}

			cookies := rec.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("SignUp() set %d cookies, want 1", len(cookies))
			}
			c := cookies[0]
			if c.Name != service.AccountCookieName || c.Value == "" || !c.HttpOnly ||
				c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Secure != tt.wantSecure {
				t.Errorf("cookie = %+v, want HttpOnly, SameSite=Lax, Path=/, Secure=%v", c, tt.wantSecure)
			}
			if c.MaxAge != int(account.SessionLifetime.Seconds()) {
				t.Errorf("cookie MaxAge = %d, want %d", c.MaxAge, int(account.SessionLifetime.Seconds()))
			}
		})
	}
}

func TestPasswordAuth_SignUpError(t *testing.T) {
	t.Parallel()

	p := newPasswordAuth(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/signup", nil)
	err := p.SignUp(rec, req, account.SignUpInput{Name: "Ada", Email: "ada@example.edu", Password: "short"})
	if _, ok := errors.AsType[*account.ValidationError](err); !ok {
		t.Fatalf("SignUp(short password) error = %v, want *ValidationError", err)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("failed SignUp() set a cookie")
	}
}

func TestPasswordAuth_Authenticate(t *testing.T) {
	t.Parallel()

	p := newPasswordAuth(t)
	valid := sessionCookie(t, p, "ada@example.edu")

	tests := []struct {
		name   string
		cookie *http.Cookie
		wantOK bool
	}{
		{name: "valid session", cookie: valid, wantOK: true},
		{name: "no cookie"},
		{name: "forged token", cookie: &http.Cookie{Name: service.AccountCookieName, Value: "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"}},
		{name: "junk value", cookie: &http.Cookie{Name: service.AccountCookieName, Value: "not-a-token"}},
		{name: "wrong cookie name", cookie: &http.Cookie{Name: "other", Value: valid.Value}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker", nil)
			// An identity header must never count: only the cookie does.
			req.Header.Set("X-User-Key", "acct-forged")
			if tt.cookie != nil {
				req.AddCookie(tt.cookie)
			}

			signedIn, ok := p.Authenticate(req)
			if ok != tt.wantOK {
				t.Fatalf("Authenticate() ok = %v, want %v", ok, tt.wantOK)
			}
			if p.IsAuthenticated(req) != tt.wantOK {
				t.Errorf("IsAuthenticated() = %v, want %v", !tt.wantOK, tt.wantOK)
			}
			key, keyOK := p.UserKey(signedIn)
			if keyOK != tt.wantOK || (tt.wantOK && key == "") {
				t.Errorf("UserKey() = %q, %v; want a key: %v", key, keyOK, tt.wantOK)
			}
		})
	}
}

func TestPasswordAuth_LogIn(t *testing.T) {
	t.Parallel()

	p := newPasswordAuth(t)
	sessionCookie(t, p, "ada@example.edu")

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/login", nil)
	if err := p.LogIn(rec, req, "ada@example.edu", "wrong horse"); !errors.Is(err, account.ErrInvalidCredentials) {
		t.Fatalf("LogIn(wrong) error = %v, want ErrInvalidCredentials", err)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Error("failed LogIn() set a cookie")
	}

	rec = httptest.NewRecorder()
	if err := p.LogIn(rec, req, "ada@example.edu", testPassword); err != nil {
		t.Fatalf("LogIn() error = %v", err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != service.AccountCookieName {
		t.Fatalf("LogIn() cookies = %v, want one session cookie", cookies)
	}
}

func TestPasswordAuth_LogOut(t *testing.T) {
	t.Parallel()

	p := newPasswordAuth(t)
	cookie := sessionCookie(t, p, "ada@example.edu")

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/logout", nil)
	req.AddCookie(cookie)
	if err := p.LogOut(rec, req); err != nil {
		t.Fatalf("LogOut() error = %v", err)
	}
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge >= 0 || cleared[0].Value != "" {
		t.Errorf("LogOut() cookies = %v, want the session cookie expired", cleared)
	}

	// The old cookie no longer works, even if the browser kept it.
	again := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/tracker", nil)
	again.AddCookie(cookie)
	if p.IsAuthenticated(again) {
		t.Error("session still valid after LogOut()")
	}

	// Signing out without a cookie is fine and still clears it.
	rec = httptest.NewRecorder()
	if err := p.LogOut(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/logout", nil)); err != nil {
		t.Errorf("LogOut(no cookie) error = %v", err)
	}
	if len(rec.Result().Cookies()) != 1 {
		t.Error("LogOut(no cookie) did not expire the cookie")
	}
}
