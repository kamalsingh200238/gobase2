package server

import (
	"fmt"

	"github.com/kamalsingh200238/gobase/internal/auth"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/labstack/echo/v4/middleware"
)

func (s *Server) registerRoutes() error {
	s.e.Use(middleware.Recover())

	s.e.Static("/static", "dist")

	authService, err := auth.NewAuthService(s.config.AuthCfg, s.db, s.eventPublisher)
	if err != nil {
		return fmt.Errorf("failed to initialize auth service: %w", err)
	}

	s.e.Use(authService.SessionMiddleware)

	s.e.GET("/", showHomePage).Name = routename.HomePage

	s.e.GET("/auth/register", authService.ShowRegisterPage).Name = routename.AuthRegisterPage
	s.e.POST("/auth/register", authService.Register).Name = routename.AuthRegister

	addr := fmt.Sprintf("%s:%d", s.config.ServerCfg.Host, s.config.ServerCfg.Port)
	return s.e.Start(addr)
}
