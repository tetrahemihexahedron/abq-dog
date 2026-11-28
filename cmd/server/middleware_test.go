package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"
)

func TestRequestLogger(t *testing.T) {
	const proxyID = "51a5ddf0-9ab7-4e42-8728-a43a39c10f27"
	for _, tt := range []struct {
		name   string
		values []string
		wantID string
	}{
		{"proxy ID", []string{proxyID}, proxyID},
		{"uppercase ID", []string{strings.ToUpper(proxyID)}, strings.ToUpper(proxyID)},
		{"missing", nil, ""},
		{"invalid UUID", []string{"z1a5ddf0-9ab7-4e42-8728-a43a39c10f27"}, ""},
		{"unhyphenated", []string{strings.ReplaceAll(proxyID, "-", "")}, ""},
		{"multiple headers", []string{proxyID, proxyID}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logOutput bytes.Buffer
			handler := handlerWithRequestLogger(newLogger(&logOutput), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestLogger(r.Context()).Info("request event")
				w.WriteHeader(http.StatusNoContent)
			}))
			request := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, value := range tt.values {
				request.Header.Add("X-Request-ID", value)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)

			if response.Code != http.StatusNoContent {
				t.Errorf("status = %d, want %d", response.Code, http.StatusNoContent)
			}
			if values := response.Header().Values("X-Request-ID"); len(values) != 1 {
				t.Fatalf("X-Request-ID values = %q, want one", values)
			}
			id := response.Header().Get("X-Request-ID")
			parsedID, err := uuid.Parse(id)
			if err != nil || len(id) != 36 {
				t.Fatalf("X-Request-ID = %q, want a hyphenated UUID", id)
			}
			if tt.wantID != "" {
				if id != tt.wantID {
					t.Errorf("X-Request-ID = %q, want %q", id, tt.wantID)
				}
			} else {
				for _, value := range tt.values {
					if suppliedID, err := uuid.Parse(value); err == nil && suppliedID == parsedID {
						t.Errorf("invalid or ambiguous request ID was preserved: %q", id)
					}
				}
			}

			var entry map[string]any
			if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
				t.Fatalf("decode log entry: %v", err)
			}
			if got := entry["request_id"]; got != id {
				t.Errorf("logged request_id = %v, want %q", got, id)
			}
			if got := entry["service"]; got != "server" {
				t.Errorf("service = %v, want server", got)
			}
		})
	}
}

func TestRequestLoggerScope(t *testing.T) {
	var logOutput bytes.Buffer
	logger := newLogger(&logOutput)
	handler := handlerWithRequestLogger(logger, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestLogger(r.Context()).Info("request event")
	}))

	var previousID string
	for range 2 {
		logOutput.Reset()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
		id := response.Header().Get("X-Request-ID")
		if id == "" || id == previousID {
			t.Fatalf("request ID = %q, want a fresh ID", id)
		}
		previousID = id

		var entry map[string]any
		if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
			t.Fatalf("decode request log entry: %v", err)
		}
		if got := entry["request_id"]; got != id {
			t.Errorf("logged request_id = %v, want %q", got, id)
		}
		if got := bytes.Count(logOutput.Bytes(), []byte(`"request_id":`)); got != 1 {
			t.Errorf("request_id field count = %d, want 1", got)
		}
	}

	logOutput.Reset()
	logger.Info("process event")
	var entry map[string]any
	if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
		t.Fatalf("decode process log entry: %v", err)
	}
	if id, ok := entry["request_id"]; ok {
		t.Errorf("request_id leaked into process log: %v", id)
	}
}
