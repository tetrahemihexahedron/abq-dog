// Package database manages the application's SQLite connections and migrations.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Open opens an existing SQLite database at an absolute filesystem path.
// The caller owns the returned pool and must close it after its users stop.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	return open(ctx, path, false)
}

func open(ctx context.Context, path string, initialize bool) (*sql.DB, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("database path must be absolute")
	}

	mode := "rw"
	if initialize {
		// To keep SQLite from creating a new db file, with SQLite's default file permissions
		if err := ensureDatabaseFile(path); err != nil {
			return nil, err
		}
		mode = "rwc"
	}

	options := url.Values{
		"mode":    {mode},
		"_pragma": {"foreign_keys(1)", "busy_timeout(5000)", "synchronous(FULL)"},
		"_txlock": {"immediate"},
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: options.Encode()}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, fmt.Errorf("opening SQLite database: %w", err)
	}

	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	startupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(startupCtx); err != nil {
		return nil, fmt.Errorf("pinging SQLite database: %w", errors.Join(err, db.Close()))
	}
	if initialize {
		if _, err := db.ExecContext(startupCtx, "PRAGMA journal_mode = WAL"); err != nil {
			return nil, fmt.Errorf("initializing WAL mode: %w", errors.Join(err, db.Close()))
		}
	}
	if err := verifySettings(startupCtx, db); err != nil {
		return nil, fmt.Errorf("checking SQLite settings: %w", errors.Join(err, db.Close()))
	}

	return db, nil
}

func ensureDatabaseFile(path string) error {
	// If the database file doesn't exist, create it with owner-only read/write permissions
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("opening database file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("closing database file: %w", err)
	}
	return nil
}

func verifySettings(ctx context.Context, db *sql.DB) error {
	var journalMode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&journalMode); err != nil {
		return fmt.Errorf("reading journal_mode: %w", err)
	}
	if journalMode != "wal" {
		return fmt.Errorf("journal_mode = %q, want WAL", journalMode)
	}

	for _, setting := range []struct {
		name string
		want int
	}{
		{"foreign_keys", 1},
		{"busy_timeout", 5000},
		{"synchronous", 2}, // FULL
	} {
		var value int
		if err := db.QueryRowContext(ctx, "PRAGMA "+setting.name).Scan(&value); err != nil {
			return fmt.Errorf("reading %s: %w", setting.name, err)
		}
		if value != setting.want {
			return fmt.Errorf("%s = %d, want %d", setting.name, value, setting.want)
		}
	}

	return nil
}
