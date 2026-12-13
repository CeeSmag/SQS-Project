package handler

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

type trackerSprintsView struct {
	projectView
	Sprints []tracker.SprintSummary
}

type trackerSprintView struct {
	projectView
	Sprint tracker.SprintDetail
	// Candidates are the active requirements not yet in the sprint.
	Candidates []tracker.RequirementItem
	// CanChange is true while the sprint is open and the actor manages
	// sprints.
	CanChange bool
}

// TrackerSprints lists sprints and offers the new sprint form at
// GET /tracker/projects/{project}/sprints.
func (h *Handler) TrackerSprints(w http.ResponseWriter, r *http.Request) {
	h.renderSprints(w, r, http.StatusOK, newFormState())
}

// TrackerCreateSprint handles POST /tracker/projects/{project}/sprints.
func (h *Handler) TrackerCreateSprint(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	sprint, err := h.tracker.CreateSprint(r.Context(), actor, projectID, sprintInput(r.PostForm))
	if err != nil {
		h.formFailed(w, r, err, "sprint", func(state formState) {
			h.renderSprints(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, sprintPath(projectID, sprint.ID))
}

// TrackerSprint shows a sprint with its requirements at
// GET /tracker/projects/{project}/sprints/{sprint}.
func (h *Handler) TrackerSprint(w http.ResponseWriter, r *http.Request) {
	h.renderSprint(w, r, http.StatusOK, newFormState())
}

// TrackerUpdateSprint handles POST .../sprints/{sprint}.
func (h *Handler) TrackerUpdateSprint(w http.ResponseWriter, r *http.Request) {
	actor, projectID, sprintID, ok := h.childForm(w, r, "sprint")
	if !ok {
		return
	}
	err := h.tracker.UpdateSprint(r.Context(), actor, projectID, sprintID, sprintInput(r.PostForm))
	h.afterSprintForm(w, r, err, "sprint", sprintPath(projectID, sprintID))
}

// TrackerSprintState handles POST .../sprints/{sprint}/start and /close.
func (h *Handler) TrackerSprintState(w http.ResponseWriter, r *http.Request) {
	actor, projectID, sprintID, ok := h.childForm(w, r, "sprint")
	if !ok {
		return
	}
	state := tracker.SprintActive
	if strings.HasSuffix(r.URL.Path, "/close") {
		state = tracker.SprintClosed
	}
	err := h.tracker.SetSprintState(r.Context(), actor, projectID, sprintID, state)
	h.afterSprintForm(w, r, err, "state", sprintPath(projectID, sprintID))
}

// TrackerAddToSprint handles POST .../sprints/{sprint}/requirements.
func (h *Handler) TrackerAddToSprint(w http.ResponseWriter, r *http.Request) {
	actor, projectID, sprintID, ok := h.childForm(w, r, "sprint")
	if !ok {
		return
	}
	err := h.tracker.AddToSprint(r.Context(), actor, projectID, sprintID, formID(r.PostForm, "requirement"))
	h.afterSprintForm(w, r, err, "scope", sprintPath(projectID, sprintID))
}

// TrackerRemoveFromSprint handles
// POST .../sprints/{sprint}/requirements/{requirement}/remove.
func (h *Handler) TrackerRemoveFromSprint(w http.ResponseWriter, r *http.Request) {
	actor, projectID, sprintID, ok := h.childForm(w, r, "sprint")
	if !ok {
		return
	}
	requirementID, ok := pathID(r, "requirement")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	err := h.tracker.RemoveFromSprint(r.Context(), actor, projectID, sprintID, requirementID)
	h.afterSprintForm(w, r, err, "scope", sprintPath(projectID, sprintID))
}

func (h *Handler) afterSprintForm(w http.ResponseWriter, r *http.Request, err error, form, next string) {
	if err != nil {
		h.formFailed(w, r, err, form, func(state formState) {
			h.renderSprint(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, next)
}

func (h *Handler) renderSprints(w http.ResponseWriter, r *http.Request, status int, form formState) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabSprints, "", form)
	if !ok {
		return
	}
	sprints, err := h.tracker.Sprints(r.Context(), actor, detail.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	view.PageTitle = view.T.Tracker.TabSprints + " — " + view.PageTitle
	h.render(w, r, status, "tracker_sprints.html", trackerSprintsView{
		projectView: view,
		Sprints:     sprints,
	})
}

func (h *Handler) renderSprint(w http.ResponseWriter, r *http.Request, status int, form formState) {
	sprintID, ok := pathID(r, "sprint")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, detail, view, ok := h.loadProjectView(w, r, tabSprints, "", form)
	if !ok {
		return
	}
	sprint, err := h.tracker.Sprint(r.Context(), actor, detail.ID, sprintID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	requirements, err := h.tracker.Requirements(r.Context(), actor, detail.ID, tracker.RequirementFilter{})
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	candidates := make([]tracker.RequirementItem, 0, len(requirements))
	for _, requirement := range requirements {
		planned := func(item tracker.RequirementItem) bool { return item.ID == requirement.ID }
		if !slices.ContainsFunc(sprint.Requirements, planned) {
			candidates = append(candidates, requirement)
		}
	}
	form.setDefault("sprint", map[string]string{"name": sprint.Name, "goal": sprint.Goal})

	view.Crumbs = itemCrumbs(projectPath(detail.ID)+"/sprints", view.T.Tracker.TabSprints, sprint.Code())
	view.PageTitle = sprint.Code() + " " + sprint.Name + " — " + view.PageTitle
	h.render(w, r, status, "tracker_sprint.html", trackerSprintView{
		projectView: view,
		Sprint:      sprint,
		Candidates:  candidates,
		CanChange:   view.Can.ManageSprints && sprint.State != tracker.SprintClosed,
	})
}

func sprintInput(form url.Values) tracker.SprintInput {
	return tracker.SprintInput{
		Name: form.Get("name"),
		Goal: form.Get("goal"),
	}
}

func sprintPath(projectID, sprintID int64) string {
	return projectPath(projectID) + "/sprints/" + strconv.FormatInt(sprintID, 10)
}
