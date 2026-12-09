package httpapi

import (
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

const hstsHeader = "max-age=31536000; includeSubDomains"

// SecurityHeaders adds defense-in-depth response headers. HSTS is only emitted
// outside local development because local traffic is served over plain HTTP.
func SecurityHeaders(isLocal bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			header := c.Response().Header()
			header.Set("X-Content-Type-Options", "nosniff")
			header.Set("X-Frame-Options", "DENY")
			header.Set("Referrer-Policy", "no-referrer")
			header.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
			header.Set("Permissions-Policy", "geolocation=(), microphone=(), camera=()")
			header.Set("Cross-Origin-Resource-Policy", "same-site")
			header.Set("X-Permitted-Cross-Domain-Policies", "none")
			// Authenticated JSON responses carry tenant metadata and short-lived
			// presigned URLs; never let a browser or intermediary cache them.
			header.Set("Cache-Control", "no-store")
			if !isLocal {
				header.Set("Strict-Transport-Security", hstsHeader)
			}
			return next(c)
		}
	}
}

// BodyLimit rejects request bodies larger than maxBytes. API JSON payloads are
// small; binary uploads go directly to object storage and never traverse this
// process.
func BodyLimit(maxBytes int64) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if maxBytes <= 0 {
				return next(c)
			}
			if c.Request().ContentLength > maxBytes {
				return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "request body too large")
			}
			c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxBytes)
			err := next(c)
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "request body too large")
			}
			return err
		}
	}
}

type tokenBucket struct {
	tokens float64
	last   time.Time
}

type rateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*tokenBucket
	rps       float64
	burst     float64
	lastSweep time.Time
}

// RateLimit applies a per-client-IP token bucket. A zero rate or burst
// disables limiting. Limits are process-local, so multi-instance deployments
// should also enforce quotas at the gateway. Set trustProxy when the API is
// only reachable through Cloudflare Tunnel so the real client IP is read from
// CF-Connecting-IP instead of the tunnel connector.
func RateLimit(rps, burst int, trustProxy bool) echo.MiddlewareFunc {
	if rps <= 0 || burst <= 0 {
		return func(next echo.HandlerFunc) echo.HandlerFunc { return next }
	}
	limiter := &rateLimiter{
		buckets:   make(map[string]*tokenBucket),
		rps:       float64(rps),
		burst:     float64(burst),
		lastSweep: time.Now(),
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if !limiter.allow(clientIP(c.Request(), trustProxy), time.Now()) {
				c.Response().Header().Set("Retry-After", "1")
				return echo.NewHTTPError(http.StatusTooManyRequests, "rate limit exceeded")
			}
			return next(c)
		}
	}
}

func (l *rateLimiter) allow(client string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastSweep) > 10*time.Minute {
		for key, bucket := range l.buckets {
			if now.Sub(bucket.last) > 10*time.Minute {
				delete(l.buckets, key)
			}
		}
		l.lastSweep = now
	}

	bucket, ok := l.buckets[client]
	if !ok {
		bucket = &tokenBucket{tokens: l.burst, last: now}
		l.buckets[client] = bucket
	}
	elapsed := now.Sub(bucket.last).Seconds()
	if elapsed > 0 {
		bucket.tokens += elapsed * l.rps
		if bucket.tokens > l.burst {
			bucket.tokens = l.burst
		}
		bucket.last = now
	}
	if bucket.tokens < 1 {
		return false
	}
	bucket.tokens--
	return true
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if forwarded := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); forwarded != "" {
			if ip := net.ParseIP(forwarded); ip != nil {
				return ip.String()
			}
		}
		if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
			first, _, _ := strings.Cut(forwarded, ",")
			if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
				return ip.String()
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
