// Package account implements the tracker's built-in sign-in: accounts with an
// email address and a password, and server-side sessions. It exists because
// the university's VibeHub setup has no single sign-on provider.
//
// Passwords are stored only as salted PBKDF2-SHA256 hashes and session tokens
// only as SHA-256 hashes, so a copy of the database reveals neither. Sessions
// live in the store, which lets them survive restarts and lets sign-out end
// them for real, with no signing secret to configure.
package account

import (
	"context"
	"errors"
	"time"
)

// Validation failure reasons carried by ValidationError.
const (
	ReasonRequired = "required"
	ReasonTooShort = "too_short"
	ReasonTooLong  = "too_long"
	ReasonInvalid  = "invalid"
)

var (
	// ErrInvalidCredentials means the email is unknown or the password is
	// wrong. The two cases are deliberately not told apart.
	ErrInvalidCredentials = errors.New("account: invalid email or password")
	// ErrTooManyAttempts means the email has had too many failed sign-ins
	// recently and is locked until the window ends.
	ErrTooManyAttempts = errors.New("account: too many failed sign-ins")
	// ErrEmailTaken means another account already uses the email address.
	ErrEmailTaken = errors.New("account: email already registered")
	// ErrNotFound means no account or no live session matches. Stores return
	// it; Service.Authenticate returns it for unknown, malformed or expired
	// tokens.
	ErrNotFound = errors.New("account: not found")
)

// ValidationError reports one invalid sign-up field. Reason is a stable code
// (ReasonRequired, ReasonTooShort, ...) that handlers translate for the user.
type ValidationError struct {
	Field  string
	Reason string
}

// Error implements the error interface.
func (e *ValidationError) Error() string {
	return "account: invalid " + e.Field + ": " + e.Reason
}

// SignUpInput is the sign-up form. Email is matched case-insensitively and
// stored in lower case; Password is used exactly as typed.
type SignUpInput struct {
	Name     string
	Email    string
	Password string
}

// NewAccount is a validated account ready to store.
type NewAccount struct {
	UserKey      string
	Email        string
	Name         string
	PasswordHash string
}

// Credentials is what sign-in needs to check a password.
type Credentials struct {
	UserKey      string
	PasswordHash string
}

// Session is a stored sign-in. TokenHash is the SHA-256 of the cookie token;
// the token itself is never stored.
type Session struct {
	TokenHash []byte
	UserKey   string
	ExpiresAt time.Time
}

// CredentialStore keeps password accounts. An account is a tracker user row with
// a password hash, so project managers can add account holders by email.
type CredentialStore interface {
	// CreateAccount stores a new user with a password hash. It returns
	// ErrEmailTaken when another password account has the same email,
	// compared case-insensitively.
	CreateAccount(ctx context.Context, account NewAccount) error
	// Credentials returns the password account for the email, compared
	// case-insensitively, or ErrNotFound.
	Credentials(ctx context.Context, email string) (Credentials, error)
}

// SessionStore keeps server-side sessions.
type SessionStore interface {
	// CreateSession stores a new session.
	CreateSession(ctx context.Context, session Session) error
	// SessionUser returns the user key of the session whose token hash
	// matches and that is still valid at now, or ErrNotFound.
	SessionUser(ctx context.Context, tokenHash []byte, now time.Time) (string, error)
	// DeleteSession removes the session; a missing session is not an error.
	DeleteSession(ctx context.Context, tokenHash []byte) error
	// DeleteExpiredSessions removes every session that expired at or before
	// now, so the table does not grow without bound.
	DeleteExpiredSessions(ctx context.Context, now time.Time) error
}

// Store is everything the account Service needs from storage. The memory
// and PostgreSQL tracker stores implement it.
type Store interface {
	CredentialStore
	SessionStore
}
