package main

import "os"

func main() {
	app := &application{
		logger: newLogger(os.Stderr),
	}
	server := app.newServer()

	app.logger.Info("Go server listening on :8081")
	if err := server.ListenAndServe(); err != nil {
		app.logger.Error("Go server failed", "error", err)
		os.Exit(1)
	}
}
