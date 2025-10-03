// Package response provides utilities for sending responses to users.
package response

import (
	"net/http"

	"github.com/angelofallars/htmx-go"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
)

func Redirect(c echo.Context, url string) error {
	if htmx.IsHTMX(c.Request()) {
		if err := htmx.NewResponse().Redirect(url).Write(c.Response().Writer); err != nil {
			log.Err(err).Msg("error in writing to the writer")
			return echo.ErrInternalServerError
		}
		return c.NoContent(http.StatusFound)
	}

	return c.Redirect(http.StatusFound, url)
}
