package handler

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

type trackerEpicView struct {
	projectView
	Epic         tracker.Epic
	Requirements []tracker.RequirementItem
}

// requirementFilterView echoes the active filter back into the filter form.
type requirementFilterView struct {
	EpicID     int64
	Priority   string
	Status     string
	Query      string
	Archived   bool
	IsFiltered bool
}

type trackerRequirementsView struct {
	projectView
	Epics []tracker.Epic
	// EpicChoices are the active epics a new requirement may be filed under.
	EpicChoices []tracker.Epic
	Items       []tracker.RequirementItem
	Filter      requirementFilterView
	StatusCodes []string
}

type trackerRequirementView struct {
	projectView
	Item tracker.RequirementDetail
	// EpicChoices are the epics the requirement may move to: active ones plus
	// its current epic.
	EpicChoices []tracker.Epic
	// Runs is the verification history: runs of the linked test cases.
	Runs []tracker.RunSummary
}

// TrackerCreateEpic handles POST /tracker/projects/{project}/epics.
func (h *Handler) TrackerCreateEpic(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	epic, err := h.tracker.CreateEpic(r.Context(), actor, projectID, epicInput(r.PostForm))
	if err != nil {
		h.formFailed(w, r, err, "epic", func(state formState) {
			h.renderProject(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, epicPath(projectID, epic.ID))
}

// TrackerEpic shows an epic with its requirements and edit form at
// GET /tracker/projects/{project}/epics/{epic}.
func (h *Handler) TrackerEpic(w http.ResponseWriter, r *http.Request) {
	h.renderEpic(w, r, http.StatusOK, newFormState())
}

// TrackerUpdateEpic handles POST /tracker/projects/{project}/epics/{epic}.
func (h *Handler) TrackerUpdateEpic(w http.ResponseWriter, r *http.Request) {
	actor, projectID, epicID, ok := h.childForm(w, r, "epic")
	if !ok {
		return
	}
	err := h.tracker.UpdateEpic(r.Context(), actor, projectID, epicID, epicInput(r.PostForm))
	h.afterEpicForm(w, r, err, epicPath(projectID, epicID))
}

// TrackerArchiveEpic handles POST .../epics/{epic}/archive and /restore.
func (h *Handler) TrackerArchiveEpic(w http.ResponseWriter, r *http.Request) {
	actor, projectID, epicID, ok := h.childForm(w, r, "epic")
	if !ok {
		return
	}
	err := h.tracker.SetEpicArchived(r.Context(), actor, projectID, epicID, isArchiveAction(r))
	h.afterEpicForm(w, r, err, epicPath(projectID, epicID))
}

// TrackerRequirements lists and filters requirements and offers the new
// requirement form at GET /tracker/projects/{project}/requirements.
func (h *Handler) TrackerRequirements(w http.ResponseWriter, r *http.Request) {
	h.renderRequirements(w, r, http.StatusOK, newFormState())
}

// TrackerCreateRequirement handles POST /tracker/projects/{project}/requirements.
func (h *Handler) TrackerCreateRequirement(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	requirement, err := h.tracker.CreateRequirement(r.Context(), actor, projectID, requirementInput(r.PostForm))
	if err != nil {
		h.formFailed(w, r, err, "requirement", func(state formState) {
			h.renderRequirements(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, requirementPath(projectID, requirement.ID))
}

// TrackerRequirement shows a requirement with its status and edit form at
// GET /tracker/projects/{project}/requirements/{requirement}.
func (h *Handler) TrackerRequirement(w http.ResponseWriter, r *http.Request) {
	h.renderRequirement(w, r, http.StatusOK, newFormState())
}

// TrackerUpdateRequirement handles POST .../requirements/{requirement}.
func (h *Handler) TrackerUpdateRequirement(w http.ResponseWriter, r *http.Request) {
	actor, projectID, requirementID, ok := h.childForm(w, r, "requirement")
	if !ok {
		return
	}
	err := h.tracker.UpdateRequirement(r.Context(), actor, projectID, requirementID, requirementInput(r.PostForm))
	h.afterRequirementForm(w, r, err, requirementPath(projectID, requirementID))
}

// TrackerArchiveRequirement handles POST .../requirements/{requirement}/archive
// and /restore. QA members get 403.
func (h *Handler) TrackerArchiveRequirement(w http.ResponseWriter, r *http.Request) {
	actor, projectID, requirementID, ok := h.childForm(w, r, "requirement")
	if !ok {
		return
	}
	err := h.tracker.SetRequirementArchived(r.Context(), actor, projectID, requirementID, isArchiveAction(r))
	h.afterRequirementForm(w, r, err, requirementPath(projectID, requirementID))
}

func (h *Handler) afterEpicForm(w http.ResponseWriter, r *http.Request, err error, next string) {
	if err != nil {
		h.formFailed(w, r, err, "epic", func(state formState) {
			h.renderEpic(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, next)
}

func (h *Handler) afterRequirementForm(w http.ResponseWriter, r *http.Request, err error, next string) {
	if err != nil {
		h.formFailed(w, r, err, "requirement", func(state formState) {
			h.renderRequirement(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, next)
}

func (h *Handler) renderEpic(w http.ResponseWriter, r *http.Request, status int, form formState) {
	epicID, ok := pathID(r, "epic")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, detail, view, ok := h.loadProjectView(w, r, tabOverview, "", form)
	if !ok {
		return
	}
	epic, err := h.tracker.Epic(r.Context(), actor, detail.ID, epicID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	items, err := h.tracker.Requirements(r.Context(), actor, detail.ID, tracker.RequirementFilter{
		EpicID:          epicID,
		IncludeArchived: true,
	})
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	view.Crumbs = itemCrumbs(projectPath(detail.ID)+"#epics", view.T.Tracker.EpicsHeading, epic.Code())
	view.PageTitle = epic.Code() + " " + epic.Title + " — " + view.PageTitle
	form.setDefault("epic", map[string]string{
		"title":       epic.Title,
		"description": epic.Description,
		"priority":    epic.Priority.Code(),
	})
	h.render(w, r, status, "tracker_epic.html", trackerEpicView{
		projectView:  view,
		Epic:         epic,
		Requirements: items,
	})
}

func (h *Handler) renderRequirements(w http.ResponseWriter, r *http.Request, status int, form formState) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabRequirements, "", form)
	if !ok {
		return
	}
	query := r.URL.Query()
	filter := requirementFilter(query)

	items, err := h.tracker.Requirements(r.Context(), actor, detail.ID, filter)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	epics, err := h.tracker.Epics(r.Context(), actor, detail.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	statuses := make([]string, 0, len(tracker.RequirementStatuses()))
	for _, s := range tracker.RequirementStatuses() {
		statuses = append(statuses, s.Code())
	}

	defaults := map[string]string{"priority": tracker.PriorityMedium.Code()}
	if filter.EpicID != 0 {
		defaults["epic"] = strconv.FormatInt(filter.EpicID, 10)
	}
	form.setDefault("requirement", defaults)

	view.PageTitle = view.T.Tracker.TabRequirements + " — " + view.PageTitle
	h.render(w, r, status, "tracker_requirements.html", trackerRequirementsView{
		projectView: view,
		Epics:       epics,
		EpicChoices: activeEpics(epics, 0),
		Items:       items,
		Filter: requirementFilterView{
			EpicID:     filter.EpicID,
			Priority:   filter.Priority.Code(),
			Status:     filter.Status.Code(),
			Query:      strings.TrimSpace(filter.Query),
			Archived:   filter.IncludeArchived,
			IsFiltered: filter != (tracker.RequirementFilter{}),
		},
		StatusCodes: statuses,
	})
}

func (h *Handler) renderRequirement(w http.ResponseWriter, r *http.Request, status int, form formState) {
	requirementID, ok := pathID(r, "requirement")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, detail, view, ok := h.loadProjectView(w, r, tabRequirements, "", form)
	if !ok {
		return
	}
	item, err := h.tracker.Requirement(r.Context(), actor, detail.ID, requirementID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	epics, err := h.tracker.Epics(r.Context(), actor, detail.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	runs, err := h.tracker.RequirementRuns(r.Context(), actor, detail.ID, requirementID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	view.Crumbs = itemCrumbs(projectPath(detail.ID)+"/requirements", view.T.Tracker.TabRequirements, item.Code())
	view.PageTitle = item.Code() + " " + item.Title + " — " + view.PageTitle
	form.setDefault("requirement", map[string]string{
		"epic":                strconv.FormatInt(item.EpicID, 10),
		"title":               item.Title,
		"description":         item.Description,
		"acceptance_criteria": item.AcceptanceCriteria,
		"priority":            item.Priority.Code(),
	})
	h.render(w, r, status, "tracker_requirement.html", trackerRequirementView{
		projectView: view,
		Item:        item,
		EpicChoices: activeEpics(epics, item.EpicID),
		Runs:        runs,
	})
}

// childForm is projectForm plus a second numeric path value, such as {epic}.
func (h *Handler) childForm(w http.ResponseWriter, r *http.Request, name string) (tracker.Actor, int64, int64, bool) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return tracker.Actor{}, 0, 0, false
	}
	childID, ok := pathID(r, name)
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return tracker.Actor{}, 0, 0, false
	}
	return actor, projectID, childID, true
}

// requirementFilter reads ?epic=&priority=&status=&q=&archived=1.
func requirementFilter(query url.Values) tracker.RequirementFilter {
	return tracker.RequirementFilter{
		EpicID:          formID(query, "epic"),
		Priority:        tracker.ParsePriority(query.Get("priority")),
		Status:          tracker.ParseRequirementStatus(query.Get("status")),
		Query:           query.Get("q"),
		IncludeArchived: query.Get("archived") == "1",
	}
}

// activeEpics keeps the epics a requirement can be filed under: the active
// ones, plus keepID (the requirement's current epic) even when archived.
func activeEpics(epics []tracker.Epic, keepID int64) []tracker.Epic {
	out := make([]tracker.Epic, 0, len(epics))
	for _, epic := range epics {
		if !epic.IsArchived() || epic.ID == keepID {
			out = append(out, epic)
		}
	}
	return out
}

func epicInput(form url.Values) tracker.EpicInput {
	return tracker.EpicInput{
		Title:       form.Get("title"),
		Description: form.Get("description"),
		Priority:    tracker.ParsePriority(form.Get("priority")),
	}
}

func requirementInput(form url.Values) tracker.RequirementInput {
	return tracker.RequirementInput{
		EpicID:             formID(form, "epic"),
		Title:              form.Get("title"),
		Description:        form.Get("description"),
		AcceptanceCriteria: form.Get("acceptance_criteria"),
		Priority:           tracker.ParsePriority(form.Get("priority")),
	}
}

func epicPath(projectID, epicID int64) string {
	return projectPath(projectID) + "/epics/" + strconv.FormatInt(epicID, 10)
}

func requirementPath(projectID, requirementID int64) string {
	return projectPath(projectID) + "/requirements/" + strconv.FormatInt(requirementID, 10)
}
