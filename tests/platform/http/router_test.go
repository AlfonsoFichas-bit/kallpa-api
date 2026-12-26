package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"kallpa-api/internal/app"
	"kallpa-api/internal/config"
	"kallpa-api/internal/domain"
	httpapi "kallpa-api/internal/platform/http"
)

// setupTestDB creates an in-memory SQLite database for testing
func setupTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect to in-memory database: %v", err)
	}
	sqlDB, err := db.DB()
	if err == nil {
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	return db
}

func testConfig() *config.Config {
	return &config.Config{
		JWTSecret:    "test-secret",
		ServiceToken: "test-service-token",
	}
}

func TestRouter_Health(t *testing.T) {
	db := setupTestDB(t)
	e, cleanup := app.NewRouterWithCleanup(db, testConfig())
	defer cleanup()

	t.Run("returns 200 OK", func(t *testing.T) {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/health", http.NoBody)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res map[string]string
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, "ok", res["status"])
	})
}

func TestRouter_Ready(t *testing.T) {
	t.Run("returns 200 OK with valid database", func(t *testing.T) {
		db := setupTestDB(t)
		e := app.NewRouter(db, testConfig())

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", http.NoBody)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res map[string]string
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, "ready", res["status"])
	})

	t.Run("returns 503 with closed database via Container.Close", func(t *testing.T) {
		db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
		require.NoError(t, err)

		container := app.NewContainer(db, testConfig())
		require.NoError(t, container.Close())

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", http.NoBody)
		rec := httptest.NewRecorder()

		container.Router.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

		var res map[string]string
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, "error", res["status"])
	})

	t.Run("decoupled RouterDeps supports custom ReadinessCheck without GORM", func(t *testing.T) {
		e := httpapi.NewRouter(&httpapi.RouterDeps{
			Config: testConfig(),
			ReadinessCheck: func(_ context.Context) error {
				return errors.New("probe failure")
			},
		})

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	})
}

func TestRouter_CustomHTTPErrorHandler(t *testing.T) {
	e := httpapi.NewRouter(&httpapi.RouterDeps{Config: testConfig()})

	e.GET("/err/not-found", func(_ *echo.Context) error {
		return domain.NewNotFound("custom item not found")
	})
	e.GET("/err/validation", func(_ *echo.Context) error {
		return domain.NewValidation("invalid payload state")
	})
	e.GET("/err/internal", func(_ *echo.Context) error {
		return errors.New("sqlite: secret table schema details")
	})

	cases := []struct {
		path        string
		wantCode    int
		wantMessage string
	}{
		{path: "/err/not-found", wantCode: http.StatusNotFound, wantMessage: "custom item not found"},
		{path: "/err/validation", wantCode: http.StatusBadRequest, wantMessage: "invalid payload state"},
		{path: "/err/internal", wantCode: http.StatusInternalServerError, wantMessage: "internal server error"},
	}

	for _, tc := range cases {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, tc.path, http.NoBody)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		assert.Equal(t, tc.wantCode, rec.Code)
		var res map[string]string
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, tc.wantMessage, res["message"])
	}
}

func TestRouter_CORSPreflight(t *testing.T) {
	t.Run("development defaults allow preflight including X-Store-ID", func(t *testing.T) {
		db := setupTestDB(t)
		e := app.NewRouter(db, testConfig())

		req := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, "/v1/orders", http.NoBody)
		req.Header.Set("Origin", "https://dashboard.kallpa.app")
		req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
		req.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type, Idempotency-Key, X-Store-ID")
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), http.MethodPatch)
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key")
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "X-Store-ID")
	})

	t.Run("explicit CORSAllowedOrigins restricts untrusted origins", func(t *testing.T) {
		db := setupTestDB(t)
		cfg := testConfig()
		cfg.AppEnv = "production"
		cfg.CORSAllowedOrigins = []string{"https://dashboard.kallpa.app"}
		e := app.NewRouter(db, cfg)

		allowedReq := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, "/v1/orders", http.NoBody)
		allowedReq.Header.Set("Origin", "https://dashboard.kallpa.app")
		allowedReq.Header.Set("Access-Control-Request-Method", http.MethodGet)
		allowedRec := httptest.NewRecorder()
		e.ServeHTTP(allowedRec, allowedReq)
		assert.Equal(t, "https://dashboard.kallpa.app", allowedRec.Header().Get("Access-Control-Allow-Origin"))

		blockedReq := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, "/v1/orders", http.NoBody)
		blockedReq.Header.Set("Origin", "https://evil.example.com")
		blockedReq.Header.Set("Access-Control-Request-Method", http.MethodGet)
		blockedRec := httptest.NewRecorder()
		e.ServeHTTP(blockedRec, blockedReq)
		assert.Empty(t, blockedRec.Header().Get("Access-Control-Allow-Origin"))
	})
}
