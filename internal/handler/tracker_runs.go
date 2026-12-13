package handler

import (
	"net/http"
	"strconv"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

type trackerRunView struct {
	projectView
	Run tracker.RunDetail
	// CanRecord is true when the actor may record results and this is the
	// latest run of an active test case.
	CanRecord    bool
	OutcomeCodes []string
}

// TrackerStartRun handles POST .../tests/{test}/runs and opens the new run.
func (h *Handler) TrackerStartRun(w http.ResponseWriter, r *http.Request) {
	actor, projectID, testCaseID, ok := h.childForm(w, r, "test")
	if !ok {
		return
	}
	run, err := h.tracker.StartRun(r.Context(), actor, projectID, testCaseID)
	if err != nil {
		h.afterTestCaseForm(w, r, err, "run", "")
		return
	}
	redirectTo(w, r, runPath(projectID, run.ID))
}

// TrackerRun shows a run's steps and the result form at
// GET /tracker/projects/{project}/runs/{run}.
func (h *Handler) TrackerRun(w http.ResponseWriter, r *http.Request) {
	h.renderRun(w, r, http.StatusOK, newFormState())
}

// TrackerRecordStep handles POST .../runs/{run}/steps/{position}: QA records
// the step's outcome and note.
func (h *Handler) TrackerRecordStep(w http.ResponseWriter, r *http.Request) {
	actor, projectID, runID, ok := h.childForm(w, r, "run")
	if !ok {
		return
	}
	position, err := strconv.Atoi(r.PathValue("position"))
	if err != nil || position < 1 {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}

	result := tracker.StepResult{
		Outcome: tracker.ParseStepOutcome(r.PostForm.Get("outcome")),
		Note:    r.PostForm.Get("note"),
	}
	err = h.tracker.RecordStepResult(r.Context(), actor, projectID, runID, position, result)
	if err != nil {
		h.formFailed(w, r, err, resultFormKey(position), func(state formState) {
			h.renderRun(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, runPath(projectID, runID)+"#step-"+strconv.Itoa(position))
}

func (h *Handler) renderRun(w http.ResponseWriter, r *http.Request, status int, form formState) {
	runID, ok := pathID(r, "run")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, detail, view, ok := h.loadProjectView(w, r, tabTests, "", form)
	if !ok {
		return
	}
	run, err := h.tracker.Run(r.Context(), actor, detail.ID, runID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	for _, step := range run.Steps {
		form.setDefault(resultFormKey(step.Position), map[string]string{
			"outcome": step.Outcome.Code(),
			"note":    step.Note,
		})
	}
	outcomes := []string{
		tracker.StepPassed.Code(),
		tracker.StepFailed.Code(),
		tracker.StepNotRun.Code(),
	}

	view.Crumbs = []tabLink{
		{Href: projectPath(detail.ID) + "/tests", Label: view.T.Tracker.TabTests},
		{Href: testCasePath(detail.ID, run.TestCase.ID), Label: run.TestCase.Code()},
		{Label: view.T.Tracker.RunLabel + " #" + strconv.Itoa(run.Seq), IsActive: true},
	}
	view.PageTitle = run.Code() + " " + run.TestCase.Title + " — " + view.PageTitle
	h.render(w, r, status, "tracker_run.html", trackerRunView{
		projectView:  view,
		Run:          run,
		CanRecord:    view.Can.RunTests && run.IsLatest && !run.TestCase.IsArchived(),
		OutcomeCodes: outcomes,
	})
}

// resultFormKey names the result form of the step at position.
func resultFormKey(position int) string {
	return "result-" + strconv.Itoa(position)
}

func runPath(projectID, runID int64) string {
	return projectPath(projectID) + "/runs/" + strconv.FormatInt(runID, 10)
}
