// cmd/worker/main.go
package main

import (
	"fmt"

	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/pkg/email"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/rs/zerolog/log"
)

func main() {
	logger.Init(logger.Config{})

	config, err := cfg.ReadWorkerConfig()
	if err != nil {
		log.Error().Err(err).Msg("cannot read config")
		return
	}

	logger.Init(logger.Config{Level: config.LogCfg.Level, Format: config.LogCfg.Format})

	srv := asynq.NewServer(
		asynq.RedisClientOpt{Addr: fmt.Sprintf("%s:%d", config.RedisCfg.Host, config.RedisCfg.Port)},
		asynq.Config{Concurrency: 10},
	)

	emailService := email.New(config.SMTPCfg)

	mux := asynq.NewServeMux()
	mux.HandleFunc(string(event.UserRegisteredEvent), emailService.SendWelcomeEmail)
	mux.HandleFunc(string(event.UserForgotPasswordEvent), emailService.SendPasswordResetEmail)

	if err := srv.Run(mux); err != nil {
		log.Error().Err(err).Msg("error in running queue worker")
	}
}
