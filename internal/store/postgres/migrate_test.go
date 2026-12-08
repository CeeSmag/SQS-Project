package postgres

import (
	"errors"
	"testing"
	"testing/fstest"
)

func TestLoadMigrations(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		files        fstest.MapFS
		wantVersions []int64
		wantErr      error
	}{
		{
			name: "sorts by version",
			files: fstest.MapFS{
				"migrations/0002_sprints.up.sql": {Data: []byte("SELECT 2")},
				"migrations/0001_init.up.sql":    {Data: []byte("SELECT 1")},
				"migrations/0010_board.up.sql":   {Data: []byte("SELECT 10")},
			},
			wantVersions: []int64{1, 2, 10},
		},
		{
			name:    "rejects missing label",
			files:   fstest.MapFS{"migrations/0001.up.sql": {Data: []byte("SELECT 1")}},
			wantErr: errBadMigrationName,
		},
		{
			name:    "rejects non-numeric version",
			files:   fstest.MapFS{"migrations/first_init.up.sql": {Data: []byte("SELECT 1")}},
			wantErr: errBadMigrationName,
		},
		{
			name:    "rejects version zero",
			files:   fstest.MapFS{"migrations/0000_init.up.sql": {Data: []byte("SELECT 1")}},
			wantErr: errBadMigrationName,
		},
		{
			name: "rejects duplicate versions",
			files: fstest.MapFS{
				"migrations/0001_init.up.sql": {Data: []byte("SELECT 1")},
				"migrations/001_again.up.sql": {Data: []byte("SELECT 1")},
			},
			wantErr: errBadMigrationName,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := loadMigrations(tt.files)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("loadMigrations() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("loadMigrations() error = %v", err)
			}
			if len(got) != len(tt.wantVersions) {
				t.Fatalf("loadMigrations() returned %d migrations, want %d", len(got), len(tt.wantVersions))
			}
			for i, m := range got {
				if m.version != tt.wantVersions[i] {
					t.Errorf("migration %d version = %d, want %d", i, m.version, tt.wantVersions[i])
				}
			}
		})
	}
}

func TestEmbeddedMigrationsLoad(t *testing.T) {
	t.Parallel()

	migrations, err := loadMigrations(migrationFiles)
	if err != nil {
		t.Fatalf("loadMigrations(embedded) error = %v", err)
	}
	if len(migrations) == 0 || migrations[0].version != 1 {
		t.Fatalf("embedded migrations = %+v, want to start at version 1", migrations)
	}
}
