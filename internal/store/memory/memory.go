// Package memory is an in-process tracker.Store used by tests and by local runs
// without DATABASE_URL. Data lives only as long as the process, so it must not
// back a deployed service: there each replica would hold different data.
package memory

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

var _ tracker.Store = (*Store)(nil)

type membershipKey struct {
	projectID int64
	userKey   string
}

// Store keeps tracker data in maps guarded by one mutex.
type Store struct {
	mu          sync.Mutex
	now         func() time.Time
	nextID      int64
	users       map[string]tracker.User
	projects    map[int64]tracker.Project
	memberships map[membershipKey]tracker.Role
}

// New returns an empty Store.
func New() *Store {
	return &Store{
		now:         time.Now,
		users:       make(map[string]tracker.User),
		projects:    make(map[int64]tracker.Project),
		memberships: make(map[membershipKey]tracker.Role),
	}
}

// UpsertUser implements tracker.UserStore.
func (s *Store) UpsertUser(_ context.Context, user tracker.User) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.users[user.Key] = user
	return nil
}

// CreateProject implements tracker.ProjectStore.
func (s *Store) CreateProject(_ context.Context, project tracker.Project) (tracker.Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.nextID++
	project.ID = s.nextID
	project.CreatedAt = s.now()
	s.projects[project.ID] = project

	if _, ok := s.users[project.CreatedBy]; !ok {
		s.users[project.CreatedBy] = tracker.User{Key: project.CreatedBy}
	}
	s.memberships[membershipKey{projectID: project.ID, userKey: project.CreatedBy}] = tracker.RoleManager
	return project, nil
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

func (s *Store) memberCountLocked(projectID int64) int {
	count := 0
	for key := range s.memberships {
		if key.projectID == projectID {
			count++
		}
	}
	return count
}
