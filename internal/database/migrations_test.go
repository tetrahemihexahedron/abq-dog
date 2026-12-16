package database_test

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"albuquerque.dog/internal/database"
)

func TestApplyMigrations(t *testing.T) {
	db := openMigrationTestDatabase(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	files := fstest.MapFS{
		"001_create_entries.sql": {Data: []byte(`
			CREATE TABLE entries (id INTEGER PRIMARY KEY);
			INSERT INTO entries DEFAULT VALUES;
		`)},
	}
	if err := database.ApplyMigrations(ctx, db, files); err != nil {
		t.Fatalf("applying initial migration: %v", err)
	}
	assertMigrationVersion(t, db, 1)

	files["002_add_name.sql"] = &fstest.MapFile{Data: []byte(`
		ALTER TABLE entries ADD COLUMN name TEXT NOT NULL DEFAULT 'initial';
		INSERT INTO entries (name) VALUES ('added');
	`)}
	for _, phase := range []string{"upgrade", "already current"} {
		t.Run(phase, func(t *testing.T) {
			if err := database.ApplyMigrations(ctx, db, files); err != nil {
				t.Fatalf("applying migrations: %v", err)
			}
			assertMigrationVersion(t, db, 2)

			var count int
			if err := db.QueryRowContext(ctx, "SELECT count(*) FROM entries WHERE name IN ('initial', 'added')").Scan(&count); err != nil {
				t.Fatalf("reading migrated rows: %v", err)
			}
			if count != 2 {
				t.Errorf("migrated row count = %d, want 2", count)
			}
		})
	}
}

func TestApplyMigrationsRollback(t *testing.T) {
	db := openMigrationTestDatabase(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	files := fstest.MapFS{
		"001_create_entries.sql": {Data: []byte(`
			CREATE TABLE entries (id INTEGER PRIMARY KEY);
			INSERT INTO entries DEFAULT VALUES;
		`)},
		"002_broken.sql": {Data: []byte(`
			CREATE TABLE partial (id INTEGER PRIMARY KEY);
			INSERT INTO entries DEFAULT VALUES;
			INSERT INTO missing_table DEFAULT VALUES;
		`)},
	}
	if err := database.ApplyMigrations(ctx, db, files); err == nil {
		t.Fatal("expected a migration failure")
	}
	assertMigrationVersion(t, db, 1)

	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM entries").Scan(&count); err != nil {
		t.Fatalf("reading committed rows: %v", err)
	}
	if count != 1 {
		t.Errorf("committed row count = %d, want 1", count)
	}
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'partial'").Scan(&count); err != nil {
		t.Fatalf("checking rolled-back schema: %v", err)
	}
	if count != 0 {
		t.Error("failed migration left its new table behind")
	}
}

func TestCheckMigrationVersion(t *testing.T) {
	files := fstest.MapFS{
		"001_create_entries.sql": {Data: []byte("CREATE TABLE entries (id INTEGER PRIMARY KEY);")},
	}
	for _, tt := range []struct {
		name    string
		version int
		wantErr bool
	}{
		{"matching", 1, false},
		{"behind", 0, true},
		{"ahead", 2, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := openMigrationTestDatabase(t)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", tt.version)); err != nil {
				t.Fatalf("setting migration version: %v", err)
			}
			err := database.CheckMigrationVersion(ctx, db, files)
			if (err != nil) != tt.wantErr {
				t.Fatalf("migration version check error = %v, want error = %t", err, tt.wantErr)
			}
		})
	}
}

func openMigrationTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "abqdog.sqlite")
	createDatabase(t, path, "WAL")
	db, err := database.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("opening test database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	return db
}

func assertMigrationVersion(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var version int
	if err := db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("reading migration version: %v", err)
	}
	if version != want {
		t.Errorf("migration version = %d, want %d", version, want)
	}
}
