package handler

import (
	"net/http"
	"strings"

	"github.com/ceesmag/sqs-project/internal/i18n"
)

const (
	noticeCookie = "cee_notice"
	// noticeMaxAge is in seconds: long enough to survive the redirect, short
	// enough that an unread notice never shows up on an unrelated visit.
	noticeMaxAge = 30

	// noticeStepAdded also reopens the new step form, so steps can be
	// entered one after another.
	noticeStepAdded = "step_added"
)

// noticeView is the one-time confirmation shown after a successful form post.
// The zero value shows nothing.
type noticeView struct {
	Code string
	Text string
}

// IsStepAdded reports whether the page follows a newly added step.
func (n noticeView) IsStepAdded() bool {
	return n.Code == noticeStepAdded
}

// trackerNotices maps a form route to the notice its success redirect
// carries. Moving a step has none: the new order is its own feedback.
func trackerNotices() map[string]string {
	const (
		project = "POST /tracker/projects/{project}"
		epic    = project + "/epics/{epic}"
		req     = project + "/requirements/{requirement}"
		test    = project + "/tests/{test}"
		sprint  = project + "/sprints/{sprint}"
	)
	return map[string]string{
		"POST /tracker/projects":          "project_created",
		project:                           "saved",
		project + "/archive":              "archived",
		project + "/restore":              "restored",
		project + "/members":              "member_added",
		project + "/members/role":         "role_changed",
		project + "/members/remove":       "member_removed",
		project + "/epics":                "epic_created",
		epic:                              "saved",
		epic + "/archive":                 "archived",
		epic + "/restore":                 "restored",
		project + "/requirements":         "requirement_created",
		req:                               "saved",
		req + "/archive":                  "archived",
		req + "/restore":                  "restored",
		project + "/tests":                "test_created",
		test:                              "saved",
		test + "/archive":                 "archived",
		test + "/restore":                 "restored",
		test + "/copy":                    "test_copied",
		test + "/steps":                   noticeStepAdded,
		test + "/steps/{position}":        "saved",
		test + "/runs":                    "run_started",
		project + "/sprints":              "sprint_created",
		sprint:                            "saved",
		sprint + "/start":                 "sprint_started",
		sprint + "/close":                 "sprint_closed",
		sprint + "/requirements":          "sprint_added",
		test + "/steps/{position}/delete": "step_removed",
		sprint + "/requirements/{requirement}/remove": "sprint_removed",
		project + "/runs/{run}/steps/{position}":      "result_saved",
	}
}

// setNotice stores the notice of the matched route in a short-lived cookie
// for the page the redirect leads to.
func setNotice(w http.ResponseWriter, r *http.Request) {
	code, ok := trackerNotices()[r.Pattern]
	if !ok {
		return
	}
	writeNoticeCookie(w, r, code, noticeMaxAge)
}

// takeNotice reads and clears the pending notice. The cookie holds only a
// code, and unknown codes are ignored, so a forged cookie cannot put text on
// the page.
func takeNotice(w http.ResponseWriter, r *http.Request, text i18n.TrackerText) noticeView {
	cookie, err := r.Cookie(noticeCookie)
	if err != nil {
		return noticeView{}
	}
	writeNoticeCookie(w, r, "", -1)

	message, ok := text.Notices[cookie.Value]
	if !ok {
		return noticeView{}
	}
	return noticeView{Code: cookie.Value, Text: message}
}

func writeNoticeCookie(w http.ResponseWriter, r *http.Request, code string, maxAge int) {
	isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	// security: a non-sensitive message code; Secure follows the request
	// scheme so plain-HTTP local runs still show notices.
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // G124: Secure is set whenever the request is HTTPS
		Name:     noticeCookie,
		Value:    code,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isSecure,
	})
}
