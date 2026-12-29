package images

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"testing"
)

func TestValidateJPEGLimits(t *testing.T) {
	data := jpegData(t)

	for _, tt := range []struct {
		name    string
		limits  Limits
		wantErr error
	}{
		{
			name:   "at all limits",
			limits: Limits{MinDimension: 12, MaxDimension: 16, MaxPixels: 192},
		},
		{
			name:    "shorter edge below minimum",
			limits:  Limits{MinDimension: 13, MaxDimension: 16, MaxPixels: 192},
			wantErr: ErrDimensionsTooSmall,
		},
		{
			name:    "longer edge above maximum",
			limits:  Limits{MinDimension: 12, MaxDimension: 15, MaxPixels: 192},
			wantErr: ErrDimensionsTooLarge,
		},
		{
			name:    "pixel limit exceeded",
			limits:  Limits{MinDimension: 12, MaxDimension: 16, MaxPixels: 191},
			wantErr: ErrPixelLimit,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ValidateJPEG(bytes.NewReader(data), tt.limits)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("validating JPEG: %v", err)
			}
			want := Metadata{MIMEType: "image/jpeg", Width: 16, Height: 12}
			if got != want {
				t.Errorf("metadata = %+v, want %+v", got, want)
			}
		})
	}
}

func TestValidateJPEGInvalidInput(t *testing.T) {
	data := jpegData(t)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 16, 12))); err != nil {
		t.Fatalf("encoding test PNG: %v", err)
	}
	limits := Limits{MinDimension: 1, MaxDimension: 100, MaxPixels: 10_000}

	for _, tt := range []struct {
		name string
		data []byte
	}{
		{"empty file", nil},
		{"valid image in an unsupported format", pngData.Bytes()},
		{"JPEG missing its end marker", data[:len(data)-2]},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := ValidateJPEG(bytes.NewReader(tt.data), limits); !errors.Is(err, ErrInvalidJPEG) {
				t.Errorf("error = %v, want %v", err, ErrInvalidJPEG)
			}
		})
	}
}

func TestValidateJPEGReadError(t *testing.T) {
	input := unreadableInput{ReadSeeker: bytes.NewReader(jpegData(t))}
	limits := Limits{MinDimension: 1, MaxDimension: 100, MaxPixels: 10_000}
	if _, err := ValidateJPEG(input, limits); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error = %v, want the operational read error", err)
	}
}

type unreadableInput struct {
	io.ReadSeeker
}

func (unreadableInput) Read([]byte) (int, error) {
	return 0, fs.ErrPermission
}

func jpegData(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewRGBA(image.Rect(0, 0, 16, 12)), nil); err != nil {
		t.Fatalf("encoding test JPEG: %v", err)
	}
	return data.Bytes()
}
