package database

import (
	"context"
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
	files, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		return fmt.Errorf("opening embedded migrations: %w", err)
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

	return ApplyMigrations(ctx, db, files)
}
