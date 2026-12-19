package model_test

import (
	"context"
	"errors"
	"github.com/hashicorp/raft"
	"os"
	"testing"
	"time"

	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func mongoFixture(t *testing.T) (*model.MongoStore, *mongo.Collection) {
	t.Helper()
	uri := os.Getenv("RAFT_TEST_MONGO_URI")
	if uri == "" {
		t.Skip("set RAFT_TEST_MONGO_URI to run real Mongo integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	database := os.Getenv("RAFT_TEST_MONGO_DATABASE")
	if database == "" {
		database = "raft_service_tests"
	}
	collection := "state_" + bson.NewObjectID().Hex()
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	store, err := model.NewMongoStore(model.MongoConfig{URI: uri, Database: database, Collection: collection, StopOnFailure: true, FailureTimeout: 30 * time.Second})
	if err != nil {
		client.Disconnect(ctx)
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := store.Close(); err != nil {
			t.Error(err)
		}
		if err := client.Database(database).Collection(collection).Drop(ctx); err != nil {
			t.Error(err)
		}
		if err := client.Disconnect(ctx); err != nil {
			t.Error(err)
		}
	})
	return store, client.Database(database).Collection(collection)
}

func TestMongoAtomicSetAndDelete(t *testing.T) {
	store, collection := mongoFixture(t)
	ctx := context.Background()
	// Each acknowledged command contains its value, index and term together.
	if err := store.Apply(model.Command{Op: "set", Key: "x", Value: `{"n":20}`}, model.ApplyResult{Index: 10, Term: 2}); err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	if err := collection.FindOne(ctx, bson.M{"_id": "x"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc["value_json"] != `{"n":20}` || doc["index"] != int64(10) || doc["term"] != int64(2) {
		t.Fatal(doc)
	}
	// Repeating the same delete is safe and leaves no document behind.
	for i := 0; i < 2; i++ {
		if err := store.Apply(model.Command{Op: "delete", Key: "x"}, model.ApplyResult{Index: 11, Term: 2}); err != nil {
			t.Fatal(err)
		}
	}
	doc = nil
	if err := collection.FindOne(ctx, bson.M{"_id": "x"}).Decode(&doc); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("deleted document still exists or read failed: %v, %v", doc, err)
	}
}

func TestMongoCancellationDoesNotAdvanceFSM(t *testing.T) {
	store, _ := mongoFixture(t)
	f := model.NewFSM(nil)
	f.SetMongo(store)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	result := f.Apply(&raft.Log{Index: 5, Term: 2, Data: []byte(`{"op":"set","key":"x","value":"10"}`)})
	err, ok := result.(error)
	if !ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("result: %v", result)
	}
	if _, exists := f.Get("x"); exists || f.AppliedIndex() != 0 {
		t.Fatal("failed write advanced RAM or applied index")
	}
}

func TestMongoRaftApplyAndRestart(t *testing.T) {
	_, collection := mongoFixture(t)
	config := newTestNode(t, t.TempDir()).Config
	config.Bootstrap = true
	config.Mongo = model.MongoConfig{URI: os.Getenv("RAFT_TEST_MONGO_URI"), Database: collection.Database().Name(), Collection: collection.Name(), StopOnFailure: true, FailureTimeout: 30 * time.Second}
	n, err := service.NewNode(config)
	if err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	waitForLeader(t, n)
	result, err := n.Apply([]byte(`{"op":"set","key":"x","value":"{\"n\":20}"}`))
	if err != nil {
		t.Fatal(err)
	}
	var doc bson.M
	ctx := context.Background()
	if err := collection.FindOne(ctx, bson.M{"_id": "x"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc["index"] != int64(result.Index) || doc["term"] != int64(result.Term) || doc["value_json"] != `{"n":20}` {
		t.Fatalf("document: %+v", doc)
	}
	if value, _ := n.FSM.Get("x"); value != `{"n":20}` {
		t.Fatal("RAM and Mongo diverged")
	}
	if err := n.Shutdown(); err != nil {
		t.Fatal(err)
	}

	// Reopen the real Raft logs and Mongo client, then replay without regression.
	config.Bootstrap = false
	resumed, err := service.NewNode(config)
	if err != nil {
		t.Fatal(err)
	}
	defer resumed.Shutdown()
	waitForLeader(t, resumed)
	if _, err := resumed.Apply([]byte(`{"op":"set","key":"ready","value":"true"}`)); err != nil {
		t.Fatal(err)
	}
	if value, _ := resumed.FSM.Get("x"); value != `{"n":20}` {
		t.Fatal("replayed RAM state was lost")
	}
	_, err = resumed.Apply([]byte(`{"op":"delete","key":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	doc = nil
	if err := collection.FindOne(ctx, bson.M{"_id": "x"}).Decode(&doc); !errors.Is(err, mongo.ErrNoDocuments) {
		t.Fatalf("deleted document still exists or read failed: %v, %v", doc, err)
	}
}
