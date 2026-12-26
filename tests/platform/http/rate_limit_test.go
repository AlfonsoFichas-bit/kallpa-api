package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	httpapi "kallpa-api/internal/platform/http"
)

func TestRateLimiterMiddleware_AllowsRequestsUnderLimit(t *testing.T) {
	e := echo.New()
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

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	// 4th request should write a single 429 JSON response without returning a duplicate HTTPError
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	var body map[string]string
	assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "rate limit exceeded", body["message"])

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

	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.RemoteAddr = "192.168.1.10:12345"
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req1, rec)
		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.RemoteAddr = "192.168.1.20:12345"
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		c := e.NewContext(req2, rec)
		err := (mw(handler))(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
	}

	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	rec = httptest.NewRecorder()
	c = e.NewContext(req2, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestRateLimiterMiddleware_RespectsXForwardedForAndTrimsSpaces(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("X-Forwarded-For", "10.0.0.1, 192.168.1.1")
	req1.RemoteAddr = "192.168.1.100:12345"

	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	// Whitespace-padded X-Forwarded-For for same IP must resolve to the same bucket
	reqPadded := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqPadded.Header.Set("X-Forwarded-For", "  10.0.0.1  , 192.168.1.2")
	reqPadded.RemoteAddr = "192.168.1.101:54321"

	rec = httptest.NewRecorder()
	c = e.NewContext(reqPadded, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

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

	req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req1.Header.Set("X-Real-IP", " 10.0.0.5 ")
	req1.RemoteAddr = "192.168.1.100:12345"

	rec := httptest.NewRecorder()
	c := e.NewContext(req1, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	c = e.NewContext(req1, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestRateLimiterMiddleware_HandlesIPv6AddressesCorrectly(t *testing.T) {
	e := echo.New()
	config := httpapi.RateLimiterConfig{
		Requests: 1,
		Window:   time.Minute,
	}
	mw := httpapi.RateLimiterMiddleware(config)

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	// [2001:db8::1]:12345 and [2001:db8::2]:12345 must NOT collide on truncated prefix "2001:db8:"
	reqV6A := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqV6A.RemoteAddr = "[2001:db8::1]:12345"

	rec := httptest.NewRecorder()
	assert.NoError(t, (mw(handler))(e.NewContext(reqV6A, rec)))
	assert.Equal(t, http.StatusOK, rec.Code)

	// Same IPv6 host on different port is rate-limited
	reqV6ADiffPort := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqV6ADiffPort.RemoteAddr = "[2001:db8::1]:54321"
	rec = httptest.NewRecorder()
	assert.NoError(t, (mw(handler))(e.NewContext(reqV6ADiffPort, rec)))
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	// Distinct IPv6 host in same /64 prefix succeeds independently
	reqV6B := httptest.NewRequest(http.MethodGet, "/test", nil)
	reqV6B.RemoteAddr = "2001:db8::2"
	rec = httptest.NewRecorder()
	assert.NoError(t, (mw(handler))(e.NewContext(reqV6B, rec)))
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestRateLimiter_CloseStopsBackgroundGoroutine(t *testing.T) {
	before := runtime.NumGoroutine()

	for i := 0; i < 20; i++ {
		rl := httpapi.NewRateLimiter(httpapi.RateLimiterConfig{
			Requests: 5,
			Window:   50 * time.Millisecond,
		})
		rl.Close()
		rl.Close() // Idempotent second Close
	}

	ctx, cancel := context.WithCancel(context.Background())
	rlCtx := httpapi.NewRateLimiterWithContext(ctx, httpapi.RateLimiterConfig{
		Requests: 5,
		Window:   50 * time.Millisecond,
	})
	cancel()
	rlCtx.Close()

	time.Sleep(20 * time.Millisecond)
	after := runtime.NumGoroutine()
	assert.LessOrEqual(t, after, before+2, "rate limiter Close() should not leak background goroutines")
}

func TestRateLimiterMiddleware_WindowExpiration(t *testing.T) {
	e := echo.New()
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

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	c = e.NewContext(req, rec)
	err = (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)

	time.Sleep(150 * time.Millisecond)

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

	e.GET("/test-route", mw(func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"message": "ok"})
	}))

	req := httptest.NewRequest(http.MethodGet, "/test-route", nil)
	req.RemoteAddr = "192.168.1.99:12345"

	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusTooManyRequests, rec.Code)
}

func TestRateLimiter_TrustedProxiesAntiSpoofing(t *testing.T) {
	e := echo.New()
	handler := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }

	t.Run("untrusted peer cannot bypass quota by rotating X-Forwarded-For", func(t *testing.T) {
		mw := httpapi.RateLimiterMiddleware(httpapi.RateLimiterConfig{
			Requests:              1,
			Window:                time.Minute,
			EnforceTrustedProxies: true,
		})

		req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
		req1.RemoteAddr = "203.0.113.50:40001"
		req1.Header.Set("X-Forwarded-For", "198.51.100.1")
		rec1 := httptest.NewRecorder()
		assert.NoError(t, (mw(handler))(e.NewContext(req1, rec1)))
		assert.Equal(t, http.StatusOK, rec1.Code)

		// Second request from same RemoteAddr with spoofed new X-Forwarded-For MUST still be rate-limited
		req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
		req2.RemoteAddr = "203.0.113.50:40002"
		req2.Header.Set("X-Forwarded-For", "198.51.100.2")
		rec2 := httptest.NewRecorder()
		assert.NoError(t, (mw(handler))(e.NewContext(req2, rec2)))
		assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	})

	t.Run("trusted proxy selects rightmost untrusted hop defeating attacker-prepended XFF", func(t *testing.T) {
		mw := httpapi.RateLimiterMiddleware(httpapi.RateLimiterConfig{
			Requests:              1,
			Window:                time.Minute,
			TrustedProxies:        []string{"10.0.0.0/8"},
			EnforceTrustedProxies: true,
		})

		// Attacker 198.51.100.77 prepends fake IP 1.1.1.1 before hitting trusted LB 10.0.1.5
		req1 := httptest.NewRequest(http.MethodGet, "/test", nil)
		req1.RemoteAddr = "10.0.1.5:8080"
		req1.Header.Set("X-Forwarded-For", "1.1.1.1, 198.51.100.77")
		rec1 := httptest.NewRecorder()
		assert.NoError(t, (mw(handler))(e.NewContext(req1, rec1)))
		assert.Equal(t, http.StatusOK, rec1.Code)

		// Attacker rotates prepended fake IP to 2.2.2.2; LB still appends 198.51.100.77 -> blocked!
		req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
		req2.RemoteAddr = "10.0.1.5:8081"
		req2.Header.Set("X-Forwarded-For", "2.2.2.2, 198.51.100.77")
		rec2 := httptest.NewRecorder()
		assert.NoError(t, (mw(handler))(e.NewContext(req2, rec2)))
		assert.Equal(t, http.StatusTooManyRequests, rec2.Code)
	})
}
