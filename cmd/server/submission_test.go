package main

import (
	"errors"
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
	atLimit := strings.Repeat("🐾", maxTextFieldBytes/len("🐾"))

	for _, tt := range []struct {
		name    string
		dogName string
		wantErr error
	}{
		{"raw text is preserved", "  Rosie 🐾  ", nil},
		{"at byte limit", atLimit, nil},
		{"over byte limit", atLimit + "x", errTextFieldTooLarge},
		{"oversized whitespace-padded value", strings.Repeat(" ", maxTextFieldBytes) + "Rosie", errTextFieldTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(dogNamePart + tt.dogName + dogFormClosing)
			details, err := readSubmissionBody(body, "dogs")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if details.DogName != tt.dogName {
				t.Errorf("dog name = %q, want %q", details.DogName, tt.dogName)
			}
		})
	}
}

func TestSubmitDogMultipart(t *testing.T) {
	app := &application{logger: newLogger(io.Discard)}
	handler := app.newHandler()
	// Short preamble lines reach the total body limit without hitting the text-field cap.
	preambleLine := strings.Repeat("x", 1022) + "\r\n"
	oversizedPreamble := strings.Repeat(preambleLine, 12<<10)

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
			"oversized text field", dogFormContentType,
			strings.NewReader(dogNamePart + strings.Repeat("x", maxTextFieldBytes+1) + dogFormClosing),
			http.StatusRequestEntityTooLarge,
		},
		{
			"oversized body without content length", dogFormContentType,
			io.MultiReader(strings.NewReader(oversizedPreamble), strings.NewReader(dogFormBody)),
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
