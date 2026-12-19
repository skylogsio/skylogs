package app

import (
	"context"
	"errors"
	"time"

	"github.com/rs/zerolog/log"
)

func (application *App) Shutdown() error {
	log.Info().Msg("shutting down application")
	var shutdownErr error

	// Allow active HTTP requests to finish before stopping the service.
	if application.Server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		err := application.Server.Shutdown(ctx)
		cancel()

		// Force-close connections if graceful shutdown fails.
		if err != nil {
			shutdownErr = errors.Join(err, application.Server.Close())
		}
	}

	// Stop Raft and close its resources even if HTTP shutdown failed.
	if application.Service != nil {
		shutdownErr = errors.Join(shutdownErr, application.Service.Shutdown())
	}
	if shutdownErr != nil {
		log.Error().Err(shutdownErr).Msg("application shutdown failed")
		return shutdownErr
	}
	log.Info().Msg("application stopped")
	return nil
}
