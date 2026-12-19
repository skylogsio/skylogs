package handler_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"RAFT_Service/internal/api/handler"
	"RAFT_Service/internal/api/routes"
	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/hashicorp/raft"
)

func TestCountTracksLocalFSM(t *testing.T) {
	fsm := model.NewFSM(nil)
	node := &model.Node{FSM: fsm}
	router := gin.New()
	routes.HomeGroupRoutes(router, handler.NewHandler(service.NewNodeService(node)), nil)
	check := func(want int) {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/count", nil))
		var got struct {
			Count int `json:"count"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if response.Code != 200 || got.Count != want {
			t.Fatalf("count: code=%d body=%s want=%d", response.Code, response.Body.String(), want)
		}
	}
	check(0)
	for i, cmd := range []string{`{"op":"set","key":"x","value":"1"}`, `{"op":"set","key":"x","value":"2"}`, `{"op":"delete","key":"x"}`} {
		result := fsm.Apply(&raft.Log{Index: uint64(i + 1), Term: 1, Data: []byte(cmd)})
		if err, ok := result.(error); ok {
			t.Fatal(err)
		}
		if i < 2 {
			check(1)
		} else {
			check(0)
		}
	}
	if err := fsm.Restore(io.NopCloser(strings.NewReader(`{"a":"1","b":"2"}`))); err != nil {
		t.Fatal(err)
	}
	check(2)
}
