// Package server contains routes and server related code
package server

import (
	"context"
	"time"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/kamalsingh200238/gobase/pkg/validation"
	"github.com/labstack/echo/v4"
)

type Server struct {
	config         *cfg.AppConfig
	db             *db.DAO
	e              *echo.Echo
	eventPublisher *event.Publisher
}

func NewServer(config *cfg.AppConfig, db *db.DAO, queueClt *event.Publisher) *Server {
	validation.New()

	echo := echo.New()
	echo.Server.IdleTimeout = time.Minute
	echo.Server.ReadTimeout = time.Second * time.Duration(config.ServerCfg.ReadTimeout)
	echo.Server.WriteTimeout = time.Second * time.Duration(config.ServerCfg.WriteTimeout)

	return &Server{
		config:         config,
		db:             db,
		e:              echo,
		eventPublisher: queueClt,
	}
}

func (s *Server) Start() error {
	return s.registerRoutes()
}

func (s *Server) Stop(ctx context.Context) error {
	return s.e.Shutdown(ctx)
}
