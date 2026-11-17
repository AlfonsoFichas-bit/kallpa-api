package http_test

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	httpapi "kallpa-api/internal/platform/http"
)

func TestRateLimiterMiddleware_AllowsRequestsUnderLimit(t *testing.T) {
	e := echo.New()
	// Low limit for testing
	config := httpapi.RateLimiterConfig{
		Requests: 5,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.168.1.1:12345"

	for i := 0; i < 5; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		// Check rate limit headers
		assert.Equal(t, "5", rec.Header().Get("X-RateLimit-Limit"))
		assert.Equal(t, strconv.Itoa(4-i), rec.Header().Get("X-RateLimit-Remaining"))
		assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
	}
}

func TestRateLimiterMiddleware_Returns429WhenLimitExceeded(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 3,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.168.1.2:12345"

	// Make 3 requests (should succeed)
	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// 4th request should be rate limited
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// Check rate limit headers on 429 response
	assert.Equal(t, "3", rec.Header().Get("X-RateLimit-Limit"))
	assert.Equal(t, "0", rec.Header().Get("X-RateLimit-Remaining"))
	assert.NotEmpty(t, rec.Header().Get("X-RateLimit-Reset"))
	assert.Equal(t, "60", rec.Header().Get("Retry-After"))
}

func TestRateLimiterMiddleware_DifferentIPsHaveSeparateLimits(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 2,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// IP 1 makes 2 requests (should succeed)
	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.RemoteAddr = "192.168.1.10:12345"
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req1, rec)
		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// IP 2 makes 2 requests (should also succeed - separate limit)
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.RemoteAddr = "192.168.1.20:12345"
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req2, rec)
		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// IP 1 3rd request should be rate limited
	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// IP 2 3rd request should also be rate limited
	rec = httptest.NewRecorder()
	c = e.NewContext(req2, rec)
	err = (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestRateLimiterMiddleware_RespectsXForwardedFor(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// First request with X-Forwarded-For
	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("X-Forwarded-For", "10.0.0.1, 192.168.1.1")
	req1.RemoteAddr = "192.168.1.100:12345"

	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Second request with same X-Forwarded-For should be rate limited
	rec = httptest.NewRecorder()
	c = e.NewContext(req1, rec)
	err = (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// Request without X-Forwarded-For (different IP) should work
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.RemoteAddr = "192.168.1.200:12345"

	rec = httptest.NewRecorder()
	c = e.NewContext(req2, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRateLimiterMiddleware_RespectsXRealIP(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// First request with X-Real-IP
	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("X-Real-IP", "10.0.0.5")
	req1.RemoteAddr = "192.168.1.100:12345"

	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Second request with same X-Real-IP should be rate limited
	rec = httptest.NewRecorder()
	c = e.NewContext(req1, rec)
	err = (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestRateLimiterMiddleware_WindowExpiration(t *testing.T) {
	e := echo.New()
	// Very short window for testing
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   100 * time.Millisecond,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.RemoteAddr = "192.168.1.50:12345"

	// First request should succeed
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Immediate second request should be rate limited
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = (mw(handler))(c)
	assert.Error(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// Wait for window to expire
	time.Sleep(150 * time.Millisecond)

	// Request after window expiration should succeed
	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRateLimiterMiddleware_AppliesToAllRoutes(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	// Register a test route
	e.GET("/test-route", mw(func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "ok"})
	}))

	req := httptest.NewRequest(http.MethodGet, "/test-route", nil)
	req.RemoteAddr = "192.168.1.99:12345"

	// First request succeeds
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Second request should be rate limited
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}
