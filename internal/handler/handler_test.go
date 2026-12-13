package handler_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ceesmag/sqs-project/internal/config"
	"github.com/ceesmag/sqs-project/internal/handler"
	"github.com/ceesmag/sqs-project/internal/i18n"
	"github.com/ceesmag/sqs-project/internal/service"
	"github.com/ceesmag/sqs-project/internal/store/memory"
	"github.com/ceesmag/sqs-project/internal/theme"
	"github.com/ceesmag/sqs-project/internal/tracker"
	"github.com/ceesmag/sqs-project/web"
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

// TestNew_AssetVersionTracksContent ensures stylesheet URLs change whenever the
// embedded CSS changes, so browsers never pair new HTML with a stale cached
// stylesheet after a deploy.
func TestNew_AssetVersionTracksContent(t *testing.T) {
	t.Parallel()

	cssURL := func(t *testing.T, assets fs.FS) string {
		t.Helper()

		h := newTestHandler(t, handler.Deps{Assets: assets})
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.Dashboard(rec, req)

		_, rest, found := strings.Cut(rec.Body.String(), `href="/static/css/main.css?v=`)
		if !found {
			t.Fatalf("versioned stylesheet link missing from home HTML")
		}
		version, _, _ := strings.Cut(rest, `"`)
		return version
	}

	original := copyFS(t, web.Assets)
	changed := copyFS(t, web.Assets)
	changed["static/css/main.css"].Data = append(changed["static/css/main.css"].Data, []byte("\n/* changed */\n")...)

	first, again, edited := cssURL(t, original), cssURL(t, copyFS(t, web.Assets)), cssURL(t, changed)
	if first == "" || first != again {
		t.Errorf("asset version not stable for identical content: %q vs %q", first, again)
	}
	if first == edited {
		t.Errorf("asset version %q did not change after css content changed", first)
	}
}

func copyFS(t *testing.T, src fs.FS) fstest.MapFS {
	t.Helper()

	out := fstest.MapFS{}
	err := fs.WalkDir(src, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(src, path)
		if err != nil {
			return err
		}
		out[path] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatalf("copying embedded assets: %v", err)
	}
	return out
}

// fakeReady is a scripted ReadinessChecker.
type fakeReady struct{ err error }

func (f fakeReady) Ping(context.Context) error { return f.err }

// TestNew_location checks that tracker pages print times in Deps.Location
// while the machine-readable datetime attributes stay UTC.
func TestNew_location(t *testing.T) {
	t.Parallel()
	istanbul := time.FixedZone("TRT", 3*60*60)
	svc := tracker.NewService(memory.New())
	h := newTestHandler(t, handler.Deps{Tracker: svc, Auth: headerAuth{}, Location: istanbul})
	mux := http.NewServeMux()
	h.RegisterTrackerRoutes(mux)
	env := &trackerEnv{t: t, svc: svc, mux: mux}
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)

	const layout = "2006-01-02 15:04"
	rec := env.get(userPM, fmt.Sprintf("/tracker/projects/%d/requirements/%d", project.ID, signIn.ID))
	assertResponse(t, rec, http.StatusOK, "",
		`datetime="`+signIn.UpdatedAt.UTC().Format(time.RFC3339)+`">`+signIn.UpdatedAt.In(istanbul).Format(layout)+"</time>")
	if utc := ">" + signIn.UpdatedAt.UTC().Format(layout) + "<"; strings.Contains(rec.Body.String(), utc) {
		t.Errorf("body shows the UTC time %q", utc)
	}
}

func TestHandler_HealthzAndReadyz(t *testing.T) {
	t.Parallel()

	healthy := newTestHandler(t, handler.Deps{Ready: fakeReady{}})
	noDeps := newTestHandler(t, handler.Deps{})
	dbDown := newTestHandler(t, handler.Deps{Ready: fakeReady{err: errors.New("dial tcp 10.0.0.5:5432: refused")}})

	for _, tc := range []struct {
		name       string
		fn         http.HandlerFunc
		path       string
		wantStatus int
		want       string
	}{
		{name: "healthz returns 200", fn: noDeps.Healthz, path: "/healthz", wantStatus: http.StatusOK, want: `"ok"`},
		{name: "readyz returns 200 without dependencies", fn: noDeps.Readyz, path: "/readyz", wantStatus: http.StatusOK, want: `"ready"`},
		{name: "readyz returns 200 when database answers", fn: healthy.Readyz, path: "/readyz", wantStatus: http.StatusOK, want: `"ready"`},
		{
			name:       "readyz returns 503 when database is down",
			fn:         dbDown.Readyz,
			path:       "/readyz",
			wantStatus: http.StatusServiceUnavailable,
			want:       `"unavailable"`,
		},
		{name: "healthz stays 200 when database is down", fn: dbDown.Healthz, path: "/healthz", wantStatus: http.StatusOK, want: `"ok"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()
			tc.fn(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			body := rec.Body.String()
			if !strings.Contains(body, tc.want) {
				t.Errorf("body = %q, want substring %q", body, tc.want)
			}
			if strings.Contains(body, "10.0.0.5") {
				t.Errorf("body = %q leaks the dependency error", body)
			}
		})
	}
}

func TestInitials(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "two words", in: "Ayşe Yılmaz", want: "AY"},
		{name: "lowercase and extra spaces", in: "  ali   veli  ", want: "AV"},
		{name: "more than two words", in: "Mehmet Ali Demir", want: "MA"},
		{name: "one word", in: "Zeynep", want: "Z"},
		{name: "turkish first letter", in: "şule çelik", want: "ŞÇ"},
		{name: "empty", in: "", want: "?"},
		{name: "only spaces", in: "   ", want: "?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := handler.Initials(tt.in); got != tt.want {
				t.Errorf("initials(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHandler_Dashboard(t *testing.T) {
	t.Parallel()

	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	ctx := t.Context()
	pm := tracker.Actor{UserKey: userPM}
	qa := tracker.Actor{UserKey: userQA}

	epic, err := env.svc.CreateEpic(ctx, pm, project.ID, tracker.EpicInput{Title: "Accounts", Priority: tracker.PriorityHigh})
	env.must(err)
	req, err := env.svc.CreateRequirement(ctx, pm, project.ID, tracker.RequirementInput{
		EpicID: epic.ID, Title: "Sign in with email", Priority: tracker.PriorityHigh,
	})
	env.must(err)
	tc, err := env.svc.CreateTestCase(ctx, qa, project.ID, tracker.TestCaseInput{Title: "Sign in", RequirementIDs: []int64{req.ID}})
	env.must(err)
	env.must(env.svc.AddStep(ctx, qa, project.ID, tc.ID, tracker.StepInput{Action: "Open the sign-in page"}))
	env.must(env.svc.AddStep(ctx, qa, project.ID, tc.ID, tracker.StepInput{Action: "Submit a wrong password"}))
	sprint, err := env.svc.CreateSprint(ctx, pm, project.ID, tracker.SprintInput{Name: "Sprint 1"})
	env.must(err)
	env.must(env.svc.AddToSprint(ctx, pm, project.ID, sprint.ID, req.ID))
	env.must(env.svc.SetSprintState(ctx, pm, project.ID, sprint.ID, tracker.SprintActive))
	run, err := env.svc.StartRun(ctx, qa, project.ID, tc.ID)
	env.must(err)
	env.must(env.svc.RecordStepResult(ctx, qa, project.ID, run.ID, 1, tracker.StepResult{Outcome: tracker.StepPassed}))
	env.must(env.svc.RecordStepResult(ctx, qa, project.ID, run.ID, 2, tracker.StepResult{Outcome: tracker.StepFailed}))

	tests := []struct {
		name        string
		user        string
		target      string
		wantStatus  int
		contains    []string
		notContains []string
	}{
		{
			name:       "turkish by default with status, members, sprint and next step",
			user:       userPM,
			target:     "/",
			wantStatus: http.StatusOK,
			contains: []string{
				`lang="tr"`, "Projeleriniz", "Düzeltme gerekiyor: 1 gereksinim başarısız", "1 başarısız",
				"3 üye", "Ada (siz)", "Proje Yöneticisi", "Bob", "İş Analisti", "Carol", "QA Analisti",
				"Sprint 1", `href="/tracker/projects/1/sprints/1/board"`,
				"Sırada ne var", "Sign in with email", "Başarısız adım 2: Submit a wrong password",
				`class="progress-failed"`, `href="/tracker/projects/1/requirements?status=failed"`,
				`aria-current="page"`, `href="/tracker/projects/1"`, `action="/logout"`,
				`/static/css/main.css?v=`, `href="/?lang=en"`,
			},
			notContains: []string{"live-console", "console.js"},
		},
		{
			name:       "english via query",
			user:       userQA,
			target:     "/?lang=en",
			wantStatus: http.StatusOK,
			contains: []string{
				`lang="en"`, "Your projects", "1 project. &lt;b&gt;Tracker&lt;/b&gt; needs work.",
				"Needs work: 1 requirement failed", "3 members", "Carol (you)", "What to do next",
				"Failed at step 2: Submit a wrong password",
			},
		},
		{
			// The phone menu needs a way back to the page that does not depend
			// on the browser closing it on a tap outside.
			name:       "the phone menu has a close button",
			user:       userPM,
			target:     "/?lang=en",
			wantStatus: http.StatusOK,
			contains: []string{
				`popovertarget="mobile-menu" popovertargetaction="hide" aria-label="Close menu"`,
			},
		},
		{
			name:        "a user with no projects is invited to create one",
			user:        userOutside,
			target:      "/?lang=en",
			wantStatus:  http.StatusOK,
			contains:    []string{"Create your first project", `href="/tracker?new=1"`},
			notContains: []string{"Sign in with email", "&lt;b&gt;Tracker&lt;/b&gt;"},
		},
		{
			name:       "unknown path is 404",
			user:       userPM,
			target:     "/missing",
			wantStatus: http.StatusNotFound,
		},
		{
			name:       "no session is 401",
			target:     "/",
			wantStatus: http.StatusUnauthorized,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := env.get(tt.user, tt.target)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body: %.300s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			body := rec.Body.String()
			for _, fragment := range tt.contains {
				if !strings.Contains(body, fragment) {
					t.Errorf("dashboard HTML missing %q", fragment)
				}
			}
			for _, fragment := range tt.notContains {
				if strings.Contains(body, fragment) {
					t.Errorf("dashboard HTML must not contain %q", fragment)
				}
			}
			if strings.Contains(strings.ToLower(body), "okan") {
				t.Error("dashboard HTML mentions Okan")
			}
			for _, cdn := range []string{"fonts.googleapis.com", "fonts.gstatic.com", "cdn.jsdelivr.net", "unpkg.com", "cdnjs.cloudflare.com"} {
				if strings.Contains(body, cdn) {
					t.Errorf("dashboard HTML must not reference external CDN %q", cdn)
				}
			}
		})
	}

	t.Run("language query sets the cookie", func(t *testing.T) {
		t.Parallel()

		cookies := env.get(userPM, "/?lang=en").Result().Cookies()
		if len(cookies) == 0 || cookies[0].Name != i18n.CookieName || cookies[0].Value != "en" {
			t.Errorf("expected lang=en cookie, got %+v", cookies)
		}
	})
}

func TestHandler_DashboardNotConfigured(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, handler.Deps{})
	rec := get(t, h.Dashboard, "/?lang=en")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "The tracker isn&#39;t configured.") {
		t.Fatalf("got %d, want 200 with the not-configured note; body: %.300s", rec.Code, rec.Body.String())
	}
}

// TestHandler_ThemeSwitching covers the light/dark switch: no stored choice
// follows the OS, ?theme= sets a cookie, and the cookie persists the choice.
func TestHandler_ThemeSwitching(t *testing.T) {
	t.Parallel()

	h := newTestHandler(t, handler.Deps{})

	tests := []struct {
		name        string
		target      string
		cookieVal   string
		wantCookie  string
		contains    []string
		notContains []string
	}{
		{
			name:   "no choice follows the system preference",
			target: "/",
			contains: []string{
				`<meta name="color-scheme" content="light dark">`,
				`href="/?theme=dark"`,
				`href="/?theme=light"`,
				`class="icon-btn theme-toggle theme-to-dark"`,
			},
			notContains: []string{"data-theme="},
		},
		{
			name:       "query selects dark and sets cookie",
			target:     "/?theme=dark",
			wantCookie: "dark",
			contains: []string{
				`data-theme="dark"`,
				`<meta name="color-scheme" content="dark">`,
			},
		},
		{
			name:       "query selects light and sets cookie",
			target:     "/?theme=light",
			wantCookie: "light",
			contains:   []string{`data-theme="light"`, `<meta name="color-scheme" content="light">`},
		},
		{
			name:      "cookie persists dark",
			target:    "/",
			cookieVal: "dark",
			contains:  []string{`data-theme="dark"`},
		},
		{
			name:        "invalid query is ignored and sets no cookie",
			target:      `/?theme=dark"><script>`,
			notContains: []string{"data-theme=", "<script>"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, http.NoBody)
			if tt.cookieVal != "" {
				req.AddCookie(&http.Cookie{Name: theme.CookieName, Value: tt.cookieVal})
			}
			rec := httptest.NewRecorder()
			h.Dashboard(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			for _, fragment := range tt.contains {
				if !strings.Contains(body, fragment) {
					t.Errorf("home HTML missing %q", fragment)
				}
			}
			for _, fragment := range tt.notContains {
				if strings.Contains(body, fragment) {
					t.Errorf("home HTML must not contain %q", fragment)
				}
			}

			var gotCookie string
			for _, c := range rec.Result().Cookies() {
				if c.Name == theme.CookieName {
					gotCookie = c.Value
				}
			}
			if gotCookie != tt.wantCookie {
				t.Errorf("theme cookie = %q, want %q", gotCookie, tt.wantCookie)
			}
		})
	}
}

func TestHandler_Chat(t *testing.T) {
	t.Parallel()

	t.Run("shows ai not configured without crashing when llm unset", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{isConfigured: false},
		})

		for _, target := range []string{"/chat", "/chat?lang=en"} {
			req := httptest.NewRequest(http.MethodGet, target, nil)
			rec := httptest.NewRecorder()
			h.ChatGet(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", target, rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "AI not configured") {
				t.Errorf("GET %s: expected 'AI not configured'", target)
			}
			// No chips are rendered, so nothing may invite the visitor to pick one.
			for _, unwanted := range []string{"data-suggest", "suggest", "Önerilen", "öneri"} {
				if strings.Contains(body, unwanted) {
					t.Errorf("GET %s: unconfigured chat must not mention suggestions, found %q", target, unwanted)
				}
			}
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

	t.Run("configured get renders suggested prompts", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{isConfigured: true},
		})

		req := httptest.NewRequest(http.MethodGet, "/chat?lang=en", nil)
		rec := httptest.NewRecorder()
		h.ChatGet(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		for _, want := range []string{"data-suggest=", "Or pick a suggested question:", "/static/js/forms.js?v="} {
			if !strings.Contains(body, want) {
				t.Errorf("/chat response missing %q", want)
			}
		}
	})

	t.Run("post echoes user prompt escaped in the conversation", func(t *testing.T) {
		t.Parallel()

		h := newTestHandler(t, handler.Deps{
			Chat: &fakeChatClient{isConfigured: true, reply: "ok"},
		})

		const prompt = `<img src=x onerror=alert(1)>`
		form := url.Values{"prompt": {prompt}}
		req := httptest.NewRequest(http.MethodPost, "/chat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		h.ChatPost(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if strings.Contains(body, prompt) {
			t.Errorf("unescaped user prompt found in chat response")
		}
		if !strings.Contains(body, "&lt;img src=x onerror=alert(1)&gt;") {
			t.Errorf("escaped user prompt bubble missing from chat response")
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
		if strings.Contains(body, "seal.svg") {
			t.Errorf("/mail must not reference the retired seal.svg")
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

	t.Run("post does not leak internal gateway errors", func(t *testing.T) {
		t.Parallel()

		fake := &fakeMailSender{
			isConfigured: true,
			err:          errors.New("mail gateway rejected token super-secret-password"),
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

func TestHandler_AppSummaryCounts(t *testing.T) {
	t.Parallel()

	components := []config.Component{
		{Key: "database", EnvPattern: "DATABASE_URL", IsConfigured: true},
		{Key: "redis", EnvPattern: "REDIS_URL", IsConfigured: false},
		{Key: "rustfs", EnvPattern: "RUSTFS_*", IsConfigured: true},
	}

	tests := []struct {
		name  string
		lang  string
		wants []string
	}{
		{
			name:  "english summary reports configured over total",
			lang:  "en",
			wants: []string{`max="3"`, `value="2"`, "2 / 3", "Components configured", "Presence only"},
		},
		{
			name:  "turkish summary reports configured over total",
			lang:  "tr",
			wants: []string{`max="3"`, `value="2"`, "2 / 3", "Yapılandırılan bileşen", "Yalnızca varlık"},
		},
	}

	h := newTestHandler(t, handler.Deps{Components: components})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/app?lang="+tt.lang, nil)
			rec := httptest.NewRecorder()
			h.App(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			for _, want := range tt.wants {
				if !strings.Contains(body, want) {
					t.Errorf("/app response missing %q", want)
				}
			}
		})
	}
}

func TestHandler_AppShowsTrackerStore(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		storeKind string
		want      string
		wantNot   string
	}{
		{name: "postgres store", storeKind: handler.StorePostgres, want: "PostgreSQL", wantNot: "lost on restart"},
		{name: "memory store warns about restarts", storeKind: handler.StoreMemory, want: "data is lost on restart"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t, handler.Deps{StoreKind: tt.storeKind})
			rec := httptest.NewRecorder()
			h.App(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/app?lang=en", nil))

			body := rec.Body.String()
			if !strings.Contains(body, tt.want) {
				t.Errorf("/app missing %q", tt.want)
			}
			if tt.wantNot != "" && strings.Contains(body, tt.wantNot) {
				t.Errorf("/app unexpectedly contains %q", tt.wantNot)
			}
		})
	}
}

// fakeAuth is a scripted AuthProvider for handler-level login tests.
type fakeAuth struct {
	isEnabled   bool
	userKey     string
	identity    service.Identity
	completeErr error
	gotCode     string
	isCleared   bool
}

func (f *fakeAuth) IsEnabled() bool                    { return f.isEnabled }
func (f *fakeAuth) IsAuthenticated(*http.Request) bool { return f.userKey != "" }
func (f *fakeAuth) UserKey(*http.Request) (string, bool) {
	return f.userKey, f.userKey != ""
}
func (f *fakeAuth) LoginURL(_ *http.Request, next string) string {
	return "https://sso.example/login?next=" + url.QueryEscape(next)
}
func (f *fakeAuth) LogoutURL(*http.Request) string { return "https://sso.example/logout" }
func (f *fakeAuth) CompleteLogin(
	_ context.Context,
	_ http.ResponseWriter,
	_ *http.Request,
	code string,
) (service.Identity, error) {
	f.gotCode = code
	if f.completeErr != nil {
		return service.Identity{}, f.completeErr
	}
	return f.identity, nil
}
func (f *fakeAuth) ClearSession(http.ResponseWriter, *http.Request) { f.isCleared = true }

func TestHandler_Login(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		auth         handler.AuthProvider
		target       string
		wantStatus   int
		wantLocation string
	}{
		{
			name:         "sso disabled redirects home",
			auth:         service.NewAuthService(config.Auth{}, nil),
			target:       "/login?next=/app",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
		},
		{
			name:         "sso enabled redirects to the login page with next",
			auth:         &fakeAuth{isEnabled: true},
			target:       "/login?next=/app",
			wantStatus:   http.StatusFound,
			wantLocation: "https://sso.example/login?next=%2Fapp",
		},
		{
			name:         "external next is reduced to root",
			auth:         &fakeAuth{isEnabled: true},
			target:       "/login?next=https://evil.example",
			wantStatus:   http.StatusFound,
			wantLocation: "https://sso.example/login?next=%2F",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t, handler.Deps{Auth: tt.auth})
			rec := httptest.NewRecorder()
			h.Login(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil))

			if rec.Code != tt.wantStatus || rec.Header().Get("Location") != tt.wantLocation {
				t.Fatalf("got %d -> %q, want %d -> %q", rec.Code, rec.Header().Get("Location"), tt.wantStatus, tt.wantLocation)
			}
		})
	}
}

func TestHandler_AuthCallback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		auth         *fakeAuth
		target       string
		wantStatus   int
		wantLocation string
		wantCode     string
	}{
		{
			name:         "sso disabled redirects home",
			auth:         &fakeAuth{isEnabled: false},
			target:       "/auth/callback?code=abc&next=/app",
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/",
		},
		{
			name:         "valid code resumes at next without the code",
			auth:         &fakeAuth{isEnabled: true},
			target:       "/auth/callback?code=abc&next=/app",
			wantStatus:   http.StatusFound,
			wantLocation: "/app",
			wantCode:     "abc",
		},
		{
			name:         "external next is reduced to root",
			auth:         &fakeAuth{isEnabled: true},
			target:       "/auth/callback?code=abc&next=//evil.example",
			wantStatus:   http.StatusFound,
			wantLocation: "/",
			wantCode:     "abc",
		},
		{
			name:         "rejected code restarts login",
			auth:         &fakeAuth{isEnabled: true, completeErr: fmt.Errorf("%w: status 410", service.ErrLoginRejected)},
			target:       "/auth/callback?code=old&next=/app",
			wantStatus:   http.StatusFound,
			wantLocation: "/login?next=%2Fapp",
			wantCode:     "old",
		},
		{
			name:       "proxy outage answers 502",
			auth:       &fakeAuth{isEnabled: true, completeErr: errors.New("login proxy returned status 503 internal-detail")},
			target:     "/auth/callback?code=abc&next=/app",
			wantStatus: http.StatusBadGateway,
			wantCode:   "abc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t, handler.Deps{Auth: tt.auth})
			rec := httptest.NewRecorder()
			h.AuthCallback(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, nil))

			if rec.Code != tt.wantStatus || rec.Header().Get("Location") != tt.wantLocation {
				t.Fatalf("got %d -> %q, want %d -> %q", rec.Code, rec.Header().Get("Location"), tt.wantStatus, tt.wantLocation)
			}
			if tt.auth.gotCode != tt.wantCode {
				t.Errorf("code passed to CompleteLogin = %q, want %q", tt.auth.gotCode, tt.wantCode)
			}
			if strings.Contains(rec.Body.String(), "internal-detail") {
				t.Error("callback response leaks internal error details")
			}
		})
	}
}

func TestHandler_AuthCallbackRecordsLogin(t *testing.T) {
	t.Parallel()

	svc := tracker.NewService(memory.New())
	auth := &fakeAuth{
		isEnabled: true,
		identity:  service.Identity{UserKey: "idp:ada", Email: "ada@example.edu", Name: "Ada"},
	}
	h := newTestHandler(t, handler.Deps{Auth: auth, Tracker: svc})

	rec := httptest.NewRecorder()
	h.AuthCallback(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/callback?code=abc&next=/tracker", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/tracker" {
		t.Fatalf("got %d -> %q, want 302 -> /tracker", rec.Code, rec.Header().Get("Location"))
	}

	ada := tracker.Actor{UserKey: "idp:ada"}
	project, err := svc.CreateProject(t.Context(), ada, tracker.ProjectInput{Name: "Check"})
	if err != nil {
		t.Fatalf("CreateProject() error = %v", err)
	}
	detail, err := svc.Project(t.Context(), ada, project.ID)
	if err != nil {
		t.Fatalf("Project() error = %v", err)
	}
	if len(detail.Members) != 1 || detail.Members[0].Email != "ada@example.edu" || detail.Members[0].Name != "Ada" {
		t.Errorf("members = %+v, want Ada's recorded email and name", detail.Members)
	}
}

func TestHandler_Logout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		auth         *fakeAuth
		wantLocation string
		wantCleared  bool
	}{
		{name: "sso disabled redirects home", auth: &fakeAuth{isEnabled: false}, wantLocation: "/"},
		{
			name:         "sso enabled clears the session and ends the sso session",
			auth:         &fakeAuth{isEnabled: true},
			wantLocation: "https://sso.example/logout",
			wantCleared:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h := newTestHandler(t, handler.Deps{Auth: tt.auth})
			rec := httptest.NewRecorder()
			h.Logout(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/logout", nil))

			if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != tt.wantLocation {
				t.Fatalf("got %d -> %q, want 303 -> %q", rec.Code, rec.Header().Get("Location"), tt.wantLocation)
			}
			if tt.auth.isCleared != tt.wantCleared {
				t.Errorf("ClearSession called = %v, want %v", tt.auth.isCleared, tt.wantCleared)
			}
		})
	}
}
