package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

// apiError is the JSON body of every failed API call. Code is stable for
// programs; Message is localized for people.
type apiError struct {
	Code    string `json:"error"`
	Message string `json:"message"`
}

type apiEpicRef struct {
	ID    int64  `json:"id"`
	Code  string `json:"code"`
	Title string `json:"title"`
}

type apiRequirement struct {
	ID        int64      `json:"id"`
	Code      string     `json:"code"`
	Title     string     `json:"title"`
	Epic      apiEpicRef `json:"epic"`
	Priority  string     `json:"priority"`
	Status    string     `json:"status"`
	TestCount int        `json:"test_count"`
	Archived  bool       `json:"archived"`
	UpdatedAt time.Time  `json:"updated_at"`
}

type apiRequirementList struct {
	Requirements []apiRequirement `json:"requirements"`
}

// APIRequirements answers GET /api/v1/projects/{project}/requirements with the
// project's requirements as JSON. It takes the same filters as the page
// (?epic=&priority=&status=&q=&archived=1).
func (h *Handler) APIRequirements(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.apiProject(w, r)
	if !ok {
		return
	}
	items, err := h.tracker.Requirements(r.Context(), actor, projectID, requirementFilter(r.URL.Query()))
	if err != nil {
		h.apiFail(w, r, err)
		return
	}

	out := apiRequirementList{Requirements: make([]apiRequirement, 0, len(items))}
	for _, item := range items {
		out.Requirements = append(out.Requirements, apiRequirementFrom(item))
	}
	h.writeJSON(w, r, http.StatusOK, out)
}

// APIArchiveRequirement answers DELETE
// /api/v1/projects/{project}/requirements/{requirement}. Requirements are
// archived, never erased, so their test history stays traceable. QA members
// get 403.
func (h *Handler) APIArchiveRequirement(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.apiProject(w, r)
	if !ok {
		return
	}
	requirementID, ok := pathID(r, "requirement")
	if !ok {
		h.apiFail(w, r, tracker.ErrNotFound)
		return
	}
	if err := h.tracker.SetRequirementArchived(r.Context(), actor, projectID, requirementID, true); err != nil {
		h.apiFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// apiProject resolves the actor and the {project} path value for an API call.
func (h *Handler) apiProject(w http.ResponseWriter, r *http.Request) (tracker.Actor, int64, bool) {
	if h.tracker == nil {
		h.apiFail(w, r, tracker.ErrNotFound)
		return tracker.Actor{}, 0, false
	}
	// The same sign-in as the pages (built-in accounts, else SSO): the local
	// user acts only when sign-in is off, never for a signed-in account.
	actor := tracker.Actor{UserKey: tracker.LocalUserKey}
	if signIn := h.signIn(); signIn != nil {
		userKey, ok := signIn.UserKey(r)
		if !ok {
			h.writeJSON(w, r, http.StatusUnauthorized, apiError{
				Code:    "unauthorized",
				Message: http.StatusText(http.StatusUnauthorized),
			})
			return tracker.Actor{}, 0, false
		}
		actor.UserKey = userKey
	}

	projectID, ok := pathID(r, "project")
	if !ok {
		h.apiFail(w, r, tracker.ErrNotFound)
		return tracker.Actor{}, 0, false
	}
	return actor, projectID, true
}

// apiFail writes err as a JSON apiError with the same status the pages use.
func (h *Handler) apiFail(w http.ResponseWriter, r *http.Request, err error) {
	lang, _ := i18n.Resolve(r)
	status, message := trackerStatus(i18n.Get(lang).Tracker, err)
	if status == http.StatusServiceUnavailable {
		h.logger.ErrorContext(r.Context(), "tracker api request failed", "err", err)
	}

	code := "unavailable"
	switch {
	case errors.Is(err, tracker.ErrNotFound):
		code = "not_found"
	case errors.Is(err, tracker.ErrForbidden):
		code = "forbidden"
	case errors.Is(err, tracker.ErrArchived):
		code = "archived"
	case errors.Is(err, tracker.ErrClosed):
		code = "closed"
	case errors.Is(err, tracker.ErrSuperseded):
		code = "superseded"
	case status == http.StatusUnprocessableEntity:
		code = "invalid"
	}
	h.writeJSON(w, r, status, apiError{Code: code, Message: message})
}

// writeJSON encodes v before writing, so an encoding failure still yields a
// clean 500 instead of a half-written body.
func (h *Handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		h.logger.ErrorContext(r.Context(), "encoding json failed", "err", err)
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if _, err := buf.WriteTo(w); err != nil {
		h.logger.ErrorContext(r.Context(), "writing json response failed", "err", err)
	}
}

func apiRequirementFrom(item tracker.RequirementItem) apiRequirement {
	return apiRequirement{
		ID:    item.ID,
		Code:  item.Code(),
		Title: item.Title,
		Epic: apiEpicRef{
			ID:    item.Epic.ID,
			Code:  item.Epic.Code(),
			Title: item.Epic.Title,
		},
		Priority:  item.Priority.Code(),
		Status:    item.Status.Code(),
		TestCount: item.TestCount,
		Archived:  item.IsArchived(),
		UpdatedAt: item.UpdatedAt,
	}
}
