package response

import (
	"github.com/angelofallars/htmx-go"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
)

// PageExpired handles 419 Page Expired errors (usually CSRF or session expiry).
// If the request is HTMX, it returns a toast notification.
// Otherwise, it renders the internal server error page (should ideally be a dedicated 419 page).
func PageExpired(c echo.Context) error {
	if htmx.IsHTMX(c.Request()) {
		err := htmx.NewResponse().
			Retarget("#toast-wrapper").
			Reswap(htmx.SwapBeforeEnd).
			Reselect("unset").
			Write(c.Response().Writer)
		if err != nil {
			log.Err(err).Msg("error in setting htmx header tags")
			return err
		}

		// TODO: ADD TOAST HERE
		err = Render(c, 419, pages.InternalServerErrorPage())
		if err != nil {
			log.Err(err).Msg("error in rendering internal server error toast")
			return err
		}

		return nil
	}

	// TODO: fix the page here
	err := Render(c, 419, pages.InternalServerErrorPage())
	if err != nil {
		log.Err(err).Msg("error in rendering internal server error page")
		return err
	}

	return nil
}
