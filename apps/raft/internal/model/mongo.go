package model

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/rs/zerolog/log"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

// MongoStore holds the single connection created at startup.
type MongoStore struct {
	client         *mongo.Client
	collection     *mongo.Collection
	ctx            context.Context
	cancel         context.CancelFunc
	failures       chan error
	stopOnFailure  bool
	failureTimeout time.Duration
}

func NewMongoStore(config MongoConfig) (*MongoStore, error) {
	if config.FailureTimeout <= 0 {
		return nil, fmt.Errorf("Mongo failure timeout must be positive")
	}

	// Connect with acknowledged, journaled writes and a per-operation timeout.
	journal := true
	client, err := mongo.Connect(options.Client().ApplyURI(config.URI).SetTimeout(5 * time.Second).
		SetWriteConcern(&writeconcern.WriteConcern{W: "majority", Journal: &journal}))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	store := &MongoStore{client: client, collection: client.Database(config.Database).Collection(config.Collection), ctx: ctx, cancel: cancel, failures: make(chan error, 1), stopOnFailure: config.StopOnFailure, failureTimeout: config.FailureTimeout}

	// Check connectivity and authentication before starting Raft.
	checkCtx, checkCancel := context.WithTimeout(ctx, 10*time.Second)
	defer checkCancel()
	if err = client.Ping(checkCtx, readpref.Primary()); err == nil {
		err = store.collection.FindOne(checkCtx, bson.D{{Key: "_id", Value: "__raft_connection_probe__"}},
			options.FindOne().SetProjection(bson.D{{Key: "_id", Value: 1}})).Err()
		if errors.Is(err, mongo.ErrNoDocuments) {
			err = nil
		}
	}
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("connect Mongo: %w", err)
	}
	return store, nil
}

func (m *MongoStore) Apply(cmd Command, result ApplyResult) error {
	// Build one document so value and Raft metadata change atomically.
	if result.Index > math.MaxInt64 || result.Term > math.MaxInt64 {
		return fmt.Errorf("Raft metadata exceeds Mongo integer range")
	}
	document := bson.D{
		{Key: "_id", Value: cmd.Key},
		{Key: "index", Value: int64(result.Index)},
		{Key: "term", Value: int64(result.Term)},
		{Key: "deleted", Value: false},
	}
	if cmd.Op == "set" {
		document = append(document, bson.E{Key: "value_json", Value: cmd.Value})
	}

	// Bound the complete write only when stopping on failure is enabled.
	writeCtx := m.ctx
	if m.stopOnFailure {
		var cancel context.CancelFunc
		writeCtx, cancel = context.WithTimeout(m.ctx, m.failureTimeout)
		defer cancel()
	}

	// Retry this command in place; later commands must not overtake a failed write.
	for {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		// Keep each attempt bounded even when the overall write has its own deadline.
		attemptCtx, attemptCancel := context.WithTimeout(writeCtx, 5*time.Second)
		var err error
		filter := bson.D{{Key: "_id", Value: cmd.Key}}
		if cmd.Op == "delete" {
			// Delete the document itself; repeated deletes are safe if it is already absent.
			_, err = m.collection.DeleteOne(attemptCtx, filter)
		} else {
			_, err = m.collection.ReplaceOne(attemptCtx, filter, document, options.Replace().SetUpsert(true))
		}
		attemptCancel()
		if err == nil {
			return nil
		}
		if m.ctx.Err() != nil {
			return m.ctx.Err()
		}
		if writeCtx.Err() != nil {
			return m.fail(err)
		}
		log.Error().Err(err).Msg("Mongo write failed; retrying current command")
		timer := time.NewTimer(time.Second)
		select {
		case <-writeCtx.Done():
			timer.Stop()
			if m.ctx.Err() != nil {
				return m.ctx.Err()
			}
			return m.fail(err)
		case <-timer.C:
		}
	}
}

// Restore replaces only this node's configured collection, without holding the FSM lock.
func (m *MongoStore) Restore(data map[string]string) error {
	// Bound recovery even when ordinary writes are configured to retry indefinitely.
	ctx, cancel := context.WithTimeout(m.ctx, m.failureTimeout)
	defer cancel()
	for {
		if err := m.ctx.Err(); err != nil {
			return err
		}
		err := m.restoreSnapshot(ctx, data)
		if err == nil {
			return nil
		}
		if m.ctx.Err() != nil {
			return m.ctx.Err()
		}
		if ctx.Err() != nil {
			return m.fail(fmt.Errorf("restore snapshot: %w", err))
		}
		log.Error().Err(err).Msg("Mongo restore failed; retrying snapshot")
		timer := time.NewTimer(time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			if m.ctx.Err() != nil {
				return m.ctx.Err()
			}
			return m.fail(fmt.Errorf("restore snapshot: %w", err))
		case <-timer.C:
		}
	}
}

func (m *MongoStore) restoreSnapshot(ctx context.Context, data map[string]string) error {
	// Build an isolated snapshot; keep the current collection untouched until publish.
	database := m.collection.Database()
	name := m.collection.Name() + "_restore_" + bson.NewObjectID().Hex()
	temporary := database.Collection(name)
	if err := database.CreateCollection(ctx, name); err != nil {
		return err
	}
	defer func() {
		// After rename this namespace no longer exists; otherwise discard partial work.
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := temporary.Drop(cleanupCtx); err != nil {
			log.Warn().Err(err).Msg("failed to clean up Mongo snapshot collection")
		}
	}()

	// Write bounded, acknowledged batches without duplicating the entire snapshot.
	batch := make([]interface{}, 0, 500)
	for key, value := range data {
		batch = append(batch, bson.D{
			{Key: "_id", Value: key},
			{Key: "value_json", Value: value},
			{Key: "deleted", Value: false},
		})
		if len(batch) == cap(batch) {
			if _, err := temporary.InsertMany(ctx, batch); err != nil {
				return err
			}
			batch = batch[:0]
		}
	}
	if len(batch) > 0 {
		if _, err := temporary.InsertMany(ctx, batch); err != nil {
			return err
		}
	}

	// Atomically publish within the same database, including empty snapshots.
	return m.client.Database("admin").RunCommand(ctx, bson.D{
		{Key: "renameCollection", Value: database.Name() + "." + name},
		{Key: "to", Value: database.Name() + "." + m.collection.Name()},
		{Key: "dropTarget", Value: true},
		{Key: "writeConcern", Value: bson.D{{Key: "w", Value: "majority"}, {Key: "j", Value: true}}},
	}).Err()
}

func (m *MongoStore) Close() error {
	// Cancel a pending write before disconnecting the shared client.
	m.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := m.client.Disconnect(ctx)
	if errors.Is(err, mongo.ErrClientDisconnected) {
		return nil
	}
	return err
}

// Failure notifies the application so the entire node can shut down normally.
func (m *MongoStore) Failure() <-chan error {
	return m.failures
}

func (m *MongoStore) fail(cause error) error {
	err := fmt.Errorf("Mongo write did not succeed within %s: %w", m.failureTimeout, cause)
	// Stop all pending writes and report the reason without blocking the FSM.
	m.cancel()
	select {
	case m.failures <- err:
	default:
	}
	return err
}
