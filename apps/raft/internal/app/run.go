package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog/log"
)

func (application *App) Run() (runErr error) {
	// Listen for shutdown signals during startup and normal operation.
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	// Server Shutdown: run on normal exit and startup failures.
	// Cancel join first; Shutdown then drains HTTP before stopping the service.
	defer func() {
		runErr = errors.Join(runErr, application.Shutdown())
	}()

	// Initialize address.
	addr := net.JoinHostPort(
		application.Config.BindAddress,
		fmt.Sprint(application.Config.HTTPPort),
	)

	// Start the Gin engine with proper routes.
	// Bind synchronously so a busy port fails before attempting to join.
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("start HTTP server: %w", err)
	}

	application.Server = &http.Server{Handler: application.Router}

	log.Info().
		Str("address", addr).
		Msg("starting http server")

	serverErr := make(chan error, 1)
	go func() {
		serverErr <- application.Server.Serve(listener)
	}()

	// Join cluster while still watching HTTP failures and shutdown signals.
	joinCtx, cancelJoin := context.WithCancel(ctx)
	joinDone := make(chan struct{})
	joinErr := make(chan error, 1)

	go func() {
		defer close(joinDone)
		joinErr <- application.Service.JoinClusterIfNeeded(joinCtx)
	}()

	defer func() {
		cancelJoin()
		<-joinDone
	}()

	// Watch Mongo write exhaustion alongside HTTP and shutdown signals.
	mongoFailure := application.Service.MongoFailure()
	select {
	case err := <-mongoFailure:
		return err
	case <-ctx.Done():
		return nil
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP server stopped: %w", err)
	case err := <-joinErr:
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("startup join: %w", err)
		}
	}

	// Log startup.
	log.Info().
		Str("node_id", application.Config.NodeID).
		Int("raft_port", application.Config.RaftPort).
		Int("http_port", application.Config.HTTPPort).
		Str("notify_url", application.Config.NotifyURL).
		Msg("application started")

	// Wait for shutdown or an unexpected HTTP server failure.
	select {
	case err := <-mongoFailure:
		return err
	case <-ctx.Done():
		return nil
	case err := <-serverErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP server stopped: %w", err)
	}
}
