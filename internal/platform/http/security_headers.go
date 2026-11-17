package http

import (
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// SecurityHeadersMiddleware adds security headers to all responses.
func SecurityHeadersMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			res := c.Response()

			// X-Frame-Options: Prevents clickjacking attacks
			res.Header().Set("X-Frame-Options", "DENY")

			// X-Content-Type-Options: Prevents MIME-sniffing
			res.Header().Set("X-Content-Type-Options", "nosniff")

			// Strict-Transport-Security: Enforces HTTPS (only if request is HTTPS)
			if isHTTPS(req) {
				res.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}

			return next(c)
		}
	}
}

// isHTTPS checks if the request is using HTTPS.
// It checks the X-Forwarded-Proto header (for reverse proxy setups) and the request URL scheme.
func isHTTPS(r *http.Request) bool {
	// Check X-Forwarded-Proto header (set by reverse proxies)
	if proto := r.Header.Get("X-Forwarded-Proto"); proto != "" {
		return strings.EqualFold(proto, "https")
	}

	// Check if the request URL scheme is HTTPS
	if r.URL != nil && r.URL.Scheme != "" {
		return strings.EqualFold(r.URL.Scheme, "https")
	}

	// Check TLS connection state
	return r.TLS != nil
}
