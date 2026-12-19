package app_test

import (
	"net"
	"strings"
	"testing"

	"RAFT_Service/internal/app"
	"RAFT_Service/internal/model"
	"github.com/gin-gonic/gin"
)

func TestRunReturnsHTTPBindFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	application := &app.App{Config: &model.Config{BindAddress: "127.0.0.1", HTTPPort: listener.Addr().(*net.TCPAddr).Port}, Router: gin.New()}
	err = application.Run()
	if err == nil || !strings.Contains(err.Error(), "start HTTP server") {
		t.Fatalf("unexpected error: %v", err)
	}
}
