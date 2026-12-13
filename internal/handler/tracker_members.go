package handler

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/ceesmag/sqs-project/internal/tracker"
)

type trackerMembersView struct {
	projectView
	// Lead says how many people work on the project.
	Lead   string
	Groups []roleGroup
}

// roleGroup is a role and the members who have it.
type roleGroup struct {
	RoleCode string
	Members  []memberRow
	// IsLocked marks a group whose only member is the last manager, who
	// can neither change role nor leave.
	IsLocked bool
}

// TrackerMembers shows who works on a project, grouped by role, at
// GET /tracker/projects/{project}/members. Every member may read it; the
// manager gets the forms.
func (h *Handler) TrackerMembers(w http.ResponseWriter, r *http.Request) {
	h.renderMembers(w, r, http.StatusOK, newFormState())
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
	h.afterMemberForm(w, r, err, "member", projectID)
}

// TrackerChangeMember handles POST /tracker/projects/{project}/members/role
// (change a member's role) and /members/remove.
func (h *Handler) TrackerChangeMember(w http.ResponseWriter, r *http.Request) {
	actor, projectID, ok := h.projectForm(w, r)
	if !ok {
		return
	}
	userKey := r.PostForm.Get("user_key")

	if !strings.HasSuffix(r.URL.Path, "/remove") {
		role := tracker.ParseRole(r.PostForm.Get("role"))
		err := h.tracker.SetMemberRole(r.Context(), actor, projectID, userKey, role)
		h.afterMemberForm(w, r, err, "members", projectID)
		return
	}

	err := h.tracker.RemoveMember(r.Context(), actor, projectID, userKey)
	if err == nil && userKey == actor.UserKey {
		// Whoever leaves a project can no longer open its pages.
		setNotice(w, r)
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	h.afterMemberForm(w, r, err, "members", projectID)
}

func (h *Handler) afterMemberForm(w http.ResponseWriter, r *http.Request, err error, form string, projectID int64) {
	if err != nil {
		h.formFailed(w, r, err, form, func(state formState) {
			h.renderMembers(w, r, http.StatusUnprocessableEntity, state)
		})
		return
	}
	redirectTo(w, r, projectPath(projectID)+"/members")
}

func (h *Handler) renderMembers(w http.ResponseWriter, r *http.Request, status int, form formState) {
	actor, detail, view, ok := h.loadProjectView(w, r, tabMembers, "", form)
	if !ok {
		return
	}

	text := view.T.Tracker
	lead := text.MembersLead
	if len(detail.Members) == 1 {
		lead = text.MembersLeadOne
	}
	form.setDefault("member", map[string]string{"role": tracker.RoleAnalyst.Code()})
	view.PageTitle = text.TabMembers + " — " + view.PageTitle

	h.render(w, r, status, "tracker_members.html", trackerMembersView{
		projectView: view,
		Lead:        fmt.Sprintf(lead, len(detail.Members), detail.Name),
		Groups:      roleGroups(memberRows(text, actor, detail.Members)),
	})
}

// roleGroups splits members by role. Roles nobody has are kept, so the page
// shows what is missing from the team.
func roleGroups(members []memberRow) []roleGroup {
	groups := make([]roleGroup, 0, len(tracker.Roles()))
	for _, role := range tracker.Roles() {
		group := roleGroup{RoleCode: role.Code(), Members: make([]memberRow, 0, len(members))}
		for _, m := range members {
			if m.RoleCode == group.RoleCode {
				group.Members = append(group.Members, m)
			}
		}
		group.IsLocked = role == tracker.RoleManager && len(group.Members) == 1
		groups = append(groups, group)
	}
	return groups
}
