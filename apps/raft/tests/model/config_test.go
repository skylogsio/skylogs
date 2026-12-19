package model_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"RAFT_Service/internal/model"
)

func TestMongoConfigDefaults(t *testing.T) {
	// Clear inherited connection settings while restoring them after the test.
	for _, key := range []string{"MONGO_URI", "MONGO_DATABASE", "MONGO_COLLECTION", "MONGO_FAILURE_TIMEOUT", "MONGO_STOP_ON_FAILURE"} {
		t.Setenv(key, "")
	}
	if err := os.Unsetenv("MONGO_STOP_ON_FAILURE"); err != nil {
		t.Fatal(err)
	}
	config, err := model.LoadMongoConfig("node2")
	if err != nil {
		t.Fatal(err)
	}
	if config.URI != "" || config.Database != "raft_service" || config.Collection != "state_node2" || !config.StopOnFailure || config.FailureTimeout != 30*time.Second {
		t.Fatal("incorrect Mongo defaults")
	}
}

func TestMongoConfigOverrides(t *testing.T) {
	t.Setenv("MONGO_URI", "mongodb://localhost:27017")
	t.Setenv("MONGO_DATABASE", "test_db")
	t.Setenv("MONGO_COLLECTION", "custom_state")
	t.Setenv("MONGO_STOP_ON_FAILURE", "false")
	t.Setenv("MONGO_FAILURE_TIMEOUT", "15s")
	config, err := model.LoadMongoConfig("node2")
	if err != nil {
		t.Fatal(err)
	}
	if config.URI != "mongodb://localhost:27017" || config.Database != "test_db" || config.Collection != "custom_state" || config.StopOnFailure || config.FailureTimeout != 15*time.Second {
		t.Fatal("Mongo configuration overrides were lost")
	}
}

func TestMongoFailureOptionsValidation(t *testing.T) {
	t.Run("invalid switch", func(t *testing.T) {
		t.Setenv("MONGO_STOP_ON_FAILURE", "invalid")
		_, err := model.LoadMongoConfig("test")
		if err == nil || !strings.Contains(err.Error(), "MONGO_STOP_ON_FAILURE") {
			t.Fatalf("invalid switch accepted: %v", err)
		}
	})
	t.Run("invalid timeout", func(t *testing.T) {
		t.Setenv("MONGO_STOP_ON_FAILURE", "true")
		t.Setenv("MONGO_FAILURE_TIMEOUT", "0s")
		_, err := model.LoadMongoConfig("test")
		if err == nil || !strings.Contains(err.Error(), "MONGO_FAILURE_TIMEOUT") {
			t.Fatalf("invalid timeout accepted: %v", err)
		}
	})
}
