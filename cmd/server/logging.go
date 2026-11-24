package main

import (
	"io"
	"log/slog"
)

func newLogger(output io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(output, nil)).With("service", "server")
}
