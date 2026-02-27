package main

import (
	"context"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/server"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/rs/zerolog/log"
)

func main() {
	logger.Init(logger.Config{})

	config, err := cfg.ReadAppConfig()
	if err != nil {
		log.Error().Err(err).Msg("cannot read config")
		return
	}

	logger.Init(logger.Config{Level: config.LogCfg.Level, Format: config.LogCfg.Format})

	dao, err := db.NewDB(config.DatabaseCfg.DBURL)
	if err != nil {
		log.Error().Err(err).Msg("cannot connect to database")
		return
	}
	defer dao.Close()

	queueClient := asynq.NewClient(
		asynq.RedisClientOpt{Addr: fmt.Sprintf("%s:%d", config.RedisCfg.Host, config.RedisCfg.Port)},
	)
	defer func() {
		if err := queueClient.Close(); err != nil {
			log.Error().Err(err).Msg("failed to close queue client")
		}
	}()
	publisher := event.NewPublisher(queueClient)

	apiServer := server.NewServer(config, dao, publisher)

	// set up context for graceful shutdown
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	// defer shutdown logic to ensure cleanup
	defer func() {
		log.Info().Msg("shutting down gracefully, press Ctrl+C again to force")
		stop()

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := apiServer.Stop(shutdownCtx); err != nil {
			log.Error().Err(err).Msg("server forced to shutdown")
		} else {
			log.Info().Msg("graceful shutdown complete")
		}
	}()

	errCh := make(chan error, 1)
	go func() {
		log.Info().Msgf("starting HTTP server on: %s:%d", config.ServerCfg.Host, config.ServerCfg.Port)
		if err := apiServer.Start(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		return
	case err := <-errCh:
		log.Error().Err(err).Msg("server encountered an error")
		return
	}
}
