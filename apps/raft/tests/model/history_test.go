package model_test

import (
	"encoding/json"
	"sync"
	"testing"
)

func TestRetainedLogChanges(t *testing.T) {
	// Start a leader and write several versions of the same key.
	n := newTestNode(t, t.TempDir())
	n.Config.Bootstrap = true
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	waitForLeader(t, n)
	var indexes []uint64
	for _, cmd := range []string{
		`{"op":"set","key":"x","value":"{\"n\":1}"}`,
		`{"op":"set","key":"x","value":"{\"n\":2}"}`,
		`{"op":"delete","key":"x"}`,
		`{"op":"set","key":"nullable","value":"null"}`,
	} {
		result, err := n.Apply([]byte(cmd))
		if err != nil {
			t.Fatal(err)
		}
		indexes = append(indexes, result.Index)
	}
	// A rejected command must not appear in the change feed.
	if _, err := n.Apply([]byte(`{"op":"unsupported"}`)); err == nil {
		t.Fatal("expected FSM error")
	}

	first, ok, err := n.GetChange(indexes[0])
	if err != nil || !ok || string(first.Value) != `{"n":1}` {
		t.Fatalf("first change: %+v, %v", first, err)
	}
	page, err := n.Changes(indexes[0], 2)
	if err != nil || len(page.Changes) != 2 || page.Changes[0].Index != indexes[1] || !page.Changes[1].Deleted || !page.HasMore {
		t.Fatalf("page: %+v, %v", page, err)
	}
	last, err := n.Changes(page.NextIndex, 2)
	if err != nil || len(last.Changes) != 1 || last.HasMore || last.Changes[0].Deleted || string(last.Changes[0].Value) != "null" {
		t.Fatalf("last: %+v, %v", last, err)
	}
	empty, err := n.Changes(^uint64(0), 100)
	if err != nil || empty.Changes == nil || len(empty.Changes) != 0 {
		t.Fatalf("empty page: %+v,%v", empty, err)
	}
	if _, ok, err := n.GetChange(^uint64(0)); err != nil || ok {
		t.Fatal("future index returned a change")
	}
	if _, ok, err := n.GetChange(1); err != nil || ok {
		t.Fatal("internal Raft entry returned a change")
	}

	// Results are independent values read from Bolt, not shared mutable buffers.
	first.Value[0] = 'x'
	again, _, err := n.GetChange(indexes[0])
	if err != nil || !json.Valid(again.Value) {
		t.Fatal("caller changed persisted history")
	}
}

func TestChangePageCacheRefreshAndIsolation(t *testing.T) {
	n := newTestNode(t, t.TempDir())
	n.Config.Bootstrap = true
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	waitForLeader(t, n)
	first, err := n.Apply([]byte(`{"op":"set","key":"x","value":"10"}`))
	if err != nil {
		t.Fatal(err)
	}

	// Repeated reads must not share writable buffers with the cached page.
	page, err := n.Changes(0, 100)
	if err != nil || len(page.Changes) != 1 {
		t.Fatalf("page=%+v, error=%v", page, err)
	}
	page.Changes[0].Value[0] = 'x'
	cached, err := n.Changes(0, 100)
	if err != nil || string(cached.Changes[0].Value) != "10" {
		t.Fatalf("cached page=%+v, error=%v", cached, err)
	}

	// A new committed command invalidates the previous response immediately.
	second, err := n.Apply([]byte(`{"op":"set","key":"x","value":"20"}`))
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := n.Changes(0, 100)
	if err != nil || len(refreshed.Changes) != 2 || refreshed.Changes[1].Index != second.Index {
		t.Fatalf("stale page=%+v, error=%v", refreshed, err)
	}
	different, err := n.Changes(first.Index, 1)
	if err != nil || len(different.Changes) != 1 || different.Changes[0].Index != second.Index {
		t.Fatalf("wrong cursor page=%+v, error=%v", different, err)
	}

	// Concurrent clients may safely read and modify their own response copies.
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			page, err := n.Changes(first.Index, 1)
			if err != nil || len(page.Changes) != 1 {
				t.Errorf("read failed: %v", err)
				return
			}
			page.Changes[0].Value[0] = 'x'
		}()
	}
	wg.Wait()
}
