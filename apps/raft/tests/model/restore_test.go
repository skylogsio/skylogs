package model_test

import (
	"io"
	"strings"
	"testing"

	"RAFT_Service/internal/model"
	"github.com/hashicorp/raft"
)

func TestRestoreKeepsMapWritable(t *testing.T) {
	for _, snapshot := range []string{`null`, `{}`, `{"previous":"10"}`} {
		t.Run(snapshot, func(t *testing.T) {
			fsm := model.NewFSM(nil)
			if err := fsm.Restore(io.NopCloser(strings.NewReader(snapshot))); err != nil {
				t.Fatal(err)
			}
			result := fsm.Apply(&raft.Log{Index: 1, Term: 1, Data: []byte(`{"op":"set","key":"x","value":"20"}`)})
			if _, ok := result.(model.ApplyResult); !ok {
				t.Fatal(result)
			}
			if value, ok := fsm.Get("x"); !ok || value != "20" {
				t.Fatalf("unexpected value: %q, %v", value, ok)
			}
		})
	}
}
