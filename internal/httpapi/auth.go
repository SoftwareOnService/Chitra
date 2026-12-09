package httpapi

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/labstack/echo/v5"

	"github.com/SoftwareOnService/Chitra/internal/authn"
	"github.com/SoftwareOnService/Chitra/internal/config"
)

// Principal is the authenticated tenant and user for a request. In OIDC mode
// both values come from verified token claims and cannot be set by the client.
type Principal struct {
	OrgID  string
	UserID string
}

type principalContextKey struct{}

var identityID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// Authentication returns middleware that resolves a Principal for every
// request. The configured mode decides whether the principal comes from a
// verified OIDC bearer token or, for local development only, trusted headers.
func Authentication(cfg config.Config, verifier authn.TokenVerifier) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			principal, err := authenticate(c, cfg, verifier)
			if err != nil {
				return err
			}
			ctx := context.WithValue(c.Request().Context(), principalContextKey{}, principal)
			c.SetRequest(c.Request().WithContext(ctx))
			return next(c)
		}
	}
}

func authenticate(c *echo.Context, cfg config.Config, verifier authn.TokenVerifier) (Principal, error) {
	switch cfg.AuthMode {
	case "development-header":
		if !cfg.IsLocal() {
			return Principal{}, echo.NewHTTPError(http.StatusNotImplemented, "development authentication is not available in this environment")
		}
		orgID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-Org-ID"))
		userID := strings.TrimSpace(c.Request().Header.Get("X-Chitra-User-ID"))
		if !identityID.MatchString(orgID) || !identityID.MatchString(userID) {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "valid X-Chitra-Org-ID and X-Chitra-User-ID headers are required")
		}
		return Principal{OrgID: orgID, UserID: userID}, nil

	case "oidc":
		raw, ok := bearerToken(c.Request())
		if !ok {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "missing bearer token")
		}
		if verifier == nil {
			return Principal{}, echo.NewHTTPError(http.StatusInternalServerError, "authentication is not configured")
		}
		claims, err := verifier.Verify(c.Request().Context(), raw)
		if err != nil {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "invalid bearer token")
		}
		principal := Principal{OrgID: claims.OrgID, UserID: claims.Subject}
		if !identityID.MatchString(principal.OrgID) || !identityID.MatchString(principal.UserID) {
			return Principal{}, echo.NewHTTPError(http.StatusUnauthorized, "token contains invalid identity claims")
		}
		return principal, nil

	default:
		return Principal{}, echo.NewHTTPError(http.StatusNotImplemented, "configured authentication mode is not implemented")
	}
}

func bearerToken(r *http.Request) (string, bool) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", false
	}
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", false
	}
	return token, true
}

func CurrentPrincipal(c *echo.Context) (Principal, error) {
	principal, ok := c.Request().Context().Value(principalContextKey{}).(Principal)
	if !ok {
		return Principal{}, errors.New("authenticated principal missing from request context")
	}
	return principal, nil
}
