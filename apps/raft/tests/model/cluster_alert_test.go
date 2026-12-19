package model_test

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestFailedFireIsRetried(t *testing.T) {
	// Fail the first Fire request and accept the next one.
	var fires atomic.Int32
	delivered := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fire" {
			if fires.Add(1) == 1 {
				http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
				return
			}
			select {
			case delivered <- struct{}{}:
			default:
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	// Start a real leader with alert monitoring enabled.
	n := newTestNode(t, t.TempDir())
	n.Config.Bootstrap = true
	n.Config.ClusterAlertFireURL = server.URL + "/fire"
	n.Config.ClusterAlertResolveURL = server.URL + "/resolve"
	n.Config.ClusterCheckInterval = 20 * time.Millisecond
	n.Config.ClusterCandidateGrace = 20 * time.Millisecond
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := n.Shutdown(); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(8 * time.Second)
	for !n.IsLeader() {
		if time.Now().After(deadline) {
			t.Fatal("leader not elected")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Add an unreachable peer so the monitor has an alert to send.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	if err := n.Join("offline", net.JoinHostPort("127.0.0.1", strconv.Itoa(port))); err != nil {
		t.Fatal(err)
	}

	// A failed Fire must be retried and successful delivery must suppress repeats.
	select {
	case <-delivered:
	case <-time.After(5 * time.Second):
		t.Fatal("failed Fire was never retried")
	}
	if count := fires.Load(); count != 2 {
		t.Fatalf("got %d Fire requests, want 2", count)
	}
	select {
	case <-delivered:
		t.Fatal("successful Fire was repeated")
	case <-time.After(50 * time.Millisecond):
	}
}
