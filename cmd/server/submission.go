package main

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"path/filepath"

	"albuquerque.dog/internal/images"
	"albuquerque.dog/internal/storage"
	"albuquerque.dog/internal/submission"
)

const (
	maxTextFieldBytes = 4 << 10
	maxImageBytes     = 15 << 20
)

var (
	errBadRequest        = errors.New("bad request")
	errTextFieldTooLarge = errors.New("text field is too large")
)

type submissionFormData struct {
	Details     submission.Details
	FieldErrors submission.FieldErrors
}

type submissionInput struct {
	Details submission.Details
	Image   *storage.StagedFile
}

func (app *application) submissionForm(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "submission/new.html", submissionFormData{})
}

func (app *application) submitDog(w http.ResponseWriter, r *http.Request) {
	const maxBodyBytes = 16 << 20

	if r.ContentLength > maxBodyBytes {
		http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if len(r.Header.Values("Content-Type")) != 1 {
		http.Error(w, "There must be exactly one Content-Type header.", http.StatusBadRequest)
		return
	}
	contentType := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(contentType)
	switch {
	case err != nil:
		http.Error(w, "Invalid Content-Type header.", http.StatusBadRequest)
		return
	case mediaType != "multipart/form-data":
		http.Error(w, "Use multipart/form-data to submit the form.", http.StatusUnsupportedMediaType)
		return
	case params["boundary"] == "":
		http.Error(w, "Missing multipart boundary.", http.StatusBadRequest)
		return
	}

	input, err := readSubmissionBody(r.Body, params["boundary"], filepath.Join(app.config.dataDir, "tmp"))
	if input.Image != nil {
		defer func() {
			if err := input.Image.Discard(); err != nil {
				requestLogger(r.Context()).ErrorContext(r.Context(), "discard staged image failed", "error", err)
			}
		}()
	}
	if err != nil {
		var stagingError *storage.StagingError
		if errors.As(err, &stagingError) && stagingError.CleanupErr != nil {
			requestLogger(r.Context()).ErrorContext(r.Context(), "discard staged image failed", "error", stagingError.CleanupErr)
		}

		var sizeErr *http.MaxBytesError
		switch {
		case errors.As(err, &sizeErr), errors.Is(err, multipart.ErrMessageTooLarge),
			errors.Is(err, errTextFieldTooLarge), errors.Is(err, storage.ErrFileTooLarge):
			http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		case errors.Is(err, errBadRequest), errors.Is(err, io.ErrUnexpectedEOF):
			http.Error(w, "The multipart form could not be read.", http.StatusBadRequest)
		default:
			app.serverError(w, r, err)
		}
		return
	}

	details, fieldErrors := submission.NormalizeAndValidate(input.Details)
	if input.Image == nil || input.Image.SizeBytes == 0 {
		fieldErrors["image"] = "Please choose a photo of your dog."
	}
	if len(fieldErrors) == 0 {
		_, err := images.ValidateJPEG(input.Image.File, images.Limits{
			MinDimension: 768,
			MaxDimension: 12_000,
			MaxPixels:    25_000_000,
		})
		if err != nil {
			if message := submissionImageErrorMessage(err); message != "" {
				fieldErrors["image"] = message
			} else {
				app.serverError(w, r, fmt.Errorf("validating submitted image: %w", err))
				return
			}
		}
	}
	if len(fieldErrors) > 0 {
		w.Header().Set("Cache-Control", "no-store")
		app.render(w, r, http.StatusUnprocessableEntity, "submission/new.html", submissionFormData{
			Details:     details,
			FieldErrors: fieldErrors,
		})
		return
	}

	http.Error(w, "Submissions are not open yet. Nothing was saved.", http.StatusNotImplemented)
}

func submissionImageErrorMessage(err error) string {
	switch {
	case errors.Is(err, images.ErrInvalidJPEG):
		return "We couldn't read that file. Please choose a valid JPEG photo."
	case errors.Is(err, images.ErrDimensionsTooSmall):
		return "That photo is too small. Please choose one at least 768 pixels wide and tall."
	case errors.Is(err, images.ErrDimensionsTooLarge):
		return "That photo is too large. Please choose one whose width and height are smaller than 12,000 pixels."
	case errors.Is(err, images.ErrPixelLimit):
		return "That photo is too large. Please choose a smaller one."
	default:
		return ""
	}
}

// readSubmissionBody returns raw text and any successfully staged image.
// The caller owns the image and must discard it, even when parsing fails.
func readSubmissionBody(body io.Reader, boundary, stagingDir string) (submissionInput, error) {
	var input submissionInput

	fields := map[string]*string{
		"dog_name":     &input.Details.DogName,
		"description":  &input.Details.Description,
		"owner_name":   &input.Details.OwnerName,
		"owner_email":  &input.Details.OwnerEmail,
		"neighborhood": &input.Details.Neighborhood,
	}
	maxParts := len(fields) + 1 // One image in addition to the text fields.
	seen := make(map[string]bool, maxParts)

	parts := multipart.NewReader(body, boundary)
	for partCount := 0; ; partCount++ {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			// Preserve the cause so size-limit errors can take precedence over bad requests.
			return input, fmt.Errorf("reading multipart headers: %w: %w", errBadRequest, err)
		}

		if partCount >= maxParts {
			return input, fmt.Errorf("%w: too many multipart parts", errBadRequest)
		}

		if len(part.Header.Values("Content-Disposition")) != 1 {
			return input, fmt.Errorf("%w: multipart part must have one Content-Disposition header", errBadRequest)
		}
		disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition != "form-data" || params["name"] == "" {
			return input, fmt.Errorf("%w: multipart part must have a named form-data disposition", errBadRequest)
		}

		name := params["name"]
		if seen[name] {
			return input, fmt.Errorf("%w: duplicate form field", errBadRequest)
		}
		seen[name] = true

		_, hasFilename := params["filename"]
		if name == "image" {
			if !hasFilename {
				return input, fmt.Errorf("%w: image part must be a file", errBadRequest)
			}
			input.Image, err = storage.StageFile(stagingDir, part, maxImageBytes)
			if err != nil {
				return input, fmt.Errorf("staging image: %w", err)
			}
			continue
		}

		field, ok := fields[name]
		if !ok {
			return input, fmt.Errorf("%w: unexpected form field", errBadRequest)
		}
		if hasFilename {
			return input, fmt.Errorf("%w: text field must not be a file", errBadRequest)
		}

		value, err := readText(part)
		if err != nil {
			return input, fmt.Errorf("reading %s field: %w", name, err)
		}
		*field = value
	}

	// Multipart EOF marks the closing boundary, not the end of the HTTP body.
	// Discard the epilogue through the same reader so the body limit still applies.
	if _, err := io.Copy(io.Discard, body); err != nil {
		return input, fmt.Errorf("reading multipart epilogue: %w", err)
	}

	return input, nil
}

func readText(part io.Reader) (string, error) {
	value, err := io.ReadAll(io.LimitReader(part, maxTextFieldBytes+1))
	if err != nil {
		return "", err
	}
	if len(value) > maxTextFieldBytes {
		return "", errTextFieldTooLarge
	}
	return string(value), nil
}
