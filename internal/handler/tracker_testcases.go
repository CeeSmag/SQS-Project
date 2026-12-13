package handler

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

// testCaseFilterView echoes the active filter back into the filter form.
type testCaseFilterView struct {
	RequirementID int64
	Query         string
	Archived      bool
	IsFiltered    bool
}

type trackerTestCasesView struct {
	projectView
	Items []tracker.TestCaseItem
	// Requirements fill the filter select; RequirementChoices are the active
	// ones a new test case may link to.
	Requirements       []tracker.RequirementItem
	RequirementChoices []tracker.RequirementItem
	Filter             testCaseFilterView
}

type trackerTestCaseView struct {
	projectView
	Item tracker.TestCaseDetail
	// RequirementChoices are the requirements the test case may link to:
	// active ones plus those it already links to.
	RequirementChoices []tracker.RequirementItem
	Runs               []tracker.RunSummary
}

// TrackerTestCases lists and filters test cases and offers the new test case
// form at GET /tracker/projects/{project}/tests.
func (h *Handler) TrackerTestCases(w http.ResponseWriter, r *http.Request) {
	h.renderTestCases(w, r, http.StatusOK, newFormState())
}

// TrackerCreateTestCase handles POST /tracker/projects/{project}/tests.
func (h *Handler) TrackerCreateTestCase(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	tc, err := h.tracker.CreateTestCase(r.Context(), actor, projectID, testCaseInput(r.PostForm))
	if err != nil {
		h.formFailed(w, r, err, "testcase", func(state formState) {
			h.renderTestCases(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, testCasePath(projectID, tc.ID))
}

// TrackerTestCase shows a test case with its steps at
// GET /tracker/projects/{project}/tests/{test}.
func (h *Handler) TrackerTestCase(w http.ResponseWriter, r *http.Request) {
	h.renderTestCase(w, r, http.StatusOK, newFormState())
}

// TrackerUpdateTestCase handles POST .../tests/{test}.
func (h *Handler) TrackerUpdateTestCase(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	err := h.tracker.UpdateTestCase(r.Context(), actor, projectID, testCaseID, testCaseInput(r.PostForm))
	h.afterTestCaseForm(w, r, err, "testcase", testCasePath(projectID, testCaseID))
}

// TrackerArchiveTestCase handles POST .../tests/{test}/archive and /restore.
func (h *Handler) TrackerArchiveTestCase(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	err := h.tracker.SetTestCaseArchived(r.Context(), actor, projectID, testCaseID, isArchiveAction(r))
	h.afterTestCaseForm(w, r, err, "testcase", testCasePath(projectID, testCaseID))
}

// TrackerCopyTestCase handles POST .../tests/{test}/copy and opens the copy.
func (h *Handler) TrackerCopyTestCase(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	tc, err := h.tracker.CopyTestCase(r.Context(), actor, projectID, testCaseID, r.PostForm.Get("title"))
	if err != nil {
		h.afterTestCaseForm(w, r, err, "copy", "")
		return
	}
	redirectTo(w, r, testCasePath(projectID, tc.ID))
}

// TrackerAddStep handles POST .../tests/{test}/steps.
func (h *Handler) TrackerAddStep(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	err := h.tracker.AddStep(r.Context(), actor, projectID, testCaseID, stepInput(r.PostForm))
	h.afterTestCaseForm(w, r, err, "newstep", testCasePath(projectID, testCaseID)+"#steps")
}

// TrackerChangeStep handles the step actions under
// .../tests/{test}/steps/{position}: a bare POST saves the step, and the
// /delete, /up and /down suffixes remove or move it.
func (h *Handler) TrackerChangeStep(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	position, err := strconv.Atoi(r.PathValue("position"))
	if err != nil || position < 1 {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}

	ctx := r.Context()
	switch {
	case strings.HasSuffix(r.URL.Path, "/delete"):
		err = h.tracker.DeleteStep(ctx, actor, projectID, testCaseID, position)
	case strings.HasSuffix(r.URL.Path, "/up"):
		err = h.tracker.MoveStep(ctx, actor, projectID, testCaseID, position, true)
	case strings.HasSuffix(r.URL.Path, "/down"):
		err = h.tracker.MoveStep(ctx, actor, projectID, testCaseID, position, false)
	default:
		err = h.tracker.UpdateStep(ctx, actor, projectID, testCaseID, position, stepInput(r.PostForm))
	}
	h.afterTestCaseForm(w, r, err, stepFormKey(position), testCasePath(projectID, testCaseID)+"#steps")
}

func (h *Handler) afterTestCaseForm(w http.ResponseWriter, r *http.Request, err error, form, next string) {
	if err != nil {
		h.formFailed(w, r, err, form, func(state formState) {
			h.renderTestCase(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, next)
}

func (h *Handler) renderTestCases(w http.ResponseWriter, r *http.Request, status int, form formState) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabTests, "", form)
	if !ok {
		return
	}
	filter := testCaseFilter(r.URL.Query())

	items, err := h.tracker.TestCases(r.Context(), actor, detail.ID, filter)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	requirements, err := h.tracker.Requirements(r.Context(), actor, detail.ID, tracker.RequirementFilter{IncludeArchived: true})
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	defaults := map[string]string{}
	if filter.RequirementID != 0 {
		defaults["requirements"] = strconv.FormatInt(filter.RequirementID, 10)
	}
	form.setDefault("testcase", defaults)

	view.PageTitle = view.T.Tracker.TabTests + " — " + view.PageTitle
	h.render(w, r, status, "tracker_testcases.html", trackerTestCasesView{
		projectView:        view,
		Items:              items,
		Requirements:       requirements,
		RequirementChoices: linkChoices(requirements, nil),
		Filter: testCaseFilterView{
			RequirementID: filter.RequirementID,
			Query:         strings.TrimSpace(filter.Query),
			Archived:      filter.IncludeArchived,
			IsFiltered:    filter.RequirementID != 0 || filter.Query != "" || filter.IncludeArchived,
		},
	})
}

func (h *Handler) renderTestCase(w http.ResponseWriter, r *http.Request, status int, form formState) {
	testCaseID, ok := pathID(r, "test")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, detail, view, ok := h.loadProjectView(w, r, tabTests, "", form)
	if !ok {
		return
	}
	item, err := h.tracker.TestCase(r.Context(), actor, detail.ID, testCaseID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	requirements, err := h.tracker.Requirements(r.Context(), actor, detail.ID, tracker.RequirementFilter{IncludeArchived: true})
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	runs, err := h.tracker.TestCaseRuns(r.Context(), actor, detail.ID, testCaseID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	linked := make([]string, 0, len(item.Requirements))
	linkedIDs := make([]int64, 0, len(item.Requirements))
	for _, requirement := range item.Requirements {
		linked = append(linked, strconv.FormatInt(requirement.ID, 10))
		linkedIDs = append(linkedIDs, requirement.ID)
	}
	form.setDefault("testcase", map[string]string{
		"title":        item.Title,
		"description":  item.Description,
		"requirements": strings.Join(linked, ","),
	})
	for _, step := range item.Steps {
		form.setDefault(stepFormKey(step.Position), map[string]string{
			"action":   step.Action,
			"expected": step.Expected,
		})
	}

	view.Crumbs = itemCrumbs(projectPath(detail.ID)+"/tests", view.T.Tracker.TabTests, item.Code())
	view.PageTitle = item.Code() + " " + item.Title + " — " + view.PageTitle
	h.render(w, r, status, "tracker_testcase.html", trackerTestCaseView{
		projectView:        view,
		Item:               item,
		RequirementChoices: linkChoices(requirements, linkedIDs),
		Runs:               runs,
	})
}

// testCaseFilter reads ?requirement=&q=&archived=1.
func testCaseFilter(query url.Values) tracker.TestCaseFilter {
	return tracker.TestCaseFilter{
		RequirementID:   formID(query, "requirement"),
		Query:           query.Get("q"),
		IncludeArchived: query.Get("archived") == "1",
	}
}

// linkChoices keeps the requirements a test case may link to: active ones
// plus those in keep, even when archived.
func linkChoices(requirements []tracker.RequirementItem, keep []int64) []tracker.RequirementItem {
	out := make([]tracker.RequirementItem, 0, len(requirements))
	for _, requirement := range requirements {
		if !requirement.IsArchived() || slices.Contains(keep, requirement.ID) {
			out = append(out, requirement)
		}
	}
	return out
}

func testCaseInput(form url.Values) tracker.TestCaseInput {
	ids := make([]int64, 0, len(form["requirements"]))
	for _, value := range form["requirements"] {
		// An unparsable id becomes 0, which the service rejects as invalid.
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			id = 0
		}
		ids = append(ids, id)
	}
	return tracker.TestCaseInput{
		Title:          form.Get("title"),
		Description:    form.Get("description"),
		RequirementIDs: ids,
	}
}

func stepInput(form url.Values) tracker.StepInput {
	return tracker.StepInput{
		Action:   form.Get("action"),
		Expected: form.Get("expected"),
	}
}

// stepFormKey names the edit form of the step at position, so a rejected
// edit re-opens with the user's input.
func stepFormKey(position int) string {
	return "step-" + strconv.Itoa(position)
}

func testCasePath(projectID, testCaseID int64) string {
	return projectPath(projectID) + "/tests/" + strconv.FormatInt(testCaseID, 10)
}
