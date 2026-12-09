// Package accounttest holds the behaviour every account.Store must share. The
// memory store runs it in every test run and the PostgreSQL store runs it in
// integration tests, so both backends answer the same way.
package accounttest

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"testing"
	"time"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
)

// StoreContract runs the shared store behaviour against fresh stores built by
// newStore. Each subtest gets its own store, so they can run in parallel.
func StoreContract(t *testing.T, newStore func(t *testing.T) account.Store) {
	t.Helper()

	t.Run("credentials match email case-insensitively", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		createAccount(t, store, "acct-ada", "ada@example.edu")
		creds, err := store.Credentials(ctx, "ADA@Example.EDU")
		if err != nil {
			t.Fatalf("Credentials() error = %v", err)
		}
		if creds.UserKey != "acct-ada" || creds.PasswordHash != "hash-acct-ada" {
			t.Errorf("Credentials() = %+v, want acct-ada with its hash", creds)
		}
	})

	t.Run("unknown email is not found", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)

		_, err := store.Credentials(t.Context(), "nobody@example.edu")
		if !errors.Is(err, account.ErrNotFound) {
			t.Errorf("Credentials() error = %v, want ErrNotFound", err)
		}
	})

	t.Run("second account with same email is rejected", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)

		createAccount(t, store, "acct-ada", "ada@example.edu")
		err := store.CreateAccount(t.Context(), account.NewAccount{
			UserKey:      "acct-other",
			Email:        "Ada@Example.edu",
			Name:         "Other",
			PasswordHash: "hash",
		})
		if !errors.Is(err, account.ErrEmailTaken) {
			t.Errorf("CreateAccount() error = %v, want ErrEmailTaken", err)
		}
	})

	t.Run("session lookup honours expiry", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		createAccount(t, store, "acct-ada", "ada@example.edu")
		now := time.Now().UTC().Truncate(time.Second)
		tokenHash := hashOf("token-1")
		createSession(t, store, tokenHash, "acct-ada", now.Add(time.Hour))

		got, err := store.SessionUser(ctx, tokenHash, now)
		if err != nil || got != "acct-ada" {
			t.Fatalf("SessionUser(before expiry) = %q, %v; want acct-ada", got, err)
		}
		_, err = store.SessionUser(ctx, tokenHash, now.Add(time.Hour))
		if !errors.Is(err, account.ErrNotFound) {
			t.Errorf("SessionUser(at expiry) error = %v, want ErrNotFound", err)
		}
		_, err = store.SessionUser(ctx, hashOf("unknown"), now)
		if !errors.Is(err, account.ErrNotFound) {
			t.Errorf("SessionUser(unknown) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("deleted session is gone", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		createAccount(t, store, "acct-ada", "ada@example.edu")
		now := time.Now().UTC()
		tokenHash := hashOf("token-1")
		createSession(t, store, tokenHash, "acct-ada", now.Add(time.Hour))

		if err := store.DeleteSession(ctx, tokenHash); err != nil {
			t.Fatalf("DeleteSession() error = %v", err)
		}
		if err := store.DeleteSession(ctx, tokenHash); err != nil {
			t.Errorf("DeleteSession(again) error = %v, want nil", err)
		}
		if _, err := store.SessionUser(ctx, tokenHash, now); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("SessionUser(after delete) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("expired sessions are deleted and live ones kept", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		createAccount(t, store, "acct-ada", "ada@example.edu")
		now := time.Now().UTC().Truncate(time.Second)
		expired, live := hashOf("expired"), hashOf("live")
		createSession(t, store, expired, "acct-ada", now.Add(-time.Minute))
		createSession(t, store, live, "acct-ada", now.Add(time.Hour))

		if err := store.DeleteExpiredSessions(ctx, now); err != nil {
			t.Fatalf("DeleteExpiredSessions() error = %v", err)
		}
		// Ask as of an earlier time: only a deleted row can be missing then.
		earlier := now.Add(-2 * time.Minute)
		if _, err := store.SessionUser(ctx, expired, earlier); !errors.Is(err, account.ErrNotFound) {
			t.Errorf("expired session still stored: error = %v, want ErrNotFound", err)
		}
		if got, err := store.SessionUser(ctx, live, now); err != nil || got != "acct-ada" {
			t.Errorf("SessionUser(live) = %q, %v; want acct-ada", got, err)
		}
	})

	t.Run("stored token hash is not aliased", func(t *testing.T) {
		t.Parallel()
		store := newStore(t)
		ctx := t.Context()

		createAccount(t, store, "acct-ada", "ada@example.edu")
		now := time.Now().UTC()
		tokenHash := hashOf("token-1")
		original := bytes.Clone(tokenHash)
		createSession(t, store, tokenHash, "acct-ada", now.Add(time.Hour))
		tokenHash[0] ^= 0xff

		if got, err := store.SessionUser(ctx, original, now); err != nil || got != "acct-ada" {
			t.Errorf("SessionUser() after caller changed its slice = %q, %v; want acct-ada", got, err)
		}
	})
}

func createAccount(t *testing.T, store account.Store, userKey, email string) {
	t.Helper()
	err := store.CreateAccount(t.Context(), account.NewAccount{
		UserKey:      userKey,
		Email:        email,
		Name:         "Ada",
		PasswordHash: "hash-" + userKey,
	})
	if err != nil {
		t.Fatalf("CreateAccount(%s) error = %v", userKey, err)
	}
}

func createSession(t *testing.T, store account.Store, tokenHash []byte, userKey string, expiresAt time.Time) {
	t.Helper()
	err := store.CreateSession(t.Context(), account.Session{
		TokenHash: tokenHash,
		UserKey:   userKey,
		ExpiresAt: expiresAt,
	})
	if err != nil {
		t.Fatalf("CreateSession() error = %v", err)
	}
}

func hashOf(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
