package handler

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

const trackerPath = "/tracker"

// Tabs of a project page.
const (
	tabOverview     = "overview"
	tabRequirements = "requirements"
	tabTests        = "tests"
	tabSprints      = "sprints"
	tabBoard        = "board"
)

// formState carries the values and field errors of the forms on one page,
// keyed by form name, so a rejected POST re-renders with the user's input.
type formState struct {
	values map[string]map[string]string
	errors map[string]map[string]string
}

func newFormState() formState {
	return formState{
		values: make(map[string]map[string]string),
		errors: make(map[string]map[string]string),
	}
}

// set pre-fills a form, for example an edit form with the stored record.
func (f formState) set(form string, values map[string]string) {
	f.values[form] = values
}

// setDefault pre-fills a form unless a rejected POST already filled it.
func (f formState) setDefault(form string, values map[string]string) {
	if _, filled := f.values[form]; !filled {
		f.values[form] = values
	}
}

// Value returns the value of a field of a form.
func (f formState) Value(form, field string) string {
	return f.values[form][field]
}

// Error returns the error message of a field of a form, or "".
func (f formState) Error(form, field string) string {
	return f.errors[form][field]
}

// Has reports whether a multi-value field, such as a set of checkboxes,
// holds value. Multiple values are stored comma-separated.
func (f formState) Has(form, field, value string) bool {
	return slices.Contains(strings.Split(f.values[form][field], ","), value)
}

// Failed reports whether a form was rejected, so its errors are shown and
// collapsed forms open.
func (f formState) Failed(form string) bool {
	return len(f.errors[form]) > 0
}

type projectRow struct {
	ID          int64
	Name        string
	RoleCode    string
	MemberCount int
	CreatedAt   time.Time
	IsArchived  bool
}

type trackerHomeView struct {
	baseView
	Projects []projectRow
	Form     formState
}

type tabLink struct {
	Href     string
	Label    string
	IsActive bool
}

// projectView is the part every project page shares: header, tabs, the
// actor's role and what it allows.
type projectView struct {
	baseView
	Project  tracker.Project
	RoleCode string
	Can      tracker.Permissions
	Tabs     []tabLink
	Form     formState
	// Names maps member user keys to display names for "started by"
	// columns; unknown keys fall back to the key itself in templates.
	Names map[string]string
	// Choice lists for selects and filters.
	PriorityCodes []string
	RoleCodes     []string
}

type memberRow struct {
	Key      string
	Name     string
	Email    string
	RoleCode string
	IsLocal  bool
}

type epicRow struct {
	tracker.Epic
	RequirementCount int
}

type trackerProjectView struct {
	projectView
	Members []memberRow
	Epics   []epicRow
}

// RegisterTrackerRoutes adds the tracker pages, form actions and JSON API to
// mux. Form
// actions are POSTs that redirect (303) on success; .../archive and
// .../restore share one handler.
func (h *Handler) RegisterTrackerRoutes(mux *http.ServeMux) {
	const project = "/tracker/projects/{project}"

	mux.HandleFunc("GET /tracker", h.TrackerHome)
	mux.HandleFunc("POST /tracker/projects", h.TrackerCreateProject)

	mux.HandleFunc("GET "+project, h.TrackerProject)
	mux.HandleFunc("POST "+project, h.TrackerUpdateProject)
	mux.HandleFunc("POST "+project+"/archive", h.TrackerArchiveProject)
	mux.HandleFunc("POST "+project+"/restore", h.TrackerArchiveProject)
	mux.HandleFunc("POST "+project+"/members", h.TrackerAddMember)
	mux.HandleFunc("POST "+project+"/members/role", h.TrackerChangeMember)
	mux.HandleFunc("POST "+project+"/members/remove", h.TrackerChangeMember)

	mux.HandleFunc("POST "+project+"/epics", h.TrackerCreateEpic)
	mux.HandleFunc("GET "+project+"/epics/{epic}", h.TrackerEpic)
	mux.HandleFunc("POST "+project+"/epics/{epic}", h.TrackerUpdateEpic)
	mux.HandleFunc("POST "+project+"/epics/{epic}/archive", h.TrackerArchiveEpic)
	mux.HandleFunc("POST "+project+"/epics/{epic}/restore", h.TrackerArchiveEpic)

	mux.HandleFunc("GET "+project+"/requirements", h.TrackerRequirements)
	mux.HandleFunc("POST "+project+"/requirements", h.TrackerCreateRequirement)
	mux.HandleFunc("GET "+project+"/requirements/{requirement}", h.TrackerRequirement)
	mux.HandleFunc("POST "+project+"/requirements/{requirement}", h.TrackerUpdateRequirement)
	mux.HandleFunc("POST "+project+"/requirements/{requirement}/archive", h.TrackerArchiveRequirement)
	mux.HandleFunc("POST "+project+"/requirements/{requirement}/restore", h.TrackerArchiveRequirement)

	const test = project + "/tests/{test}"
	mux.HandleFunc("GET "+project+"/tests", h.TrackerTestCases)
	mux.HandleFunc("POST "+project+"/tests", h.TrackerCreateTestCase)
	mux.HandleFunc("GET "+test, h.TrackerTestCase)
	mux.HandleFunc("POST "+test, h.TrackerUpdateTestCase)
	mux.HandleFunc("POST "+test+"/archive", h.TrackerArchiveTestCase)
	mux.HandleFunc("POST "+test+"/restore", h.TrackerArchiveTestCase)
	mux.HandleFunc("POST "+test+"/copy", h.TrackerCopyTestCase)
	mux.HandleFunc("POST "+test+"/steps", h.TrackerAddStep)
	mux.HandleFunc("POST "+test+"/runs", h.TrackerStartRun)
	mux.HandleFunc("GET "+project+"/runs/{run}", h.TrackerRun)
	mux.HandleFunc("POST "+project+"/runs/{run}/steps/{position}", h.TrackerRecordStep)
	for _, action := range []string{"", "/delete", "/up", "/down"} {
		mux.HandleFunc("POST "+test+"/steps/{position}"+action, h.TrackerChangeStep)
	}

	const sprint = project + "/sprints/{sprint}"
	mux.HandleFunc("GET "+project+"/sprints", h.TrackerSprints)
	mux.HandleFunc("POST "+project+"/sprints", h.TrackerCreateSprint)
	mux.HandleFunc("GET "+sprint, h.TrackerSprint)
	mux.HandleFunc("POST "+sprint, h.TrackerUpdateSprint)
	mux.HandleFunc("POST "+sprint+"/start", h.TrackerSprintState)
	mux.HandleFunc("POST "+sprint+"/close", h.TrackerSprintState)
	mux.HandleFunc("POST "+sprint+"/requirements", h.TrackerAddToSprint)
	mux.HandleFunc("POST "+sprint+"/requirements/{requirement}/remove", h.TrackerRemoveFromSprint)
	mux.HandleFunc("GET "+sprint+"/board", h.TrackerBoard)
	mux.HandleFunc("GET "+project+"/board", h.TrackerProjectBoard)

	const api = "/api/v1/projects/{project}"
	mux.HandleFunc("GET "+api+"/requirements", h.APIRequirements)
	mux.HandleFunc("DELETE "+api+"/requirements/{requirement}", h.APIArchiveRequirement)
	mux.HandleFunc("GET "+api+"/sprints/{sprint}/board", h.APIBoard)
}

// TrackerHome lists the actor's projects and offers the new project form at
// GET /tracker.
func (h *Handler) TrackerHome(w http.ResponseWriter, r *http.Request) {
	h.renderTrackerHome(w, r, http.StatusOK, newFormState())
}

// TrackerCreateProject handles POST /tracker/projects: it creates the project
// with the actor as manager and redirects to it, or re-renders the form with
// field errors (422).
func (h *Handler) TrackerCreateProject(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.trackerForm(w, r)
	if !ok {
		return
	}

	project, err := h.tracker.CreateProject(r.Context(), actor, projectInput(r.PostForm))
	if err != nil {
		h.formFailed(w, r, err, "project", func(form formState) {
			h.renderTrackerHome(w, r, http.StatusUnprocessableEntity, form)
		})
		return
	}
	redirectTo(w, r, projectPath(project.ID))
}

// TrackerProject shows a project overview at GET /tracker/projects/{project}:
// its epics, members and settings. Unknown projects and non-members get 404.
func (h *Handler) TrackerProject(w http.ResponseWriter, r *http.Request) {
	h.renderProject(w, r, http.StatusOK, newFormState())
}

// TrackerUpdateProject handles POST /tracker/projects/{project}: the manager
// edits the name and description.
func (h *Handler) TrackerUpdateProject(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	err := h.tracker.UpdateProject(r.Context(), actor, projectID, projectInput(r.PostForm))
	h.afterProjectForm(w, r, err, "settings", projectPath(projectID)+"#settings")
}

// TrackerArchiveProject handles POST /tracker/projects/{project}/archive and
// /restore.
func (h *Handler) TrackerArchiveProject(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	err := h.tracker.SetProjectArchived(r.Context(), actor, projectID, isArchiveAction(r))
	h.afterProjectForm(w, r, err, "settings", projectPath(projectID))
}

// TrackerAddMember handles POST /tracker/projects/{project}/members: the
// manager adds a user who has signed in before, by email or user key.
func (h *Handler) TrackerAddMember(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	err := h.tracker.AddMember(
		r.Context(),
		actor,
		projectID,
		r.PostForm.Get("user"),
		tracker.ParseRole(r.PostForm.Get("role")),
	)
	h.afterProjectForm(w, r, err, "member", projectPath(projectID)+"#members")
}

// TrackerChangeMember handles POST /tracker/projects/{project}/members/role
// (change a member's role) and /members/remove.
func (h *Handler) TrackerChangeMember(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	userKey := r.PostForm.Get("user_key")

	var err error
	if strings.HasSuffix(r.URL.Path, "/remove") {
		err = h.tracker.RemoveMember(r.Context(), actor, projectID, userKey)
	} else {
		err = h.tracker.SetMemberRole(r.Context(), actor, projectID, userKey, tracker.ParseRole(r.PostForm.Get("role")))
	}
	h.afterProjectForm(w, r, err, "members", projectPath(projectID)+"#members")
}

func (h *Handler) afterProjectForm(w http.ResponseWriter, r *http.Request, err error, form, next string) {
	if err != nil {
		h.formFailed(w, r, err, form, func(state formState) {
			h.renderProject(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, next)
}

func (h *Handler) renderTrackerHome(w http.ResponseWriter, r *http.Request, status int, form formState) {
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
			IsArchived:  p.IsArchived(),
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

func (h *Handler) renderProject(w http.ResponseWriter, r *http.Request, status int, form formState) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabOverview, "", form)
	if !ok {
		return
	}

	epics, err := h.tracker.Epics(r.Context(), actor, detail.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	requirements, err := h.tracker.Requirements(r.Context(), actor, detail.ID, tracker.RequirementFilter{})
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	counts := make(map[int64]int, len(epics))
	for _, item := range requirements {
		counts[item.EpicID]++
	}

	epicRows := make([]epicRow, 0, len(epics))
	for _, epic := range epics {
		epicRows = append(epicRows, epicRow{Epic: epic, RequirementCount: counts[epic.ID]})
	}

	members := make([]memberRow, 0, len(detail.Members))
	for _, m := range detail.Members {
		members = append(members, memberRow{
			Key:      m.Key,
			Name:     m.Name,
			Email:    m.Email,
			RoleCode: m.Role.Code(),
			IsLocal:  m.Key == tracker.LocalUserKey,
		})
	}

	form.setDefault("settings", map[string]string{"name": detail.Name, "description": detail.Description})
	form.setDefault("epic", map[string]string{"priority": tracker.PriorityMedium.Code()})
	form.setDefault("member", map[string]string{"role": tracker.RoleAnalyst.Code()})

	h.render(w, r, status, "tracker_project.html", trackerProjectView{
		projectView: view,
		Members:     members,
		Epics:       epicRows,
	})
}

// loadProjectView resolves the actor and the {project} path value, loads the
// project, and builds the shared page header. On failure it has answered.
func (h *Handler) loadProjectView(
	w http.ResponseWriter,
	r *http.Request,
	tab, subtitle string,
	form formState,
) (tracker.Actor, tracker.ProjectDetail, projectView, bool) {
	actor, ok := h.trackerActor(w, r)
	if !ok {
		return tracker.Actor{}, tracker.ProjectDetail{}, projectView{}, false
	}
	projectID, ok := pathID(r, "project")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return tracker.Actor{}, tracker.ProjectDetail{}, projectView{}, false
	}
	detail, err := h.tracker.Project(r.Context(), actor, projectID)
	if err != nil {
		h.trackerError(w, r, err)
		return tracker.Actor{}, tracker.ProjectDetail{}, projectView{}, false
	}

	lang, _ := i18n.Resolve(r)
	t := i18n.Get(lang)
	title := detail.Name + " — " + t.NavTracker
	if subtitle != "" {
		title = subtitle + " — " + title
	}

	priorities := make([]string, 0, len(tracker.Priorities()))
	for _, p := range tracker.Priorities() {
		priorities = append(priorities, p.Code())
	}
	roles := make([]string, 0, len(tracker.Roles()))
	for _, role := range tracker.Roles() {
		roles = append(roles, role.Code())
	}

	permissions := detail.Role.Permissions()
	if detail.IsArchived() {
		// Archived projects are read-only; only restoring remains.
		permissions = tracker.Permissions{ManageProject: permissions.ManageProject}
	}

	names := make(map[string]string, len(detail.Members)+1)
	for _, m := range detail.Members {
		names[m.Key] = cmp.Or(m.Name, m.Email, m.Key)
	}
	// The local user has no name of its own; label it after the loop so the
	// bare key never wins.
	names[tracker.LocalUserKey] = t.Tracker.LocalUser

	return actor, detail, projectView{
		baseView:      h.resolveBaseView(w, r, trackerPath, title),
		Names:         names,
		Project:       detail.Project,
		RoleCode:      detail.Role.Code(),
		Can:           permissions,
		Tabs:          projectTabs(t.Tracker, detail.ID, tab),
		Form:          form,
		PriorityCodes: priorities,
		RoleCodes:     roles,
	}, true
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

// trackerForm resolves the actor and parses a size-limited form body.
func (h *Handler) trackerForm(w http.ResponseWriter, r *http.Request) (tracker.Actor, bool) {
	actor, ok := h.trackerActor(w, r)
	if !ok {
		return tracker.Actor{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBodyBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return tracker.Actor{}, false
	}
	return actor, true
}

// projectForm is trackerForm plus the {project} path value.
func (h *Handler) projectForm(w http.ResponseWriter, r *http.Request) (tracker.Actor, int64, bool) {
	actor, ok := h.trackerForm(w, r)
	if !ok {
		return tracker.Actor{}, 0, false
	}
	projectID, ok := pathID(r, "project")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return tracker.Actor{}, 0, false
	}
	return actor, projectID, true
}

// formFailed answers a rejected form: a validation error re-renders the page
// through rerender with the posted values and a localized field message;
// anything else goes to trackerError.
func (h *Handler) formFailed(
	w http.ResponseWriter,
	r *http.Request,
	err error,
	form string,
	rerender func(formState),
) {
	verr, isValidation := errors.AsType[*tracker.ValidationError](err)
	if !isValidation {
		h.trackerError(w, r, err)
		return
	}

	lang, _ := i18n.Resolve(r)
	state := newFormState()
	values := make(map[string]string, len(r.PostForm))
	for key, posted := range r.PostForm {
		values[key] = strings.Join(posted, ",")
	}
	state.set(form, values)
	state.errors[form] = map[string]string{
		verr.Field: validationMessage(i18n.Get(lang).Tracker, verr),
	}
	rerender(state)
}

// trackerError maps tracker errors to HTTP answers: not found 404, role
// violation 403, archived 409, anything else is logged and answered 503
// without detail.
func (h *Handler) trackerError(w http.ResponseWriter, r *http.Request, err error) {
	lang, _ := i18n.Resolve(r)
	status, message := trackerStatus(i18n.Get(lang).Tracker, err)
	if status == http.StatusServiceUnavailable {
		h.logger.ErrorContext(r.Context(), "tracker request failed", "err", err)
	}
	http.Error(w, message, status)
}

// trackerStatus picks the HTTP status and user-facing message for err.
func trackerStatus(text i18n.TrackerText, err error) (int, string) {
	switch {
	case errors.Is(err, tracker.ErrNotFound):
		return http.StatusNotFound, text.ErrNotFound
	case errors.Is(err, tracker.ErrForbidden):
		return http.StatusForbidden, text.ErrForbidden
	case errors.Is(err, tracker.ErrArchived):
		return http.StatusConflict, text.ErrArchived
	case errors.Is(err, tracker.ErrClosed):
		return http.StatusConflict, text.ErrClosed
	case errors.Is(err, tracker.ErrSuperseded):
		return http.StatusConflict, text.ErrSuperseded
	default:
		if verr, ok := errors.AsType[*tracker.ValidationError](err); ok {
			return http.StatusUnprocessableEntity, validationMessage(text, verr)
		}
		return http.StatusServiceUnavailable, text.ErrService
	}
}

func validationMessage(text i18n.TrackerText, verr *tracker.ValidationError) string {
	switch verr.Reason {
	case tracker.ReasonTooLong:
		return text.ErrTooLong
	case tracker.ReasonInvalid:
		return text.ErrInvalid
	case tracker.ReasonUnknownUser:
		return text.ErrUnknownUser
	case tracker.ReasonLastManager:
		return text.ErrLastManager
	case tracker.ReasonTooMany:
		return text.ErrTooMany
	case tracker.ReasonActiveExists:
		return text.ErrActiveExists
	case tracker.ReasonNoSteps:
		return text.ErrNoSteps
	default:
		return text.ErrRequired
	}
}

func projectTabs(text i18n.TrackerText, projectID int64, active string) []tabLink {
	base := projectPath(projectID)
	return []tabLink{
		{Href: base, Label: text.TabOverview, IsActive: active == tabOverview},
		{Href: base + "/requirements", Label: text.TabRequirements, IsActive: active == tabRequirements},
		{Href: base + "/tests", Label: text.TabTests, IsActive: active == tabTests},
		{Href: base + "/sprints", Label: text.TabSprints, IsActive: active == tabSprints},
		{Href: base + "/board", Label: text.TabBoard, IsActive: active == tabBoard},
	}
}

func projectInput(form url.Values) tracker.ProjectInput {
	return tracker.ProjectInput{
		Name:        form.Get("name"),
		Description: form.Get("description"),
	}
}

// isArchiveAction tells an .../archive route from its .../restore twin.
func isArchiveAction(r *http.Request) bool {
	return strings.HasSuffix(r.URL.Path, "/archive")
}

// pathID parses a positive numeric path value.
func pathID(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// formID parses a positive numeric form or query value; anything else is 0.
func formID(form url.Values, name string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(form.Get(name)), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// redirectTo answers a successful form post with 303 See Other. Every target
// comes from projectPath and its siblings: the constant /tracker/ prefix plus
// decimal ids, never request text. The check below keeps that invariant
// explicit; anything else is a programming error and answers 500.
func redirectTo(w http.ResponseWriter, r *http.Request, target string) {
	if !strings.HasPrefix(target, trackerPath+"/") {
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	//nolint:gosec // G710: target is a local /tracker/ path built from int64 ids, checked above.
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func projectPath(id int64) string {
	return "/tracker/projects/" + strconv.FormatInt(id, 10)
}
