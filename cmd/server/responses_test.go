package main

import (
	"bytes"
	"encoding/json"
	"html/template"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRender(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{
		logger: newLogger(&logOutput),
		templates: map[string]*template.Template{
			"test.html": template.Must(template.New("base.html").Parse(`<p>Hello, {{.Name}}!</p>`)),
		},
	}
	data := struct{ Name string }{Name: "Juniper"}
	handler := handlerWithRequestLogger(app.logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// set the status code to something other than 200, since it would be 200 if not set
		app.render(w, r, http.StatusCreated, "test.html", data)
	}))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusCreated {
		t.Errorf("status = %d, want %d", response.Code, http.StatusCreated)
	}
	if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("content type = %q, want text/html; charset=utf-8", got)
	}
	if got := response.Body.String(); got != "<p>Hello, Juniper!</p>" {
		t.Errorf("body = %q, want rendered template with supplied data", got)
	}
	if logOutput.Len() != 0 {
		t.Errorf("unexpected log output: %q", logOutput.String())
	}
}

func TestRenderErrors(t *testing.T) {
	for _, tt := range []struct {
		name      string
		templates map[string]*template.Template
	}{
		{
			name: "missing template",
		},
		{
			name: "execution failure after partial output",
			templates: map[string]*template.Template{
				"test.html": template.Must(template.New("base.html").Parse(`partial page output{{index . 0}}`)),
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logOutput bytes.Buffer
			app := &application{
				logger:    newLogger(&logOutput),
				templates: tt.templates,
			}
			handler := handlerWithRequestLogger(app.logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				app.render(w, r, http.StatusOK, "test.html", nil)
			}))
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

			if response.Code != http.StatusInternalServerError {
				t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
			}
			if got := response.Body.String(); got != "Internal Server Error\n" {
				t.Errorf("body = %q, want generic error without partial page output", got)
			}
			if got := response.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
				t.Errorf("content type = %q, want text/plain; charset=utf-8", got)
			}

			var entry map[string]any
			if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
				t.Fatalf("decoding error log: %v", err)
			}
			if got := entry["level"]; got != "ERROR" {
				t.Errorf("log level = %v, want ERROR", got)
			}
			if got := entry["request_id"]; got != response.Header().Get("X-Request-ID") {
				t.Errorf("logged request_id = %v, want response request ID", got)
			}
			if message, ok := entry["error"].(string); !ok || message == "" {
				t.Error("log does not contain the underlying error")
			}
		})
	}
}
