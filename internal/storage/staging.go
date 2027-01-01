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

// StagedFile holds a file and its metadata. Treat the contents as immutable.
// The caller should call Discard when the file is no longer needed.
type StagedFile struct {
	File      *os.File
	SizeBytes int64
	SHA256    string
}

// StageFile copies input into an exclusive, owner-only temporary file in dir.
// The private directory must already exist. Input is not closed. On success,
// the returned file is positioned at EOF. On failure, StageFile attempts to
// discard the temporary file and returns a *StageError and no staged file.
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
	staged = &StagedFile{File: file}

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

// Discard closes and removes the staged file. It is safe to call more than once.
func (staged *StagedFile) Discard() error {
	var err error
	if closeErr := staged.File.Close(); closeErr != nil && !errors.Is(closeErr, fs.ErrClosed) {
		err = fmt.Errorf("closing staged file: %w", closeErr)
	}
	if removeErr := os.Remove(staged.File.Name()); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
		err = errors.Join(err, fmt.Errorf("removing staged file: %w", removeErr))
	}
	return err
}
