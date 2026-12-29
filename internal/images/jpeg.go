// Package images inspects and validates image files.
package images

import (
	"errors"
	"fmt"
	"image/jpeg"
	"io"
)

// Limits bounds both encoded dimensions and decoded pixels.
// All limits must be positive, with MinDimension no greater than MaxDimension.
type Limits struct {
	MinDimension int
	MaxDimension int
	MaxPixels    int64
}

// Metadata describes an encoded image, without applying EXIF orientation.
type Metadata struct {
	MIMEType string
	Width    int
	Height   int
}

// These errors identify rejected input. Other errors indicate invalid limits or
// operational I/O failures. Callers can distinguish them with errors.Is.
var (
	ErrInvalidJPEG        = errors.New("invalid or unsupported JPEG image")
	ErrDimensionsTooSmall = errors.New("image dimensions are below the minimum")
	ErrDimensionsTooLarge = errors.New("image dimensions exceed the maximum")
	ErrPixelLimit         = errors.New("image exceeds the pixel limit")
)

// ValidateJPEG checks dimensions and pixel count before requiring successful
// full decoding.
//
// The caller must bound the encoded byte size before validation and keep the
// input immutable throughout validation. Input may be an open staged file or a
// bytes.Reader. Validation reads from the beginning, leaves the read position
// unspecified, and never closes the caller-owned input.
func ValidateJPEG(input io.ReadSeeker, limits Limits) (Metadata, error) {
	if limits.MinDimension <= 0 || limits.MaxDimension < limits.MinDimension || limits.MaxPixels <= 0 {
		return Metadata{}, errors.New("validating JPEG limits: invalid limits")
	}

	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return Metadata{}, fmt.Errorf("rewinding JPEG input: %w", err)
	}
	config, err := jpeg.DecodeConfig(input)
	if err != nil {
		return Metadata{}, fmt.Errorf("reading JPEG header: %w", classifyJPEGError(err))
	}
	if min(config.Width, config.Height) < limits.MinDimension {
		return Metadata{}, ErrDimensionsTooSmall
	}
	if max(config.Width, config.Height) > limits.MaxDimension {
		return Metadata{}, ErrDimensionsTooLarge
	}
	if int64(config.Width)*int64(config.Height) > limits.MaxPixels {
		return Metadata{}, ErrPixelLimit
	}

	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return Metadata{}, fmt.Errorf("rewinding JPEG input: %w", err)
	}
	if _, err := jpeg.Decode(input); err != nil {
		return Metadata{}, fmt.Errorf("decoding JPEG: %w", classifyJPEGError(err))
	}

	return Metadata{
		MIMEType: "image/jpeg",
		Width:    config.Width,
		Height:   config.Height,
	}, nil
}

func classifyJPEGError(err error) error {
	var formatErr jpeg.FormatError
	var unsupportedErr jpeg.UnsupportedError
	if errors.As(err, &formatErr) || errors.As(err, &unsupportedErr) || errors.Is(err, io.ErrUnexpectedEOF) {
		return ErrInvalidJPEG
	}
	return err
}
