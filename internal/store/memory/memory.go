// Package memory is an in-process tracker.Store and account.Store used by
// tests and by local runs without DATABASE_URL. Data lives only as long as the process, so it must not
// back a deployed service: there each replica would hold different data.
package memory

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

var _ tracker.Store = (*Store)(nil)

type membershipKey struct {
	projectID int64
	userKey   string
}

// Store keeps tracker data in maps guarded by one mutex. Records are stored
// and returned by value, so callers never share memory with the store.
type Store struct {
	mu  sync.Mutex
	now func() time.Time
	// lastID holds one counter per table, like PostgreSQL identity columns.
	lastID       map[string]int64
	users        map[string]tracker.User
	projects     map[int64]tracker.Project
	memberships  map[membershipKey]tracker.Role
	epics        map[int64]tracker.Epic
	requirements map[int64]tracker.Requirement
	testCases    map[int64]tracker.TestCase
	steps        map[int64][]tracker.TestStep
	links        map[tracker.Link]struct{}
	sprints      map[int64]tracker.Sprint
	sprintItems  map[tracker.SprintItem]struct{}
	runs         map[int64]tracker.TestRun
	runSteps     map[int64][]tracker.RunStep
	// passwords maps the user key of each password account to its hash.
	passwords map[string]string
	// sessions is keyed by string(token hash).
	sessions map[string]account.Session
}

// New returns an empty Store.
func New() *Store {
	return &Store{
		now:          time.Now,
		lastID:       make(map[string]int64),
		users:        make(map[string]tracker.User),
		projects:     make(map[int64]tracker.Project),
		memberships:  make(map[membershipKey]tracker.Role),
		epics:        make(map[int64]tracker.Epic),
		requirements: make(map[int64]tracker.Requirement),
		testCases:    make(map[int64]tracker.TestCase),
		steps:        make(map[int64][]tracker.TestStep),
		links:        make(map[tracker.Link]struct{}),
		sprints:      make(map[int64]tracker.Sprint),
		sprintItems:  make(map[tracker.SprintItem]struct{}),
		runs:         make(map[int64]tracker.TestRun),
		runSteps:     make(map[int64][]tracker.RunStep),
		passwords:    make(map[string]string),
		sessions:     make(map[string]account.Session),
	}
}

// UpsertUser implements tracker.UserStore.
func (s *Store) UpsertUser(_ context.Context, user tracker.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.users[user.Key] = user
	return nil
}

// FindUser implements tracker.UserStore.
func (s *Store) FindUser(_ context.Context, keyOrEmail string) (tracker.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if user, ok := s.users[keyOrEmail]; ok {
		return user, nil
	}
	// Map order is random; pick the smallest key so duplicate emails resolve
	// the same way every time.
	for _, key := range slices.Sorted(maps.Keys(s.users)) {
		user := s.users[key]
		if user.Email != "" && strings.EqualFold(user.Email, keyOrEmail) {
			return user, nil
		}
	}
	return tracker.User{}, tracker.ErrNotFound
}

// CreateProject implements tracker.ProjectStore.
func (s *Store) CreateProject(_ context.Context, project tracker.Project) (tracker.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	project.ID = s.newIDLocked("projects")
	project.CreatedAt = s.now()
	s.projects[project.ID] = project

	if _, ok := s.users[project.CreatedBy]; !ok {
		s.users[project.CreatedBy] = tracker.User{Key: project.CreatedBy}
	}
	s.memberships[membershipKey{projectID: project.ID, userKey: project.CreatedBy}] = tracker.RoleManager
	return project, nil
}

// UpdateProject implements tracker.ProjectStore.
func (s *Store) UpdateProject(_ context.Context, project tracker.Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.projects[project.ID]
	if !ok {
		return tracker.ErrNotFound
	}
	stored.Name, stored.Description, stored.ArchivedAt = project.Name, project.Description, project.ArchivedAt
	s.projects[project.ID] = stored
	return nil
}

// ProjectsForUser implements tracker.ProjectStore.
func (s *Store) ProjectsForUser(_ context.Context, userKey string) ([]tracker.ProjectSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	summaries := make([]tracker.ProjectSummary, 0)
	for key, role := range s.memberships {
		if key.userKey != userKey {
			continue
		}
		summaries = append(summaries, tracker.ProjectSummary{
			Project:     s.projects[key.projectID],
			Role:        role,
			MemberCount: s.memberCountLocked(key.projectID),
		})
	}

	// Newest first; IDs grow with time, so they break CreatedAt ties.
	slices.SortFunc(summaries, func(a, b tracker.ProjectSummary) int {
		return cmp.Or(b.CreatedAt.Compare(a.CreatedAt), cmp.Compare(b.ID, a.ID))
	})
	return summaries, nil
}

// ProjectMembership implements tracker.ProjectStore.
func (s *Store) ProjectMembership(
	_ context.Context,
	projectID int64,
	userKey string,
) (tracker.Project, tracker.Role, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	project, ok := s.projects[projectID]
	if !ok {
		return tracker.Project{}, tracker.RoleUnknown, tracker.ErrNotFound
	}
	return project, s.memberships[membershipKey{projectID: projectID, userKey: userKey}], nil
}

// Members implements tracker.MemberStore.
func (s *Store) Members(_ context.Context, projectID int64) ([]tracker.Member, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	members := make([]tracker.Member, 0)
	for key, role := range s.memberships {
		if key.projectID != projectID {
			continue
		}
		members = append(members, tracker.Member{User: s.users[key.userKey], Role: role})
	}

	slices.SortFunc(members, func(a, b tracker.Member) int {
		return cmp.Or(
			cmp.Compare(a.Role, b.Role),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.Key, b.Key),
		)
	})
	return members, nil
}

// SetMember implements tracker.MemberStore.
func (s *Store) SetMember(_ context.Context, projectID int64, userKey string, role tracker.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[projectID]; !ok {
		return tracker.ErrNotFound
	}
	if _, ok := s.users[userKey]; !ok {
		return tracker.ErrNotFound
	}
	s.memberships[membershipKey{projectID: projectID, userKey: userKey}] = role
	return nil
}

// RemoveMember implements tracker.MemberStore.
func (s *Store) RemoveMember(_ context.Context, projectID int64, userKey string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.memberships, membershipKey{projectID: projectID, userKey: userKey})
	return nil
}

// CreateEpic implements tracker.EpicStore.
func (s *Store) CreateEpic(_ context.Context, epic tracker.Epic) (tracker.Epic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.projects[epic.ProjectID]; !ok {
		return tracker.Epic{}, tracker.ErrNotFound
	}
	epic.ID = s.newIDLocked("epics")
	epic.Seq = nextSeq(s.epics, epic.ProjectID, func(e tracker.Epic) (int64, int) { return e.ProjectID, e.Seq })
	epic.CreatedAt = s.now()
	epic.UpdatedAt = epic.CreatedAt
	s.epics[epic.ID] = epic
	return epic, nil
}

// UpdateEpic implements tracker.EpicStore.
func (s *Store) UpdateEpic(_ context.Context, epic tracker.Epic) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.epics[epic.ID]
	if !ok || stored.ProjectID != epic.ProjectID {
		return tracker.ErrNotFound
	}
	stored.Title, stored.Description, stored.Priority = epic.Title, epic.Description, epic.Priority
	stored.ArchivedAt = epic.ArchivedAt
	stored.UpdatedAt = s.now()
	s.epics[epic.ID] = stored
	return nil
}

// Epics implements tracker.EpicStore.
func (s *Store) Epics(_ context.Context, projectID int64) ([]tracker.Epic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return inProject(s.epics, projectID, func(e tracker.Epic) (int64, int) { return e.ProjectID, e.Seq }), nil
}

// CreateRequirement implements tracker.RequirementStore.
func (s *Store) CreateRequirement(_ context.Context, requirement tracker.Requirement) (tracker.Requirement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if epic, ok := s.epics[requirement.EpicID]; !ok || epic.ProjectID != requirement.ProjectID {
		return tracker.Requirement{}, tracker.ErrNotFound
	}
	requirement.ID = s.newIDLocked("requirements")
	requirement.Seq = nextSeq(s.requirements, requirement.ProjectID, requirementSeq)
	requirement.CreatedAt = s.now()
	requirement.UpdatedAt = requirement.CreatedAt
	s.requirements[requirement.ID] = requirement
	return requirement, nil
}

// UpdateRequirement implements tracker.RequirementStore.
func (s *Store) UpdateRequirement(_ context.Context, requirement tracker.Requirement) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	stored, ok := s.requirements[requirement.ID]
	if !ok || stored.ProjectID != requirement.ProjectID {
		return tracker.ErrNotFound
	}
	if epic, found := s.epics[requirement.EpicID]; !found || epic.ProjectID != requirement.ProjectID {
		return tracker.ErrNotFound
	}
	stored.EpicID = requirement.EpicID
	stored.Title, stored.Description = requirement.Title, requirement.Description
	stored.AcceptanceCriteria, stored.Priority = requirement.AcceptanceCriteria, requirement.Priority
	stored.ArchivedAt = requirement.ArchivedAt
	stored.UpdatedAt = s.now()
	s.requirements[requirement.ID] = stored
	return nil
}

// Requirements implements tracker.RequirementStore.
func (s *Store) Requirements(_ context.Context, projectID int64) ([]tracker.Requirement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return inProject(s.requirements, projectID, requirementSeq), nil
}

func (s *Store) newIDLocked(table string) int64 {
	s.lastID[table]++
	return s.lastID[table]
}

func (s *Store) memberCountLocked(projectID int64) int {
	count := 0
	for key := range s.memberships {
		if key.projectID == projectID {
			count++
		}
	}
	return count
}

func requirementSeq(r tracker.Requirement) (int64, int) { return r.ProjectID, r.Seq }

// nextSeq returns one more than the highest sequence number in the project.
func nextSeq[T any](records map[int64]T, projectID int64, key func(T) (int64, int)) int {
	highest := 0
	for _, record := range records {
		if project, seq := key(record); project == projectID {
			highest = max(highest, seq)
		}
	}
	return highest + 1
}

// inProject returns the project's records ordered by sequence number, as a
// new non-nil slice.
func inProject[T any](records map[int64]T, projectID int64, key func(T) (int64, int)) []T {
	out := make([]T, 0)
	for _, record := range records {
		if project, _ := key(record); project == projectID {
			out = append(out, record)
		}
	}
	slices.SortFunc(out, func(a, b T) int {
		_, seqA := key(a)
		_, seqB := key(b)
		return cmp.Compare(seqA, seqB)
	})
	return out
}
