package main

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"

	"albuquerque.dog/internal/submission"
)

const maxTextFieldBytes = 4 << 10

var errTextFieldTooLarge = errors.New("text field is too large")

type submissionFormData struct {
	Details     submission.Details
	FieldErrors submission.FieldErrors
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

	details, err := readSubmissionBody(r.Body, params["boundary"])
	if err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) || errors.Is(err, multipart.ErrMessageTooLarge) ||
			errors.Is(err, errTextFieldTooLarge) {
			http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "The multipart form could not be read.", http.StatusBadRequest)
		}
		return
	}

	details, fieldErrors := submission.NormalizeAndValidate(details)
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

func readSubmissionBody(body io.Reader, boundary string) (submission.Details, error) {
	var details submission.Details
	fields := map[string]*string{
		"dog_name":     &details.DogName,
		"description":  &details.Description,
		"owner_name":   &details.OwnerName,
		"owner_email":  &details.OwnerEmail,
		"neighborhood": &details.Neighborhood,
	}
	seen := make(map[string]bool, len(fields))

	parts := multipart.NewReader(body, boundary)
	for partCount := 0; ; partCount++ {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return submission.Details{}, fmt.Errorf("reading multipart headers: %w", err)
		}

		if partCount >= len(fields) {
			return submission.Details{}, errors.New("too many multipart parts")
		}

		if len(part.Header.Values("Content-Disposition")) != 1 {
			return submission.Details{}, errors.New("multipart part must have one Content-Disposition header")
		}
		disposition, params, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil || disposition != "form-data" || params["name"] == "" {
			return submission.Details{}, errors.New("multipart part must have a named form-data disposition")
		}
		if _, hasFilename := params["filename"]; hasFilename {
			return submission.Details{}, errors.New("file parts are not supported")
		}

		name := params["name"]
		field, ok := fields[name]
		if !ok {
			return submission.Details{}, errors.New("unexpected form field")
		}
		if seen[name] {
			return submission.Details{}, errors.New("duplicate form field")
		}
		seen[name] = true

		value, err := readText(part)
		if err != nil {
			return submission.Details{}, fmt.Errorf("reading %s field: %w", name, err)
		}
		*field = value
	}

	// Multipart EOF marks the closing boundary, not the end of the HTTP body.
	// Discard the epilogue through the same reader so the body limit still applies.
	if _, err := io.Copy(io.Discard, body); err != nil {
		return submission.Details{}, fmt.Errorf("reading multipart epilogue: %w", err)
	}

	return details, nil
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
