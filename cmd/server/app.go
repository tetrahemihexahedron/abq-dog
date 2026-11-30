package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
)

type application struct {
	logger    *slog.Logger
	templates map[string]*template.Template
}

func newApplication(logger *slog.Logger, templateFiles fs.FS) (*application, error) {
	templates, err := loadTemplates(templateFiles)
	if err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}

	return &application{
		logger:    logger,
		templates: templates,
	}, nil
}

func (app *application) newServer() *http.Server {
	return &http.Server{
		Addr:     ":8081",
		Handler:  app.newHandler(),
		ErrorLog: slog.NewLogLogger(app.logger.Handler(), slog.LevelError),
	}
}

func (app *application) newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", app.healthcheck)
	mux.HandleFunc("GET /{$}", app.home)

	return handlerWithRequestLogger(app.logger, mux)
}
