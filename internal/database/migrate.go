package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
)

//go:embed migrations
var embeddedMigrations embed.FS

// Migrate initializes the database if needed and applies embedded migrations.
// The parent directory must already exist. Stop other database users before
// calling, and supply a context with a finite deadline.
func Migrate(ctx context.Context, path string) (err error) {
	files, err := migrationFiles()
	if err != nil {
		return err
	}

	db, err := open(ctx, path, true)
	if err != nil {
		return fmt.Errorf("opening database for migration: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing database: %w", closeErr))
		}
	}()

	return applyMigrations(ctx, db, files)
}

// CheckSchemaVersion checks that the database version matches the embedded
// migrations without modifying the database. Supply a context with a finite deadline.
func CheckSchemaVersion(ctx context.Context, db *sql.DB) error {
	files, err := migrationFiles()
	if err != nil {
		return err
	}
	return checkMigrationVersion(ctx, db, files)
}

func migrationFiles() (fs.FS, error) {
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("opening embedded migrations: %w", err)
	}
	return files, nil
}
