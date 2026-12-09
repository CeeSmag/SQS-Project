package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// SessionLifetime bounds how long a sign-in lasts before the user has to
	// sign in again.
	SessionLifetime = 12 * time.Hour

	// DefaultHashIterations is the PBKDF2-HMAC-SHA256 work factor OWASP
	// recommends for new password hashes.
	DefaultHashIterations = 600_000

	tokenBytes       = 32
	userKeyPrefix    = "acct-"
	minPasswordRunes = 8
	maxPasswordRunes = 128
	maxNameRunes     = 80
	maxEmailBytes    = 254
)

// Options tunes a Service. The zero value is right for production.
type Options struct {
	// HashIterations is the PBKDF2 work factor for new password hashes; zero
	// means DefaultHashIterations. Tests lower it to stay fast. Existing
	// hashes keep the work factor they were made with.
	HashIterations int
}

// Service signs users up, in and out. It is safe for concurrent use.
type Service struct {
	store      Store
	iterations int
	// dummyHash is checked when the email is unknown, so a failed sign-in
	// takes as long whether or not the account exists.
	dummyHash string
	limiter   *limiter
}

// NewService returns a Service backed by store. It fails only if the
// password hasher cannot run.
func NewService(store Store, opts Options) (*Service, error) {
	iterations := opts.HashIterations
	if iterations <= 0 {
		iterations = DefaultHashIterations
	}

	dummyHash, err := hashPassword(rand.Text(), iterations)
	if err != nil {
		return nil, fmt.Errorf("preparing password hasher: %w", err)
	}

	return &Service{
		store:      store,
		iterations: iterations,
		dummyHash:  dummyHash,
		limiter:    newLimiter(),
	}, nil
}

// SignUp creates an account and starts a session for it, returning the
// session token for the cookie. It returns a *ValidationError for a bad name,
// email or password and ErrEmailTaken when the email already has an account.
func (s *Service) SignUp(ctx context.Context, in SignUpInput) (string, error) {
	name := strings.TrimSpace(in.Name)
	email := normalizeEmail(in.Email)
	if err := validateSignUp(name, email, in.Password); err != nil {
		return "", err
	}

	hash, err := hashPassword(in.Password, s.iterations)
	if err != nil {
		return "", err
	}

	userKey := userKeyPrefix + rand.Text()
	err = s.store.CreateAccount(ctx, NewAccount{
		UserKey:      userKey,
		Email:        email,
		Name:         name,
		PasswordHash: hash,
	})
	if err != nil {
		return "", fmt.Errorf("creating account: %w", err)
	}

	return s.startSession(ctx, userKey)
}

// LogIn checks the email and password and starts a session, returning the
// session token for the cookie. It returns ErrInvalidCredentials for an
// unknown email or a wrong password and ErrTooManyAttempts while the email
// is locked after repeated failures.
func (s *Service) LogIn(ctx context.Context, email, password string) (string, error) {
	email = normalizeEmail(email)
	now := time.Now()
	if s.limiter.isLocked(email, now) {
		return "", ErrTooManyAttempts
	}

	creds, err := s.store.Credentials(ctx, email)
	switch {
	case errors.Is(err, ErrNotFound):
		// Spend the same hashing time as a real check so response timing
		// does not reveal which emails have accounts.
		if _, verifyErr := verifyPassword(password, s.dummyHash); verifyErr != nil {
			return "", verifyErr
		}
		s.limiter.fail(email, now)
		return "", ErrInvalidCredentials
	case err != nil:
		return "", fmt.Errorf("loading credentials: %w", err)
	}

	ok, err := verifyPassword(password, creds.PasswordHash)
	if err != nil {
		return "", fmt.Errorf("checking password: %w", err)
	}
	if !ok {
		s.limiter.fail(email, now)
		return "", ErrInvalidCredentials
	}

	s.limiter.reset(email)
	return s.startSession(ctx, creds.UserKey)
}

// Authenticate returns the user key of the live session for token. It
// returns ErrNotFound for a malformed, unknown or expired token; other
// errors come from the store.
func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	tokenHash, ok := hashToken(token)
	if !ok {
		return "", ErrNotFound
	}
	userKey, err := s.store.SessionUser(ctx, tokenHash, time.Now())
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("loading session: %w", err)
	}
	return userKey, nil
}

// LogOut ends the session for token. A malformed or unknown token is not an
// error: the user is signed out either way.
func (s *Service) LogOut(ctx context.Context, token string) error {
	tokenHash, ok := hashToken(token)
	if !ok {
		return nil
	}
	if err := s.store.DeleteSession(ctx, tokenHash); err != nil {
		return fmt.Errorf("deleting session: %w", err)
	}
	return nil
}

// startSession stores a new session for userKey and returns its token. It
// first clears expired sessions, which keeps the table small without a
// background job.
func (s *Service) startSession(ctx context.Context, userKey string) (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	tokenHash := sha256.Sum256(raw)

	now := time.Now()
	if err := s.store.DeleteExpiredSessions(ctx, now); err != nil {
		return "", fmt.Errorf("deleting expired sessions: %w", err)
	}
	err := s.store.CreateSession(ctx, Session{
		TokenHash: tokenHash[:],
		UserKey:   userKey,
		ExpiresAt: now.Add(SessionLifetime),
	})
	if err != nil {
		return "", fmt.Errorf("creating session: %w", err)
	}
	return token, nil
}

// hashToken decodes a cookie token and returns the SHA-256 of its bytes. It
// reports false for anything that is not a token this service issued, so
// junk cookies never reach the store.
func hashToken(token string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, false
	}
	sum := sha256.Sum256(raw)
	return sum[:], true
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateSignUp(name, email, password string) error {
	nameRunes := utf8.RuneCountInString(name)
	passwordRunes := utf8.RuneCountInString(password)
	switch {
	case name == "":
		return &ValidationError{Field: "name", Reason: ReasonRequired}
	case nameRunes > maxNameRunes:
		return &ValidationError{Field: "name", Reason: ReasonTooLong}
	case email == "":
		return &ValidationError{Field: "email", Reason: ReasonRequired}
	case len(email) > maxEmailBytes || !isPlainAddress(email):
		return &ValidationError{Field: "email", Reason: ReasonInvalid}
	case password == "":
		return &ValidationError{Field: "password", Reason: ReasonRequired}
	case passwordRunes < minPasswordRunes:
		return &ValidationError{Field: "password", Reason: ReasonTooShort}
	case passwordRunes > maxPasswordRunes:
		return &ValidationError{Field: "password", Reason: ReasonTooLong}
	default:
		return nil
	}
}

// isPlainAddress accepts a bare address such as ada@example.edu and rejects
// display-name forms ("Ada <ada@example.edu>") and anything unparsable.
func isPlainAddress(email string) bool {
	addr, err := mail.ParseAddress(email)
	return err == nil && addr.Name == "" && addr.Address == email
}
