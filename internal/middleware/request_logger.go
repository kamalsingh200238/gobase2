package middleware

import (
	"strings"
	"time"

	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog"
)

// RequestLogger logs request completion with status, duration, and size.
// It reads the logger from the request context (injected by RequestID middleware).
// Skips logging for static assets and health check endpoints.
func RequestLogger() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			path := c.Request().URL.Path
			if shouldSkipLog(path) {
				return next(c)
			}

			start := time.Now()
			err := next(c)
			duration := time.Since(start)

			subLogger := logger.FromContext(c.Request().Context())
			status := c.Response().Status

			evt := logEventForStatus(subLogger, status)
			evt.Int("status", status).
				Dur("duration_ms", duration).
				Int64("bytes_out", c.Response().Size).
				Str("ip", c.RealIP()).
				Str("user_agent", c.Request().UserAgent()).
				Msg("request completed")

			return err
		}
	}
}

func shouldSkipLog(path string) bool {
	return path == "/healthz" ||
		path == "/readyz" ||
		path == "/static" ||
		strings.HasPrefix(path, "/static/")
}

func logEventForStatus(logger *zerolog.Logger, status int) *zerolog.Event {
	switch {
	case status >= 500:
		return logger.Error()
	case status >= 400:
		return logger.Warn()
	default:
		return logger.Info()
	}
}
