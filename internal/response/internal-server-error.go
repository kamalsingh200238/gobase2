package response

import (
	"net/http"

	"github.com/angelofallars/htmx-go"
	"github.com/kamalsingh200238/gobase/pkg/logger"
	"github.com/kamalsingh200238/gobase/pkg/ui/components"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
)

func InternalServerError(c echo.Context) error {
	if htmx.IsHTMX(c.Request()) {
		err := htmx.NewResponse().
			Retarget("#toast-wrapper").
			Reswap(htmx.SwapBeforeEnd).
			Write(c.Response().Writer)
		if err != nil {
			logger.FromContext(c.Request().Context()).Err(err).Msg("failed to write htmx header to response")
			return err
		}

		return Render(c, http.StatusInternalServerError, components.Toast("Internal Server Error", "error"))
	}

	return Render(c, http.StatusInternalServerError, pages.InternalServerErrorPage())
}
