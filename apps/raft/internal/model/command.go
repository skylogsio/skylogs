package model

import (
	"bytes"
	"encoding/json"
	"sync"
)

type Command struct {
	Op    string `json:"op"`
	Key   string `json:"key"`
	Value string `json:"value"`
}

// ApplyResult identifies the committed command applied by the FSM.
type ApplyResult struct {
	Index uint64 `json:"index"`
	Term  uint64 `json:"term"`
}

// Change describes one retained, applied command in the Raft log.
type Change struct {
	Index   uint64          `json:"index"`
	Term    uint64          `json:"term"`
	Key     string          `json:"key"`
	Value   json.RawMessage `json:"value"`
	Deleted bool            `json:"deleted,omitempty"`
}

type ChangePage struct {
	Changes   []Change `json:"changes"`
	NextIndex uint64   `json:"next_index"`
	HasMore   bool     `json:"has_more"`
}

// changePageCache retains only the latest query result, not the whole history.
type changePageCache struct {
	mu                    sync.Mutex
	valid                 bool
	index, first, applied uint64
	limit                 int
	page                  ChangePage
}

func cloneChangePage(page ChangePage) ChangePage {
	changes := make([]Change, len(page.Changes))
	for i, change := range page.Changes {
		changes[i] = change
		changes[i].Value = bytes.Clone(change.Value)
	}
	page.Changes = changes
	return page
}
