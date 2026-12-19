package model_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"RAFT_Service/internal/api/handler"
	"RAFT_Service/internal/api/routes"
	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
	"github.com/gin-gonic/gin"
)

func waitForLeader(t *testing.T, n *model.Node) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !n.IsLeader() {
		if time.Now().After(deadline) {
			t.Fatal("leader not elected")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestWriteMetadataAndHistorySurviveRestart(t *testing.T) {
	// Exercise the HTTP write response through a real Raft leader.
	gin.SetMode(gin.TestMode)
	n := newTestNode(t, t.TempDir())
	n.Config.Bootstrap = true
	if err := n.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer n.Shutdown()
	waitForLeader(t, n)
	router := gin.New()
	routes.HomeGroupRoutes(router, handler.NewHandler(service.NewNodeService(n)), n.ClusterStatus)
	var metadata []model.ApplyResult
	for _, input := range []struct{ path, body string }{{"/set", `{"key":"x","value":{"n":1}}`}, {"/", `{"key":"x"}`}} {
		req := httptest.NewRequest(http.MethodPost, input.path, strings.NewReader(input.body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != http.StatusOK {
			t.Fatalf("write: %d %s", response.Code, response.Body.String())
		}
		var result model.ApplyResult
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Index == 0 || result.Term == 0 {
			t.Fatalf("missing metadata: %+v", result)
		}
		metadata = append(metadata, result)
		lookup := httptest.NewRecorder()
		router.ServeHTTP(lookup, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/change/%d", result.Index), nil))
		if lookup.Code != http.StatusOK {
			t.Fatalf("lookup: %s", lookup.Body.String())
		}
	}
	// Verify HTTP pagination reads the retained Bolt log in index order.
	pageResponse := httptest.NewRecorder()
	router.ServeHTTP(pageResponse, httptest.NewRequest(http.MethodGet, "/change?index=0&limit=1", nil))
	var page model.ChangePage
	if pageResponse.Code != http.StatusOK {
		t.Fatalf("list: %s", pageResponse.Body.String())
	}
	if err := json.Unmarshal(pageResponse.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Changes) != 1 || page.Changes[0].Index != metadata[0].Index || !page.HasMore {
		t.Fatalf("HTTP page: %+v", page)
	}
	missing := httptest.NewRecorder()
	router.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/change/18446744073709551615", nil))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing index: %d", missing.Code)
	}
	if metadata[1].Index <= metadata[0].Index {
		t.Fatal("indexes are not increasing")
	}
	if err := n.Shutdown(); err != nil {
		t.Fatal(err)
	}

	// Reopen the persisted logs; history must be rebuilt by replay.
	config := *n.Config
	config.Bootstrap = false
	resumed := &model.Node{Config: &config, FSM: model.NewFSM(nil), Logger: n.Logger}
	if err := resumed.SetupRaft(); err != nil {
		t.Fatal(err)
	}
	defer resumed.Shutdown()
	waitForLeader(t, resumed)
	// A completed write guarantees preceding committed commands have been applied.
	if _, err := resumed.Apply([]byte(`{"op":"set","key":"ready","value":"true"}`)); err != nil {
		t.Fatal(err)
	}
	for i, result := range metadata {
		change, ok, err := resumed.GetChange(result.Index)
		if err != nil || !ok || change.Term != result.Term || change.Deleted != (i == 1) {
			t.Fatalf("restored change: %+v", change)
		}
	}
}
