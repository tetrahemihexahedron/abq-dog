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
)

func main() {
	logger := newLogger(os.Stderr)
	cfg, err := loadConfig()
	if err != nil {
		logger.Error("Configuration failed", "error", err)
		os.Exit(1)
	}

	app, err := newApplication(cfg, logger, os.DirFS("templates"))
	if err != nil {
		logger.Error("Application initialization failed", "error", err)
		os.Exit(1)
	}

	server := app.newServer()
	if err := serve(context.Background(), server, logger, 5*time.Second); err != nil {
		logger.Error("Go server failed", "error", err)
		os.Exit(1)
	}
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
			err = fmt.Errorf("shut down HTTP server: %w", errors.Join(err, server.Close()))
		}
		shutdownErrors <- err
	}()

	logger.Info("Starting HTTP server", "address", server.Addr)
	serverErr := server.ListenAndServe()
	// In case serving failed before a signal arrived, call stop() to trigger the shutdown goroutine.
	stop()
	shutdownErr := <-shutdownErrors

	if !errors.Is(serverErr, http.ErrServerClosed) {
		return errors.Join(fmt.Errorf("serve HTTP: %w", serverErr), shutdownErr)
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
