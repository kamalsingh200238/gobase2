// Package response provides utilities for sending responses to users.
package response

import (
	"net/http"

	"github.com/angelofallars/htmx-go"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/labstack/echo/v4"
)

func Redirect(c echo.Context, url string) error {
	if htmx.IsHTMX(c.Request()) {
		if err := htmx.NewResponse().Redirect(url).Write(c.Response().Writer); err != nil {
			logger.FromContext(c.Request().Context()).Err(err).Msg("error in writing to the writer")
			return echo.ErrInternalServerError
		}
		return c.NoContent(http.StatusFound)
	}

	return c.Redirect(http.StatusFound, url)
}
