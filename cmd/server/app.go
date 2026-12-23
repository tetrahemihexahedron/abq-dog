package main

import (
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"
)

type application struct {
	config    config
	logger    *slog.Logger
	templates map[string]*template.Template
}

func newApplication(cfg config, logger *slog.Logger, templateFiles fs.FS) (*application, error) {
	templates, err := loadTemplates(templateFiles)
	if err != nil {
		return nil, fmt.Errorf("loading templates: %w", err)
	}

	return &application{
		config:    cfg,
		logger:    logger,
		templates: templates,
	}, nil
}

func (app *application) newServer() *http.Server {
	return &http.Server{
		Addr:              ":8081",
		Handler:           app.newHandler(),
		ErrorLog:          slog.NewLogLogger(app.logger.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       3 * time.Minute,
		MaxHeaderBytes:    32 * 1024,
	}
}

func (app *application) newHandler() http.Handler {
	mux := http.NewServeMux()
	csrf := http.NewCrossOriginProtection()
	mux.HandleFunc("GET /{$}", app.home)
	mux.HandleFunc("GET /about", app.about)
	mux.HandleFunc("GET /submit", app.submissionForm)
	mux.Handle("POST /submit", csrf.Handler(http.HandlerFunc(app.submitDog)))
	mux.HandleFunc("GET /healthz", app.healthcheck)

	return handlerWithRequestLogger(app.logger, mux)
}
