package main

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"albuquerque.dog/internal/storage"
	"albuquerque.dog/internal/submission"
)

const (
	maxTextFieldBytes = 4 << 10
	maxImageBytes     = 15 << 20
)

var errTextFieldTooLarge = errors.New("text field is too large")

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
	if err != nil {
		var stagingError *storage.StagingError
		if errors.As(err, &stagingError) && stagingError.CleanupErr != nil {
			requestLogger(r.Context()).ErrorContext(r.Context(), "discard staged image failed", "error", stagingError.CleanupErr)
		}

		var sizeErr *http.MaxBytesError
		var pathErr *os.PathError
		switch {
		case errors.As(err, &pathErr), errors.Is(err, io.ErrShortWrite):
			app.serverError(w, r, err)
		case errors.As(err, &sizeErr), errors.Is(err, multipart.ErrMessageTooLarge),
			errors.Is(err, errTextFieldTooLarge), errors.Is(err, storage.ErrFileTooLarge):
			http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		default:
			http.Error(w, "The multipart form could not be read.", http.StatusBadRequest)
		}
		return
	}
	if input.Image != nil {
		defer func() {
			if err := input.Image.Discard(); err != nil {
				requestLogger(r.Context()).ErrorContext(r.Context(), "discard staged image failed", "error", err)
			}
		}()
	}

	details, fieldErrors := submission.NormalizeAndValidate(input.Details)
	if input.Image == nil || input.Image.SizeBytes == 0 {
		fieldErrors["image"] = "Please choose a photo of your dog."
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

// readSubmissionBody returns raw text and a caller-owned staged image, if present.
// On failure, any staged image is discarded before returning.
func readSubmissionBody(body io.Reader, boundary, stagingDir string) (_ submissionInput, err error) {
	var input submissionInput
	defer func() {
		if err != nil && input.Image != nil {
			err = errors.Join(err, input.Image.Discard())
		}
	}()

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
			return submissionInput{}, fmt.Errorf("reading multipart headers: %w", err)
		}

		if partCount >= maxParts {
			return submissionInput{}, errors.New("too many multipart parts")
		}

		if len(part.Header.Values("Content-Disposition")) != 1 {
			return submissionInput{}, errors.New("multipart part must have one Content-Disposition header")
		}
		disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition != "form-data" || params["name"] == "" {
			return submissionInput{}, errors.New("multipart part must have a named form-data disposition")
		}

		name := params["name"]
		if seen[name] {
			return submissionInput{}, errors.New("duplicate form field")
		}
		seen[name] = true

		_, hasFilename := params["filename"]
		if name == "image" {
			if !hasFilename {
				return submissionInput{}, errors.New("image part must be a file")
			}
			input.Image, err = storage.StageFile(stagingDir, part, maxImageBytes)
			if err != nil {
				return submissionInput{}, fmt.Errorf("staging image: %w", err)
			}
			continue
		}

		field, ok := fields[name]
		if !ok {
			return submissionInput{}, errors.New("unexpected form field")
		}
		if hasFilename {
			return submissionInput{}, errors.New("text field must not be a file")
		}

		value, err := readText(part)
		if err != nil {
			return submissionInput{}, fmt.Errorf("reading %s field: %w", name, err)
		}
		*field = value
	}

	// Multipart EOF marks the closing boundary, not the end of the HTTP body.
	// Discard the epilogue through the same reader so the body limit still applies.
	if _, err := io.Copy(io.Discard, body); err != nil {
		return submissionInput{}, fmt.Errorf("reading multipart epilogue: %w", err)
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
