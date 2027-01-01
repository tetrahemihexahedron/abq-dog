// Package storage manages application files and records.
package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
)

var ErrFileTooLarge = errors.New("file exceeds the byte limit")

// StagingError reports a primary staging failure in Err and any failure discarding
// the temporary file in CleanupErr. Error and Unwrap expose only Err; callers
// should handle CleanupErr separately.
type StagingError struct {
	Err        error
	CleanupErr error
}

func (err *StagingError) Error() string { return err.Err.Error() }

func (err *StagingError) Unwrap() error { return err.Err }

// StagedFile provides read-only access to a temporary file and its metadata.
// The caller should call Discard when the file is no longer needed.
// A StagedFile must not be copied or used concurrently.
type StagedFile struct {
	SizeBytes int64
	SHA256    string

	file     *os.File // Nil after closing.
	tempPath string   // Empty after removing the temporary name.
}

// StageFile copies input into an exclusive, owner-only temporary file in dir.
// The private directory must already exist. Input is not closed. On success,
// the returned file is positioned at EOF. On failure, StageFile attempts to
// discard the temporary file and returns a *StagingError and no staged file.
func StageFile(dir string, input io.Reader, maxBytes int64) (_ *StagedFile, err error) {
	var staged *StagedFile
	defer func() {
		if err != nil {
			stagingError := &StagingError{Err: err}
			if staged != nil {
				stagingError.CleanupErr = staged.Discard()
			}
			err = stagingError
		}
	}()

	if dir == "" {
		return nil, errors.New("staging file: directory is required")
	}
	if maxBytes <= 0 || maxBytes == math.MaxInt64 {
		return nil, errors.New("staging file: invalid byte limit")
	}

	file, err := os.CreateTemp(dir, "staged-*")
	if err != nil {
		return nil, fmt.Errorf("creating staged file: %w", err)
	}
	staged = &StagedFile{file: file, tempPath: file.Name()}

	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(input, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("copying input to staged file: %w", err)
	}
	if size > maxBytes {
		return nil, ErrFileTooLarge
	}

	staged.SizeBytes = size
	staged.SHA256 = hex.EncodeToString(hash.Sum(nil))
	return staged, nil
}

// Read reads from the staged file. It returns fs.ErrClosed after Discard.
func (staged *StagedFile) Read(p []byte) (int, error) {
	if staged.file == nil {
		return 0, fs.ErrClosed
	}
	return staged.file.Read(p)
}

// Seek changes the read position. It returns fs.ErrClosed after Discard.
func (staged *StagedFile) Seek(offset int64, whence int) (int64, error) {
	if staged.file == nil {
		return 0, fs.ErrClosed
	}
	return staged.file.Seek(offset, whence)
}

// Discard closes the file and removes only its temporary name. It is safe to
// call more than once. A failed removal can be retried with another Discard.
func (staged *StagedFile) Discard() error {
	var err error
	if staged.file != nil {
		if closeErr := staged.file.Close(); closeErr != nil {
			err = fmt.Errorf("closing staged file: %w", closeErr)
		}
		staged.file = nil
	}
	if staged.tempPath != "" {
		if removeErr := os.Remove(staged.tempPath); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("removing staged file: %w", removeErr))
		} else {
			staged.tempPath = ""
		}
	}
	return err
}
