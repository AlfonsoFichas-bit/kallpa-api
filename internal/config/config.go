package config

import (
	"log"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config represents the application configuration settings.
type Config struct {
	DBName            string
	Port              string
	LogLevel          string
	JWTSecret         string
	ServiceToken      string
	ReadTimeout       time.Duration
	WriteTimeout      time.Duration
	IdleTimeout       time.Duration
	RateLimitRequests int
	RateLimitWindow   time.Duration
}

// Load retrieves configuration from environment variables and an optional .env file.
func Load() *Config {
	// Try to load .env file, ignore error if it doesn't exist
	_ = godotenv.Load()

	cfg := &Config{
		DBName:            GetEnv("DB_NAME", "kallpa.db"),
		Port:              GetEnv("PORT", "8080"),
		LogLevel:          GetEnv("LOG_LEVEL", "info"),
		JWTSecret:         GetEnv("JWT_SECRET", ""),
		ServiceToken:      GetEnv("SERVICE_TOKEN", ""),
		ReadTimeout:       GetEnvDuration("READ_TIMEOUT", 15*time.Second),
		WriteTimeout:      GetEnvDuration("WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:       GetEnvDuration("IDLE_TIMEOUT", 60*time.Second),
		RateLimitRequests: GetEnvInt("RATE_LIMIT_REQUESTS", 100),
		RateLimitWindow:   GetEnvDuration("RATE_LIMIT_WINDOW", time.Minute),
	}

	if cfg.JWTSecret == "" {
		log.Println("WARNING: JWT_SECRET is empty! Using default for development only.")
		cfg.JWTSecret = "secret"
	}

	return cfg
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
