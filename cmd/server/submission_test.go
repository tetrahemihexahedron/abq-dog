package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const (
	dogFormContentType = "multipart/form-data; boundary=dogs"
	dogNamePart        = "--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"\r\n\r\n"
	dogFormClosing     = "\r\n--dogs--\r\n"
	dogFormBody        = dogNamePart + "Rosie" + dogFormClosing
)

func TestSubmissionForm(t *testing.T) {
	app, err := newApplication(config{}, newLogger(io.Discard), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}

	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/submit", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusOK)
	}
	if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("content type = %q, want text/html; charset=utf-8", got)
	}
	body := response.Body.String()
	if !strings.Contains(body, "<form") || !strings.Contains(body, `name="dog_name"`) {
		t.Error("response does not contain a form with the dog's name field")
	}
}

func TestSubmitDogCrossOrigin(t *testing.T) {
	app := &application{logger: newLogger(io.Discard)}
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
			req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/submit", strings.NewReader(dogFormBody))
			req.Header.Set("Content-Type", dogFormContentType)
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
	app := &application{logger: newLogger(io.Discard)}
	handler := app.newHandler()

	req := httptest.NewRequest(http.MethodPost, "/submit", nil)
	req.ContentLength = 20 << 20
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
	}
}

func TestReadSubmissionBody(t *testing.T) {
	const name = "  Rosie 🐾  "
	body := strings.NewReader(dogNamePart + name + dogFormClosing)
	details, err := readSubmissionBody(body, "dogs")
	if err != nil {
		t.Fatalf("reading submission body: %v", err)
	}
	if details.DogName != name {
		t.Errorf("dog name = %q, want %q", details.DogName, name)
	}
}

func TestSubmitDogMultipart(t *testing.T) {
	app := &application{logger: newLogger(io.Discard)}
	handler := app.newHandler()
	oversized := strings.Repeat("x", 12<<20)

	for _, tt := range []struct {
		name        string
		contentType string
		body        io.Reader
		status      int
	}{
		{"form data", dogFormContentType, strings.NewReader(dogFormBody), http.StatusNotImplemented},
		{"unsupported media type", "application/x-www-form-urlencoded", strings.NewReader("dog_name=Rosie"), http.StatusUnsupportedMediaType},
		{"missing boundary", "multipart/form-data", strings.NewReader(dogFormBody), http.StatusBadRequest},
		{"truncated part", dogFormContentType, strings.NewReader(dogNamePart + "Rosie"), http.StatusBadRequest},
		{
			"oversized part without content length", dogFormContentType,
			io.MultiReader(strings.NewReader(dogNamePart), strings.NewReader(oversized), strings.NewReader(dogFormClosing)),
			http.StatusRequestEntityTooLarge,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/submit", tt.body)
			// Size errors must come from reading the body, not the Content-Length check.
			req.ContentLength = -1
			req.Header.Set("Content-Type", tt.contentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
		})
	}
}
