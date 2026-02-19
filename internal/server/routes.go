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

	// Auth-required routes
	authGroup := s.e.Group("", authService.RequireAuth)
	authGroup.GET("/", showHomePage).Name = routename.HomePage
	authGroup.POST("/auth/logout", authService.Logout).Name = routename.AuthLogout

	// Guest-only routes
	guestGroup := s.e.Group("", authService.RequireGuest)
	guestGroup.GET("/auth/register", authService.ShowRegisterPage).Name = routename.AuthRegisterPage
	guestGroup.POST("/auth/register", authService.Register).Name = routename.AuthRegister
	guestGroup.GET("/auth/login", authService.ShowLoginPage).Name = routename.AuthLoginPage
	guestGroup.POST("/auth/login", authService.Login).Name = routename.AuthLogin

	addr := fmt.Sprintf("%s:%d", s.config.ServerCfg.Host, s.config.ServerCfg.Port)
	return s.e.Start(addr)
}
