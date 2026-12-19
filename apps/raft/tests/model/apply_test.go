package model_test

import (
	"strings"
	"testing"
	"time"
)

func TestApplyReportsFSMErrors(t *testing.T) {
	// Start a single-node leader so commands pass through the real Raft future.
	n := newTestNode(t, t.TempDir())
	n.Config.Bootstrap = true
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := n.Shutdown(); err != nil {
			t.Error(err)
		}
	})
	deadline := time.Now().Add(8 * time.Second)
	for !n.IsLeader() {
		if time.Now().After(deadline) {
			t.Fatal("leader was not elected")
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Save a valid value before testing rejected commands.
	if _, err := n.Apply([]byte(`{"op":"set","key":"x","value":"10"}`)); err != nil {
		t.Fatal(err)
	}

	// FSM errors must reach the caller without changing existing data.
	for _, tc := range []struct{ name, command, message string }{
		{"unknown operation", `{"op":"update","key":"x","value":"20"}`, `unsupported operation: "update"`},
		{"missing operation", `{"key":"x"}`, `unsupported operation: ""`},
		{"invalid JSON", `{`, "unexpected end of JSON input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := n.Apply([]byte(tc.command))
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("unexpected error: %v", err)
			}
			if value, ok := n.FSM.Get("x"); !ok || value != "10" {
				t.Fatalf("data changed: %q, %v", value, ok)
			}
		})
	}

	// A rejected command must not prevent later valid commands from being applied.
	if _, err := n.Apply([]byte(`{"op":"delete","key":"x"}`)); err != nil {
		t.Fatal(err)
	}
	if _, ok := n.FSM.Get("x"); ok {
		t.Fatal("delete was not applied")
	}
}
