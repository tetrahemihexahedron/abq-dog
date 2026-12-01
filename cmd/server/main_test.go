package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"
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

func TestServeGracefulShutdown(t *testing.T) {
	requestStarted := make(chan struct{})
	finishRequest := make(chan struct{})
	shutdownStarted := make(chan struct{})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(requestStarted)
			select {
			case <-finishRequest:
				io.WriteString(w, "finished")
			case <-r.Context().Done():
			}
		}),
	}
	server.RegisterOnShutdown(func() { close(shutdownStarted) })
	url, cancel, done := startTestServer(t, server, 5*time.Second)

	requestDone := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 5 * time.Second}
		response, err := client.Get(url)
		if err == nil {
			var body []byte
			body, err = io.ReadAll(response.Body)
			response.Body.Close()
			if err == nil && string(body) != "finished" {
				err = fmt.Errorf("response body = %q, want finished", body)
			}
		}
		requestDone <- err
	}()
	waitForEvent(t, requestStarted, "request to start")

	cancel()
	waitForEvent(t, shutdownStarted, "shutdown to start")
	select {
	case err := <-done:
		t.Fatalf("server returned before the active request finished: %v", err)
	case <-time.After(20 * time.Millisecond):
	}
	close(finishRequest)

	for _, result := range []struct {
		name string
		done <-chan error
	}{
		{"request", requestDone},
		{"shutdown", done},
	} {
		select {
		case err := <-result.done:
			if err != nil {
				t.Fatalf("%s failed: %v", result.name, err)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("timed out waiting for %s", result.name)
		}
	}
}

func TestServeShutdownTimeout(t *testing.T) {
	requestStarted := make(chan struct{})
	requestCanceled := make(chan struct{})
	server := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(requestStarted)
			<-r.Context().Done()
			close(requestCanceled)
		}),
	}
	url, cancel, done := startTestServer(t, server, 50*time.Millisecond)

	requestDone := make(chan struct{})
	go func() {
		client := &http.Client{Timeout: 5 * time.Second}
		response, _ := client.Get(url)
		if response != nil {
			response.Body.Close()
		}
		close(requestDone)
	}()
	waitForEvent(t, requestStarted, "request to start")

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("shutdown error = %v, want deadline exceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for shutdown")
	}
	waitForEvent(t, requestCanceled, "remaining request to be canceled")
	waitForEvent(t, requestDone, "client connection to close")
}

func TestServeListenFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	server := &http.Server{Addr: listener.Addr().String()}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, server, newLogger(io.Discard), time.Second)
	}()
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serve waited for cancellation after a listener failure")
	}
	var listenError *net.OpError
	if !errors.As(err, &listenError) {
		t.Fatalf("serve error = %v, want listener error", err)
	}
}

func startTestServer(t *testing.T, server *http.Server, shutdownTimeout time.Duration) (string, context.CancelFunc, <-chan error) {
	t.Helper()
	addresses := make(chan string, 1)
	server.Addr = "127.0.0.1:0"
	server.BaseContext = func(listener net.Listener) context.Context {
		addresses <- listener.Addr().String()
		return context.Background()
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, server, newLogger(io.Discard), shutdownTimeout)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		server.Close()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("server did not stop during cleanup")
		}
	})

	var address string
	select {
	case address = <-addresses:
	case err := <-done:
		t.Fatalf("server failed to start: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for server to start")
	}
	return "http://" + address, cancel, done
}

func waitForEvent(t *testing.T, event <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-event:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", description)
	}
}
