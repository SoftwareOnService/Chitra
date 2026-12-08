package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/SoftwareOnService/Chitra/internal/config"
)

type Principal struct {
	OrgID  string
	UserID string
}

type principalContextKey struct{}

var identityID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

func Authentication(cfg config.Config) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if cfg.AuthMode != "development-header" {
				return echo.NewHTTPError(http.StatusNotImplemented, "configured authentication mode is not implemented")
			}
			orgID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-Org-ID"))
			userID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-User-ID"))
			if !identityID.MatchString(orgID) || !identityID.MatchString(userID) {
				return echo.NewHTTPError(http.StatusUnauthorized, "valid X-Chitra-Org-ID and X-Chitra-User-ID headers are required")
			}
			principal := Principal{OrgID: orgID, UserID: userID}
			ctx := context.WithValue(c.Request().Context(), principalContextKey{}, principal)
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

func CurrentPrincipal(c *echo.Context) (Principal, error) {
	principal, ok := c.Request().Context().Value(principalContextKey{}).(Principal)
	if !ok {
		return Principal{}, errors.New("authenticated principal missing from request context")
	}
	return principal, nil
}
