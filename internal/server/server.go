// Package server contains routes and server related code
package server

import (
	"context"
	"time"

	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/cfg"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/labstack/echo/v4"
)

// Server is the main HTTP server struct that holds dependencies
// like configuration, database connection, and event publisher.
type Server struct {
	config         *cfg.AppConfig
	db             *db.DAO
	e              *echo.Echo
	eventPublisher *event.Publisher
}

// NewServer initializes a new Server instance with the provided dependencies.
// It configures the Echo instance with timeouts and validation.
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
