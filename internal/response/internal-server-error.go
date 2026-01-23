package response

import (
	"net/http"

	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
)

func InternalServerError(c echo.Context) error {
	return Render(c, http.StatusInternalServerError, pages.InternalServerErrorPage())
}
