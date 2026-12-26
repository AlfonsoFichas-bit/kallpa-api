package http_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"kallpa-api/internal/config"
	httpapi "kallpa-api/internal/platform/http"
)

// setupTestDB creates an in-memory SQLite database for testing
func setupTestDB(t *testing.T) *gorm.DB {
	db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("failed to connect to in-memory database: %v", err)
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
	e := httpapi.NewRouter(db, testConfig())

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
		e := httpapi.NewRouter(db, testConfig())

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", http.NoBody)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res map[string]string
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, "ready", res["status"])
	})

	t.Run("returns 503 with invalid database", func(t *testing.T) {
		// Create a DB that will fail
		db, err := gorm.Open(sqlite.Open("file::memory:?cache=shared"), &gorm.Config{})
		assert.NoError(t, err)

		// Close the underlying SQL DB to simulate invalid database
		sqlDB, err := db.DB()
		assert.NoError(t, err)
		_ = sqlDB.Close() // Ignore error in test cleanup

		e := httpapi.NewRouter(db, testConfig())

		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ready", http.NoBody)
		rec := httptest.NewRecorder()

		e.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code)

		var res map[string]string
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
		assert.Equal(t, "error", res["status"])
	})
}

func TestRouter_CORSPreflight(t *testing.T) {
	db := setupTestDB(t)
	e := httpapi.NewRouter(db, testConfig())

	req := httptest.NewRequestWithContext(context.Background(), http.MethodOptions, "/v1/orders", http.NoBody)
	req.Header.Set("Origin", "https://dashboard.kallpa.app")
	req.Header.Set("Access-Control-Request-Method", http.MethodPatch)
	req.Header.Set("Access-Control-Request-Headers", "Authorization, Content-Type, Idempotency-Key")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Methods"), http.MethodPatch)
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key")
}
