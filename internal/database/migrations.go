package database

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strings"
)

// ApplyMigrations applies pending SQL files to an existing database.
// The filesystem must contain the complete migration history at its root, numbered
// consecutively as 001_description.sql, 002_description.sql, and so on.
// Migration SQL must not contain its own transaction control statements.
// Run with other database users stopped and a context with a finite deadline.
func ApplyMigrations(ctx context.Context, db *sql.DB, files fs.FS) error {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return fmt.Errorf("listing migrations: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	// ReadDir sorts by filename; fixed-width consecutive numbers give numeric order.
	for i, name := range names {
		prefix := fmt.Sprintf("%03d_", i+1)
		if !strings.HasPrefix(name, prefix) {
			return fmt.Errorf("migration %q must start with %q", name, prefix)
		}
	}

	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("reading migration version: %w", err)
	}
	if version < 0 || version > len(names) {
		return fmt.Errorf("database migration version %d is outside the supported range 0..%d", version, len(names))
	}

	for i := version; i < len(names); i++ {
		name := names[i]
		script, err := fs.ReadFile(files, name)
		if err != nil {
			return fmt.Errorf("reading migration %q: %w", name, err)
		}
		if err := applyMigration(ctx, db, i+1, string(script)); err != nil {
			return fmt.Errorf("applying migration %q: %w", name, err)
		}
	}

	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, version int, script string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, script); err != nil {
		return fmt.Errorf("executing SQL: %w", err)
	}
	// PRAGMA assignments cannot use bound parameters; version is runner-controlled.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return fmt.Errorf("updating migration version: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing transaction: %w", err)
	}

	return nil
}
