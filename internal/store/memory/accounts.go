package memory

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
)

var _ account.Store = (*Store)(nil)

// CreateAccount implements account.CredentialStore.
func (s *Store) CreateAccount(_ context.Context, acct account.NewAccount) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for key := range s.passwords {
		if strings.EqualFold(s.users[key].Email, acct.Email) {
			return account.ErrEmailTaken
		}
	}
	s.users[acct.UserKey] = tracker.User{Key: acct.UserKey, Email: acct.Email, Name: acct.Name}
	s.passwords[acct.UserKey] = acct.PasswordHash
	return nil
}

// Credentials implements account.CredentialStore.
func (s *Store) Credentials(_ context.Context, email string) (account.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, key := range slices.Sorted(maps.Keys(s.passwords)) {
		if strings.EqualFold(s.users[key].Email, email) {
			return account.Credentials{UserKey: key, PasswordHash: s.passwords[key]}, nil
		}
	}
	return account.Credentials{}, account.ErrNotFound
}

// CreateSession implements account.SessionStore.
func (s *Store) CreateSession(_ context.Context, session account.Session) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	session.TokenHash = slices.Clone(session.TokenHash)
	s.sessions[string(session.TokenHash)] = session
	return nil
}

// SessionUser implements account.SessionStore.
func (s *Store) SessionUser(_ context.Context, tokenHash []byte, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	session, ok := s.sessions[string(tokenHash)]
	if !ok || !now.Before(session.ExpiresAt) {
		return "", account.ErrNotFound
	}
	return session.UserKey, nil
}

// DeleteSession implements account.SessionStore.
func (s *Store) DeleteSession(_ context.Context, tokenHash []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.sessions, string(tokenHash))
	return nil
}

// DeleteExpiredSessions implements account.SessionStore.
func (s *Store) DeleteExpiredSessions(_ context.Context, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	maps.DeleteFunc(s.sessions, func(_ string, session account.Session) bool {
		return !now.Before(session.ExpiresAt)
	})
	return nil
}
