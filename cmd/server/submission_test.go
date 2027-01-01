package main

import (
	"bytes"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"albuquerque.dog/internal/submission"
)

const (
	dogFormContentType = "multipart/form-data; boundary=dogs"
	dogNamePart        = "--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"\r\n\r\n"
	dogFormClosing     = "\r\n--dogs--\r\n"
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
	if strings.Contains(body, `id="submission-errors"`) || strings.Contains(body, `aria-invalid="true"`) {
		t.Error("initial form contains validation errors")
	}
	if !strings.Contains(body, "<form") {
		t.Error("response does not contain a form")
	}
	for _, name := range []string{"dog_name", "description", "image", "owner_name", "owner_email", "neighborhood"} {
		if !strings.Contains(body, `name="`+name+`"`) {
			t.Errorf("response does not contain the %s field", name)
		}
	}

	imageInput := regexp.MustCompile(`<input\b[^>]*\bname="image"[^>]*>`).FindString(body)
	for _, want := range []string{`type="file"`, `accept="image/jpeg"`, ` required`, `aria-describedby="image-help"`} {
		if !strings.Contains(imageInput, want) {
			t.Errorf("photo input does not contain %q", want)
		}
	}
	if strings.Contains(imageInput, " multiple") {
		t.Error("photo input allows multiple files")
	}
}

func TestSubmissionFormImageError(t *testing.T) {
	app, err := newApplication(config{}, newLogger(io.Discard), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}

	message := "Please choose a JPEG photo."
	var output bytes.Buffer
	err = app.templates["submission/new.html"].ExecuteTemplate(&output, "base.html", submissionFormData{
		FieldErrors: submission.FieldErrors{"image": message},
	})
	if err != nil {
		t.Fatalf("rendering form with a photo error: %v", err)
	}
	for _, want := range []string{
		`href="#image"`,
		`id="image-error"`,
		`aria-invalid="true"`,
		`aria-describedby="image-help image-error"`,
		html.EscapeString(message),
	} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("photo error markup does not contain %q", want)
		}
	}
}

func TestSubmitDogCrossOrigin(t *testing.T) {
	app := &application{config: submissionTestConfig(t), logger: newLogger(io.Discard)}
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
			req := httptest.NewRequest(http.MethodPost, "http://localhost:8080/submit", validSubmissionBody(t))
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

func TestSubmitDogContentType(t *testing.T) {
	app := &application{logger: newLogger(io.Discard)}
	handler := app.newHandler()

	for _, tt := range []struct {
		name         string
		contentTypes []string
		status       int
	}{
		{"missing header", nil, http.StatusBadRequest},
		{"unsupported media type", []string{"application/x-www-form-urlencoded"}, http.StatusUnsupportedMediaType},
		{"missing boundary", []string{"multipart/form-data"}, http.StatusBadRequest},
		{"duplicate headers", []string{dogFormContentType, dogFormContentType}, http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/submit", validSubmissionBody(t))
			for _, contentType := range tt.contentTypes {
				req.Header.Add("Content-Type", contentType)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
		})
	}
}

func TestSubmitDogBodyLimit(t *testing.T) {
	const limit = 16 << 20
	app := &application{config: submissionTestConfig(t), logger: newLogger(io.Discard)}
	handler := app.newHandler()

	for _, tt := range []struct {
		name          string
		body          io.Reader
		contentLength int64
	}{
		{"declared length above limit", validSubmissionBody(t), limit + 1},
		{
			"unknown length oversized epilogue",
			io.MultiReader(validSubmissionBody(t), strings.NewReader(strings.Repeat("x", limit))),
			-1,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/submit", tt.body)
			req.ContentLength = tt.contentLength
			req.Header.Set("Content-Type", dogFormContentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != http.StatusRequestEntityTooLarge {
				t.Errorf("status = %d, want %d", response.Code, http.StatusRequestEntityTooLarge)
			}
			assertNoSubmissionFiles(t, app.config.dataDir)
		})
	}
}

func TestSubmitDogValidationErrors(t *testing.T) {
	app, err := newApplication(config{}, newLogger(io.Discard), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}
	raw := submission.Details{
		DogName:      " \t\u2003 ",
		Description:  " \r\nFirst line.\r\n</textarea><script>alert(1)</script>\r\n ",
		OwnerName:    `  Sam "<script>alert(2)</script>"  `,
		OwnerEmail:   " not-an-email ",
		Neighborhood: " Nob\u2003Hill ",
	}
	body := submissionTextBody(t,
		submissionTestField{"dog_name", raw.DogName},
		submissionTestField{"description", raw.Description},
		submissionTestField{"owner_name", raw.OwnerName},
		submissionTestField{"owner_email", raw.OwnerEmail},
		submissionTestField{"neighborhood", raw.Neighborhood},
	)
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	req.Header.Set("Content-Type", dogFormContentType)
	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, req)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
	if got := response.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("content type = %q, want text/html; charset=utf-8", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("cache control = %q, want no-store", got)
	}

	rendered := response.Body.String()
	for _, want := range []string{
		`value="` + html.EscapeString(`Sam "<script>alert(2)</script>"`) + `"`,
		html.EscapeString("First line.\n</textarea><script>alert(1)</script>"),
		`value="not-an-email"`,
		`value="Nob Hill"`,
		`aria-invalid="true"`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("response does not contain %q", want)
		}
	}
	_, fieldErrors := submission.NormalizeAndValidate(raw)
	for name, message := range fieldErrors {
		if !strings.Contains(rendered, html.EscapeString(message)) {
			t.Errorf("response does not contain the %s validation message", name)
		}
	}
	if strings.Contains(rendered, "<script>") {
		t.Error("response contains unescaped submitted HTML")
	}
}

func TestReadSubmissionBody(t *testing.T) {
	atLimit := strings.Repeat("🐾", maxTextFieldBytes/len("🐾"))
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
		{
			name:   "at raw byte limit",
			fields: []submissionTestField{{"dog_name", atLimit}},
			want:   submission.Details{DogName: atLimit},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			input, err := readSubmissionBody(submissionTextBody(t, tt.fields...), "dogs", t.TempDir())
			if err != nil {
				t.Fatalf("reading submission body: %v", err)
			}
			if input.Details != tt.want {
				t.Errorf("details = %#v, want %#v", input.Details, tt.want)
			}
			if input.Image != nil {
				defer input.Image.Discard()
				t.Error("text-only body returned an image")
			}
		})
	}
}

func TestSubmitDogInvalidParts(t *testing.T) {
	app := &application{config: submissionTestConfig(t), logger: newLogger(io.Discard)}
	handler := app.newHandler()
	oversizedText := strings.Repeat("🐾", maxTextFieldBytes/len("🐾")) + "x"
	image := submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", value: "image bytes"}
	const imagePart = "--dogs\r\nContent-Disposition: form-data; name=\"image\"; filename=\"dog.jpg\"\r\n\r\n"

	for _, tt := range []struct {
		name   string
		body   io.Reader
		status int
	}{
		{"truncated part", strings.NewReader(dogNamePart + "Rosie"), http.StatusBadRequest},
		{
			"duplicate field after empty value",
			submissionTextBody(t, submissionTestField{"dog_name", ""}, submissionTestField{"dog_name", "Rosie"}),
			http.StatusBadRequest,
		},
		{"unexpected field", submissionTextBody(t, submissionTestField{"unexpected", "value"}), http.StatusBadRequest},
		{
			"non-form disposition",
			strings.NewReader("--dogs\r\nContent-Disposition: attachment; name=\"dog_name\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"duplicate disposition headers",
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"\r\nContent-Disposition: form-data; name=\"owner_name\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"file part with empty filename",
			strings.NewReader("--dogs\r\nContent-Disposition: form-data; name=\"dog_name\"; filename=\"\"\r\n\r\nRosie" + dogFormClosing),
			http.StatusBadRequest,
		},
		{
			"oversized text field",
			submissionTextBody(t, submissionTestField{"dog_name", oversizedText}),
			http.StatusRequestEntityTooLarge,
		},
		{
			"image supplied as text",
			submissionTextBody(t, submissionTestField{"image", "not a file part"}),
			http.StatusBadRequest,
		},
		{
			"duplicate image",
			submissionPartsBody(t, image, image),
			http.StatusBadRequest,
		},
		{
			"duplicate image after empty file",
			submissionPartsBody(t, submissionTestPart{name: "image", isFile: true}, image),
			http.StatusBadRequest,
		},
		{
			"unexpected file after image",
			submissionPartsBody(t, image, submissionTestPart{name: "extra", isFile: true, filename: "extra.jpg", value: "extra"}),
			http.StatusBadRequest,
		},
		{
			"oversized text after image",
			submissionPartsBody(t, image, submissionTestPart{name: "dog_name", value: oversizedText}),
			http.StatusRequestEntityTooLarge,
		},
		{
			"truncated image",
			strings.NewReader(imagePart + "partial image bytes"),
			http.StatusBadRequest,
		},
		{
			"malformed headers after image",
			strings.NewReader(imagePart + "image bytes\r\n--dogs\r\ninvalid header\r\n\r\n"),
			http.StatusBadRequest,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/submit", tt.body)
			req.Header.Set("Content-Type", dogFormContentType)
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, req)
			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
			assertNoSubmissionFiles(t, app.config.dataDir)
		})
	}
}

func validSubmissionBody(t *testing.T) io.Reader {
	t.Helper()
	return submissionPartsBody(t,
		submissionTestPart{name: "dog_name", value: "Rosie"},
		submissionTestPart{name: "owner_name", value: "Sam Example"},
		submissionTestPart{name: "owner_email", value: "sam@example.com"},
		submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", contentType: "application/octet-stream", value: submissionTestJPEG(t, 768, 768)},
	)
}

type submissionTestField struct {
	name  string
	value string
}

func submissionTextBody(t *testing.T, fields ...submissionTestField) io.Reader {
	t.Helper()
	parts := make([]submissionTestPart, len(fields))
	for i, field := range fields {
		parts[i] = submissionTestPart{name: field.name, value: field.value}
	}
	return submissionPartsBody(t, parts...)
}

type submissionTestPart struct {
	name        string
	value       string
	isFile      bool
	filename    string
	contentType string
}

func submissionPartsBody(t *testing.T, parts ...submissionTestPart) io.Reader {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if err := writer.SetBoundary("dogs"); err != nil {
		t.Fatalf("setting multipart boundary: %v", err)
	}
	for _, part := range parts {
		params := map[string]string{"name": part.name}
		if part.isFile {
			params["filename"] = part.filename
		}
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", mime.FormatMediaType("form-data", params))
		if part.contentType != "" {
			header.Set("Content-Type", part.contentType)
		}
		output, err := writer.CreatePart(header)
		if err != nil {
			t.Fatalf("creating multipart part: %v", err)
		}
		if _, err := io.WriteString(output, part.value); err != nil {
			t.Fatalf("writing multipart part: %v", err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("closing multipart body: %v", err)
	}
	return &body
}

func submissionTestConfig(t *testing.T) config {
	t.Helper()
	cfg := config{dataDir: t.TempDir()}
	if err := os.Mkdir(filepath.Join(cfg.dataDir, "tmp"), 0700); err != nil {
		t.Fatalf("creating test staging directory: %v", err)
	}
	t.Cleanup(func() { assertNoSubmissionFiles(t, cfg.dataDir) })
	return cfg
}

func assertNoSubmissionFiles(t *testing.T, dataDir string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(dataDir, "tmp"))
	if err != nil {
		t.Fatalf("reading staging directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("staging directory contains %d files, want none", len(entries))
	}
}
