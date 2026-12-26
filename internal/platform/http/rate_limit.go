package http

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

// RateLimiterConfig holds configuration for the rate limiter.
type RateLimiterConfig struct {
	// Requests is the maximum number of requests allowed in the window.
	// Default: 100
	Requests int
	// Window is the time window for the rate limit.
	// Default: 1 minute
	Window time.Duration
}

// DefaultRateLimiterConfig returns the default rate limiter configuration.
func DefaultRateLimiterConfig() RateLimiterConfig {
	return RateLimiterConfig{
		Requests: 100,
		Window:   time.Minute,
	}
}

// clientState holds the request timestamps for a single client (IP).
type clientState struct {
	requests []time.Time
}

// normalizeConfig applies defaults for zero values.
func normalizeConfig(config RateLimiterConfig) RateLimiterConfig {
	if config.Requests <= 0 {
		config.Requests = 100
	}
	if config.Window <= 0 {
		config.Window = time.Minute
	}
	return config
}

// RateLimiterMiddleware creates a rate limiting middleware using sliding window algorithm.
// It limits requests per client IP within the configured time window.
// When limit is exceeded, returns 429 with rate limit headers.
func RateLimiterMiddleware(config RateLimiterConfig) echo.MiddlewareFunc {
	// Apply defaults for zero values
	config = normalizeConfig(config)

	// Use a map to store client states (in-memory, per IP)
	clients := make(map[string]*clientState)
	var clientsMu sync.RWMutex

	// Cleanup old entries periodically
	go func() {
		ticker := time.NewTicker(config.Window)
		defer ticker.Stop()
		for range ticker.C {
			now := time.Now()
			cutoff := now.Add(-config.Window)

			clientsMu.Lock()
			for ip, state := range clients {
				// Remove old timestamps
				valid := state.requests[:0]
				for _, t := range state.requests {
					if t.After(cutoff) {
						valid = append(valid, t)
					}
				}
				state.requests = valid
				// Remove client if no recent requests
				if len(state.requests) == 0 {
					delete(clients, ip)
				}
			}
			clientsMu.Unlock()
		}
	}()

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			res := c.Response()

			// Get client IP
			ip := getClientIP(req)

			now := time.Now()
			cutoff := now.Add(-config.Window)

			// Get or create client state and process under a single lock
			clientsMu.Lock()
			state, exists := clients[ip]
			if !exists {
				state = &clientState{requests: make([]time.Time, 0, config.Requests)}
				clients[ip] = state
			}

			// Filter out old requests outside the window
			valid := state.requests[:0]
			for _, t := range state.requests {
				if t.After(cutoff) {
					valid = append(valid, t)
				}
			}
			state.requests = valid

			currentCount := len(state.requests)
			remaining := config.Requests - currentCount - 1 // -1 for current request

			// Calculate reset time (end of current window)
			resetTime := now.Add(config.Window).Unix()

			// Set rate limit headers
			res.Header().Set("X-RateLimit-Limit", strconv.Itoa(config.Requests))
			res.Header().Set("X-RateLimit-Remaining", strconv.Itoa(maxInt(0, remaining)))
			res.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetTime, 10))

			// Check if limit exceeded
			if currentCount >= config.Requests {
				// Limit exceeded - return 429
				res.Header().Set("Retry-After", strconv.Itoa(int(config.Window.Seconds())))
				clientsMu.Unlock()
				_ = c.JSON(http.StatusTooManyRequests, map[string]string{"message": "rate limit exceeded"})
				return echo.NewHTTPError(http.StatusTooManyRequests, "rate limit exceeded")
			}

			// Add current request timestamp
			state.requests = append(state.requests, now)
			clientsMu.Unlock()

			return next(c)
		}
	}
}

// getClientIP extracts the client IP from the request.
// It checks X-Forwarded-For header first (for reverse proxy setups), then RemoteAddr.
func getClientIP(r *http.Request) string {
	// Check X-Forwarded-For header
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		// X-Forwarded-For can contain multiple IPs, take the first one
		if idx := findComma(forwarded); idx >= 0 {
			return forwarded[:idx]
		}
		return forwarded
	}

	// Check X-Real-IP header
	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return realIP
	}

	// Fall back to RemoteAddr
	ip := r.RemoteAddr
	if idx := findColon(ip); idx >= 0 {
		ip = ip[:idx]
	}
	return ip
}

// findComma returns the index of the first comma in the string, or -1 if not found.
func findComma(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] == ',' {
			return i
		}
	}
	return -1
}

// findColon returns the index of the last colon in the string (for IPv6), or -1 if not found.
func findColon(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == ':' {
			return i
		}
	}
	return -1
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
