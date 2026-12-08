package postgres

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// migrationLockID is the pg_advisory_lock key that makes replicas starting at
// the same time apply migrations one after another, never twice.
const migrationLockID int64 = 0x747261636b6572 // "tracker"

const unlockTimeout = 5 * time.Second

//go:embed migrations/*.up.sql
var migrationFiles embed.FS

var errBadMigrationName = errors.New("postgres: migration file name must be NNNN_name.up.sql")

type migration struct {
	version int64
	name    string
	sql     string
}

// loadMigrations reads the embedded NNNN_name.up.sql files in version order.
func loadMigrations(files fs.FS) ([]migration, error) {
	names, err := fs.Glob(files, "migrations/*.up.sql")
	if err != nil {
		return nil, fmt.Errorf("listing migrations: %w", err)
	}

	migrations := make([]migration, 0, len(names))
	for _, name := range names {
		base := strings.TrimSuffix(path.Base(name), ".up.sql")
		rawVersion, label, ok := strings.Cut(base, "_")
		version, convErr := strconv.ParseInt(rawVersion, 10, 64)
		if !ok || label == "" || convErr != nil || version <= 0 {
			return nil, fmt.Errorf("%w: %s", errBadMigrationName, name)
		}

		body, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, fmt.Errorf("reading migration %s: %w", name, err)
		}
		migrations = append(migrations, migration{version: version, name: label, sql: string(body)})
	}

	slices.SortFunc(migrations, func(a, b migration) int { return cmp.Compare(a.version, b.version) })
	for i := 1; i < len(migrations); i++ {
		if migrations[i].version == migrations[i-1].version {
			return nil, fmt.Errorf("%w: duplicate version %d", errBadMigrationName, migrations[i].version)
		}
	}
	return migrations, nil
}

// migrate applies every embedded migration newer than the schema's current
// version, each in its own transaction, while holding an advisory lock.
func migrate(ctx context.Context, pool *pgxpool.Pool) (applied int, err error) {
	migrations, err := loadMigrations(migrationFiles)
	if err != nil {
		return 0, err
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		return 0, fmt.Errorf("acquiring migration connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLockID); err != nil {
		return 0, fmt.Errorf("taking migration lock: %w", err)
	}
	defer func() {
		// Unlock even when ctx was cancelled mid-migration; otherwise the lock
		// stays held until this pooled connection closes.
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), unlockTimeout)
		defer cancel()
		if _, unlockErr := conn.Exec(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationLockID); unlockErr != nil {
			err = errors.Join(err, fmt.Errorf("releasing migration lock: %w", unlockErr))
		}
	}()

	const createVersionTable = `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    bigint      PRIMARY KEY,
		name       text        NOT NULL,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`
	if _, err := conn.Exec(ctx, createVersionTable); err != nil {
		return 0, fmt.Errorf("creating schema_migrations: %w", err)
	}

	var current int64
	if err := conn.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM schema_migrations").Scan(&current); err != nil {
		return 0, fmt.Errorf("reading schema version: %w", err)
	}

	for _, m := range migrations {
		if m.version <= current {
			continue
		}
		if err := applyMigration(ctx, conn.Conn(), m); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

func applyMigration(ctx context.Context, conn *pgx.Conn, m migration) error {
	err := pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		// No arguments, so pgx sends the file with the simple protocol, which
		// allows several statements in one call.
		if _, err := tx.Exec(ctx, m.sql); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version, name) VALUES ($1, $2)", m.version, m.name)
		return err
	})
	if err != nil {
		return fmt.Errorf("applying migration %04d_%s: %w", m.version, m.name, err)
	}
	return nil
}
