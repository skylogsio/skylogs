package handler_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"RAFT_Service/internal/api/handler"
	"RAFT_Service/internal/api/routes"
	"github.com/gin-gonic/gin"
)

func TestChangeAPIRejectsInvalidParameters(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	routes.HomeGroupRoutes(router, handler.NewHandler(nil), nil)
	for _, path := range []string{
		"/change/0", "/change/no", "/change?index=-1", "/change?index=18446744073709551616",
		"/change?limit=0", "/change?limit=1001", "/change?limit=no",
	} {
		t.Run(path, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
			if response.Code != http.StatusBadRequest {
				t.Fatalf("code=%d, body=%s", response.Code, response.Body.String())
			}
		})
	}
}
