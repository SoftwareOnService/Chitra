package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/SoftwareOnService/Chitra/internal/authn"
	"github.com/SoftwareOnService/Chitra/internal/config"
)

type stubVerifier struct {
	claims authn.Claims
	err    error
	calls  int
}

func (s *stubVerifier) Verify(context.Context, string) (authn.Claims, error) {
	s.calls++
	return s.claims, s.err
}

func newAuthEcho(cfg config.Config, verifier authn.TokenVerifier) *echo.Echo {
	e := echo.New()
	e.Use(Authentication(cfg, verifier))
	e.GET("/whoami", func(c *echo.Context) error {
		principal, err := CurrentPrincipal(c)
		if err != nil {
			return err
		}
		return c.JSON(http.StatusOK, principal)
	})
	return e
}

func TestAuthenticationOIDCUsesTokenClaimsAndIgnoresHeaders(t *testing.T) {
	verifier := &stubVerifier{claims: authn.Claims{Subject: "user-1", OrgID: "org-1"}}
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, verifier)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	req.Header.Set("X-Chitra-Org-ID", "attacker-org")
	req.Header.Set("X-Chitra-User-ID", "attacker-user")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"OrgID":"org-1"`)
	assert.Contains(t, rec.Body.String(), `"UserID":"user-1"`)
	assert.NotContains(t, rec.Body.String(), "attacker")
	assert.Equal(t, 1, verifier.calls)
}

func TestAuthenticationOIDCRejectsMissingToken(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, &stubVerifier{})

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/whoami", nil))

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticationOIDCRejectsInvalidToken(t *testing.T) {
	verifier := &stubVerifier{err: authn.ErrInvalidToken}
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, verifier)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("Authorization", "Bearer bad-token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticationOIDCRequiresConfiguredVerifier(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
}

func TestAuthenticationOIDCRejectsInvalidIdentityClaims(t *testing.T) {
	for _, claims := range []authn.Claims{
		{Subject: "user-1", OrgID: ""},
		{Subject: "", OrgID: "org-1"},
		{Subject: "user 1", OrgID: "org-1"},
		{Subject: "user-1", OrgID: "org/../1"},
	} {
		verifier := &stubVerifier{claims: claims}
		e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, verifier)

		req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
		req.Header.Set("Authorization", "Bearer test-token")
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code, "claims %+v", claims)
	}
}

func TestAuthenticationDevelopmentHeaderLocal(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "local", AuthMode: "development-header"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("X-Chitra-Org-ID", "local-org")
	req.Header.Set("X-Chitra-User-ID", "local-user")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"OrgID":"local-org"`)
	assert.Contains(t, rec.Body.String(), `"UserID":"local-user"`)
}

func TestAuthenticationDevelopmentHeaderRejectsInvalidIdentity(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "local", AuthMode: "development-header"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("X-Chitra-Org-ID", "local-org")
	req.Header.Set("X-Chitra-User-ID", "bad user")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAuthenticationDevelopmentHeaderRejectedOutsideLocal(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "development-header"}, nil)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("X-Chitra-Org-ID", "org-1")
	req.Header.Set("X-Chitra-User-ID", "user-1")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotImplemented, rec.Code)
}

func TestAuthenticationUnknownMode(t *testing.T) {
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "basic"}, nil)

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/whoami", nil))

	assert.Equal(t, http.StatusNotImplemented, rec.Code)
}

func TestBearerToken(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   string
		ok     bool
	}{
		{name: "valid", header: "Bearer abc.def.ghi", want: "abc.def.ghi", ok: true},
		{name: "case insensitive", header: "bearer abc", want: "abc", ok: true},
		{name: "trims whitespace", header: "Bearer   abc  ", want: "abc", ok: true},
		{name: "empty", header: "", ok: false},
		{name: "wrong scheme", header: "Basic abc", ok: false},
		{name: "no token", header: "Bearer", ok: false},
		{name: "empty token", header: "Bearer   ", ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			got, ok := bearerToken(req)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCurrentPrincipalMissing(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	c := e.NewContext(req, httptest.NewRecorder())

	_, err := CurrentPrincipal(c)
	assert.Error(t, err)
}

func TestAuthenticationWrapsVerifierErrors(t *testing.T) {
	verifier := &stubVerifier{err: errors.New("upstream unavailable")}
	e := newAuthEcho(config.Config{Environment: "production", AuthMode: "oidc"}, verifier)

	req := httptest.NewRequest(http.MethodGet, "/whoami", nil)
	req.Header.Set("Authorization", "Bearer test-token")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.NotContains(t, rec.Body.String(), "upstream unavailable")
}
