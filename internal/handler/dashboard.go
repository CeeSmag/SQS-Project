package handler

import (
	"net/http"
	"time"

	"github.com/ceesmag/sqs-project/internal/i18n"
	"github.com/ceesmag/sqs-project/internal/tracker"
)

// progressWidth is the SVG view-box width of a sprint progress bar.
const progressWidth = 100

type dashboardView struct {
	baseView
	IsConfigured bool
	Totals       tracker.StatusCounts
	RunsThisWeek int
	Projects     []dashboardProject
	Sprints      []dashboardSprint
	Attention    []attentionRow
	Runs         []dashboardRunRow
}

type dashboardProject struct {
	ID        int64
	Name      string
	RoleCode  string
	WorstCode string
	Counts    tracker.StatusCounts
}

type dashboardSprint struct {
	ProjectID   int64
	ProjectName string
	SprintID    int64
	Code        string
	Name        string
	Goal        string
	Counts      tracker.StatusCounts
	Bars        []progressBar
}

// progressBar is one coloured segment of a sprint's progress bar, in
// view-box units.
type progressBar struct {
	StatusCode string
	X          int
	Width      int
}

type attentionRow struct {
	ProjectID     int64
	ProjectName   string
	RequirementID int64
	Code          string
	Title         string
	RunID         int64
	RunCode       string
	StepPosition  int
	StepAction    string
}

type dashboardRunRow struct {
	ProjectID   int64
	ProjectName string
	RunID       int64
	Code        string
	Title       string
	StartedBy   string
	StartedAt   time.Time
	StatusCode  string
}

// Dashboard renders CEE Tracker's home at "/": requirement totals, active
// sprints, failed requirements and recent runs across the user's projects.
// Signed-out visitors never get here; the auth middleware sends them to
// /login.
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
	d, err := h.tracker.Dashboard(r.Context(), actor)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	view := dashboardView{
		baseView:     h.resolveBaseView(w, r, "/", t.NavHome),
		IsConfigured: true,
		Totals:       d.Totals,
		RunsThisWeek: d.RunsThisWeek,
		Projects:     make([]dashboardProject, 0, len(d.Projects)),
		Sprints:      make([]dashboardSprint, 0, len(d.Sprints)),
		Attention:    make([]attentionRow, 0, len(d.Attention)),
		Runs:         make([]dashboardRunRow, 0, len(d.RecentRuns)),
	}
	for _, p := range d.Projects {
		view.Projects = append(view.Projects, dashboardProject{
			ID:        p.ID,
			Name:      p.Name,
			RoleCode:  p.Role.Code(),
			WorstCode: p.Counts.Worst().Code(),
			Counts:    p.Counts,
		})
	}
	for _, sp := range d.Sprints {
		view.Sprints = append(view.Sprints, dashboardSprint{
			ProjectID:   sp.Project.ID,
			ProjectName: sp.Project.Name,
			SprintID:    sp.Sprint.ID,
			Code:        sp.Sprint.Code(),
			Name:        sp.Sprint.Name,
			Goal:        sp.Sprint.Goal,
			Counts:      sp.Counts,
			Bars:        progressBars(sp.Counts),
		})
	}
	for _, a := range d.Attention {
		view.Attention = append(view.Attention, attentionRow{
			ProjectID:     a.Project.ID,
			ProjectName:   a.Project.Name,
			RequirementID: a.Requirement.ID,
			Code:          a.Requirement.Code(),
			Title:         a.Requirement.Title,
			RunID:         a.Run.ID,
			RunCode:       a.Run.Code(),
			StepPosition:  a.FailedStep.Position,
			StepAction:    a.FailedStep.Action,
		})
	}
	for _, run := range d.RecentRuns {
		startedBy := run.StartedByName
		if run.StartedBy == tracker.LocalUserKey || startedBy == "" {
			startedBy = t.Tracker.LocalUser
		}
		view.Runs = append(view.Runs, dashboardRunRow{
			ProjectID:   run.Project.ID,
			ProjectName: run.Project.Name,
			RunID:       run.ID,
			Code:        run.Code(),
			Title:       run.TestCase.Title,
			StartedBy:   startedBy,
			StartedAt:   run.StartedAt,
			StatusCode:  run.Status.Code(),
		})
	}
	h.render(w, r, http.StatusOK, "dashboard.html", view)
}

// progressBars splits a sprint's requirements into verified, failed and
// waiting segments that together span progressWidth. Rounding is absorbed
// by the last non-empty segment so the bar is always full.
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
