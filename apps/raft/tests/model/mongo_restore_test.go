package model_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"

	"RAFT_Service/internal/model"
	"github.com/hashicorp/raft"
	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestMongoRestoreReplacesState(t *testing.T) {
	store, collection := mongoFixture(t)
	fsm := model.NewFSM(nil)
	fsm.SetMongo(store)
	// Seed obsolete data and exercise deletion before recovery.
	for _, op := range []string{"set", "delete"} {
		if err := store.Apply(model.Command{Op: op, Key: op, Value: `"old"`}, model.ApplyResult{Index: 1, Term: 1}); err != nil {
			t.Fatal(err)
		}
	}
	// Cross the batch boundary and verify every restored value in both stores.
	data := make(map[string]string)
	for i := 0; i < 1001; i++ {
		data[fmt.Sprintf("key-%d", i)] = fmt.Sprintf(`{"n":%d}`, i)
	}
	snapshot, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := fsm.Restore(io.NopCloser(strings.NewReader(string(snapshot)))); err != nil {
		t.Fatal(err)
	}
	cursor, err := collection.Find(context.Background(), bson.D{})
	if err != nil {
		t.Fatal(err)
	}
	var docs []bson.M
	if err := cursor.All(context.Background(), &docs); err != nil {
		t.Fatal(err)
	}
	if len(docs) != len(data) {
		t.Fatalf("restored documents: %d", len(docs))
	}
	for _, doc := range docs {
		key := doc["_id"].(string)
		expected, ok := data[key]
		if !ok || doc["value_json"] != expected || doc["deleted"] != false {
			t.Fatalf("unexpected document: %v", doc)
		}
		if value, ok := fsm.Get(key); !ok || value != expected {
			t.Fatalf("FSM mismatch for %s", key)
		}
	}
	// The existing Apply connection must keep targeting the published collection.
	if result := fsm.Apply(&raft.Log{Index: 10, Term: 2, Data: []byte(`{"op":"set","key":"after-restore","value":"new"}`)}); result == nil {
		t.Fatal("missing apply result")
	} else if err, ok := result.(error); ok {
		t.Fatal(err)
	}
	var applied bson.M
	if err := collection.FindOne(context.Background(), bson.M{"_id": "after-restore"}).Decode(&applied); err != nil || applied["value_json"] != `"new"` {
		t.Fatalf("apply after restore: %v, error=%v", applied, err)
	}
	// An empty snapshot must remove all Mongo state as well as memory.
	if err := fsm.Restore(io.NopCloser(strings.NewReader(`null`))); err != nil {
		t.Fatal(err)
	}
	count, err := collection.CountDocuments(context.Background(), bson.D{})
	if err != nil || count != 0 {
		t.Fatalf("empty restore: count=%d error=%v", count, err)
	}
	if len(fsm.GetAll()) != 0 {
		t.Fatal("FSM retained old data")
	}
}

func TestMongoRestoreFailureKeepsPreviousFSM(t *testing.T) {
	store, _ := mongoFixture(t)
	fsm := model.NewFSM(nil)
	fsm.Apply(&raft.Log{Index: 3, Term: 1, Data: []byte(`{"op":"set","key":"old","value":"kept"}`)})
	fsm.SetMongo(store)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := fsm.Restore(io.NopCloser(strings.NewReader(`{"new":"value"}`))); err == nil {
		t.Fatal("expected restore failure")
	}
	if value, ok := fsm.Get("old"); !ok || value != `"kept"` || fsm.AppliedIndex() != 3 {
		t.Fatal("failed restore changed FSM")
	}
}
