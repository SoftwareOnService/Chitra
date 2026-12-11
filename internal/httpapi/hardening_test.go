package httpapi

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSecurityHeaders(t *testing.T) {
	e := echo.New()
	e.Use(SecurityHeaders(false))
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	require.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "no-referrer", rec.Header().Get("Referrer-Policy"))
	assert.Contains(t, rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'")
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Equal(t, "none", rec.Header().Get("X-Permitted-Cross-Domain-Policies"))
	assert.NotEmpty(t, rec.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersOmitHSTSOnLocalHTTP(t *testing.T) {
	e := echo.New()
	e.Use(SecurityHeaders(true))
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	assert.Empty(t, rec.Header().Get("Strict-Transport-Security"))
}

func TestBodyLimitRejectsOversizedContentLength(t *testing.T) {
	e := echo.New()
	e.Use(BodyLimit(16))
	e.POST("/", func(c *echo.Context) error {
		_, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return err
		}
		return c.NoContent(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", 32)))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestBodyLimitAllowsSmallRequests(t *testing.T) {
	e := echo.New()
	e.Use(BodyLimit(16))
	e.POST("/", func(c *echo.Context) error {
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return err
		}
		assert.Equal(t, "small", string(body))
		return c.NoContent(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader("small"))
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)
}

func TestBodyLimitRejectsChunkedOversizedBody(t *testing.T) {
	e := echo.New()
	e.Use(BodyLimit(8))
	e.POST("/", func(c *echo.Context) error {
		_, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "request body too large")
		}
		return c.NoContent(http.StatusNoContent)
	})

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(strings.Repeat("a", 64)))
	req.ContentLength = -1
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestRateLimitAllowsBurstThenRejects(t *testing.T) {
	e := echo.New()
	e.Use(RateLimit(1, 2, false))
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	request := func(remote string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec.Code
	}

	assert.Equal(t, http.StatusNoContent, request("203.0.113.9:1000"))
	assert.Equal(t, http.StatusNoContent, request("203.0.113.9:1001"))
	assert.Equal(t, http.StatusTooManyRequests, request("203.0.113.9:1002"))
	assert.Equal(t, http.StatusNoContent, request("203.0.113.10:1000"), "other clients are unaffected")
}

func TestRateLimitDisabledWhenZero(t *testing.T) {
	e := echo.New()
	e.Use(RateLimit(0, 0, false))
	e.GET("/", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })

	for i := 0; i < 20; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.9:1000"
		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
	}
}

func TestClientIPStripsPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.9:1000"
	assert.Equal(t, "203.0.113.9", clientIP(req, false))

	req.RemoteAddr = "[2001:db8::1]:1000"
	assert.Equal(t, "2001:db8::1", clientIP(req, false))
}

func TestClientIPIgnoresProxyHeadersWhenUntrusted(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("CF-Connecting-IP", "203.0.113.50")
	req.Header.Set("X-Forwarded-For", "203.0.113.51")

	assert.Equal(t, "127.0.0.1", clientIP(req, false))
}

func TestClientIPUsesCloudflareHeaderWhenTrusted(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("CF-Connecting-IP", "203.0.113.50")

	assert.Equal(t, "203.0.113.50", clientIP(req, true))
}

func TestClientIPFallsBackToForwardedForWhenTrusted(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("X-Forwarded-For", "203.0.113.51, 10.0.0.1")

	assert.Equal(t, "203.0.113.51", clientIP(req, true))
}

func TestClientIPRejectsInvalidProxyHeader(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:5000"
	req.Header.Set("CF-Connecting-IP", "not-an-ip")

	assert.Equal(t, "127.0.0.1", clientIP(req, true))
}
