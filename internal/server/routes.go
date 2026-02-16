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

	authService := auth.NewAuthService(s.config.AuthCfg, s.db, s.eventPublisher)

	s.e.Use(authService.SessionMiddleware)

	s.e.GET("/", showHomePage).Name = routename.HomePage

	s.e.GET("/auth/register", authService.ShowRegisterPage).Name = routename.AuthRegisterPage
	s.e.POST("/auth/register", authService.Register).Name = routename.AuthRegister

	s.e.GET("/auth/login", authService.ShowLoginPage).Name = routename.AuthLoginPage
	s.e.POST("/auth/login", authService.Login).Name = routename.AuthLogin
	s.e.POST("/auth/logout", authService.Logout).Name = routename.AuthLogout

	addr := fmt.Sprintf("%s:%d", s.config.ServerCfg.Host, s.config.ServerCfg.Port)
	return s.e.Start(addr)
}
