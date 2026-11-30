package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNewServer(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{logger: newLogger(&logOutput)}
	server := app.newServer()

	if server.Addr != ":8081" {
		t.Errorf("address = %q, want :8081", server.Addr)
	}

	server.ErrorLog.Print("test server error")

	var entry map[string]any
	if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
		t.Fatalf("decode server error from application log: %v", err)
	}
	if got := entry["level"]; got != "ERROR" {
		t.Errorf("server error level = %v, want ERROR", got)
	}
}
