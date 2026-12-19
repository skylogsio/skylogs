package app

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"RAFT_Service/internal/api/handler"
	"RAFT_Service/internal/api/routes"
	"RAFT_Service/internal/model"
	"RAFT_Service/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// App holds application configuration, services, and HTTP routing.
type App struct {
	Config  *model.Config
	Service *service.NodeService
	Router  *gin.Engine
	Server  *http.Server
}

// New initializes the application and its Raft-backed services.
func New() (*App, error) {
	// Load configuration.
	config := model.ParseConfig()

	// Check for existing Raft data.
	existing, err := HasRaftData(config.DataDir)
	if err != nil {
		return nil, fmt.Errorf("check Raft data: %w", err)
	}
	if existing {
		log.Info().
			Str("data_dir", config.DataDir).
			Msg("existing raft files found, disabling bootstrap and joining through VIP")

		config.JoinAddress = "http://" + config.VIP + ":" + strconv.Itoa(config.HTTPPort)
		config.Bootstrap = false
	}

	// Create and start the Raft node.
	node, err := service.NewNode(config)
	if err != nil {
		return nil, err
	}

	// Create application service and handlers.
	nodeService := service.NewNodeService(node)
	h := handler.NewHandler(nodeService)

	// Create Gin router.
	router := gin.New()

	router.Use(gin.LoggerWithConfig(gin.LoggerConfig{
		// Include the set key without reading or logging the request body again.
		Formatter: func(p gin.LogFormatterParams) string {
			key := ""
			if value, ok := p.Keys["set_key"].(string); ok {
				key = fmt.Sprintf(" | key=%q", value)
			}
			return fmt.Sprintf("[GIN] %s | %3d | %13v | %15s | %-7s %q%s\n%s",
				p.TimeStamp.Format("2006/01/02 - 15:04:05"), p.StatusCode,
				p.Latency, p.ClientIP, p.Method, p.Path, key, p.ErrorMessage)
		},
		SkipPaths: []string{
			"/leader",
			"/health",
			"/status",
			"/cluster/status",
		},
	}))

	router.Use(gin.Recovery())

	// Register existing routes and the new cluster status endpoint.
	routes.HomeGroupRoutes(router, h, node.ClusterStatus)

	return &App{
		Config:  config,
		Service: nodeService,
		Router:  router,
	}, nil
}

// HasRaftData checks for known Raft files, including empty files and partial
// snapshots. It detects file presence, not valid state or cluster membership.
func HasRaftData(dir string) (bool, error) {
	for _, name := range []string{"raft-log.db", "raft-stable.db"} {
		exists, err := raftFileExists(filepath.Join(dir, name))
		if err != nil || exists {
			return exists, err
		}
	}
	snapshots := filepath.Join(dir, "snapshots")
	entries, err := os.ReadDir(snapshots)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		for _, name := range []string{"meta.json", "state.bin"} {
			exists, err := raftFileExists(filepath.Join(snapshots, entry.Name(), name))
			if err != nil || exists {
				return exists, err
			}
		}
	}
	return false, nil
}

func raftFileExists(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return info.Mode().IsRegular(), nil
}
