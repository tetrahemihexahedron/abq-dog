package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestHome(t *testing.T) {
	var logOutput bytes.Buffer
	app, err := newApplication(config{}, newLogger(&logOutput), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}
	handler := app.newHandler()

	for _, tt := range []struct {
		name   string
		method string
		path   string
		status int
	}{
		{"get", http.MethodGet, "/", http.StatusOK},
		{"head", http.MethodHead, "/", http.StatusOK},
		{"post", http.MethodPost, "/", http.StatusMethodNotAllowed},
		{"unknown path", http.MethodGet, "/not-found", http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusOK {
				if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("content type = %q, want text/html; charset=utf-8", got)
				}
				if tt.method == http.MethodGet {
					body := response.Body.String()
					if !strings.Contains(body, "<title>Dogs of Albuquerque coming soon</title>") {
						t.Error("response does not contain the rendered site title")
					}
					if !strings.Contains(body, "COMING SOON!") {
						t.Error("response does not contain the coming-soon message")
					}
				}
			}
		})
	}
	if logOutput.Len() != 0 {
		t.Errorf("unexpected log output: %q", logOutput.String())
	}
}

func TestAbout(t *testing.T) {
	var logOutput bytes.Buffer
	app, err := newApplication(config{}, newLogger(&logOutput), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}
	handler := app.newHandler()

	for _, tt := range []struct {
		name   string
		method string
		path   string
		status int
	}{
		{"get", http.MethodGet, "/about", http.StatusOK},
		{"head", http.MethodHead, "/about", http.StatusOK},
		{"post", http.MethodPost, "/about", http.StatusMethodNotAllowed},
		{"trailing slash", http.MethodGet, "/about/", http.StatusNotFound},
		{"subpath", http.MethodGet, "/about/other", http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusOK {
				if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("content type = %q, want text/html; charset=utf-8", got)
				}
				if tt.method == http.MethodGet {
					body := response.Body.String()
					if !strings.Contains(body, "<title>About · Dogs of Albuquerque</title>") {
						t.Error("response does not contain the about page title")
					}
					if !strings.Contains(body, "<h1") {
						t.Error("response does not contain a page heading")
					}
				}
			}
		})
	}
	if logOutput.Len() != 0 {
		t.Errorf("unexpected log output: %q", logOutput.String())
	}
}

func TestSubmissionForm(t *testing.T) {
	var logOutput bytes.Buffer
	app, err := newApplication(config{}, newLogger(&logOutput), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}
	handler := app.newHandler()

	for _, tt := range []struct {
		method string
		status int
	}{
		{http.MethodGet, http.StatusOK},
		{http.MethodPost, http.StatusNotImplemented},
	} {
		t.Run(tt.method, func(t *testing.T) {
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tt.method, "/submit", nil))

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.method == http.MethodGet {
				if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
					t.Errorf("content type = %q, want text/html; charset=utf-8", got)
				}
				body := response.Body.String()
				if !strings.Contains(body, "<form") || !strings.Contains(body, `name="dog_name"`) {
					t.Error("response does not contain a form with the dog's name field")
				}
			}
		})
	}
}

func TestSubmitDogCrossOrigin(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{logger: newLogger(&logOutput)}
	handler := app.newHandler()

	for _, tt := range []struct {
		name      string
		fetchSite string
		origin    string
		status    int
	}{
		{"same-origin fetch metadata", "same-origin", "", http.StatusNotImplemented},
		{"cross-site fetch metadata", "cross-site", "", http.StatusForbidden},
		{"matching origin without fetch metadata", "", "http://localhost:8080", http.StatusNotImplemented},
		{"different origin without fetch metadata", "", "http://other.example", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/submit", nil)
			if tt.fetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tt.fetchSite)
			}
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
		})
	}
}

func TestSubmitDogRejectsOversizedContentLength(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{logger: newLogger(&logOutput)}
	handler := app.newHandler()

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req.ContentLength = 20 << 20
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestHealthcheck(t *testing.T) {
	for _, tt := range []struct {
		name   string
		method string
		path   string
		status int
	}{
		{"get", http.MethodGet, "/healthz", http.StatusOK},
		{"head", http.MethodHead, "/healthz", http.StatusOK},
		{"post", http.MethodPost, "/healthz", http.StatusMethodNotAllowed},
		{"trailing slash", http.MethodGet, "/healthz/", http.StatusNotFound},
		{"subpath", http.MethodGet, "/healthz/other", http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logOutput bytes.Buffer
			app := &application{logger: newLogger(&logOutput)}
			handler := app.newServer().Handler
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))

			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusOK && response.Body.Len() != 0 {
				t.Errorf("body = %q, want empty", response.Body.String())
			}
			if logOutput.Len() != 0 {
				t.Errorf("unexpected log output: %q", logOutput.String())
			}
		})
	}
}
