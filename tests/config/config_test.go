package config_test

import (
	"os"
	"testing"

	"kallpa-api/internal/config"
)

func TestConfigLoad_Defaults(t *testing.T) {
	// Clear environment variables to test defaults
	os.Unsetenv("DB_NAME")
	os.Unsetenv("PORT")
	os.Unsetenv("LOG_LEVEL")
	os.Unsetenv("JWT_SECRET")
	os.Unsetenv("SERVICE_TOKEN")

	cfg := config.Load()

	if cfg.DBName != "kallpa.db" {
		t.Errorf("Expected DBName default to be 'kallpa.db', got '%s'", cfg.DBName)
	}
	if cfg.Port != "8080" {
		t.Errorf("Expected Port default to be '8080', got '%s'", cfg.Port)
	}
	if cfg.LogLevel != "info" {
		t.Errorf("Expected LogLevel default to be 'info', got '%s'", cfg.LogLevel)
	}
	if cfg.JWTSecret != "secret" {
		t.Errorf("Expected JWTSecret default to be 'secret', got '%s'", cfg.JWTSecret)
	}
	if cfg.ServiceToken != "" {
		t.Errorf("Expected ServiceToken default to be empty, got '%s'", cfg.ServiceToken)
	}
}

func TestConfigLoad_OverridesByEnv(t *testing.T) {
	os.Setenv("DB_NAME", "testdb")
	os.Setenv("PORT", "3000")
	os.Setenv("LOG_LEVEL", "debug")
	os.Setenv("JWT_SECRET", "mysecret")
	os.Setenv("SERVICE_TOKEN", "myservicetoken")

	defer os.Unsetenv("DB_NAME")
	defer os.Unsetenv("PORT")
	defer os.Unsetenv("LOG_LEVEL")
	defer os.Unsetenv("JWT_SECRET")
	defer os.Unsetenv("SERVICE_TOKEN")

	cfg := config.Load()

	if cfg.DBName != "testdb" {
		t.Errorf("Expected DBName to be 'testdb', got '%s'", cfg.DBName)
	}
	if cfg.Port != "3000" {
		t.Errorf("Expected Port to be '3000', got '%s'", cfg.Port)
	}
	if cfg.LogLevel != "debug" {
		t.Errorf("Expected LogLevel to be 'debug', got '%s'", cfg.LogLevel)
	}
	if cfg.JWTSecret != "mysecret" {
		t.Errorf("Expected JWTSecret to be 'mysecret', got '%s'", cfg.JWTSecret)
	}
	if cfg.ServiceToken != "myservicetoken" {
		t.Errorf("Expected ServiceToken to be 'myservicetoken', got '%s'", cfg.ServiceToken)
	}
}

func TestConfigLoad_EmptyJWTSecret(t *testing.T) {
	os.Unsetenv("JWT_SECRET")

	cfg := config.Load()

	// Should use default "secret" when JWT_SECRET is empty
	if cfg.JWTSecret != "secret" {
		t.Errorf("Expected JWTSecret to be 'secret' when empty, got '%s'", cfg.JWTSecret)
	}
}

func TestGetEnv(t *testing.T) {
	// Test with env set
	os.Setenv("TEST_KEY", "test_value")
	defer os.Unsetenv("TEST_KEY")

	result := config.GetEnv("TEST_KEY", "fallback")
	if result != "test_value" {
		t.Errorf("Expected 'test_value', got '%s'", result)
	}
}

func TestGetEnv_Fallback(t *testing.T) {
	result := config.GetEnv("NONEXISTENT_KEY", "fallback_value")
	if result != "fallback_value" {
		t.Errorf("Expected 'fallback_value', got '%s'", result)
	}
}
