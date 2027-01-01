package storage

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	info, err := os.Stat(stagedFilePath(t, dir))
	if err != nil {
		t.Fatalf("reading staged file information: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("permissions = %o, want 600", info.Mode().Perm())
	}

	if _, err := staged.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("rewinding staged file: %v", err)
	}
	got, err := io.ReadAll(staged)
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

func TestStagedFileDiscardReusedPath(t *testing.T) {
	dir := t.TempDir()
	staged, err := StageFile(dir, strings.NewReader("original"), 100)
	if err != nil {
		t.Fatalf("staging file: %v", err)
	}
	defer staged.Discard()
	tempPath := stagedFilePath(t, dir)

	if err := staged.Discard(); err != nil {
		t.Fatalf("discarding staged file: %v", err)
	}
	if err := os.WriteFile(tempPath, []byte("replacement"), 0600); err != nil {
		t.Fatalf("reusing temporary pathname: %v", err)
	}
	if err := staged.Discard(); err != nil {
		t.Fatalf("discarding staged file again: %v", err)
	}
	got, err := os.ReadFile(tempPath)
	if err != nil {
		t.Fatalf("reading replacement file: %v", err)
	}
	if string(got) != "replacement" {
		t.Errorf("replacement bytes = %q, want %q", got, "replacement")
	}
}

func TestStagedFileDiscardRetry(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("directory permissions do not prevent removal by root")
	}
	dir := t.TempDir()
	staged, err := StageFile(dir, strings.NewReader("original"), 100)
	if err != nil {
		t.Fatalf("staging file: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Errorf("restoring staging directory permissions: %v", err)
		}
		if err := staged.Discard(); err != nil {
			t.Errorf("discarding staged file during cleanup: %v", err)
		}
	})

	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatalf("restricting staging directory permissions: %v", err)
	}
	if err := staged.Discard(); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("discard error = %v, want fs.ErrPermission", err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatalf("restoring staging directory permissions: %v", err)
	}
	if err := staged.Discard(); err != nil {
		t.Fatalf("retrying staged file cleanup: %v", err)
	}
	assertNoStagedFiles(t, dir)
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
				t.Fatalf("error = %v, want *StagingError", err)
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

func stagedFilePath(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading staging directory: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("staged file count = %d, want 1", len(entries))
	}
	return filepath.Join(dir, entries[0].Name())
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
