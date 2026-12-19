package model_test

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"RAFT_Service/internal/model"
	"github.com/hashicorp/raft"
	raftboltdb "github.com/hashicorp/raft-boltdb"
)

func TestFSMTracksCompletedCommands(t *testing.T) {
	f := model.NewFSM(nil)
	if f.AppliedIndex() != 0 {
		t.Fatal("new FSM has an applied index")
	}
	result := f.Apply(&raft.Log{Index: 5, Term: 2, Data: []byte(`{"op":"set","key":"x","value":"10"}`)})
	if _, ok := result.(model.ApplyResult); !ok {
		t.Fatal(result)
	}
	if f.AppliedIndex() != 5 {
		t.Fatal("completed index not published")
	}
	if value, ok := f.Get("x"); !ok || value != "10" {
		t.Fatal("data not visible at completed index")
	}
	f.Apply(&raft.Log{Index: 8, Term: 2, Data: []byte(`{"op":"unknown"}`)})
	if f.AppliedIndex() != 5 {
		t.Fatal("failed command advanced the index")
	}
	if err := f.Restore(io.NopCloser(strings.NewReader(`{"x":"20"}`))); err != nil {
		t.Fatal(err)
	}
	if f.AppliedIndex() != 0 {
		t.Fatal("restore retained the old command boundary")
	}
}

func TestChangesUseCompletedSnapshotBoundary(t *testing.T) {
	// Prepare a snapshot applied through index 10, plus an unapplied log at 11.
	dir := t.TempDir()
	n := newTestNode(t, dir)
	_, transport := raft.NewInmemTransport(raft.ServerAddress("snapshot-test"))
	defer transport.Close()
	snapshots, err := raft.NewFileSnapshotStore(dir, 2, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	configuration := raft.Configuration{Servers: []raft.Server{{ID: "test", Address: "snapshot-test", Suffrage: raft.Voter}}}
	sink, err := snapshots.Create(1, 10, 2, configuration, 1, transport)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(sink, `{"x":"20"}`); err != nil {
		t.Fatal(err)
	}
	if err := sink.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := raftboltdb.NewBoltStore(filepath.Join(dir, "raft-log.db"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range []*raft.Log{
		{Index: 2, Term: 1, Type: raft.LogCommand, Data: []byte(`{"op":"set","key":"x","value":"10"}`)},
		{Index: 10, Term: 2, Type: raft.LogCommand, Data: []byte(`{"op":"set","key":"x","value":"20"}`)},
		{Index: 11, Term: 2, Type: raft.LogCommand, Data: []byte(`{"op":"set","key":"x","value":"30"}`)},
	} {
		if err := store.StoreLog(entry); err != nil {
			store.Close()
			t.Fatal(err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	// Restore current data without applying the later, uncommitted command.
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	if value, _ := n.FSM.Get("x"); value != "20" {
		t.Fatalf("restored value: %s", value)
	}
	change, ok, err := n.GetChange(10)
	if err != nil || !ok || string(change.Value) != "20" {
		t.Fatalf("restored boundary: %+v, %v", change, err)
	}
	if _, ok, err := n.GetChange(11); err != nil || ok {
		t.Fatal("unapplied command exposed")
	}
	page, err := n.Changes(0, 100)
	if err != nil || len(page.Changes) != 2 || page.NextIndex != 10 {
		t.Fatalf("page beyond applied boundary: %+v, %v", page, err)
	}
}
