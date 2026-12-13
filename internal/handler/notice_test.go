package handler_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/ceesmag/sqs-project/internal/handler"
	"github.com/ceesmag/sqs-project/internal/i18n"
)

const noticeCookieName = "cee_notice"

// noticeFrom returns the notice cookie rec sets, or nil.
func noticeFrom(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == noticeCookieName {
			return cookie
		}
	}
	return nil
}

// getWithNotice loads target carrying a notice cookie with value.
func (e *trackerEnv) getWithNotice(user, target, value string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, target, nil)
	req.Header.Set(testUserHeader, user)
	req.AddCookie(&http.Cookie{Name: noticeCookieName, Value: value})
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

// TestHandler_NoticeRoutes catches a notice whose route was renamed or whose
// text is missing in a language; either would silently show nothing.
func TestHandler_NoticeRoutes(t *testing.T) {
	t.Parallel()

	env := newTrackerEnv(t, headerAuth{})
	placeholder := regexp.MustCompile(`\{[a-z]+\}`)
	for pattern, code := range handler.TrackerNotices() {
		t.Run(pattern, func(t *testing.T) {
			t.Parallel()

			method, path, _ := strings.Cut(pattern, " ")
			target := placeholder.ReplaceAllString(path, "1")
			req := httptest.NewRequestWithContext(t.Context(), method, target, nil)
			if _, got := env.mux.Handler(req); got != pattern {
				t.Errorf("%s matches route %q, want %q", target, got, pattern)
			}
			for _, lang := range []i18n.Lang{i18n.LangTR, i18n.LangEN} {
				if i18n.Get(lang).Tracker.Notices[code] == "" {
					t.Errorf("notice %q has no %s text", code, lang.Code())
				}
			}
		})
	}
}

func TestHandler_NoticeAfterFormPost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		user     string
		path     string
		form     url.Values
		wantCode string // empty when the post must not confirm anything
		wantText string
	}{
		{
			name:     "saved requirement",
			user:     userPM,
			path:     "/requirements/1",
			form:     url.Values{"epic": {"1"}, "title": {"Sign in fast"}, "priority": {"high"}},
			wantCode: "saved",
			wantText: "Changes saved.",
		},
		{
			name:     "archived requirement",
			user:     userPM,
			path:     "/requirements/1/archive",
			wantCode: "archived",
			wantText: "Archived. You can restore it at any time.",
		},
		{
			name:     "added step",
			user:     userQA,
			path:     "/tests/1/steps",
			form:     url.Values{"action": {"Sign out"}},
			wantCode: "step_added",
			wantText: "Step added. You can write the next one.",
		},
		{name: "moved step", user: userQA, path: "/tests/1/steps/1/down"},
		{name: "rejected form", user: userQA, path: "/tests/1/steps", form: url.Values{"action": {""}}},
		{name: "forbidden action", user: userQA, path: "/requirements/1/archive"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			env := newTrackerEnv(t, headerAuth{})
			project := env.seedProject()
			_, signIn := env.seedRequirements(project.ID)
			env.seedTestCase(project.ID, signIn.ID)

			rec := env.post(tt.user, "/tracker/projects/1"+tt.path, tt.form)
			cookie := noticeFrom(rec)
			if tt.wantCode == "" {
				if cookie != nil {
					t.Errorf("post set notice %q, want none", cookie.Value)
				}
				return
			}
			if cookie == nil {
				t.Fatalf("post set no notice; status = %d", rec.Code)
			}
			isGuarded := cookie.HttpOnly && cookie.SameSite == http.SameSiteLaxMode
			if cookie.Value != tt.wantCode || !isGuarded {
				t.Errorf("notice cookie = %+v, want code %q, HttpOnly and SameSite=Lax", cookie, tt.wantCode)
			}

			next, _, _ := strings.Cut(rec.Header().Get("Location"), "#")
			page := env.getWithNotice(tt.user, next+"?lang=en", cookie.Value)
			assertResponse(t, page, http.StatusOK, "", tt.wantText)
			if cleared := noticeFrom(page); cleared == nil || cleared.MaxAge >= 0 {
				t.Errorf("page left the notice cookie in place: %+v", cleared)
			}
		})
	}
}

func TestHandler_NoticeIgnoresUnknownCode(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	env.seedProject()

	rec := env.getWithNotice(userPM, "/tracker/projects/1?lang=en", "your-account-was-closed")
	assertResponse(t, rec, http.StatusOK, "")
	for _, unwanted := range []string{"your-account-was-closed", "data-notice"} {
		if strings.Contains(rec.Body.String(), unwanted) {
			t.Errorf("page shows %q for an unknown notice code", unwanted)
		}
	}
}

// TestHandler_AddStepStaysOpen checks that steps can be entered one after
// another without reopening the form.
func TestHandler_AddStepStaysOpen(t *testing.T) {
	t.Parallel()
	env := newTrackerEnv(t, headerAuth{})
	project := env.seedProject()
	_, signIn := env.seedRequirements(project.ID)
	env.seedTestCase(project.ID, signIn.ID)

	const open = `<details class="disclosure" open data-focus="newstep-action">`
	after := env.getWithNotice(userQA, "/tracker/projects/1/tests/1", "step_added")
	if !strings.Contains(after.Body.String(), open) {
		t.Error("the new step form is closed after adding a step")
	}
	if strings.Contains(env.get(userQA, "/tracker/projects/1/tests/1").Body.String(), open) {
		t.Error("the new step form is open on an ordinary visit")
	}
}
