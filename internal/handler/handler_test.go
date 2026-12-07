package handler_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/config"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/handler"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/service"
	"github.com/okan-ceng/faculty-pcb-showcase/web"
)

type fakeChatClient struct {
	isConfigured bool
	reply        string
	err          error
}

func (f *fakeChatClient) IsConfigured() bool {
	return f.isConfigured
}

func (f *fakeChatClient) Ask(_ context.Context, _ string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.reply, nil
}

type fakeMailSender struct {
	isConfigured bool
	err          error
	got          service.MailMessage
}

func (f *fakeMailSender) IsConfigured() bool {
	return f.isConfigured
}

func (f *fakeMailSender) Send(_ context.Context, msg service.MailMessage) error {
	f.got = msg
	return f.err
}

func newTestHandler(t *testing.T, deps handler.Deps) *handler.Handler {
	t.Helper()

	if deps.Assets == nil {
		deps.Assets = web.Assets
	}
	if deps.Logger == nil {
		deps.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	h, err := handler.New(deps)
	if err != nil {
		t.Fatalf("handler.New() unexpected error = %v", err)
	}
	return h
}

func TestHandler_HealthzAndReadyz(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, handler.Deps{})

	for _, tc := range []struct {
		name string
		fn   http.HandlerFunc
		path string
		want string
	}{
		{name: "healthz returns 200", fn: h.Healthz, path: "/healthz", want: `"ok"`},
		{name: "readyz returns 200", fn: h.Readyz, path: "/readyz", want: `"ready"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			tc.fn(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Body.String(), tc.want) {
				t.Errorf("body = %q, want substring %q", rec.Body.String(), tc.want)
			}
		})
	}
}

func TestHandler_HomeAndLocalization(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, handler.Deps{})

	t.Run("default turkish landing page has required elements and zero cdns", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.Home(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}

		body := rec.Body.String()
		required := []string{
			`lang="tr"`,
			"OKAN ÜNİVERSİTESİ",
			"Bilgisayar Mühendisliği Bölümü",
			i18n.DisclaimerText,
			"/static/img/pcb-hero.svg",
			`id="live-console-output"`,
			`class="brand-seal"`,
			`class="faculty-strip"`,
		}
		for _, fragment := range required {
			if !strings.Contains(body, fragment) {
				t.Errorf("home HTML missing %q", fragment)
			}
		}

		forbiddenCDNs := []string{
			"fonts.googleapis.com",
			"fonts.gstatic.com",
			"cdn.jsdelivr.net",
			"unpkg.com",
			"cdnjs.cloudflare.com",
		}
		for _, cdn := range forbiddenCDNs {
			if strings.Contains(body, cdn) {
				t.Errorf("home HTML must not reference external CDN %q", cdn)
			}
		}
	})

	t.Run("query param switches to english and sets cookie", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/?lang=en", nil)
		rec := httptest.NewRecorder()
		h.Home(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `lang="en"`) || !strings.Contains(body, "Computer Engineering Department") {
			t.Errorf("expected English content, got snippet: %.240s", body)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 || cookies[0].Name != i18n.CookieName || cookies[0].Value != "en" {
			t.Errorf("expected lang=en cookie, got %+v", cookies)
		}
	})

	t.Run("non-root path returns 404", func(t *testing.T) {
		t.Parallel()

		req := httptest.NewRequest(http.MethodGet, "/missing", nil)
		rec := httptest.NewRecorder()
		h.Home(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
		}
	})
}

func TestHandler_Chat(t *testing.T) {
	t.Parallel()

	t.Run("shows ai not configured without crashing when llm unset", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{isConfigured: false},
		})

		req := httptest.NewRequest(http.MethodGet, "/chat", nil)
		rec := httptest.NewRecorder()
		h.ChatGet(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if !strings.Contains(rec.Body.String(), "AI not configured") {
			t.Errorf("expected 'AI not configured' in /chat response")
		}
	})

	t.Run("post renders escaped assistant reply when configured", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{
				isConfigured: true,
				reply:        "Safe reply <script>alert(1)</script>",
			},
		})

		form := url.Values{"prompt": {"Explain Go"}}
		req := httptest.NewRequest(http.MethodPost, "/chat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ChatPost(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Safe reply") {
			t.Errorf("missing assistant reply in response")
		}
		if strings.Contains(body, "<script>alert(1)</script>") {
			t.Errorf("unescaped script tag found in chat response")
		}
	})

	t.Run("post returns 400 on invalid prompt", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{
				isConfigured: true,
				err:          service.ErrInvalidPrompt,
			},
		})

		form := url.Values{"prompt": {""}}
		req := httptest.NewRequest(http.MethodPost, "/chat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ChatPost(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestHandler_Mail(t *testing.T) {
	t.Parallel()

	t.Run("shows disabled contact form when vk_mail unset", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Mail: &fakeMailSender{isConfigured: false},
		})

		req := httptest.NewRequest(http.MethodGet, "/mail?lang=en", nil)
		rec := httptest.NewRecorder()
		h.MailGet(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "disabled") {
			t.Errorf("expected disabled notice in /mail response")
		}
	})

	t.Run("post dispatches valid contact form", func(t *testing.T) {
		t.Parallel()

		fake := &fakeMailSender{isConfigured: true}
		h := newTestHandler(t, handler.Deps{Mail: fake})

		form := url.Values{
			"name":    {"Ada"},
			"email":   {"ada@example.com"},
			"subject": {"Question"},
			"body":    {"Hello department"},
		}
		req := httptest.NewRequest(http.MethodPost, "/mail?lang=en", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.MailPost(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if fake.got.Email != "ada@example.com" {
			t.Errorf("sent email = %q, want %q", fake.got.Email, "ada@example.com")
		}
	})

	t.Run("post does not leak internal smtp errors", func(t *testing.T) {
		t.Parallel()

		fake := &fakeMailSender{
			isConfigured: true,
			err:          errors.New("smtp auth failed for super-secret-password"),
		}
		h := newTestHandler(t, handler.Deps{Mail: fake})

		form := url.Values{
			"name":    {"Ada"},
			"email":   {"ada@example.com"},
			"subject": {"Question"},
			"body":    {"Hello department"},
		}
		req := httptest.NewRequest(http.MethodPost, "/mail?lang=en", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.MailPost(rec, req)

		if rec.Code != http.StatusBadGateway {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadGateway)
		}
		if strings.Contains(rec.Body.String(), "super-secret-password") {
			t.Fatal("internal error details leaked into /mail HTML response")
		}
	})
}

func TestHandler_AppNeverLeaksSecrets(t *testing.T) {
	t.Parallel()

	const (
		dbSecret     = "postgres://admin:DB_SUPER_SECRET_999@db.internal:5432/app"
		redisSecret  = "redis://:REDIS_SUPER_SECRET_888@redis.internal:6379/0"
		rustfsSecret = "RUSTFS_SUPER_SECRET_777"
	)

	env := map[string]string{
		"DATABASE_URL":      dbSecret,
		"REDIS_URL":         redisSecret,
		"RUSTFS_ACCESS_KEY": rustfsSecret,
	}
	environ := []string{
		"DATABASE_URL=" + dbSecret,
		"REDIS_URL=" + redisSecret,
		"RUSTFS_ACCESS_KEY=" + rustfsSecret,
	}

	cfg, err := config.LoadFromEnv(func(k string) string { return env[k] }, environ)
	if err != nil {
		t.Fatalf("config.LoadFromEnv() unexpected error = %v", err)
	}

	h := newTestHandler(t, handler.Deps{
		Components: cfg.Components(),
	})

	req := httptest.NewRequest(http.MethodGet, "/app?lang=en", nil)
	rec := httptest.NewRecorder()
	h.App(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	body := rec.Body.String()
	for _, want := range []string{"DATABASE_URL", "REDIS_URL", "RUSTFS_*", "Configured"} {
		if !strings.Contains(body, want) {
			t.Errorf("/app response missing %q", want)
		}
	}
	for _, secret := range []string{dbSecret, redisSecret, rustfsSecret, "DB_SUPER_SECRET_999", "REDIS_SUPER_SECRET_888"} {
		if strings.Contains(body, secret) {
			t.Fatalf("/app leaked secret value %q into HTML", secret)
		}
	}
}

func TestHandler_LoginAndLogout(t *testing.T) {
	t.Parallel()

	t.Run("login skips auth and redirects home when sso disabled", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Auth: service.NewAuthService(config.Auth{}),
		})

		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		rec := httptest.NewRecorder()
		h.Login(rec, req)

		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Fatalf("got %d -> %q, want 303 -> /", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("login redirects to sso url when enabled and blocks open redirect", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Auth: service.NewAuthService(config.Auth{
				URL:  "https://sso.vibehub.local",
				Path: "/oauth2/start",
			}),
		})

		req := httptest.NewRequest(http.MethodGet, "/login?next=https://evil.example", nil)
		rec := httptest.NewRecorder()
		h.Login(rec, req)

		want := "https://sso.vibehub.local/oauth2/start?rd=%2F"
		if rec.Code != http.StatusFound || rec.Header().Get("Location") != want {
			t.Fatalf("got %d -> %q, want 302 -> %q", rec.Code, rec.Header().Get("Location"), want)
		}
	})

	t.Run("logout clears session cookie", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Auth: service.NewAuthService(config.Auth{
				URL:  "https://sso.vibehub.local",
				Path: "/oauth2/start",
			}),
		})

		req := httptest.NewRequest(http.MethodGet, "/logout", nil)
		rec := httptest.NewRecorder()
		h.Logout(rec, req)

		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
			t.Fatalf("got %d -> %q, want 303 -> /", rec.Code, rec.Header().Get("Location"))
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 || cookies[0].Name != service.SessionCookieName || cookies[0].MaxAge >= 0 {
			t.Errorf("expected expired %s cookie, got %+v", service.SessionCookieName, cookies)
		}
	})
}
