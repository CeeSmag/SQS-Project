package service_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
)

const testUserKey = "idp-1:alice"

// testSessionSecret is built at run time rather than written as a literal so
// source credential scanners do not mistake the fixture for a real key.
var testSessionSecret = strings.Repeat("s", config.MinSessionSecretBytes)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// proxyCall records what the fake login proxy received.
type proxyCall struct {
	mu          sync.Mutex
	method      string
	path        string
	contentType string
	code        string
	calls       int
}

// fakeProxy answers every token request with status and body, without network I/O.
func fakeProxy(status int, body string, rec *proxyCall) *http.Client {
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if rec != nil {
			raw, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			form, err := url.ParseQuery(string(raw))
			if err != nil {
				return nil, err
			}
			rec.mu.Lock()
			rec.method = r.Method
			rec.path = r.URL.Path
			rec.contentType = r.Header.Get("Content-Type")
			rec.code = form.Get("code")
			rec.calls++
			rec.mu.Unlock()
		}
		return &http.Response{
			StatusCode: status,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    r,
		}, nil
	})}
}

func enabledAuthConfig() config.Auth {
	return config.Auth{
		URL:           "https://vibehub.example",
		Path:          "proj-1/web",
		AppURL:        "https://app.example",
		SessionSecret: testSessionSecret,
	}
}

// loginAs runs a successful callback exchange and returns the session cookie.
func loginAs(t *testing.T, svc *service.AuthService) *http.Cookie {
	t.Helper()

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, service.CallbackPath+"?code=abc", nil)
	if _, err := svc.CompleteLogin(t.Context(), rec, req, "abc"); err != nil {
		t.Fatalf("CompleteLogin() unexpected error = %v", err)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == service.SessionCookieName {
			return c
		}
	}
	t.Fatalf("CompleteLogin() set no %s cookie", service.SessionCookieName)
	return nil
}

func requestWithCookie(t *testing.T, c *http.Cookie) *http.Request {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/app", nil)
	if c != nil {
		req.AddCookie(c)
	}
	return req
}

func TestNewAuthService_EphemeralKeyWithoutSecret(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		secret        string
		wantEphemeral bool
	}{
		{name: "no secret uses a random per-process key", secret: "", wantEphemeral: true},
		{name: "configured secret is used", secret: testSessionSecret, wantEphemeral: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := enabledAuthConfig()
			cfg.SessionSecret = tt.secret
			if got := service.NewAuthService(cfg, nil).UsesEphemeralKey(); got != tt.wantEphemeral {
				t.Errorf("UsesEphemeralKey() = %v, want %v", got, tt.wantEphemeral)
			}
		})
	}
}

func TestAuthService_DisabledByDefault(t *testing.T) {
	t.Parallel()

	svc := service.NewAuthService(config.Auth{}, nil)
	if svc.IsEnabled() {
		t.Fatal("IsEnabled() = true, want false")
	}

	req := requestWithCookie(t, nil)
	if !svc.IsAuthenticated(req) {
		t.Error("IsAuthenticated() = false when auth is disabled, want true")
	}
	if got := svc.LoginURL(req, "/app"); got != "/" {
		t.Errorf("LoginURL() = %q, want %q", got, "/")
	}
	if got := svc.LogoutURL(req); got != "/" {
		t.Errorf("LogoutURL() = %q, want %q", got, "/")
	}
	if key, ok := svc.UserKey(req); ok || key != "" {
		t.Errorf("UserKey() = %q, %v; want no user when auth is disabled", key, ok)
	}
}

func TestAuthService_IsAuthenticated(t *testing.T) {
	t.Parallel()

	issuer := service.NewAuthService(enabledAuthConfig(), fakeProxy(http.StatusOK, `{"user_key":"`+testUserKey+`"}`, nil))
	valid := loginAs(t, issuer)

	otherCfg := enabledAuthConfig()
	otherCfg.SessionSecret = "ffffffffffffffffffffffffffffffff"
	foreign := loginAs(t, service.NewAuthService(otherCfg, fakeProxy(http.StatusOK, `{"user_key":"`+testUserKey+`"}`, nil)))

	payload, sig, _ := strings.Cut(valid.Value, ".")
	tampered := &http.Cookie{Name: service.SessionCookieName, Value: payload + "x." + sig}

	tests := []struct {
		name   string
		cookie *http.Cookie
		header map[string]string
		want   bool
	}{
		{name: "no cookie is rejected", want: false},
		{
			name:   "arbitrary cookie value is rejected",
			cookie: &http.Cookie{Name: service.SessionCookieName, Value: "active-session"},
			want:   false,
		},
		{
			name:   "forwarded user header is not trusted",
			header: map[string]string{"X-Forwarded-User": "student@okan.edu.tr", "X-Auth-Request-User": "student"},
			want:   false,
		},
		{name: "tampered payload is rejected", cookie: tampered, want: false},
		{name: "cookie signed with another secret is rejected", cookie: foreign, want: false},
		{name: "cookie from this service is accepted", cookie: valid, want: true},
	}

	// A second instance with the same SESSION_SECRET stands in for another replica.
	replica := service.NewAuthService(enabledAuthConfig(), nil)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := requestWithCookie(t, tt.cookie)
			for k, v := range tt.header {
				req.Header.Set(k, v)
			}
			if got := replica.IsAuthenticated(req); got != tt.want {
				t.Errorf("IsAuthenticated() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAuthService_SessionExpires(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		svc := service.NewAuthService(enabledAuthConfig(), fakeProxy(http.StatusOK, `{"user_key":"`+testUserKey+`"}`, nil))
		cookie := loginAs(t, svc)

		if cookie.MaxAge != int(service.SessionLifetime.Seconds()) {
			t.Errorf("cookie MaxAge = %d, want %d", cookie.MaxAge, int(service.SessionLifetime.Seconds()))
		}
		if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
			t.Errorf("cookie HttpOnly=%v SameSite=%v, want true and Lax", cookie.HttpOnly, cookie.SameSite)
		}
		if !svc.IsAuthenticated(requestWithCookie(t, cookie)) {
			t.Fatal("fresh session rejected")
		}

		time.Sleep(service.SessionLifetime - time.Second)
		if !svc.IsAuthenticated(requestWithCookie(t, cookie)) {
			t.Error("session rejected one second before expiry")
		}

		time.Sleep(time.Second)
		if svc.IsAuthenticated(requestWithCookie(t, cookie)) {
			t.Error("session accepted after SessionLifetime")
		}
	})
}

func TestAuthService_UserKey(t *testing.T) {
	t.Parallel()

	issuer := service.NewAuthService(enabledAuthConfig(), fakeProxy(http.StatusOK, `{"user_key":"`+testUserKey+`"}`, nil))
	valid := loginAs(t, issuer)
	payload, sig, _ := strings.Cut(valid.Value, ".")

	tests := []struct {
		name    string
		cookie  *http.Cookie
		wantKey string
		wantOK  bool
	}{
		{name: "valid session returns its user", cookie: valid, wantKey: testUserKey, wantOK: true},
		{name: "no cookie returns no user"},
		{name: "tampered cookie returns no user", cookie: &http.Cookie{Name: service.SessionCookieName, Value: payload + "x." + sig}},
	}

	replica := service.NewAuthService(enabledAuthConfig(), nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			key, ok := replica.UserKey(requestWithCookie(t, tt.cookie))
			if key != tt.wantKey || ok != tt.wantOK {
				t.Errorf("UserKey() = %q, %v; want %q, %v", key, ok, tt.wantKey, tt.wantOK)
			}
		})
	}
}

func TestAuthService_LoginURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		appURL       string
		forwardProto string
		next         string
		wantReturnTo string
	}{
		{
			name:         "uses VK_APP_URL and keeps an allowed page route",
			appURL:       "https://app.example",
			next:         "/chat?lang=en",
			wantReturnTo: "https://app.example/auth/callback?next=%2Fchat",
		},
		{
			name:         "blocks external next target",
			appURL:       "https://app.example",
			next:         "https://evil.example/phish",
			wantReturnTo: "https://app.example/auth/callback?next=%2F",
		},
		{
			name:         "falls back to request origin without VK_APP_URL",
			forwardProto: "https",
			next:         "/app",
			wantReturnTo: "https://showcase.internal/auth/callback?next=%2Fapp",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := enabledAuthConfig()
			cfg.AppURL = tt.appURL
			svc := service.NewAuthService(cfg, nil)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "http://showcase.internal/login", nil)
			if tt.forwardProto != "" {
				req.Header.Set("X-Forwarded-Proto", tt.forwardProto)
			}

			got, err := url.Parse(svc.LoginURL(req, tt.next))
			if err != nil {
				t.Fatalf("LoginURL() is not a URL: %v", err)
			}
			if base := got.Scheme + "://" + got.Host + got.Path; base != "https://vibehub.example/auth/proj-1/web/login" {
				t.Errorf("login base = %q, want %q", base, "https://vibehub.example/auth/proj-1/web/login")
			}
			if rt := got.Query().Get("return_to"); rt != tt.wantReturnTo {
				t.Errorf("return_to = %q, want %q", rt, tt.wantReturnTo)
			}
		})
	}
}

func TestAuthService_LogoutURL(t *testing.T) {
	t.Parallel()

	svc := service.NewAuthService(enabledAuthConfig(), nil)
	want := "https://vibehub.example/auth/proj-1/web/logout?return_to=https%3A%2F%2Fapp.example%2F"
	if got := svc.LogoutURL(requestWithCookie(t, nil)); got != want {
		t.Errorf("LogoutURL() = %q, want %q", got, want)
	}
}

func TestAuthService_CompleteLogin(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		code        string
		status      int
		body        string
		wantErr     error
		wantAnyErr  bool
		wantSession bool
		wantCalls   int
		wantUser    service.Identity
	}{
		{
			name:        "valid code creates a session",
			code:        "abc",
			status:      http.StatusOK,
			body:        `{"user_key":"` + testUserKey + `","email":"alice@example.com","name":"Alice"}`,
			wantSession: true,
			wantCalls:   1,
			wantUser:    service.Identity{UserKey: testUserKey, Email: "alice@example.com", Name: "Alice"},
		},
		{
			name:      "missing user_key creates no session",
			code:      "abc",
			status:    http.StatusOK,
			body:      `{"email":"alice@example.com"}`,
			wantErr:   service.ErrLoginRejected,
			wantCalls: 1,
		},
		{
			name:      "reused code is rejected",
			code:      "abc",
			status:    http.StatusBadRequest,
			body:      `{"error":{"code":"CODE_ALREADY_USED"}}`,
			wantErr:   service.ErrLoginRejected,
			wantCalls: 1,
		},
		{
			name:      "expired login is rejected",
			code:      "abc",
			status:    http.StatusGone,
			body:      `{"error":{"code":"SESSION_EXPIRED"}}`,
			wantErr:   service.ErrLoginRejected,
			wantCalls: 1,
		},
		{
			name:       "proxy outage is an error but not a rejection",
			code:       "abc",
			status:     http.StatusBadGateway,
			wantAnyErr: true,
			wantCalls:  1,
		},
		{
			name:      "empty code never reaches the proxy",
			code:      "  ",
			status:    http.StatusOK,
			body:      `{"user_key":"` + testUserKey + `"}`,
			wantErr:   service.ErrLoginRejected,
			wantCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calls := &proxyCall{}
			svc := service.NewAuthService(enabledAuthConfig(), fakeProxy(tt.status, tt.body, calls))

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, service.CallbackPath, nil)
			identity, err := svc.CompleteLogin(t.Context(), rec, req, tt.code)
			if identity != tt.wantUser {
				t.Errorf("CompleteLogin() identity = %+v, want %+v", identity, tt.wantUser)
			}

			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("CompleteLogin() error = %v, want %v", err, tt.wantErr)
				}
			case tt.wantAnyErr:
				if err == nil || errors.Is(err, service.ErrLoginRejected) {
					t.Fatalf("CompleteLogin() error = %v, want a non-rejection error", err)
				}
			case err != nil:
				t.Fatalf("CompleteLogin() unexpected error = %v", err)
			}

			hasSession := false
			for _, c := range rec.Result().Cookies() {
				if c.Name == service.SessionCookieName && c.Value != "" {
					hasSession = svc.IsAuthenticated(requestWithCookie(t, c))
				}
			}
			if hasSession != tt.wantSession {
				t.Errorf("valid session created = %v, want %v", hasSession, tt.wantSession)
			}

			calls.mu.Lock()
			defer calls.mu.Unlock()
			if calls.calls != tt.wantCalls {
				t.Fatalf("token endpoint calls = %d, want %d", calls.calls, tt.wantCalls)
			}
			if tt.wantCalls == 0 {
				return
			}
			if calls.method != http.MethodPost || calls.path != "/auth/proj-1/web/token" {
				t.Errorf("token request = %s %s, want POST /auth/proj-1/web/token", calls.method, calls.path)
			}
			if calls.contentType != "application/x-www-form-urlencoded" || calls.code != tt.code {
				t.Errorf("token request content-type=%q code=%q, want form-encoded code %q", calls.contentType, calls.code, tt.code)
			}
		})
	}
}

func TestSanitizeNext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want string
	}{
		{name: "root stays root", raw: "/", want: "/"},
		{name: "allows chat page", raw: "/chat", want: "/chat"},
		{name: "allows mail page", raw: "/mail", want: "/mail"},
		{name: "allows app page", raw: "/app", want: "/app"},
		{name: "allows tracker page", raw: "/tracker", want: "/tracker"},
		{name: "tracker subpage returns to root", raw: "/tracker/projects/7", want: "/"},
		{name: "drops query string", raw: "/chat?lang=en", want: "/chat"},
		{name: "trims surrounding spaces", raw: "  /app  ", want: "/app"},
		{name: "empty defaults to root", raw: "", want: "/"},
		{name: "unknown local path defaults to root", raw: "/admin", want: "/"},
		{name: "trailing slash is not a route", raw: "/chat/", want: "/"},
		{name: "routes are case sensitive", raw: "/CHAT", want: "/"},
		{name: "blocks absolute external url", raw: "https://evil.example/phish", want: "/"},
		{name: "blocks protocol-relative url", raw: "//evil.example", want: "/"},
		{name: "blocks backslash bypass", raw: `/\evil.example`, want: "/"},
		{name: "blocks crlf injection", raw: "/app\r\nSet-Cookie: a=b", want: "/"},
		{name: "blocks tab that browsers would strip into //", raw: "/\t/evil.example", want: "/"},
		{name: "blocks null byte", raw: "/app\x00", want: "/"},
		{name: "blocks percent-encoded path", raw: "/%61pp", want: "/"},
		{name: "blocks allowed route as a prefix", raw: "/chat/../../evil", want: "/"},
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
