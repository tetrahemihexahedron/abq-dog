package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewServer(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{logger: newLogger(&logOutput)}
	server := app.newServer()

	if server.Addr != ":8081" {
		t.Errorf("address = %q, want :8081", server.Addr)
	}

	server.ErrorLog.Print("test server error")

	var entry map[string]any
	if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
		t.Fatalf("decode server error from application log: %v", err)
	}
	if got := entry["level"]; got != "ERROR" {
		t.Errorf("server error level = %v, want ERROR", got)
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
