package handler

import (
	"net/http"
	"strconv"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// boardColumn is one status column of the sprint board.
type boardColumn struct {
	StatusCode string
	Items      []tracker.RequirementItem
}

type trackerBoardView struct {
	projectView
	HasSprint bool
	Board     tracker.Board
	Columns   []boardColumn
	Sprints   []tracker.SprintSummary
	// Source is the JSON endpoint the page polls for live updates.
	Source string
}

type apiBoardSprint struct {
	ID    int64  `json:"id"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	State string `json:"state"`
}

type apiBoardCard struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	Title         string `json:"title"`
	Priority      string `json:"priority"`
	PriorityLabel string `json:"priority_label"`
	TestCount     int    `json:"test_count"`
}

type apiBoardColumn struct {
	Status       string         `json:"status"`
	Label        string         `json:"label"`
	Requirements []apiBoardCard `json:"requirements"`
}

type apiBoard struct {
	Sprint  apiBoardSprint   `json:"sprint"`
	Columns []apiBoardColumn `json:"columns"`
	Total   int              `json:"total"`
}

// TrackerProjectBoard shows the board of the project's current sprint (the
// active one, or else the newest) at GET /tracker/projects/{project}/board.
func (h *Handler) TrackerProjectBoard(w http.ResponseWriter, r *http.Request) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabBoard, "", newFormState())
	if !ok {
		return
	}
	sprint, found, err := h.tracker.CurrentSprint(r.Context(), actor, detail.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	if !found {
		view.PageTitle = view.T.Tracker.TabBoard + " — " + view.PageTitle
		h.render(w, r, http.StatusOK, "tracker_board.html", trackerBoardView{projectView: view})
		return
	}
	h.renderBoard(w, r, actor, view, sprint.ID)
}

// TrackerBoard shows one sprint's board at
// GET /tracker/projects/{project}/sprints/{sprint}/board.
func (h *Handler) TrackerBoard(w http.ResponseWriter, r *http.Request) {
	sprintID, ok := pathID(r, "sprint")
	if !ok {
		h.trackerError(w, r, tracker.ErrNotFound)
		return
	}
	actor, _, view, ok := h.loadProjectView(w, r, tabBoard, "", newFormState())
	if !ok {
		return
	}
	h.renderBoard(w, r, actor, view, sprintID)
}

// APIBoard answers GET /api/v1/projects/{project}/sprints/{sprint}/board with
// the board as JSON. The board page polls it to stay live.
func (h *Handler) APIBoard(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.apiProject(w, r)
	if !ok {
		return
	}
	sprintID, ok := pathID(r, "sprint")
	if !ok {
		h.apiFail(w, r, tracker.ErrNotFound)
		return
	}
	board, err := h.tracker.Board(r.Context(), actor, projectID, sprintID)
	if err != nil {
		h.apiFail(w, r, err)
		return
	}

	lang, _ := i18n.Resolve(r)
	text := i18n.Get(lang).Tracker
	out := apiBoard{
		Sprint: apiBoardSprint{
			ID:    board.Sprint.ID,
			Code:  board.Sprint.Code(),
			Name:  board.Sprint.Name,
			State: board.Sprint.State.Code(),
		},
		Columns: make([]apiBoardColumn, 0, 3),
		Total:   board.Total(),
	}
	for _, column := range boardColumns(board) {
		cards := make([]apiBoardCard, 0, len(column.Items))
		for _, item := range column.Items {
			cards = append(cards, apiBoardCard{
				ID:            item.ID,
				Code:          item.Code(),
				Title:         item.Title,
				Priority:      item.Priority.Code(),
				PriorityLabel: text.PriorityName(item.Priority.Code()),
				TestCount:     item.TestCount,
			})
		}
		out.Columns = append(out.Columns, apiBoardColumn{
			Status:       column.StatusCode,
			Label:        text.StatusName(column.StatusCode),
			Requirements: cards,
		})
	}
	h.writeJSON(w, r, http.StatusOK, out)
}

func (h *Handler) renderBoard(w http.ResponseWriter, r *http.Request, actor tracker.Actor, view projectView, sprintID int64) {
	board, err := h.tracker.Board(r.Context(), actor, view.Project.ID, sprintID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}
	sprints, err := h.tracker.Sprints(r.Context(), actor, view.Project.ID)
	if err != nil {
		h.trackerError(w, r, err)
		return
	}

	view.PageTitle = board.Sprint.Code() + " " + view.T.Tracker.TabBoard + " — " + view.PageTitle
	h.render(w, r, http.StatusOK, "tracker_board.html", trackerBoardView{
		projectView: view,
		HasSprint:   true,
		Board:       board,
		Columns:     boardColumns(board),
		Sprints:     sprints,
		Source:      boardAPIPath(view.Project.ID, sprintID),
	})
}

// boardColumns orders the board's columns: waiting, failed, verified.
func boardColumns(board tracker.Board) []boardColumn {
	return []boardColumn{
		{StatusCode: tracker.RequirementWaiting.Code(), Items: board.Waiting},
		{StatusCode: tracker.RequirementFailed.Code(), Items: board.Failed},
		{StatusCode: tracker.RequirementVerified.Code(), Items: board.Verified},
	}
}

func boardAPIPath(projectID, sprintID int64) string {
	return "/api/v1/projects/" + strconv.FormatInt(projectID, 10) + "/sprints/" + strconv.FormatInt(sprintID, 10) + "/board"
}
