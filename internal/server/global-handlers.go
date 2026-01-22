package server

import (
	"net/http"

	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
)

func showHomePage(c echo.Context) error {
	return response.Render(c, http.StatusOK, pages.HomePage(c))
}
