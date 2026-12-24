package main

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"albuquerque.dog/internal/submission"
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
	if !strings.Contains(body, "<form") {
		t.Error("response does not contain a form")
	}
	for _, name := range []string{"dog_name", "description", "owner_name", "owner_email", "neighborhood"} {
		if !strings.Contains(body, `name="`+name+`"`) {
			t.Errorf("response does not contain the %s field", name)
		}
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
	raw := submission.Details{
		DogName:      "  Rosie 🐾  ",
		Description:  "  Loves <sticks>.\r\nTwo  spaces.\rAnother line.  ",
		OwnerName:    " Sam\tExample ",
		OwnerEmail:   " Sam+Dogs@EXAMPLE.COM ",
		Neighborhood: " Nob\u2003Hill ",
	}

	for _, tt := range []struct {
		name   string
		fields []submissionTestField
		want   submission.Details
	}{
		{
			name: "raw fields in arbitrary order",
			fields: []submissionTestField{
				{"owner_email", raw.OwnerEmail},
				{"description", raw.Description},
				{"dog_name", raw.DogName},
				{"neighborhood", raw.Neighborhood},
				{"owner_name", raw.OwnerName},
			},
			want: raw,
		},
		{
			name: "optional fields omitted",
			fields: []submissionTestField{
				{"dog_name", "Rosie"},
				{"owner_name", "Sam"},
				{"owner_email", "sam@example.com"},
			},
			want: submission.Details{DogName: "Rosie", OwnerName: "Sam", OwnerEmail: "sam@example.com"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			details, err := readSubmissionBody(submissionTextBody(t, tt.fields...), "dogs")
			if err != nil {
				t.Fatalf("reading submission body: %v", err)
			}
			if details != tt.want {
				t.Errorf("details = %#v, want %#v", details, tt.want)
			}
		})
	}
}

func TestReadSubmissionBodyTextLimits(t *testing.T) {
	for _, name := range []string{"dog_name", "description", "owner_name", "owner_email", "neighborhood"} {
		t.Run(name, func(t *testing.T) {
			body := submissionTextBody(t, submissionTestField{name, strings.Repeat("x", maxTextFieldBytes+1)})
			if _, err := readSubmissionBody(body, "dogs"); !errors.Is(err, errTextFieldTooLarge) {
				t.Errorf("error = %v, want %v", err, errTextFieldTooLarge)
			}
		})
	}
}

func TestReadText(t *testing.T) {
	atLimit := strings.Repeat("🐾", maxTextFieldBytes/len("🐾"))

	for _, tt := range []struct {
		name    string
		value   string
		wantErr error
	}{
		{"raw text is preserved", "  Rosie 🐾  ", nil},
		{"at byte limit", atLimit, nil},
		{"over byte limit", atLimit + "x", errTextFieldTooLarge},
		{"oversized whitespace-padded value", strings.Repeat(" ", maxTextFieldBytes) + "Rosie", errTextFieldTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			value, err := readText(strings.NewReader(tt.value))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if value != tt.value {
				t.Errorf("value = %q, want %q", value, tt.value)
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
			"duplicate field after empty value", dogFormContentType,
			submissionTextBody(t, submissionTestField{"dog_name", ""}, submissionTestField{"dog_name", "Rosie"}),
			http.StatusBadRequest,
		},
		{"unexpected field", dogFormContentType, submissionTextBody(t, submissionTestField{"unexpected", "value"}), http.StatusBadRequest},
		{"unnamed field", dogFormContentType, submissionTextBody(t, submissionTestField{"", "Rosie"}), http.StatusBadRequest},
		{
			"missing disposition", dogFormContentType,
			strings.NewReader("--dogs\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"malformed disposition", dogFormContentType,
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"non-form disposition", dogFormContentType,
			strings.NewReader("--dogs\r\nContent-Disposition: attachment; name=\"dog_name\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"duplicate disposition headers", dogFormContentType,
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"\r\nContent-Disposition: form-data; name=\"owner_name\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"text field sent as file", dogFormContentType,
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"; filename=\"rosie.jpg\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"empty filename", dogFormContentType,
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"; filename=\"\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"too many parts", dogFormContentType,
			submissionTextBody(t,
				submissionTestField{"dog_name", "Rosie"},
				submissionTestField{"description", "Likes sticks."},
				submissionTestField{"owner_name", "Sam"},
				submissionTestField{"owner_email", "sam@example.com"},
				submissionTestField{"neighborhood", "Nob Hill"},
				submissionTestField{"dog_name", "Rosie"},
			),
			http.StatusBadRequest,
		},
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

type submissionTestField struct {
	name  string
	value string
}

func submissionTextBody(t *testing.T, fields ...submissionTestField) io.Reader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.SetBoundary("dogs"); err != nil {
		t.Fatalf("setting multipart boundary: %v", err)
	}
	for _, field := range fields {
		if err := writer.WriteField(field.name, field.value); err != nil {
			t.Fatalf("writing multipart field: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing multipart body: %v", err)
	}
	return &body
}
