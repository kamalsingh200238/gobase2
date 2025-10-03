// Package urlbuilder handles creating url from route names
package urlbuilder

import (
	"fmt"
	"net/url"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v4"
)

type URLBuilder struct {
	routeName   string
	pathParams  []any
	queryParams url.Values
}

func New(routeName string, pathParams ...any) *URLBuilder {
	return &URLBuilder{
		routeName:   routeName,
		pathParams:  pathParams,
		queryParams: url.Values{},
	}
}

func (u *URLBuilder) Query(key, value string) {
	u.queryParams.Set(key, value)
}

func (u *URLBuilder) String(ctx echo.Context) string {
	relativePath := ctx.Echo().Reverse(u.routeName, u.pathParams...)
	fullURL := fmt.Sprintf("%s://%s%s", ctx.Scheme(), ctx.Request().Host, relativePath)

	if len(u.queryParams) > 0 {
		fullURL += "?" + u.queryParams.Encode()
	}
	return fullURL
}

func (u *URLBuilder) BuildSafe(ctx echo.Context) templ.SafeURL {
	return templ.URL(u.String(ctx))
}
