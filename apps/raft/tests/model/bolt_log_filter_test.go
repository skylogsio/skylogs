package model_test

import (
	"bytes"
	"errors"
	"log"
	"testing"

	"RAFT_Service/internal/model"
)

func TestBoltLogFilter(t *testing.T) {
	for _, flags := range []int{0, log.LstdFlags} {
		var output bytes.Buffer
		logger := log.New(model.BoltLogFilter{Output: &output}, "", flags)
		logger.Print("Rollback failed: tx closed")
		if output.Len() != 0 {
			t.Fatalf("redundant cleanup message was printed: %s", output.String())
		}
		for _, message := range []string{"Rollback failed: disk error", "connect Mongo: tx closed", "Rollback failed: tx closed unexpectedly", "failed to apply command"} {
			output.Reset()
			logger.Print(message)
			if !bytes.Contains(output.Bytes(), []byte(message)) {
				t.Fatalf("real log was lost: %q", message)
			}
		}
	}
}

type failedLogWriter struct{}

func (failedLogWriter) Write([]byte) (int, error) { return 0, errLogWrite }

var errLogWrite = errors.New("log destination unavailable")

func TestBoltLogFilterPreservesWriteErrors(t *testing.T) {
	filter := model.BoltLogFilter{Output: failedLogWriter{}}
	if _, err := filter.Write([]byte("real error\n")); !errors.Is(err, errLogWrite) {
		t.Fatalf("write error was lost: %v", err)
	}
}
