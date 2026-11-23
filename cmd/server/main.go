package main

import (
	"fmt"
	"log"
	"net/http"
)

func main() {
	log.Println("Go server listening on :8081")
	log.Fatal(http.ListenAndServe(":8081", newHandler()))
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		log.Printf("Go received %s %s", r.Method, r.URL.Path)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintln(w, `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Go test</title>
</head>
<body>
  <h1>Hello from Go</h1>
</body>
</html>`)
	})

	return mux
}
