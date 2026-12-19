package model

import (
	"encoding/json"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/hashicorp/raft"
	appLog "github.com/rs/zerolog/log"
)

// Command represents a command to be applied to the FSM

// FSM is the finite state machine that manages the key-value store
type FSM struct {
	mu           sync.RWMutex
	data         map[string]string
	appliedIndex uint64
	notifier     *Notifier
	mongo        *MongoStore
}

func NewFSM(notifier *Notifier) *FSM {
	return &FSM{
		data:     make(map[string]string),
		notifier: notifier,
	}
}

func (f *FSM) Apply(log *raft.Log) interface{} {
	//here we can persist our data on another database
	//redisDB := db.NewRedis()
	var cmd Command
	if err := json.Unmarshal(log.Data, &cmd); err != nil {
		return err
	}

	// Validate before writing to Mongo.
	if cmd.Op != "set" && cmd.Op != "delete" {
		return fmt.Errorf("unsupported operation: %q", cmd.Op)
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	// Save the document first; publish RAM changes only after Mongo acknowledges.
	if f.mongo != nil {
		if err := f.mongo.Apply(cmd, ApplyResult{Index: log.Index, Term: log.Term}); err != nil {
			return err
		}
	}

	switch cmd.Op {
	case "set":
		f.data[cmd.Key] = cmd.Value
		f.notifier.Notify(cmd.Key, json.RawMessage(cmd.Value))
		//if err := redisDB.Save(cmd); err != nil {
		//	return err
		//}
	case "delete":
		delete(f.data, cmd.Key)
		f.notifier.Notify(cmd.Key, nil)
	default:
		return fmt.Errorf("unsupported operation: %q", cmd.Op)
	}
	// Publish the index only after the data change has completed.
	f.appliedIndex = log.Index
	// Record completed sets on every node, including followers, without the value.
	if cmd.Op == "set" {
		appLog.Info().Str("key", cmd.Key).Uint64("index", log.Index).
			Uint64("term", log.Term).Msg("raft set applied")
	}
	return ApplyResult{Index: log.Index, Term: log.Term}
}

// Snapshot returns a snapshot of the FSM
func (f *FSM) Snapshot() (raft.FSMSnapshot, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	// Create a copy of the data
	data := make(map[string]string)
	for k, v := range f.data {
		data[k] = v
	}

	return &fsmSnapshot{data: data}, nil
}

// Restore restores the FSM from a snapshot
func (f *FSM) Restore(rc io.ReadCloser) error {
	started := time.Now()
	defer rc.Close()
	appLog.Info().Bool("mongo_enabled", f.mongo != nil).Msg("snapshot restore started")

	var data map[string]string
	if err := json.NewDecoder(rc).Decode(&data); err != nil {
		return err
	}

	// Keep the restored map writable even when the snapshot contains null.
	if data == nil {
		data = make(map[string]string)
	}

	// Rebuild Mongo before publishing the restored map; reads keep using the old map.
	if f.mongo != nil {
		if err := f.mongo.Restore(data); err != nil {
			return err
		}
	}

	f.mu.Lock()

	f.data = data
	f.appliedIndex = 0 // The node obtains the restored boundary from Raft snapshot metadata.
	keys := len(data)
	f.mu.Unlock()

	// Report completion only after Mongo and the restored in-memory state are ready.
	appLog.Info().Int("keys", keys).Dur("duration", time.Since(started)).
		Bool("mongo_enabled", f.mongo != nil).Msg("snapshot restore completed")
	return nil
}

// Get retrieves a value from the FSM
func (f *FSM) Get(key string) (string, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	val, ok := f.data[key]
	return val, ok
}

// Count returns the number of live keys without copying the map.
func (f *FSM) Count() int {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return len(f.data)
}

// GetAll returns all data
func (f *FSM) GetAll() map[string]string {
	f.mu.RLock()
	defer f.mu.RUnlock()

	result := make(map[string]string)
	for k, v := range f.data {
		result[k] = v
	}
	return result
}

// AppliedIndex returns the last command completed by this FSM, not merely queued by Raft.
func (f *FSM) AppliedIndex() uint64 {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.appliedIndex
}

// SetMongo attaches the startup connection before Raft begins applying commands.
func (f *FSM) SetMongo(store *MongoStore) {
	f.mongo = store
}
