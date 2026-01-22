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

	auth, _ := auth.NewAuthService(s.config.AuthCfg, s.db, s.eventPublisher)

	s.e.Logger.Info("check")

	s.e.GET("/auth/register", auth.ShowRegisterPage).Name = routename.AuthRegisterPage
	// s.e.POST("/auth/register", auth.RegisterUser).Name = "auth.register"

	addr := fmt.Sprintf("%s:%d", s.config.ServerCfg.Host, s.config.ServerCfg.Port)
	return s.e.Start(addr)
}
