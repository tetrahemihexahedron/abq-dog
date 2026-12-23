package main

import "net/http"

func (app *application) home(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "home/coming-soon.html", nil)
}

func (app *application) about(w http.ResponseWriter, r *http.Request) {
	app.render(w, r, http.StatusOK, "about/index.html", nil)
}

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

	http.Error(w, "Submissions are not open yet. Nothing was saved.", http.StatusNotImplemented)
}

func (app *application) healthcheck(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusOK)
}
