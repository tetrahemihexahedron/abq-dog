package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestNewLogger(t *testing.T) {
	var logOutput bytes.Buffer
	logger := newLogger(&logOutput)
	logger.Debug("debug message")
	if logOutput.Len() != 0 {
		t.Fatalf("unexpected DEBUG log output: %q", logOutput.String())
	}

	logger.Info("test message")

	var entry map[string]any
	if err := json.Unmarshal(logOutput.Bytes(), &entry); err != nil {
		t.Fatalf("decode log entry: %v", err)
	}
	if got := entry["service"]; got != "server" {
		t.Errorf("service = %v, want server", got)
	}
	if got := entry["level"]; got != "INFO" {
		t.Errorf("level = %v, want INFO", got)
	}
	if got := entry["msg"]; got != "test message" {
		t.Errorf("msg = %v, want test message", got)
	}
}
