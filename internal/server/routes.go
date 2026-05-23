package server

import (
	"fmt"

	"github.com/kamalsingh200238/gobase/internal/auth"
	customMiddleware "github.com/kamalsingh200238/gobase/internal/middleware"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/labstack/echo/v4/middleware"
)

func (s *Server) registerRoutes() error {
	s.e.Use(middleware.Recover())
	s.e.Use(customMiddleware.RequestID())
	s.e.Use(customMiddleware.RequestLogger())

	s.e.Static("/static", "dist")

	authService := auth.NewAuthService(s.config.AuthCfg, s.db, s.eventPublisher)

	s.e.Use(authService.SessionMiddleware)

	// Auth-required routes
	authGroup := s.e.Group("", authService.RequireAuth)
	authGroup.GET("/", showHomePage).Name = routename.HomePage
	authGroup.POST("/auth/logout", authService.Logout).Name = routename.AuthLogout
	authGroup.POST("/auth/update-password", authService.UpdatePassword).Name = routename.AuthUpdatePassword

	// Guest-only routes
	guestGroup := s.e.Group("", authService.RequireGuest)
	guestGroup.GET("/auth/register", authService.ShowRegisterPage).Name = routename.AuthRegisterPage
	guestGroup.POST("/auth/register", authService.Register).Name = routename.AuthRegister

	guestGroup.GET("/auth/login", authService.ShowLoginPage).Name = routename.AuthLoginPage
	guestGroup.POST("/auth/login", authService.Login).Name = routename.AuthLogin

	guestGroup.GET("/auth/forgot-password", authService.ShowForgotPasswordPage).Name = routename.AuthForgotPasswordPage
	guestGroup.POST("/auth/forgot-password", authService.ForgotPassword).Name = routename.AuthForgotPassword
	guestGroup.GET("/auth/password-reset", authService.ShowPasswordResetPage).Name = routename.AuthPasswordResetPage
	guestGroup.POST("/auth/password-reset", authService.ResetPassword).Name = routename.AuthPasswordReset

	addr := fmt.Sprintf("%s:%d", s.config.ServerCfg.Host, s.config.ServerCfg.Port)
	return s.e.Start(addr)
}
