package storage

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestStageFile(t *testing.T) {
	dir := t.TempDir()
	// Staging preserves all bytes without interpreting the image or its metadata.
	data := []byte("original\x00bytes, metadata, and trailing data")
	staged, err := StageFile(dir, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("staging file at the byte limit: %v", err)
	}
	defer staged.Discard()

	if staged.SizeBytes != int64(len(data)) {
		t.Errorf("size = %d, want %d", staged.SizeBytes, len(data))
	}
	if want := fmt.Sprintf("%x", sha256.Sum256(data)); staged.SHA256 != want {
		t.Errorf("SHA256 = %q, want %q", staged.SHA256, want)
	}
	if filepath.Dir(staged.File.Name()) != dir {
		t.Errorf("staged file %q is not in %q", staged.File.Name(), dir)
	}
	info, err := staged.File.Stat()
	if err != nil {
		t.Fatalf("reading staged file information: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}

	if _, err := staged.File.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("rewinding staged file: %v", err)
	}
	got, err := io.ReadAll(staged.File)
	if err != nil {
		t.Fatalf("reading staged file: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Errorf("staged bytes = %q, want %q", got, data)
	}

	if err := staged.Discard(); err != nil {
		t.Fatalf("discarding staged file: %v", err)
	}
	assertNoStagedFiles(t, dir)
	if err := staged.Discard(); err != nil {
		t.Fatalf("discarding staged file again: %v", err)
	}
}

func TestStageFileReadLimit(t *testing.T) {
	dir := t.TempDir()
	const maxBytes int64 = 3
	input := strings.NewReader("too many bytes")

	staged, err := StageFile(dir, input, maxBytes)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("error = %v, want %v", err, ErrFileTooLarge)
	}
	if staged != nil {
		defer staged.Discard()
		t.Error("failed staging returned a file")
	}
	if got := input.Size() - int64(input.Len()); got > maxBytes+1 {
		t.Errorf("input bytes consumed = %d, want at most %d", got, maxBytes+1)
	}
	assertNoStagedFiles(t, dir)
}

func TestStageFileFailureCleanup(t *testing.T) {
	for _, tt := range []struct {
		name    string
		input   io.Reader
		limit   int64
		wantErr error
	}{
		{"above byte limit", strings.NewReader("too many bytes"), 3, ErrFileTooLarge},
		{
			"interrupted input",
			io.MultiReader(strings.NewReader("partial input"), iotest.ErrReader(io.ErrUnexpectedEOF)),
			100,
			io.ErrUnexpectedEOF,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			staged, err := StageFile(dir, tt.input, tt.limit)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("error = %v, want %v", err, tt.wantErr)
			}
			var stageErr *StagingError
			if !errors.As(err, &stageErr) {
				t.Fatalf("error = %v, want *StageError", err)
			}
			if stageErr.CleanupErr != nil {
				t.Errorf("cleanup error = %v, want none", stageErr.CleanupErr)
			}
			if staged != nil {
				defer staged.Discard()
				t.Error("failed staging returned a file")
			}
			assertNoStagedFiles(t, dir)
		})
	}
}

func assertNoStagedFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading staging directory: %v", err)
	}
	if len(entries) != 0 {
		t.Errorf("staging directory contains %d files, want none", len(entries))
	}
}
