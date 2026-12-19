package service

import (
	. "RAFT_Service/internal/model"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"encoding/json"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/hashicorp/go-hclog"
	"github.com/hashicorp/raft"
	"github.com/rs/zerolog/log"
)

type JoinRequest struct {
	NodeID      string `json:"node_id" binding:"required"`
	RaftAddress string `json:"raft_address" binding:"required"`
}

func NewNode(config *Config) (*Node, error) {
	// Create logger for Raft (must use hclog)
	logger := hclog.New(&hclog.LoggerOptions{
		Name:   "raft",
		Level:  hclog.Info,
		Output: os.Stdout,
		// Color:  hclog.ColorOff, //for removing colors and readable log
	})
	// Create notifier
	notifier := NewNotifier(config.NotifyURL, config.NotifySecret, config.NotifyHeader, log.Logger)
	// Create FSM and open Mongo once before starting Raft.
	fsm := NewFSM(notifier)
	if config.Mongo.URI != "" {
		store, err := NewMongoStore(config.Mongo)
		if err != nil {
			return nil, err
		}
		fsm = NewFSM(nil)
		fsm.SetMongo(store)
	}

	node := &Node{
		Config: config,
		FSM:    fsm,
		Logger: logger,
	}

	if err := node.SetupRaft(); err != nil {
		return nil, err
	}

	return node, nil
}

type NodeService struct {
	node *Node
}

func NewNodeService(node *Node) *NodeService {
	return &NodeService{
		node: node,
	}
}

func (ns *NodeService) Set(cmd Command) (ApplyResult, error) {

	cmdBytes, err := json.Marshal(cmd)
	if err != nil {
		return ApplyResult{}, err
	}

	return ns.node.Apply(cmdBytes)
}

func (ns *NodeService) Delete(cmd Command) (ApplyResult, error) {
	cmdBytes, err := json.Marshal(cmd)
	if err != nil {
		return ApplyResult{}, err
	}
	return ns.node.Apply(cmdBytes)
}

func (ns *NodeService) Count() int {
	return ns.node.FSM.Count()
}

func (ns *NodeService) Get(key string) (string, bool) {
	return ns.node.FSM.Get(key)
}

func (ns *NodeService) GetAll() map[string]string {
	return ns.node.FSM.GetAll()
}

func (ns *NodeService) Join(req JoinRequest) error {
	return ns.node.Join(req.NodeID, req.RaftAddress)
}
func (ns *NodeService) Status() gin.H {
	leader_addr, _ := ns.node.GetLeader()
	return gin.H{
		"node_id":   ns.node.Config.NodeID,
		"is_leader": ns.node.IsLeader(),
		"leader":    leader_addr,
		"state":     ns.node.State(),
	}
}
func (ns *NodeService) Shutdown() error {
	return ns.node.Shutdown()
}

func (ns *NodeService) RemoveServer() raft.IndexFuture {
	return ns.node.RemoveServer()
}

func (ns *NodeService) Leader() (gin.H, int) {

	isLeader := ns.node.IsLeader()
	leaderAddr, leaderId := ns.node.GetLeader()

	statusCode := http.StatusServiceUnavailable
	if isLeader {
		statusCode = http.StatusOK
	}

	return gin.H{
		"leader":     isLeader,
		"leaderNode": leaderId,
		"address":    leaderAddr,
	}, statusCode
}

// JoinClusterIfNeeded retries temporary failures within a bounded startup window.
func (ns *NodeService) JoinClusterIfNeeded(ctx context.Context) error {
	// Skip joining when bootstrapping or no join address is configured.
	config := ns.node.Config
	if config.JoinAddress == "" || config.Bootstrap {
		return nil
	}

	// Prepare the join address and request payload.
	joinURL := strings.TrimRight(config.JoinAddress, "/") + "/join"
	parsed, err := url.Parse(joinURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return fmt.Errorf("invalid join address: %q", config.JoinAddress)
	}
	body, err := json.Marshal(JoinRequest{
		NodeID:      config.NodeID,
		RaftAddress: fmt.Sprintf("%s:%d", config.AdvertiseAddress, config.RaftPort),
	})
	if err != nil {
		return fmt.Errorf("marshal join request: %w", err)
	}

	// Bound each request and the complete join operation.
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 5 * time.Second}

	// Retry temporary failures, stopping on success or a permanent error.
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("join cluster: %w", err)
		}
		retry, err := sendJoin(ctx, client, joinURL, body)
		if err == nil {
			log.Info().Int("attempt", attempt).Msg("successfully joined cluster")
			return nil
		}
		lastErr = err
		if !retry {
			return err
		}
		if attempt == 5 {
			break
		}

		// Wait between attempts while allowing immediate cancellation.
		delay := time.Second << (attempt - 1)
		if delay > 4*time.Second {
			delay = 4 * time.Second
		}
		log.Warn().Err(err).Int("attempt", attempt).Dur("retry_in", delay).Msg("join failed; retrying")
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return fmt.Errorf("join cluster: %w", ctx.Err())
		case <-timer.C:
		}
	}
	return fmt.Errorf("join cluster failed after 5 attempts: %w", lastErr)
}

// sendJoin returns whether a failed request can be retried.
func sendJoin(ctx context.Context, client *http.Client, joinURL string, body []byte) (bool, error) {
	// Build and send one cancellable join request.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, joinURL, bytes.NewReader(body))
	if err != nil {
		return false, fmt.Errorf("create join request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return true, fmt.Errorf("send join request: %w", err)
	}
	defer resp.Body.Close()

	// Accept success or classify the response for retry.
	if resp.StatusCode == http.StatusOK {
		return false, nil
	}
	detail, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	retry := resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout
	return retry, fmt.Errorf("join request returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(detail)))
}

func (ns *NodeService) GetChange(index uint64) (Change, bool, error) {
	return ns.node.GetChange(index)
}

func (ns *NodeService) Changes(index uint64, limit int) (ChangePage, error) {
	return ns.node.Changes(index, limit)
}

func (ns *NodeService) MongoFailure() <-chan error {
	return ns.node.MongoFailure()
}
