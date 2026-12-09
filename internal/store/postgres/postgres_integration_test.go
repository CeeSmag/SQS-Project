//go:build integration

package postgres_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/account"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/account/accounttest"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/store/postgres"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker"
	"github.com/okan-ceng/faculty-pcb-showcase/internal/tracker/trackertest"
)

// These tests need a disposable PostgreSQL server:
//
//	TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable \
//	  go test -tags=integration ./internal/store/postgres/...
//
// Each store gets its own schema, so subtests run in parallel without sharing rows.

func TestStore_Contract(t *testing.T) {
	t.Parallel()

	trackertest.StoreContract(t, func(t *testing.T) tracker.Store {
		t.Helper()
		return openIsolatedStore(t)
	})
}

func TestStore_AccountContract(t *testing.T) {
	t.Parallel()

	accounttest.StoreContract(t, func(t *testing.T) account.Store {
		t.Helper()
		return openIsolatedStore(t)
	})
}

func TestOpen_MigrationsAreIdempotent(t *testing.T) {
	t.Parallel()

	databaseURL := isolatedSchemaURL(t)
	for range 2 {
		store, err := postgres.Open(t.Context(), databaseURL, discardLogger())
		if err != nil {
			t.Fatalf("Open() error = %v", err)
		}
		store.Close()
	}
}

func TestOpen_RejectsInvalidURL(t *testing.T) {
	t.Parallel()

	_, err := postgres.Open(t.Context(), "postgres://user:hunter2@[::1", discardLogger())
	if err == nil {
		t.Fatal("Open() error = nil, want ErrInvalidURL")
	}
	if got := err.Error(); got != postgres.ErrInvalidURL.Error() {
		t.Errorf("Open() error = %q, want %q without the URL", got, postgres.ErrInvalidURL)
	}
}

func openIsolatedStore(t *testing.T) *postgres.Store {
	t.Helper()

	store, err := postgres.Open(t.Context(), isolatedSchemaURL(t), discardLogger())
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	t.Cleanup(store.Close)
	return store
}

// isolatedSchemaURL creates a fresh schema and returns TEST_DATABASE_URL with
// search_path pointing at it; the schema is dropped when the test ends.
func isolatedSchemaURL(t *testing.T) string {
	t.Helper()

	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}

	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatalf("rand.Read() error = %v", err)
	}
	schema := "test_" + hex.EncodeToString(suffix)

	admin, err := pgx.Connect(t.Context(), base)
	if err != nil {
		t.Fatalf("connecting to TEST_DATABASE_URL: %v", err)
	}
	defer func() {
		if closeErr := admin.Close(t.Context()); closeErr != nil {
			t.Errorf("closing admin connection: %v", closeErr)
		}
	}()
	if _, err = admin.Exec(t.Context(), "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		t.Fatalf("creating schema: %v", err)
	}

	t.Cleanup(func() {
		// t.Context is already cancelled when cleanups run.
		ctx := context.Background()
		conn, connErr := pgx.Connect(ctx, base)
		if connErr != nil {
			t.Errorf("connecting for cleanup: %v", connErr)
			return
		}
		defer func() {
			if closeErr := conn.Close(ctx); closeErr != nil {
				t.Errorf("closing cleanup connection: %v", closeErr)
			}
		}()
		if _, dropErr := conn.Exec(ctx, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); dropErr != nil {
			t.Errorf("dropping schema: %v", dropErr)
		}
	})

	parsed, err := url.Parse(base)
	if err != nil {
		t.Fatalf("parsing TEST_DATABASE_URL: %v", err)
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
