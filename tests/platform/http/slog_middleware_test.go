package http_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"

	httpapi "kallpa-api/internal/platform/http"
)

func captureSlog(t *testing.T) (*bytes.Buffer, func()) {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	return &buf, func() { slog.SetDefault(old) }
}

func TestSlogMiddleware_StatusAndRequestID(t *testing.T) {
	buf, restore := captureSlog(t)
	defer restore()

	e := echo.New()
	mw := httpapi.SlogMiddleware()

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusTeapot)
	}

	req := httptest.NewRequest(http.MethodGet, "/foo?bar=1", nil)
	req.Header.Set(echo.HeaderXRequestID, "req-123")
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusTeapot, rec.Code)

	var entry map[string]any
	// The handler writes a single JSON log line.
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		assert.NoError(t, json.Unmarshal(line, &entry))
	}
	assert.Equal(t, "GET", entry["method"])
	assert.Equal(t, "/foo?bar=1", entry["uri"])
	// JSON numbers decode as float64.
	assert.Equal(t, float64(http.StatusTeapot), entry["status"])
	assert.Equal(t, "req-123", entry["request_id"])
	assert.NotEmpty(t, entry["latency"])
}

func TestSlogMiddleware_ErrorStatus(t *testing.T) {
	buf, restore := captureSlog(t)
	defer restore()

	e := echo.New()
	mw := httpapi.SlogMiddleware()

	handler := func(c *echo.Context) error {
		return echo.NewHTTPError(http.StatusNotFound, "not found")
	}

	req := httptest.NewRequest(http.MethodPost, "/missing", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	// middleware returns the error from next
	assert.Error(t, err)

	var entry map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		assert.NoError(t, json.Unmarshal(line, &entry))
	}
	assert.Equal(t, "POST", entry["method"])
	assert.Equal(t, "/missing", entry["uri"])
	assert.Equal(t, float64(http.StatusNotFound), entry["status"])
}

func TestSlogMiddleware_MissingRequestID(t *testing.T) {
	buf, restore := captureSlog(t)
	defer restore()

	e := echo.New()
	mw := httpapi.SlogMiddleware()

	handler := func(c *echo.Context) error {
		return c.NoContent(http.StatusOK)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)

	err := (mw(handler))(c)
	assert.NoError(t, err)

	var entry map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		assert.NoError(t, json.Unmarshal(line, &entry))
	}
	// request_id should be present (possibly empty string)
	_, ok := entry["request_id"]
	assert.True(t, ok)
}
