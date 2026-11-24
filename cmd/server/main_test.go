package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthcheck(t *testing.T) {
	handler := newHandler()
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
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tt.method, tt.path, nil))

			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusOK && response.Body.Len() != 0 {
				t.Errorf("body = %q, want empty", response.Body.String())
			}
		})
	}
}
