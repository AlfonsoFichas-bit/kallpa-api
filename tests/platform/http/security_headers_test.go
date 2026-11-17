package http_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	httpapi "kallpa-api/internal/platform/http"
)

func TestSecurityHeadersMiddleware_HeadersPresent(t *testing.T) {
	e := echo.New()
	mw := httpapi.SecurityHeadersMiddleware()

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Check security headers
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	// HSTS should not be set for HTTP requests
	assert.Empty(t, rec.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersMiddleware_HSTSOnHTTPS(t *testing.T) {
	e := echo.New()
	mw := httpapi.SecurityHeadersMiddleware()

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// Test with X-Forwarded-Proto: https
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Check security headers
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "max-age=31536000; includeSubDomains", rec.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersMiddleware_HSTSOnHTTPSURLScheme(t *testing.T) {
	e := echo.New()
	mw := httpapi.SecurityHeadersMiddleware()

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// Test with HTTPS URL scheme
	req := httptest.NewRequest(http.MethodGet, "https://example.com/test", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Check security headers
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
	assert.Equal(t, "max-age=31536000; includeSubDomains", rec.Header().Get("Strict-Transport-Security"))
}

func TestSecurityHeadersMiddleware_AppliesToAllRoutes(t *testing.T) {
	e := echo.New()
	mw := httpapi.SecurityHeadersMiddleware()

	// Register a test route
	e.GET("/test-route", mw(func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "ok"})
	}))

	req := httptest.NewRequest(http.MethodGet, "/test-route", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "DENY", rec.Header().Get("X-Frame-Options"))
	assert.Equal(t, "nosniff", rec.Header().Get("X-Content-Type-Options"))
}
