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
	for _, name := range []string{"abqdog.sqlite", "dogs #?.sqlite"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			createDatabase(t, path)

			db, err := database.Open(t.Context(), path)
			if err != nil {
				t.Fatalf("open database: %v", err)
			}
			if err := db.Close(); err != nil {
				t.Fatalf("close database: %v", err)
			}
		})
	}
}

func TestOpenMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.sqlite")
	db, err := database.Open(t.Context(), path)
	if db != nil {
		db.Close()
		t.Error("open returned a pool for a missing database")
	}
	if err == nil {
		t.Fatal("expected an error for a missing database")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database file should not have been created; stat error = %v", err)
	}
}

func TestOpenRequiresAbsolutePath(t *testing.T) {
	db, err := database.Open(t.Context(), "data/abqdog.sqlite")
	if db != nil {
		db.Close()
		t.Error("open returned a pool for a relative path")
	}
	if err == nil {
		t.Fatal("expected an error for a relative path")
	}
}

func createDatabase(t *testing.T, path string) {
	t.Helper()
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rwc"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatalf("create test database: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	}()

	if _, err := db.ExecContext(t.Context(), "PRAGMA journal_mode = WAL"); err != nil {
		t.Fatalf("initialize test database: %v", err)
	}
}
