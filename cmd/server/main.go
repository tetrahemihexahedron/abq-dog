package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
)

func main() {
	logger := newLogger(os.Stderr)
	server := &http.Server{
		Addr:     ":8081",
		Handler:  newHandler(logger),
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}

	logger.Info("Go server listening on :8081")
	if err := server.ListenAndServe(); err != nil {
		logger.Error("Go server failed", "error", err)
		os.Exit(1)
	}
}

func newHandler(logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintln(w, `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Go test</title>
</head>
<body>
  <h1>Hello from Go</h1>
</body>
</html>`)
	})

	return handlerWithRequestLogger(logger, mux)
}
