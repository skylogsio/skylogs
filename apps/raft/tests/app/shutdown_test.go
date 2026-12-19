package app_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"RAFT_Service/internal/app"
)

func TestShutdownWaitsForActiveRequest(t *testing.T) {
	// Hold an active request while shutdown stops accepting new connections.
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = io.WriteString(w, "completed")
	}))
	defer server.Close()
	var releaseOnce sync.Once
	finishRequest := func() { releaseOnce.Do(func() { close(release) }) }
	defer finishRequest()
	application := &app.App{Server: server.Config}
	response := make(chan error, 1)
	go func() {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get(server.URL)
		if err == nil {
			defer resp.Body.Close()
			var body []byte
			body, err = io.ReadAll(resp.Body)
			if err == nil && string(body) != "completed" {
				t.Errorf("unexpected body: %q", body)
			}
		}
		response <- err
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not start")
	}

	// Shutdown must wait until the handler finishes, rather than closing it.
	done := make(chan error, 1)
	go func() { done <- application.Shutdown() }()
	select {
	case err := <-done:
		t.Fatalf("shutdown ended before handler: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	finishRequest()
	select {
	case err := <-response:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request interrupted or stuck")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown stuck")
	}

	// Repeated calls must return safely without running cleanup again.
	if err := application.Shutdown(); err != nil {
		t.Fatal(err)
	}
}

func TestShutdownForceClosesAfterDeadline(t *testing.T) {
	// Keep a handler active beyond the graceful shutdown deadline.
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
	}))
	defer server.Close()
	defer close(release)
	clientDone := make(chan struct{})
	go func() {
		defer close(clientDone)
		client := &http.Client{Timeout: 20 * time.Second}
		resp, err := client.Get(server.URL)
		if err == nil {
			resp.Body.Close()
		}
	}()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("request did not start")
	}

	// The deadline must be returned, and Close must unblock the HTTP client.
	application := &app.App{Server: server.Config}
	err := application.Shutdown()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected shutdown error: %v", err)
	}
	select {
	case <-clientDone:
	case <-time.After(time.Second):
		t.Fatal("HTTP connection was not force-closed")
	}

}
