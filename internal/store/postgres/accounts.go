package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
)

// accountEmailIndex is the unique index that keeps one password account per
// email (migration 0005).
const accountEmailIndex = "users_account_email_idx"

var _ account.Store = (*Store)(nil)

// CreateAccount implements account.CredentialStore.
func (s *Store) CreateAccount(ctx context.Context, acct account.NewAccount) error {
	const query = `INSERT INTO users (user_key, email, name, password_hash) VALUES ($1, $2, $3, $4)`
	_, err := s.pool.Exec(ctx, query, acct.UserKey, acct.Email, acct.Name, acct.PasswordHash)
	if isUniqueViolation(err, accountEmailIndex) {
		return account.ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("inserting account: %w", err)
	}
	return nil
}

// Credentials implements account.CredentialStore.
func (s *Store) Credentials(ctx context.Context, email string) (account.Credentials, error) {
	const query = `SELECT user_key, password_hash FROM users
		WHERE password_hash <> '' AND lower(email) = lower($1)`

	var creds account.Credentials
	err := s.pool.QueryRow(ctx, query, email).Scan(&creds.UserKey, &creds.PasswordHash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return account.Credentials{}, account.ErrNotFound
		}
		return account.Credentials{}, fmt.Errorf("querying credentials: %w", err)
	}
	return creds, nil
}

// CreateSession implements account.SessionStore.
func (s *Store) CreateSession(ctx context.Context, session account.Session) error {
	const query = `INSERT INTO sessions (token_hash, user_key, expires_at) VALUES ($1, $2, $3)`
	if _, err := s.pool.Exec(ctx, query, session.TokenHash, session.UserKey, session.ExpiresAt); err != nil {
		return fmt.Errorf("inserting session: %w", err)
	}
	return nil
}

// SessionUser implements account.SessionStore.
func (s *Store) SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (string, error) {
	const query = `SELECT user_key FROM sessions WHERE token_hash = $1 AND expires_at > $2`

	var userKey string
	if err := s.pool.QueryRow(ctx, query, tokenHash, now).Scan(&userKey); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", account.ErrNotFound
		}
		return "", fmt.Errorf("querying session: %w", err)
	}
	return userKey, nil
}

// DeleteSession implements account.SessionStore.
func (s *Store) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions implements account.SessionStore.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now time.Time) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= $1`, now); err != nil {
		return fmt.Errorf("deleting expired sessions: %w", err)
	}
	return nil
}
