package handler

import (
	"cmp"
	"fmt"
	"net/http"

	"github.com/ceesmag/sqs-project/internal/i18n"
	"github.com/ceesmag/sqs-project/internal/tracker"
)

const (
	// progressWidth is the SVG view-box width of a progress bar.
	progressWidth = 100

	// The home page shows only the start of long lists; the project pages
	// have the rest.
	homeMemberLimit   = 5
	homeStepLimit     = 3
	overviewStepLimit = 6
)

type dashboardView struct {
	baseView
	IsConfigured bool
	// Summary is the one-line state of all projects.
	Summary  string
	Projects []briefView
}

// briefView is a project summary as the home page and the project overview
// show it: what it is, how it stands, who works on it and what comes next.
type briefView struct {
	tracker.Project
	StatusCode string
	Headline   string
	Counts     []statusCount
	Bars       []progressBar
	// MemberTotal is the size of the team; Members may be cut short.
	MemberTotal   string
	Members       []memberRow
	MembersHidden string
	Sprint        *tracker.Sprint
	Steps         []nextStepRow
	StepsHidden   string
	// NoSteps explains an empty Steps list.
	NoSteps string
}

// briefPart is what the shared summary templates need: the texts and the
// project they describe.
type briefPart struct {
	T     i18n.Bundle
	Brief briefView
}

func newBriefPart(t i18n.Bundle, brief briefView) briefPart {
	return briefPart{T: t, Brief: brief}
}

// statusCount is how many active requirements have a status.
type statusCount struct {
	Code  string
	Count int
	Label string
}

// progressBar is one coloured segment of a progress bar, in view-box units.
type progressBar struct {
	StatusCode string
	X          int
	Width      int
}

// memberRow is one person on a project.
type memberRow struct {
	Key      string
	Name     string
	Email    string
	Initials string
	RoleCode string
	IsYou    bool
}

// nextStepRow is one open requirement, what it waits for and the link that
// deals with it.
type nextStepRow struct {
	Href   string
	Code   string
	Title  string
	Note   string
	Action tabLink // empty when the actor's role cannot do it
}

// Dashboard renders CEE Tracker's home at "/": one summary per active project
// of the user, failing projects first. Signed-out visitors never get here;
// the auth middleware sends them to /login.
func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	lang, _ := i18n.Resolve(r)
	t := i18n.Get(lang)
	if h.tracker == nil {
		h.render(w, r, http.StatusOK, "dashboard.html", dashboardView{
			baseView: h.resolveBaseView(w, r, "/", t.NavHome),
		})
		return
	}

	actor, ok := h.trackerActor(w, r)
	if !ok {
		return
	}
	briefs, err := h.tracker.Dashboard(r.Context(), actor)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	projects := make([]briefView, 0, len(briefs))
	failing := make([]string, 0, len(briefs))
	for _, brief := range briefs {
		view := newBriefView(t, actor, brief, homeStepLimit)
		view.hideMembersAfter(t.Dashboard, homeMemberLimit)
		projects = append(projects, view)
		if brief.Counts.Failed > 0 {
			failing = append(failing, brief.Name)
		}
	}
	h.render(w, r, http.StatusOK, "dashboard.html", dashboardView{
		baseView:     h.resolveBaseView(w, r, "/", t.NavHome),
		IsConfigured: true,
		Summary:      t.Dashboard.Summary(len(projects), failing),
		Projects:     projects,
	})
}

// newBriefView prepares a project summary for display, with at most maxSteps
// next steps.
func newBriefView(t i18n.Bundle, actor tracker.Actor, brief tracker.ProjectBrief, maxSteps int) briefView {
	counts := brief.Counts
	view := briefView{
		Project:     brief.Project,
		StatusCode:  counts.Worst().Code(),
		Headline:    t.Dashboard.Headline(counts.Verified, counts.Failed, counts.Waiting),
		Counts:      statusCounts(t.Dashboard, counts),
		Bars:        progressBars(counts),
		MemberTotal: t.Dashboard.Members(len(brief.Members)),
		Members:     memberRows(t.Tracker, actor, brief.Members),
		Sprint:      brief.ActiveSprint,
		Steps:       make([]nextStepRow, 0, min(len(brief.NextSteps), maxSteps)),
		NoSteps:     t.Dashboard.NextDone,
	}
	if counts.Total() == 0 {
		view.NoSteps = t.Dashboard.NextEmpty
	}

	can := brief.Role.Permissions()
	if brief.IsArchived() {
		can = tracker.Permissions{}
	}
	for _, step := range brief.NextSteps[:min(len(brief.NextSteps), maxSteps)] {
		view.Steps = append(view.Steps, nextStep(t.Dashboard, can, brief.ID, step))
	}
	if hidden := len(brief.NextSteps) - len(view.Steps); hidden > 0 {
		view.StepsHidden = fmt.Sprintf(t.Dashboard.NextMore, hidden)
	}
	return view
}

// hideMembersAfter cuts the member list to limit people and says how many
// more there are.
func (v *briefView) hideMembersAfter(text i18n.DashboardText, limit int) {
	if hidden := len(v.Members) - limit; hidden > 0 {
		v.Members = v.Members[:limit]
		v.MembersHidden = fmt.Sprintf(text.MembersMore, hidden)
	}
}

// nextStep words one next step and links it to the page that deals with it,
// if the role allows that.
func nextStep(text i18n.DashboardText, can tracker.Permissions, projectID int64, step tracker.NextStep) nextStepRow {
	code := step.Kind.Code()
	row := nextStepRow{
		Href:  requirementPath(projectID, step.Requirement.ID),
		Code:  step.Requirement.Code(),
		Title: step.Requirement.Title,
		Note:  text.NextNotes[code],
	}

	canAct := can.RunTests
	href := ""
	switch step.Kind {
	case tracker.NextFixFailure:
		row.Note += fmt.Sprintf(" %d: %s", step.FailedStep.Position, step.FailedStep.Action)
		canAct = true // everyone may read a run
		href = runPath(projectID, step.Run.ID)
	case tracker.NextFinishRun:
		row.Note += ": " + step.Run.Code() + " " + step.TestCase.Title
		href = runPath(projectID, step.Run.ID)
	case tracker.NextRunTest:
		row.Note += ": " + step.TestCase.Code() + " " + step.TestCase.Title
		href = testCasePath(projectID, step.TestCase.ID)
	case tracker.NextWriteTest:
		canAct = can.EditTests
		href = fmt.Sprintf("%s/tests?new=1&requirement=%d", projectPath(projectID), step.Requirement.ID)
	default:
		canAct = false
	}
	if canAct {
		row.Action = tabLink{Href: href, Label: text.NextActions[code]}
	}
	return row
}

// memberRows prepares members for display. The local user has no name of its
// own and is labelled instead.
func memberRows(text i18n.TrackerText, actor tracker.Actor, members []tracker.Member) []memberRow {
	rows := make([]memberRow, 0, len(members))
	for _, m := range members {
		row := memberRow{
			Key:      m.Key,
			Name:     cmp.Or(m.Name, m.Email, m.Key),
			Email:    m.Email,
			RoleCode: m.Role.Code(),
			IsYou:    m.Key == actor.UserKey,
		}
		if m.Key == tracker.LocalUserKey {
			row.Name = text.LocalUser
			row.IsYou = false
		}
		row.Initials = initials(row.Name)
		rows = append(rows, row)
	}
	return rows
}

// statusCounts lists the statuses that occur, in the order of the bar.
func statusCounts(text i18n.DashboardText, c tracker.StatusCounts) []statusCount {
	all := []statusCount{
		{Code: tracker.RequirementVerified.Code(), Count: c.Verified},
		{Code: tracker.RequirementFailed.Code(), Count: c.Failed},
		{Code: tracker.RequirementWaiting.Code(), Count: c.Waiting},
	}
	counts := make([]statusCount, 0, len(all))
	for _, entry := range all {
		if entry.Count == 0 {
			continue
		}
		entry.Label = text.CountNames[entry.Code]
		counts = append(counts, entry)
	}
	return counts
}

// progressBars splits requirements into verified, failed and waiting
// segments that together span progressWidth. Rounding is absorbed by the last
// non-empty segment so the bar is always full.
func progressBars(c tracker.StatusCounts) []progressBar {
	bars := make([]progressBar, 0, 3)
	total := c.Total()
	if total == 0 {
		return bars
	}
	parts := []struct {
		code  string
		count int
	}{
		{code: tracker.RequirementVerified.Code(), count: c.Verified},
		{code: tracker.RequirementFailed.Code(), count: c.Failed},
		{code: tracker.RequirementWaiting.Code(), count: c.Waiting},
	}
	x := 0
	for _, part := range parts {
		if part.count == 0 {
			continue
		}
		width := part.count * progressWidth / total
		bars = append(bars, progressBar{StatusCode: part.code, X: x, Width: width})
		x += width
	}
	bars[len(bars)-1].Width += progressWidth - x
	return bars
}
