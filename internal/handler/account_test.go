package handler_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/memory"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const accountPassword = "correct horse"

// newAccountHandler returns a handler with built-in accounts over one memory
// store, which also backs the tracker.
func newAccountHandler(t *testing.T) *handler.Handler {
	t.Helper()
	store := memory.New()
	accounts, err := account.NewService(store, account.Options{HashIterations: 1000})
	if err != nil {
		t.Fatalf("account.NewService() error = %v", err)
	}
	return newTestHandler(t, handler.Deps{
		Accounts: service.NewPasswordAuth(accounts, nil),
		Tracker:  tracker.NewService(store),
	})
}

func postForm(t *testing.T, fn http.HandlerFunc, target string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func get(t *testing.T, fn http.HandlerFunc, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	fn(rec, req)
	return rec
}

func signUpForm(name, email, password string) url.Values {
	return url.Values{"name": {name}, "email": {email}, "password": {password}}
}

// accountCookie signs up through the handler and returns the session cookie.
func accountCookie(t *testing.T, h *handler.Handler, email string) *http.Cookie {
	t.Helper()
	rec := postForm(t, h.SignupPost, "/signup", signUpForm("Ada Lovelace", email, accountPassword))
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

func TestHandler_LoginPage(t *testing.T) {
	t.Parallel()

	h := newAccountHandler(t)
	cookie := accountCookie(t, h, "ada@example.edu")

	tests := []struct {
		name         string
		target       string
		cookie       *http.Cookie
		wantStatus   int
		wantLocation string
		wantBody     []string
	}{
		{
			name:       "form keeps an allowlisted next page",
			target:     "/login?next=/tracker&lang=en",
			wantStatus: http.StatusOK,
			wantBody:   []string{`action="/login"`, `name="next" value="/tracker"`, "Sign in", `href="/signup"`},
		},
		{
			name:       "foreign next page becomes home",
			target:     "/login?next=https://evil.example",
			wantStatus: http.StatusOK,
			wantBody:   []string{`name="next" value="/"`},
		},
		{
			name:       "turkish by default",
			target:     "/login",
			wantStatus: http.StatusOK,
			wantBody:   []string{"Giriş yap", "Hesap oluşturun"},
		},
		{
			name:         "signed-in visitor goes on to next",
			target:       "/login?next=/app",
			cookie:       cookie,
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/app",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var cookies []*http.Cookie
			if tt.cookie != nil {
				cookies = append(cookies, tt.cookie)
			}
			rec := get(t, h.Login, tt.target, cookies...)
			if rec.Code != tt.wantStatus {
				t.Fatalf("GET %s = %d, want %d", tt.target, rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
			body := rec.Body.String()
			for _, want := range tt.wantBody {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q", want)
				}
			}
		})
	}
}

func TestHandler_LoginPost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		form         url.Values
		wantStatus   int
		wantLocation string
		wantBody     string
		wantCookie   bool
	}{
		{
			name:         "right password goes to next",
			form:         url.Values{"email": {"ADA@example.edu"}, "password": {accountPassword}, "next": {"/tracker"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/tracker",
			wantCookie:   true,
		},
		{
			name:         "next outside the allowlist goes home",
			form:         url.Values{"email": {"ada@example.edu"}, "password": {accountPassword}, "next": {"//evil.example"}},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
			wantCookie:   true,
		},
		{
			name:       "wrong password",
			form:       url.Values{"email": {"ada@example.edu"}, "password": {"wrong horse"}},
			wantStatus: http.StatusUnauthorized,
			wantBody:   "Wrong email or password.",
		},
		{
			name:       "unknown email gets the same message",
			form:       url.Values{"email": {"bob@example.edu"}, "password": {accountPassword}},
			wantStatus: http.StatusUnauthorized,
			wantBody:   "Wrong email or password.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newAccountHandler(t)
			accountCookie(t, h, "ada@example.edu")

			rec := postForm(t, h.LoginPost, "/login?lang=en", tt.form)
			if rec.Code != tt.wantStatus {
				t.Fatalf("POST /login = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := rec.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body missing %q", tt.wantBody)
			}
			hasCookie := false
			for _, c := range rec.Result().Cookies() {
				hasCookie = hasCookie || (c.Name == service.AccountCookieName && c.Value != "")
			}
			if hasCookie != tt.wantCookie {
				t.Errorf("session cookie set = %v, want %v", hasCookie, tt.wantCookie)
			}
		})
	}
}

func TestHandler_LoginPost_lockout(t *testing.T) {
	t.Parallel()

	h := newAccountHandler(t)
	accountCookie(t, h, "ada@example.edu")

	wrong := url.Values{"email": {"ada@example.edu"}, "password": {"wrong horse"}}
	for range 5 {
		postForm(t, h.LoginPost, "/login", wrong)
	}
	right := url.Values{"email": {"ada@example.edu"}, "password": {accountPassword}}
	rec := postForm(t, h.LoginPost, "/login?lang=en", right)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("POST /login while locked = %d, want 429", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Try again in 15 minutes.") {
		t.Error("locked response does not explain the wait")
	}
}

func TestHandler_SignupGet(t *testing.T) {
	t.Parallel()

	h := newAccountHandler(t)
	cookie := accountCookie(t, h, "ada@example.edu")

	rec := get(t, h.SignupGet, "/signup?lang=en")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /signup = %d, want 200", rec.Code)
	}
	for _, want := range []string{`action="/signup"`, `autocomplete="new-password"`, "Create account", `href="/login"`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("body missing %q", want)
		}
	}

	rec = get(t, h.SignupGet, "/signup", cookie)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/tracker" {
		t.Errorf("GET /signup signed in = %d -> %q, want 303 -> /tracker", rec.Code, rec.Header().Get("Location"))
	}
}

func TestHandler_SignupPost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		form       url.Values
		wantStatus int
		wantBody   []string
	}{
		{
			name:       "short password keeps the typed name and email",
			form:       signUpForm("Grace", "grace@example.edu", "short"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{"Password must be at least 8 characters.", `value="Grace"`, `value="grace@example.edu"`},
		},
		{
			name:       "missing name",
			form:       signUpForm("", "grace@example.edu", accountPassword),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{"Enter your name."},
		},
		{
			name:       "bad email",
			form:       signUpForm("Grace", "grace", accountPassword),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{"Enter a valid email address."},
		},
		{
			name:       "email already registered",
			form:       signUpForm("Ada again", "Ada@Example.edu", accountPassword),
			wantStatus: http.StatusConflict,
			wantBody:   []string{"An account with this email already exists."},
		},
		{
			name:       "markup in the name is escaped",
			form:       signUpForm("<script>alert(1)</script>", "x", accountPassword),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{"&lt;script&gt;alert(1)&lt;/script&gt;"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newAccountHandler(t)
			accountCookie(t, h, "ada@example.edu")

			rec := postForm(t, h.SignupPost, "/signup?lang=en", tt.form)
			if rec.Code != tt.wantStatus {
				t.Fatalf("POST /signup = %d, want %d", rec.Code, tt.wantStatus)
			}
			body := rec.Body.String()
			for _, want := range tt.wantBody {
				if !strings.Contains(body, want) {
					t.Errorf("body missing %q", want)
				}
			}
			if strings.Contains(body, "<script>alert(1)") {
				t.Error("body contains unescaped markup")
			}
			if strings.Contains(body, accountPassword) {
				t.Error("body echoes the password")
			}
		})
	}
}

func TestHandler_AccountRoutesOffWithoutAccounts(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, handler.Deps{})
	tests := []struct {
		name string
		fn   http.HandlerFunc
		post bool
	}{
		{name: "sign-up form", fn: h.SignupGet},
		{name: "sign-up post", fn: h.SignupPost, post: true},
		{name: "sign-in post", fn: h.LoginPost, post: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var rec *httptest.ResponseRecorder
			if tt.post {
				rec = postForm(t, tt.fn, "/x", url.Values{})
			} else {
				rec = get(t, tt.fn, "/x")
			}
			if rec.Code != http.StatusNotFound {
				t.Errorf("status = %d, want 404", rec.Code)
			}
		})
	}
}

func TestHandler_LogoutAccount(t *testing.T) {
	t.Parallel()

	h := newAccountHandler(t)
	cookie := accountCookie(t, h, "ada@example.edu")

	// GET never signs out: another site could trigger it.
	rec := get(t, h.Logout, "/logout", cookie)
	if rec.Code != http.StatusSeeOther || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("GET /logout = %d with cookies %v, want 303 and no cookie change", rec.Code, rec.Result().Cookies())
	}
	if get(t, h.SignupGet, "/signup", cookie).Code != http.StatusSeeOther {
		t.Fatal("session ended by GET /logout")
	}

	rec = postForm(t, h.Logout, "/logout", url.Values{}, cookie)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("POST /logout = %d -> %q, want 303 -> /", rec.Code, rec.Header().Get("Location"))
	}
	if get(t, h.SignupGet, "/signup", cookie).Code != http.StatusOK {
		t.Error("session still valid after POST /logout")
	}
}

func TestHandler_NavShowsSignInState(t *testing.T) {
	t.Parallel()

	h := newAccountHandler(t)
	cookie := accountCookie(t, h, "ada@example.edu")

	out := get(t, h.Home, "/?lang=en").Body.String()
	if !strings.Contains(out, `href="/login"`) || strings.Contains(out, `action="/logout"`) {
		t.Error("signed-out nav should link to /login and have no sign-out form")
	}
	in := get(t, h.Home, "/?lang=en", cookie).Body.String()
	if !strings.Contains(in, `action="/logout"`) || !strings.Contains(in, "Logout") {
		t.Error("signed-in nav should have a POST sign-out form")
	}
}
