package i18n_test

import (
	"testing"

	"github.com/ceesmag/sqs-project/internal/i18n"
)

func TestDashboardText_Summary(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		total   int
		failing []string
		want    string
	}{
		{name: "one healthy project", total: 1, want: "1 project. No requirement has failed."},
		{name: "one of two failing", total: 2, failing: []string{"Library app"}, want: "2 projects. Library app needs work."},
		{name: "several failing", total: 3, failing: []string{"A", "B"}, want: "3 projects. 2 need work."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Get(i18n.LangEN).Dashboard.Summary(tt.total, tt.failing); got != tt.want {
				t.Errorf("Summary() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDashboardText_Headline(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                      string
		verified, failed, waiting int
		want                      string
	}{
		{name: "a failure comes first", verified: 1, failed: 1, waiting: 1, want: "Needs work: 1 requirement failed"},
		{name: "several failures", failed: 2, want: "Needs work: 2 requirements failed"},
		{name: "waiting", verified: 1, waiting: 2, want: "In progress: 2 waiting for tests"},
		{name: "all verified", verified: 3, want: "Done: every requirement is verified"},
		{name: "nothing yet", want: "Not started: no requirements yet"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Get(i18n.LangEN).Dashboard.Headline(tt.verified, tt.failed, tt.waiting); got != tt.want {
				t.Errorf("Headline() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDashboardText_MoreSteps(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		lang i18n.Lang
		n    int
		want string
	}{
		{name: "one in english", lang: i18n.LangEN, n: 1, want: "1 more requirement"},
		{name: "several in english", lang: i18n.LangEN, n: 2, want: "2 more requirements"},
		{name: "one in turkish", lang: i18n.LangTR, n: 1, want: "1 gereksinim daha"},
		{name: "several in turkish", lang: i18n.LangTR, n: 2, want: "2 gereksinim daha"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Get(tt.lang).Dashboard.MoreSteps(tt.n); got != tt.want {
				t.Errorf("MoreSteps(%d) = %q, want %q", tt.n, got, tt.want)
			}
		})
	}
}

// TestNextStepTexts makes sure every kind of next step is worded in both
// languages.
func TestNextStepTexts(t *testing.T) {
	t.Parallel()
	for _, lang := range []i18n.Lang{i18n.LangTR, i18n.LangEN} {
		text := i18n.Get(lang).Dashboard
		for _, kind := range []string{"failed", "write_test", "run_test", "finish_run"} {
			if text.NextNotes[kind] == "" || text.NextActions[kind] == "" {
				t.Errorf("lang %v has no text for next step %q", lang, kind)
			}
		}
		for _, status := range []string{"verified", "failed", "waiting"} {
			if text.CountNames[status] == "" {
				t.Errorf("lang %v has no count name for %q", lang, status)
			}
		}
	}
}
