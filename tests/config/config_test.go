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

func TestConfigLoad_AIDefaultsAndDeepSeekAliases(t *testing.T) {
	envKeys := []string{
		"AI_PROVIDER", "AI_API_KEY", "AI_BASE_URL", "AI_MODEL", "AI_TIMEOUT",
		"DEEPSEEK_API_KEY", "DEEPSEEK_BASE_URL", "DEEPSEEK_MODEL",
	}
	for _, k := range envKeys {
		os.Unsetenv(k)
	}
	defer func() {
		for _, k := range envKeys {
			os.Unsetenv(k)
		}
	}()

	// 1. Without API key, provider defaults to "dummy"
	cfg := config.Load()
	if cfg.AIProvider != "dummy" {
		t.Errorf("Expected AIProvider default 'dummy' without key, got %q", cfg.AIProvider)
	}
	if cfg.AIBaseURL != "https://api.deepseek.com/v1" {
		t.Errorf("Expected default AIBaseURL 'https://api.deepseek.com/v1', got %q", cfg.AIBaseURL)
	}
	if cfg.AIModel != "deepseek-chat" {
		t.Errorf("Expected default AIModel 'deepseek-chat', got %q", cfg.AIModel)
	}

	// 2. With DEEPSEEK_API_KEY set (Python .env compatibility), provider auto-selects "deepseek"
	os.Setenv("DEEPSEEK_API_KEY", "ds-secret-key")
	os.Setenv("DEEPSEEK_BASE_URL", "https://api.deepseek.com")
	os.Setenv("DEEPSEEK_MODEL", "deepseek-reasoner")

	cfgAlias := config.Load()
	if cfgAlias.AIProvider != "deepseek" {
		t.Errorf("Expected AIProvider 'deepseek' when DEEPSEEK_API_KEY is set, got %q", cfgAlias.AIProvider)
	}
	if cfgAlias.AIAPIKey != "ds-secret-key" {
		t.Errorf("Expected AIAPIKey 'ds-secret-key', got %q", cfgAlias.AIAPIKey)
	}
	if cfgAlias.AIBaseURL != "https://api.deepseek.com" {
		t.Errorf("Expected AIBaseURL 'https://api.deepseek.com', got %q", cfgAlias.AIBaseURL)
	}
	if cfgAlias.AIModel != "deepseek-reasoner" {
		t.Errorf("Expected AIModel 'deepseek-reasoner', got %q", cfgAlias.AIModel)
	}

	// 3. Explicit AI_* variables take precedence over DEEPSEEK_* aliases
	os.Setenv("AI_PROVIDER", "dummy")
	os.Setenv("AI_API_KEY", "primary-key")
	os.Setenv("AI_BASE_URL", "https://custom.llm.local/v1")
	os.Setenv("AI_MODEL", "gpt-4o-mini")
	os.Setenv("AI_TIMEOUT", "40s")

	cfgExplicit := config.Load()
	if cfgExplicit.AIProvider != "dummy" {
		t.Errorf("Expected explicit AIProvider 'dummy', got %q", cfgExplicit.AIProvider)
	}
	if cfgExplicit.AIAPIKey != "primary-key" {
		t.Errorf("Expected explicit AIAPIKey 'primary-key', got %q", cfgExplicit.AIAPIKey)
	}
	if cfgExplicit.AIBaseURL != "https://custom.llm.local/v1" {
		t.Errorf("Expected explicit AIBaseURL, got %q", cfgExplicit.AIBaseURL)
	}
	if cfgExplicit.AIModel != "gpt-4o-mini" {
		t.Errorf("Expected explicit AIModel 'gpt-4o-mini', got %q", cfgExplicit.AIModel)
	}
	if cfgExplicit.AITimeout.Seconds() != 40 {
		t.Errorf("Expected AITimeout 40s, got %v", cfgExplicit.AITimeout)
	}
	if cfgExplicit.TelegramBaseURL != "https://api.telegram.org" {
		t.Errorf("Expected default TelegramBaseURL 'https://api.telegram.org', got %q", cfgExplicit.TelegramBaseURL)
	}

	os.Setenv("TELEGRAM_BASE_URL", "http://127.0.0.1:9000/")
	defer os.Unsetenv("TELEGRAM_BASE_URL")
	cfgTelegram := config.Load()
	if cfgTelegram.TelegramBaseURL != "http://127.0.0.1:9000" {
		t.Errorf("Expected trimmed TelegramBaseURL 'http://127.0.0.1:9000', got %q", cfgTelegram.TelegramBaseURL)
	}
}
