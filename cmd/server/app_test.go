package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestNewServer(t *testing.T) {
	var logOutput bytes.Buffer
	app := &application{logger: newLogger(&logOutput)}
	server := app.newServer()

	if server.Addr != ":8081" {
		t.Errorf("address = %q, want :8081", server.Addr)
	}
	for name, timeout := range map[string]time.Duration{
		"ReadHeaderTimeout": server.ReadHeaderTimeout,
		"ReadTimeout":       server.ReadTimeout,
		"WriteTimeout":      server.WriteTimeout,
		"IdleTimeout":       server.IdleTimeout,
	} {
		if timeout <= 0 {
			t.Errorf("%s = %v, want a positive timeout", name, timeout)
		}
	}
	if server.MaxHeaderBytes <= 0 {
		t.Errorf("MaxHeaderBytes = %d, want an explicit positive limit", server.MaxHeaderBytes)
	}

	server.ErrorLog.Print("test server error")

	var entry map[string]any
	if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
		t.Fatalf("decoding server error from application log: %v", err)
	}
	if got := entry["level"]; got != "ERROR" {
		t.Errorf("server error level = %v, want ERROR", got)
	}
}
