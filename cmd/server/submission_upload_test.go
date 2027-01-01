package main

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"albuquerque.dog/internal/submission"
)

func TestReadSubmissionBodyImage(t *testing.T) {
	data := "original\x00bytes, metadata, and trailing data"
	want := submission.Details{
		DogName:      "  Rosie 🐾  ",
		Description:  "Loves sticks.",
		OwnerName:    "Sam Example",
		OwnerEmail:   "sam@example.com",
		Neighborhood: "Nob Hill",
	}
	text := []submissionTestPart{
		{name: "dog_name", value: want.DogName},
		{name: "description", value: want.Description},
		{name: "owner_name", value: want.OwnerName},
		{name: "owner_email", value: want.OwnerEmail},
		{name: "neighborhood", value: want.Neighborhood},
	}

	for _, tt := range []struct {
		name       string
		imageFirst bool
		filename   string
	}{
		{"image first", true, "dog.jpg"},
		{"image last", false, "../../client-filename.jpg"},
		{"empty filename", true, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			image := submissionTestPart{name: "image", isFile: true, filename: tt.filename, value: data}
			parts := append([]submissionTestPart{}, text...)
			if tt.imageFirst {
				parts = append([]submissionTestPart{image}, parts...)
			} else {
				parts = append(parts, image)
			}

			input, err := readSubmissionBody(submissionPartsBody(t, parts...), "dogs", dir)
			if err != nil {
				t.Fatalf("reading submission body: %v", err)
			}
			if input.Image == nil {
				t.Fatal("no staged image returned")
			}
			defer input.Image.Discard()
			if input.Details != want {
				t.Errorf("details = %#v, want %#v", input.Details, want)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatalf("reading staging directory: %v", err)
			}
			if len(entries) != 1 {
				t.Errorf("staged file count = %d, want 1", len(entries))
			}
			if _, err := input.Image.Seek(0, io.SeekStart); err != nil {
				t.Fatalf("rewinding staged image: %v", err)
			}
			got, err := io.ReadAll(input.Image)
			if err != nil {
				t.Fatalf("reading staged image: %v", err)
			}
			if string(got) != data {
				t.Errorf("staged bytes = %q, want %q", got, data)
			}
		})
	}
}

func TestSubmitDogImage(t *testing.T) {
	image := submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", value: submissionTestJPEG(t, 768, 768)}
	invalidImage := submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", contentType: "image/jpeg", value: "not a JPEG"}
	for _, tt := range []struct {
		name    string
		image   []submissionTestPart
		dogName string
		status  int
	}{
		{"valid JPEG", []submissionTestPart{image}, "  Rosie  ", http.StatusNotImplemented},
		{"invalid image declared as JPEG", []submissionTestPart{invalidImage}, "  Rosie  ", http.StatusUnprocessableEntity},
		{"missing image", nil, "  Rosie  ", http.StatusUnprocessableEntity},
		{"empty image", []submissionTestPart{{name: "image", isFile: true, filename: "dog.jpg"}}, "  Rosie  ", http.StatusUnprocessableEntity},
		{"no file selected", []submissionTestPart{{name: "image", isFile: true}}, "  Rosie  ", http.StatusUnprocessableEntity},
		{"text error skips image validation", []submissionTestPart{invalidImage}, "  ", http.StatusUnprocessableEntity},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := submissionTestConfig(t)
			var logOutput bytes.Buffer
			app, err := newApplication(cfg, newLogger(&logOutput), os.DirFS("../../templates"))
			if err != nil {
				t.Fatalf("initializing application: %v", err)
			}
			parts := append([]submissionTestPart{}, tt.image...)
			parts = append(parts,
				submissionTestPart{name: "dog_name", value: tt.dogName},
				submissionTestPart{name: "owner_name", value: "Sam Example"},
				submissionTestPart{name: "owner_email", value: "sam@example.com"},
			)
			req := httptest.NewRequest(http.MethodPost, "/submit", submissionPartsBody(t, parts...))
			req.Header.Set("Content-Type", dogFormContentType)
			response := httptest.NewRecorder()
			app.newHandler().ServeHTTP(response, req)

			if response.Code != tt.status {
				t.Fatalf("status = %d, want %d", response.Code, tt.status)
			}
			if tt.status == http.StatusUnprocessableEntity {
				if got := response.Header().Get("Cache-Control"); got != "no-store" {
					t.Errorf("cache control = %q, want no-store", got)
				}
				if tt.dogName != "  " {
					for _, want := range []string{
						`id="image-error"`, `href="#image"`, `value="Rosie"`,
						`aria-invalid="true"`, `aria-describedby="image-help image-error"`,
						"Please select your photo again.",
					} {
						if !strings.Contains(response.Body.String(), want) {
							t.Errorf("photo error response does not contain %q", want)
						}
					}
				} else if strings.Contains(response.Body.String(), `id="image-error"`) {
					t.Error("image validation ran despite a text error")
				}
			}
			if logOutput.Len() != 0 {
				t.Errorf("log = %q, want no logs for ordinary validation", logOutput.String())
			}
			assertNoSubmissionFiles(t, cfg.dataDir)
		})
	}
}

func TestSubmitDogImageByteLimit(t *testing.T) {
	for _, tt := range []struct {
		name   string
		size   int
		status int
	}{
		{"at limit", 15 << 20, http.StatusNotImplemented},
		{"above limit", (15 << 20) + 1, http.StatusRequestEntityTooLarge},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := submissionTestConfig(t)
			app := &application{config: cfg, logger: newLogger(io.Discard)}
			jpeg := submissionTestJPEG(t, 768, 768)
			body := submissionPartsBody(t,
				submissionTestPart{name: "dog_name", value: "Rosie"},
				submissionTestPart{name: "owner_name", value: "Sam Example"},
				submissionTestPart{name: "owner_email", value: "sam@example.com"},
				submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", value: jpeg + strings.Repeat("x", tt.size-len(jpeg))},
			)
			req := httptest.NewRequest(http.MethodPost, "/submit", body)
			req.Header.Set("Content-Type", dogFormContentType)
			response := httptest.NewRecorder()
			app.newHandler().ServeHTTP(response, req)

			if response.Code != tt.status {
				t.Errorf("status = %d, want %d", response.Code, tt.status)
			}
			assertNoSubmissionFiles(t, cfg.dataDir)
		})
	}
}

func TestSubmitDogReadFailure(t *testing.T) {
	cfg := submissionTestConfig(t)
	var logOutput bytes.Buffer
	app := &application{config: cfg, logger: newLogger(&logOutput)}
	const prefix = "--dogs\r\nContent-Disposition: form-data; name=\"image\"; filename=\"dog.jpg\"\r\n\r\npartial image bytes"
	body := io.MultiReader(strings.NewReader(prefix), iotest.ErrReader(io.ErrClosedPipe))
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	req.Header.Set("Content-Type", dogFormContentType)
	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, req)

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	if got := response.Body.String(); got != "Internal Server Error\n" {
		t.Errorf("response = %q, want generic server error", got)
	}
	log := logOutput.String()
	if strings.Count(log, "\n") != 1 || !strings.Contains(log, "request failed") {
		t.Errorf("log = %q, want one request failure", log)
	}
	if strings.Contains(log, "dog.jpg") {
		t.Error("log contains the client filename")
	}
	assertNoSubmissionFiles(t, cfg.dataDir)
}

func TestSubmitDogStagingFailure(t *testing.T) {
	// A missing private staging directory is an operational failure, not bad input.
	cfg := config{dataDir: t.TempDir()}
	var logOutput bytes.Buffer
	app := &application{config: cfg, logger: newLogger(&logOutput)}
	req := httptest.NewRequest(http.MethodPost, "/submit", validSubmissionBody(t))
	req.Header.Set("Content-Type", dogFormContentType)
	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, req)

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", response.Code, http.StatusInternalServerError)
	}
	if got := response.Body.String(); got != "Internal Server Error\n" {
		t.Errorf("response = %q, want generic server error", got)
	}
	if strings.Count(logOutput.String(), "\n") != 1 || !strings.Contains(logOutput.String(), "request failed") {
		t.Errorf("log = %q, want one request failure", logOutput.String())
	}
	if strings.Contains(logOutput.String(), "dog.jpg") {
		t.Error("log contains the client filename")
	}
	if _, err := os.Stat(filepath.Join(cfg.dataDir, "tmp")); !os.IsNotExist(err) {
		t.Errorf("staging directory error = %v, want directory to remain absent", err)
	}
}
