package model_test

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"RAFT_Service/internal/model"
	"github.com/boltdb/bolt"
	"github.com/hashicorp/go-hclog"
)

func newTestNode(t *testing.T, dir string) *model.Node {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return &model.Node{
		Config: &model.Config{NodeID: "test", DataDir: dir, BindAddress: "127.0.0.1", AdvertiseAddress: "127.0.0.1", RaftPort: port},
		FSM:    model.NewFSM(nil), Logger: hclog.NewNullLogger(),
	}
}

func assertResourcesReleased(t *testing.T, n *model.Node, stores []string) {
	t.Helper()
	// Rebinding verifies the Raft listener is closed.
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(n.Config.RaftPort)))
	if err != nil {
		t.Fatalf("transport still open: %v", err)
	}
	listener.Close()
	// A bounded Bolt open detects leaked file locks without hanging the test.
	for _, name := range stores {
		db, err := bolt.Open(filepath.Join(n.Config.DataDir, name), 0600, &bolt.Options{Timeout: 100 * time.Millisecond})
		if err != nil {
			t.Fatalf("store %s still locked: %v", name, err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNodeShutdownReleasesResources(t *testing.T) {
	n := newTestNode(t, t.TempDir())
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := n.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	if err := n.Shutdown(); err != nil {
		t.Fatal(err)
	}
	assertResourcesReleased(t, n, []string{"raft-log.db", "raft-stable.db"})
}

func TestSetupFailureReleasesResources(t *testing.T) {
	for _, tc := range []struct {
		name, block string
		stores      []string
	}{
		{"stable store failure", "raft-stable.db", []string{"raft-log.db"}},
		{"snapshot store failure", "snapshots", []string{"raft-log.db", "raft-stable.db"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.block)
			if tc.block == "snapshots" {
				if err := os.WriteFile(path, nil, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(path, 0755); err != nil {
					t.Fatal(err)
				}
			}
			n := newTestNode(t, dir)
			if err := n.SetupRaft(); err == nil {
				n.Shutdown()
				t.Fatal("expected startup failure")
			}
			if err := n.Shutdown(); err != nil {
				t.Fatal(err)
			}
			assertResourcesReleased(t, n, tc.stores)
		})
	}
}
