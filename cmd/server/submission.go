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

func (app *application) submissionForm(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "submission/new.html", nil)
}

func (app *application) submitDog(w http.ResponseWriter, r *http.Request) {
	const maxBodyBytes = 11 << 20

	if r.ContentLength > maxBodyBytes {
		http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	contentType := r.Header.Get("Content-Type")
	mediaType, params, err := mime.ParseMediaType(contentType)
	switch {
	case err != nil && contentType != "":
		http.Error(w, "Invalid Content-Type header.", http.StatusBadRequest)
		return
	case mediaType != "multipart/form-data":
		http.Error(w, "Use multipart/form-data to submit the form.", http.StatusUnsupportedMediaType)
		return
	case params["boundary"] == "":
		http.Error(w, "Missing multipart boundary.", http.StatusBadRequest)
		return
	}

	if _, err := readSubmissionBody(r.Body, params["boundary"]); err != nil {
		var sizeErr *http.MaxBytesError
		if errors.As(err, &sizeErr) || errors.Is(err, multipart.ErrMessageTooLarge) ||
			errors.Is(err, errTextFieldTooLarge) {
			http.Error(w, "The submission is too large.", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "The multipart form could not be read.", http.StatusBadRequest)
		}
		return
	}

	http.Error(w, "Submissions are not open yet. Nothing was saved.", http.StatusNotImplemented)
}

func readSubmissionBody(body io.Reader, boundary string) (submission.Details, error) {
	var details submission.Details
	parts := multipart.NewReader(body, boundary)
	for {
		part, err := parts.NextRawPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return submission.Details{}, fmt.Errorf("reading multipart headers: %w", err)
		}

		if part.FormName() == "dog_name" && part.FileName() == "" {
			value, err := readText(part)
			if err != nil {
				return submission.Details{}, fmt.Errorf("reading dog name: %w", err)
			}
			details.DogName = value
		} else if _, err := io.Copy(io.Discard, part); err != nil {
			return submission.Details{}, fmt.Errorf("reading multipart part: %w", err)
		}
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
