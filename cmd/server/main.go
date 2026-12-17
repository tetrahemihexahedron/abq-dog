package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"albuquerque.dog/internal/database"
)

func main() {
	logger := newLogger(os.Stderr)
	if err := run(context.Background(), os.Args[1:], logger); err != nil {
		logger.Error("Go server failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, logger *slog.Logger) (err error) {
	if len(args) > 1 || (len(args) == 1 && args[0] != "migrate") {
		return errors.New("usage: server [migrate]")
	}

	cfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("loading configuration: %w", err)
	}

	if len(args) == 1 {
		migrationCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		migrationCtx, cancel := context.WithTimeout(migrationCtx, time.Minute)
		defer cancel()

		logger.Info("Applying database migrations")
		if err := database.Migrate(migrationCtx, cfg.databasePath); err != nil {
			return fmt.Errorf("migrating database: %w", err)
		}
		logger.Info("Database migrations applied")
		return nil
	}

	startupCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	db, err := database.Open(startupCtx, cfg.databasePath)
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing database: %w", closeErr))
		}
	}()

	if err := database.CheckSchemaVersion(startupCtx, db); err != nil {
		return fmt.Errorf("checking database schema version: %w", err)
	}
	cancel()

	app, err := newApplication(cfg, logger, os.DirFS("templates"))
	if err != nil {
		return fmt.Errorf("initializing application: %w", err)
	}

	return serve(ctx, app.newServer(), logger, 5*time.Second)
}

func serve(ctx context.Context, server *http.Server, logger *slog.Logger, shutdownTimeout time.Duration) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	shutdownErrors := make(chan error, 1)

	go func() {
		<-ctx.Done()
		// Restore default handling of signals, so a second signal can terminate the program immediately.
		stop()

		logger.Info("Stopping HTTP server")
		// The signal context has been canceled; draining needs its own deadline.
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()

		err := server.Shutdown(shutdownCtx)
		if err != nil {
			// Shutdown leaves active connections open when its deadline expires.
			err = fmt.Errorf("shutting down HTTP server: %w", errors.Join(err, server.Close()))
		}
		shutdownErrors <- err
	}()

	logger.Info("Starting HTTP server", "address", server.Addr)
	serverErr := server.ListenAndServe()
	// In case serving failed before a signal arrived, call stop() to trigger the shutdown goroutine.
	stop()
	shutdownErr := <-shutdownErrors

	if !errors.Is(serverErr, http.ErrServerClosed) {
		return errors.Join(fmt.Errorf("serving HTTP: %w", serverErr), shutdownErr)
	}
	if shutdownErr != nil {
		return shutdownErr
	}

	logger.Info("HTTP server stopped")
	return nil
}

func newLogger(output io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil)).With("service", "server")
}
