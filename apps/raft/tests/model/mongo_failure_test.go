package model_test

import (
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"RAFT_Service/internal/app"
	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
	"github.com/gin-gonic/gin"
)

// The proxy interrupts only test connections, without stopping the shared Mongo server.
type mongoTestProxy struct {
	net.Listener
	mu          sync.Mutex
	down        bool
	connections map[net.Conn]bool
}

func mongoProxy(t *testing.T) (*mongoTestProxy, string) {
	t.Helper()
	uri := os.Getenv("RAFT_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("set RAFT_TEST_MONGO_URI to run real Mongo failure tests")
	}
	parsed, err := url.Parse(uri)
	if err != nil {
		t.Fatal("invalid test Mongo URI")
	}
	if parsed.Scheme != "mongodb" || strings.Contains(parsed.Host, ",") {
		t.Skip("proxy test requires a single mongodb host")
	}
	upstream := parsed.Host
	if _, _, err := net.SplitHostPort(upstream); err != nil {
		upstream = net.JoinHostPort(parsed.Hostname(), "27017")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxy := &mongoTestProxy{Listener: listener, connections: make(map[net.Conn]bool)}
	t.Cleanup(func() { proxy.Listener.Close(); proxy.setDown(true) })
	go func() {
		for {
			incoming, err := listener.Accept()
			if err != nil {
				return
			}
			proxy.mu.Lock()
			if proxy.down {
				proxy.mu.Unlock()
				incoming.Close()
				continue
			}
			proxy.mu.Unlock()
			outgoing, err := net.DialTimeout("tcp", upstream, time.Second)
			if err != nil {
				incoming.Close()
				continue
			}
			proxy.mu.Lock()
			if proxy.down {
				proxy.mu.Unlock()
				incoming.Close()
				outgoing.Close()
				continue
			}
			proxy.connections[incoming] = true
			proxy.connections[outgoing] = true
			proxy.mu.Unlock()
			go func() {
				go io.Copy(outgoing, incoming)
				io.Copy(incoming, outgoing)
				incoming.Close()
				outgoing.Close()
				proxy.mu.Lock()
				delete(proxy.connections, incoming)
				delete(proxy.connections, outgoing)
				proxy.mu.Unlock()
			}()
		}
	}()
	parsed.Host = listener.Addr().String()
	return proxy, parsed.String()
}

func (p *mongoTestProxy) setDown(down bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.down = down
	if down {
		for connection := range p.connections {
			connection.Close()
		}
	}
}

func TestMongoFailureStopsApplication(t *testing.T) {
	_, collection := mongoFixture(t)
	proxy, uri := mongoProxy(t)
	store, err := model.NewMongoStore(model.MongoConfig{URI: uri, Database: collection.Database().Name(), Collection: collection.Name(), StopOnFailure: true, FailureTimeout: 250 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	n := newTestNode(t, t.TempDir())
	n.FSM.SetMongo(store)
	n.Config.Bootstrap = true
	if err := n.SetupRaft(); err != nil {
		store.Close()
		t.Fatal(err)
	}
	defer n.Shutdown()
	waitForLeader(t, n)
	application := &app.App{Config: n.Config, Service: service.NewNodeService(n), Router: gin.New()}
	stopped := make(chan error, 1)
	go func() { stopped <- application.Run() }()
	proxy.setDown(true)
	_, err = n.Apply([]byte(`{"op":"set","key":"x","value":"10"}`))
	if err == nil {
		t.Fatal("Mongo outage returned successful Apply")
	}
	select {
	case err := <-stopped:
		if err == nil || !strings.Contains(err.Error(), "Mongo write did not succeed") {
			t.Fatalf("shutdown error: %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("application did not stop after Mongo failure")
	}
	if n.State() != "Shutdown" {
		t.Fatalf("Raft is still active: %s", n.State())
	}
	if _, ok := n.FSM.Get("x"); ok {
		t.Fatal("failed write appeared in RAM")
	}
}

func TestMongoFailureCanKeepRetrying(t *testing.T) {
	_, collection := mongoFixture(t)
	proxy, uri := mongoProxy(t)
	store, err := model.NewMongoStore(model.MongoConfig{URI: uri, Database: collection.Database().Name(), Collection: collection.Name(), StopOnFailure: false, FailureTimeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	proxy.setDown(true)
	done := make(chan error, 1)
	go func() {
		done <- store.Apply(model.Command{Op: "set", Key: "x", Value: "10"}, model.ApplyResult{Index: 5, Term: 2})
	}()
	// The stop timeout is ignored in retry-only mode.
	select {
	case err := <-done:
		t.Fatalf("Apply stopped retrying: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	select {
	case err := <-store.Failure():
		t.Fatalf("unexpected fatal failure: %v", err)
	default:
	}
	proxy.setDown(false)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(12 * time.Second):
		t.Fatal("write did not recover after reconnection")
	}
}
