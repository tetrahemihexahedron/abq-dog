package database_test

import (
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"albuquerque.dog/internal/database"
)

func TestOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abqdog.sqlite")
	createDatabase(t, path, "WAL")

	db, err := database.Open(t.Context(), path)
	if err != nil {
		t.Fatalf("opening database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("closing database: %v", err)
		}
	})

	assertSettings(t, db)
	// Drop the idle connection so the next query opens a replacement.
	db.SetMaxIdleConns(0)
	db.SetMaxIdleConns(1)
	assertSettings(t, db)
}

func TestOpenRequiresWAL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "abqdog.sqlite")
	createDatabase(t, path, "DELETE")

	db, err := database.Open(t.Context(), path)
	if err == nil {
		db.Close()
		t.Fatal("expected an error for a database without WAL")
	}
}

func TestOpenMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	db, err := database.Open(t.Context(), path)
	if err == nil {
		db.Close()
		t.Fatal("expected an error for a missing database")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database file should not have been created; stat error = %v", err)
	}
}

func assertSettings(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, setting := range []struct {
		query string
		want  string
	}{
		{"PRAGMA journal_mode", "wal"},
		{"PRAGMA foreign_keys", "1"},
		{"PRAGMA busy_timeout", "5000"},
		{"PRAGMA synchronous", "2"},
	} {
		var value string
		if err := db.QueryRowContext(t.Context(), setting.query).Scan(&value); err != nil {
			t.Fatalf("reading %s: %v", setting.query, err)
		}
		if value != setting.want {
			t.Errorf("%s = %q, want %q", setting.query, value, setting.want)
		}
	}
}

func createDatabase(t *testing.T, path, journalMode string) {
	t.Helper()
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rwc"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatalf("creating test database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	}()

	if _, err := db.ExecContext(t.Context(), "PRAGMA journal_mode = "+journalMode); err != nil {
		t.Fatalf("initializing test database: %v", err)
	}
}
