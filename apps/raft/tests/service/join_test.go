package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
)

func joinService(address string) *service.NodeService {
	return service.NewNodeService(&model.Node{Config: &model.Config{
		JoinAddress: address, NodeID: "node2", AdvertiseAddress: "127.0.0.1", RaftPort: 7000,
	}})
}

func TestJoinRetriesTemporaryFailure(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/join" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if attempts.Add(1) == 1 {
			http.Error(w, "leader not ready", 503)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	if err := joinService(server.URL + "/").JoinClusterIfNeeded(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := attempts.Load(); got != 2 {
		t.Fatalf("got %d attempts", got)
	}
}

func TestJoinDoesNotRetryBadRequest(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.Error(w, "invalid node", 400)
	}))
	defer server.Close()
	err := joinService(server.URL).JoinClusterIfNeeded(context.Background())
	if err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts.Load() != 1 {
		t.Fatal("permanent failure retried")
	}
}

func TestJoinCancellationDuringRequest(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- joinService(server.URL).JoinClusterIfNeeded(ctx) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("request not started")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("join ignored cancellation")
	}
}

func TestJoinCancellationDuringBackoff(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not ready", 503)
		cancel()
	}))
	defer server.Close()
	err := joinService(server.URL).JoinClusterIfNeeded(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestJoinRetryLimit(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		http.Error(w, "not ready", 503)
	}))
	defer server.Close()
	err := joinService(server.URL).JoinClusterIfNeeded(context.Background())
	if err == nil || attempts.Load() != 5 {
		t.Fatalf("attempts=%d, error=%v", attempts.Load(), err)
	}
}

func TestJoinSkipsBootstrapAndMissingAddress(t *testing.T) {
	for _, config := range []*model.Config{{}, {Bootstrap: true, JoinAddress: "invalid"}} {
		ns := service.NewNodeService(&model.Node{Config: config})
		if err := ns.JoinClusterIfNeeded(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestJoinDeadline(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := joinService(server.URL).JoinClusterIfNeeded(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("unexpected error: %v", err)
	}
}
