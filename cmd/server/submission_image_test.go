package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestSubmitDogImageIgnoresDeclaredMIME(t *testing.T) {
	cfg := submissionTestConfig(t)
	var logOutput bytes.Buffer
	app := &application{config: cfg, logger: newLogger(&logOutput)}
	body := submissionPartsBody(t,
		submissionTestPart{name: "dog_name", value: "Rosie"},
		submissionTestPart{name: "owner_name", value: "Sam Example"},
		submissionTestPart{name: "owner_email", value: "sam@example.com"},
		submissionTestPart{name: "image", isFile: true, filename: "dog.png", contentType: "image/png", value: submissionTestJPEG(t, 768, 768)},
	)
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	req.Header.Set("Content-Type", dogFormContentType)
	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, req)

	if response.Code != http.StatusNotImplemented {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusNotImplemented)
	}
	if logOutput.Len() != 0 {
		t.Errorf("log = %q, want no logs for a valid JPEG", logOutput.String())
	}
}

func TestSubmitDogImageTooSmall(t *testing.T) {
	cfg := submissionTestConfig(t)
	var logOutput bytes.Buffer
	app, err := newApplication(cfg, newLogger(&logOutput), os.DirFS("../../templates"))
	if err != nil {
		t.Fatalf("initializing application: %v", err)
	}
	body := submissionPartsBody(t,
		submissionTestPart{name: "dog_name", value: "Rosie"},
		submissionTestPart{name: "owner_name", value: "Sam Example"},
		submissionTestPart{name: "owner_email", value: "sam@example.com"},
		submissionTestPart{name: "image", isFile: true, filename: "dog.jpg", value: submissionTestJPEG(t, 767, 768)},
	)
	req := httptest.NewRequest(http.MethodPost, "/submit", body)
	req.Header.Set("Content-Type", dogFormContentType)
	response := httptest.NewRecorder()
	app.newHandler().ServeHTTP(response, req)

	if response.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusUnprocessableEntity)
	}
	rendered := response.Body.String()
	if !strings.Contains(rendered, `id="image-error"`) {
		t.Error("response does not contain an inline photo error")
	}
	if !strings.Contains(rendered, "768") {
		t.Error("response does not explain the minimum photo dimensions")
	}
	if logOutput.Len() != 0 {
		t.Errorf("log = %q, want no logs for ordinary validation", logOutput.String())
	}
}

func submissionTestJPEG(t *testing.T, width, height int) string {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, width, height)), nil); err != nil {
		t.Fatalf("encoding test JPEG: %v", err)
	}
	return data.String()
}
