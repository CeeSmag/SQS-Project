package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const trackerPath = "/tracker"

type projectForm struct {
	Name        string
	Description string
	// Errors maps a field name ("name", "description") to its message.
	Errors map[string]string
}

type projectRow struct {
	ID          int64
	Name        string
	RoleCode    string
	MemberCount int
	CreatedAt   time.Time
}

type trackerHomeView struct {
	baseView
	Projects []projectRow
	Form     projectForm
}

type memberRow struct {
	Name     string
	Email    string
	RoleCode string
	IsLocal  bool
}

type trackerProjectView struct {
	baseView
	Project  tracker.Project
	RoleCode string
	Members  []memberRow
}

// TrackerHome lists the actor's projects and offers the new project form at
// GET /tracker.
func (h *Handler) TrackerHome(w http.ResponseWriter, r *http.Request) {
	h.renderTrackerHome(w, r, http.StatusOK, projectForm{})
}

// TrackerCreateProject handles POST /tracker/projects: it creates the project
// with the actor as manager and redirects to it, or re-renders the form with
// field errors (422).
func (h *Handler) TrackerCreateProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.trackerActor(w, r)
	if !ok {
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	input := tracker.ProjectInput{
		Name:        r.PostForm.Get("name"),
		Description: r.PostForm.Get("description"),
	}
	project, err := h.tracker.CreateProject(r.Context(), actor, input)
	if err != nil {
		if verr, isValidation := errors.AsType[*tracker.ValidationError](err); isValidation {
			lang, _ := i18n.Resolve(r)
			h.renderTrackerHome(w, r, http.StatusUnprocessableEntity, projectForm{
				Name:        input.Name,
				Description: input.Description,
				Errors:      map[string]string{verr.Field: validationMessage(i18n.Get(lang).Tracker, verr)},
			})
			return
		}
		h.trackerError(w, r, err)
		return
	}

	http.Redirect(w, r, projectPath(project.ID), http.StatusSeeOther)
}

// TrackerProject shows one project and its members at
// GET /tracker/projects/{id}. Unknown projects and non-members get 404.
func (h *Handler) TrackerProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.trackerActor(w, r)
	if !ok {
		return
	}

	projectID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || projectID <= 0 {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}

	detail, err := h.tracker.Project(r.Context(), actor, projectID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	members := make([]memberRow, 0, len(detail.Members))
	for _, m := range detail.Members {
		members = append(members, memberRow{
			Name:     m.Name,
			Email:    m.Email,
			RoleCode: m.Role.Code(),
			IsLocal:  m.Key == tracker.LocalUserKey,
		})
	}

	lang, _ := i18n.Resolve(r)
	base := h.resolveBaseView(w, r, trackerPath, detail.Name+" — "+i18n.Get(lang).NavTracker)
	h.render(w, r, http.StatusOK, "tracker_project.html", trackerProjectView{
		baseView: base,
		Project:  detail.Project,
		RoleCode: detail.Role.Code(),
		Members:  members,
	})
}

func (h *Handler) renderTrackerHome(w http.ResponseWriter, r *http.Request, status int, form projectForm) {
	actor, ok := h.trackerActor(w, r)
	if !ok {
		return
	}

	summaries, err := h.tracker.Projects(r.Context(), actor)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	rows := make([]projectRow, 0, len(summaries))
	for _, p := range summaries {
		rows = append(rows, projectRow{
			ID:          p.ID,
			Name:        p.Name,
			RoleCode:    p.Role.Code(),
			MemberCount: p.MemberCount,
			CreatedAt:   p.CreatedAt,
		})
	}

	lang, _ := i18n.Resolve(r)
	base := h.resolveBaseView(w, r, trackerPath, i18n.Get(lang).NavTracker)
	h.render(w, r, status, "tracker.html", trackerHomeView{
		baseView: base,
		Projects: rows,
		Form:     form,
	})
}

// trackerActor returns who is acting. With VibeHub login off everyone is the
// local user; with it on, the auth middleware has already required a valid
// session, so a missing user here answers 401 defensively.
func (h *Handler) trackerActor(w http.ResponseWriter, r *http.Request) (tracker.Actor, bool) {
	if h.tracker == nil {
		http.NotFound(w, r)
		return tracker.Actor{}, false
	}
	if h.auth == nil || !h.auth.IsEnabled() {
		return tracker.Actor{UserKey: tracker.LocalUserKey}, true
	}

	userKey, ok := h.auth.UserKey(r)
	if !ok {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return tracker.Actor{}, false
	}
	return tracker.Actor{UserKey: userKey}, true
}

// trackerError maps tracker errors to HTTP answers: not found 404, role
// violation 403, anything else is logged and answered 503 without detail.
func (h *Handler) trackerError(w http.ResponseWriter, r *http.Request, err error) {
	lang, _ := i18n.Resolve(r)
	text := i18n.Get(lang).Tracker

	switch {
	case errors.Is(err, tracker.ErrNotFound):
		http.Error(w, text.ErrNotFound, http.StatusNotFound)
	case errors.Is(err, tracker.ErrForbidden):
		http.Error(w, text.ErrForbidden, http.StatusForbidden)
	default:
		h.logger.ErrorContext(r.Context(), "tracker request failed", "err", err)
		http.Error(w, text.ErrService, http.StatusServiceUnavailable)
	}
}

func validationMessage(text i18n.TrackerText, verr *tracker.ValidationError) string {
	if verr.Reason == tracker.ReasonTooLong {
		return text.ErrTooLong
	}
	return text.ErrRequired
}

func projectPath(id int64) string {
	return "/tracker/projects/" + strconv.FormatInt(id, 10)
}
