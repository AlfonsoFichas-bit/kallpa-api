package config

import (
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// MinProductionJWTSecretLength is the minimum byte length required for JWT_SECRET in production.
const MinProductionJWTSecretLength = 32

var (
	// ErrWeakJWTSecret indicates that JWT_SECRET is missing, uses the development default, or is too short for production.
	ErrWeakJWTSecret = errors.New("JWT_SECRET must be at least 32 characters and not use default development values in production")
	// ErrWildcardCORSInProduction indicates that CORS_ALLOWED_ORIGINS cannot contain '*' in production.
	ErrWildcardCORSInProduction = errors.New("CORS_ALLOWED_ORIGINS cannot contain wildcard '*' in production")
	// ErrInvalidTrustedProxy indicates that TRUSTED_PROXIES contains an invalid IP address or CIDR range.
	ErrInvalidTrustedProxy = errors.New("invalid IP or CIDR in TRUSTED_PROXIES")
)

// Config represents the application configuration settings.
type Config struct {
	AppEnv                string
	DBName                string
	Port                  string
	LogLevel              string
	JWTSecret             string
	ServiceToken          string
	ReadTimeout           time.Duration
	WriteTimeout          time.Duration
	IdleTimeout           time.Duration
	RateLimitRequests     int
	RateLimitWindow       time.Duration
	CORSAllowedOrigins    []string
	TrustedProxies        []string
	AIProvider            string
	AIAPIKey              string
	AIBaseURL             string
	AIModel               string
	AITimeout             time.Duration
	TelegramBaseURL       string
	TelegramWebhookSecret string
}

// IsProduction reports whether the application is running in a production environment.
func (c *Config) IsProduction() bool {
	if c == nil {
		return false
	}
	env := strings.ToLower(strings.TrimSpace(c.AppEnv))
	return env == "production" || env == "prod"
}

// Validate checks security-critical configuration invariants.
func (c *Config) Validate() error {
	if c == nil {
		return errors.New("nil configuration")
	}

	for _, entry := range c.TrustedProxies {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "/") {
			if _, _, err := net.ParseCIDR(trimmed); err != nil {
				return fmt.Errorf("%w: %q", ErrInvalidTrustedProxy, trimmed)
			}
			continue
		}
		if net.ParseIP(trimmed) == nil {
			return fmt.Errorf("%w: %q", ErrInvalidTrustedProxy, trimmed)
		}
	}

	if c.IsProduction() {
		secret := strings.TrimSpace(c.JWTSecret)
		if secret == "" || secret == "secret" || len(secret) < MinProductionJWTSecretLength {
			return ErrWeakJWTSecret
		}

		for _, origin := range c.CORSAllowedOrigins {
			if strings.TrimSpace(origin) == "*" {
				return ErrWildcardCORSInProduction
			}
		}
	}

	return nil
}

// LoadAndValidate loads configuration from environment variables and validates security invariants.
func LoadAndValidate() (*Config, error) {
	cfg := Load()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Load retrieves configuration from environment variables and an optional .env file.
func Load() *Config {
	// Try to load .env file, ignore error if it doesn't exist
	_ = godotenv.Load()

	appEnv := strings.ToLower(strings.TrimSpace(GetEnv("APP_ENV", "development")))
	if appEnv == "" {
		appEnv = "development"
	}

	aiAPIKey := strings.TrimSpace(GetEnv("AI_API_KEY", ""))
	if aiAPIKey == "" {
		aiAPIKey = strings.TrimSpace(GetEnv("DEEPSEEK_API_KEY", ""))
	}

	aiBaseURL := strings.TrimSpace(GetEnv("AI_BASE_URL", ""))
	if aiBaseURL == "" {
		aiBaseURL = strings.TrimSpace(GetEnv("DEEPSEEK_BASE_URL", "https://api.deepseek.com/v1"))
	}

	aiModel := strings.TrimSpace(GetEnv("AI_MODEL", ""))
	if aiModel == "" {
		aiModel = strings.TrimSpace(GetEnv("DEEPSEEK_MODEL", "deepseek-chat"))
	}

	aiProvider := strings.ToLower(strings.TrimSpace(GetEnv("AI_PROVIDER", "")))
	if aiProvider == "" {
		if aiAPIKey != "" {
			aiProvider = "deepseek"
		} else {
			aiProvider = "dummy"
		}
	}

	cfg := &Config{
		AppEnv:                appEnv,
		DBName:                GetEnv("DB_NAME", "kallpa.db"),
		Port:                  GetEnv("PORT", "8080"),
		LogLevel:              GetEnv("LOG_LEVEL", "info"),
		JWTSecret:             GetEnv("JWT_SECRET", ""),
		ServiceToken:          GetEnv("SERVICE_TOKEN", ""),
		ReadTimeout:           GetEnvDuration("READ_TIMEOUT", 15*time.Second),
		WriteTimeout:          GetEnvDuration("WRITE_TIMEOUT", 45*time.Second),
		IdleTimeout:           GetEnvDuration("IDLE_TIMEOUT", 60*time.Second),
		RateLimitRequests:     GetEnvInt("RATE_LIMIT_REQUESTS", 100),
		RateLimitWindow:       GetEnvDuration("RATE_LIMIT_WINDOW", time.Minute),
		CORSAllowedOrigins:    parseCSVEnv("CORS_ALLOWED_ORIGINS"),
		TrustedProxies:        parseCSVEnv("TRUSTED_PROXIES"),
		AIProvider:            aiProvider,
		AIAPIKey:              aiAPIKey,
		AIBaseURL:             aiBaseURL,
		AIModel:               aiModel,
		AITimeout:             GetEnvDuration("AI_TIMEOUT", 25*time.Second),
		TelegramBaseURL:       strings.TrimRight(strings.TrimSpace(GetEnv("TELEGRAM_BASE_URL", "https://api.telegram.org")), "/"),
		TelegramWebhookSecret: strings.TrimSpace(GetEnv("TELEGRAM_WEBHOOK_SECRET", "")),
	}

	if cfg.AITimeout > 0 && cfg.WriteTimeout > 0 && cfg.WriteTimeout <= cfg.AITimeout {
		adjusted := cfg.AITimeout + 10*time.Second
		log.Printf("WARNING: WRITE_TIMEOUT (%s) <= AI_TIMEOUT (%s); adjusting WRITE_TIMEOUT to %s to prevent premature socket disconnects.", cfg.WriteTimeout, cfg.AITimeout, adjusted)
		cfg.WriteTimeout = adjusted
	}

	if cfg.JWTSecret == "" && !cfg.IsProduction() {
		log.Println("WARNING: JWT_SECRET is empty! Using default for development only.")
		cfg.JWTSecret = "secret"
	}

	return cfg
}

func parseCSVEnv(key string) []string {
	raw := strings.TrimSpace(GetEnv(key, ""))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// GetEnv returns the value of the environment variable key, or fallback if unset.
func GetEnv(key, fallback string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return fallback
}

// GetEnvInt returns the value of the environment variable key parsed as an int, or fallback if unset.
func GetEnvInt(key string, fallback int) int {
	if value, exists := os.LookupEnv(key); exists {
		if i, err := strconv.Atoi(value); err == nil {
			return i
		}
	}
	return fallback
}

// GetEnvDuration returns the value of the environment variable key parsed as a duration, or fallback if unset.
func GetEnvDuration(key string, fallback time.Duration) time.Duration {
	if value, exists := os.LookupEnv(key); exists {
		if d, err := time.ParseDuration(value); err == nil {
			return d
		}
	}
	return fallback
}
