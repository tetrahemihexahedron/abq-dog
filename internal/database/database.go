// Package database manages the application's SQLite connections and migrations.
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Open opens an existing SQLite database at an absolute filesystem path.
// The caller owns the returned pool and must close it after its users stop.
func Open(ctx context.Context, path string) (*sql.DB, error) {
	if !filepath.IsAbs(path) {
		return nil, errors.New("database path must be absolute")
	}

	options := url.Values{
		"mode":    {"rw"},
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
	if err := verifySettings(startupCtx, db); err != nil {
		return nil, fmt.Errorf("checking SQLite settings: %w", errors.Join(err, db.Close()))
	}

	return db, nil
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
