package main

import (
	"bytes"
	"fmt"
	"net/http"
)

func (app *application) render(w http.ResponseWriter, r *http.Request, status int, name string, data any) {
	page, ok := app.templates[name]
	if !ok {
		app.serverError(w, r, fmt.Errorf("template %q is not cached", name))
		return
	}

	// Finish rendering before committing the response, so errors cannot send a partial page.
	var output bytes.Buffer
	if err := page.ExecuteTemplate(&output, "base.html", data); err != nil {
		app.serverError(w, r, fmt.Errorf("rendering template %q: %w", name, err))
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if _, err := output.WriteTo(w); err != nil {
		requestLogger(r.Context()).ErrorContext(r.Context(), "write response failed", "error", err)
	}
}

func (app *application) serverError(w http.ResponseWriter, r *http.Request, err error) {
	requestLogger(r.Context()).ErrorContext(r.Context(), "request failed", "error", err)
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}
