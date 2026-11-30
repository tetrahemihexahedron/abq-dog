package main

import (
	"io"
	"log/slog"
	"os"
)

func main() {
	logger := newLogger(os.Stderr)
	app, err := newApplication(logger, os.DirFS("templates"))
	if err != nil {
		logger.Error("Application initialization failed", "error", err)
		os.Exit(1)
	}

	server := app.newServer()

	app.logger.Info("Starting HTTP server listening on :8081")
	if err := server.ListenAndServe(); err != nil {
		app.logger.Error("Go server failed", "error", err)
		os.Exit(1)
	}
}

func newLogger(output io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil)).With("service", "server")
}
