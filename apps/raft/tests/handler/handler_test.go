package handler_test

import (
	"RAFT_Service/internal/api/handler"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// A nil service ensures invalid input is rejected before any service operation.
func TestRejectInvalidRequests(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := handler.NewHandler(nil)
	router := gin.New()
	router.POST("/set", h.HandleSet)
	router.POST("/", h.HandleDelete)
	router.POST("/join", h.HandleJoin)
	cases := []struct{ name, path, body string }{
		{"set missing key", "/set", `{"value":10}`},
		{"set empty key", "/set", `{"key":"","value":10}`},
		{"set missing value", "/set", `{"key":"x"}`},
		{"set null key", "/set", `{"key":null,"value":10}`},
		{"set malformed JSON", "/set", `{"key":`},
		{"delete missing key", "/", `{}`},
		{"delete empty key", "/", `{"key":""}`},
		{"join missing id", "/join", `{"raft_address":"127.0.0.1:7000"}`},
		{"join empty id", "/join", `{"node_id":"","raft_address":"127.0.0.1:7000"}`},
		{"join missing address", "/join", `{"node_id":"n2"}`},
		{"join empty address", "/join", `{"node_id":"n2","raft_address":""}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// Repeat to exercise overlapping bindings under the race detector.
			for i := 0; i < 20; i++ {
				request := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
				request.Header.Set("Content-Type", "application/json")
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				if response.Code != http.StatusBadRequest {
					t.Fatalf("got %d: %s", response.Code, response.Body.String())
				}
			}
		})
	}
}
