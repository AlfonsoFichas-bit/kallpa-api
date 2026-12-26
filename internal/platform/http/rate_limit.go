package http

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"strings"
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
	// TrustedProxies lists proxy IPs or CIDR blocks allowed to supply X-Forwarded-For / X-Real-IP headers.
	TrustedProxies []string
	// EnforceTrustedProxies instructs the rate limiter to ignore proxy headers unless RemoteAddr matches TrustedProxies.
	EnforceTrustedProxies bool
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

// RateLimiter manages per-IP sliding-window request quotas with deterministic lifecycle cleanup.
type RateLimiter struct {
	config      RateLimiterConfig
	trustedNets []*net.IPNet
	mu          sync.Mutex
	clients     map[string]*clientState
	lastSweep   time.Time
	stopCh      chan struct{}
	doneCh      chan struct{}
	closeOnce   sync.Once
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

// NewRateLimiter creates a RateLimiter with a background cleanup goroutine that stops when Close is called.
func NewRateLimiter(config RateLimiterConfig) *RateLimiter {
	return newRateLimiter(config, true)
}

// NewRateLimiterWithContext creates a RateLimiter whose background cleanup goroutine stops when ctx is cancelled or Close is called.
func NewRateLimiterWithContext(ctx context.Context, config RateLimiterConfig) *RateLimiter {
	rl := NewRateLimiter(config)
	go func() {
		select {
		case <-ctx.Done():
			rl.Close()
		case <-rl.doneCh:
		}
	}()
	return rl
}

func newRateLimiter(config RateLimiterConfig, startJanitor bool) *RateLimiter {
	cfg := normalizeConfig(config)
	rl := &RateLimiter{
		config:      cfg,
		trustedNets: parseTrustedProxies(cfg.TrustedProxies),
		clients:     make(map[string]*clientState),
		lastSweep:   time.Now(),
		stopCh:      make(chan struct{}),
		doneCh:      make(chan struct{}),
	}

	if !startJanitor {
		close(rl.doneCh)
		return rl
	}

	go func() {
		defer close(rl.doneCh)
		ticker := time.NewTicker(cfg.Window)
		defer ticker.Stop()

		for {
			select {
			case <-rl.stopCh:
				return
			case now := <-ticker.C:
				rl.mu.Lock()
				rl.sweepExpiredLocked(now)
				rl.mu.Unlock()
			}
		}
	}()

	return rl
}

// Close stops the background cleanup goroutine idempotently and waits for it to exit.
func (rl *RateLimiter) Close() {
	rl.closeOnce.Do(func() {
		close(rl.stopCh)
	})
	<-rl.doneCh
}

func (rl *RateLimiter) sweepExpiredLocked(now time.Time) {
	cutoff := now.Add(-rl.config.Window)
	for ip, state := range rl.clients {
		valid := state.requests[:0]
		for _, t := range state.requests {
			if t.After(cutoff) {
				valid = append(valid, t)
			}
		}
		state.requests = valid
		if len(state.requests) == 0 {
			delete(rl.clients, ip)
		}
	}
	rl.lastSweep = now
}

// Middleware returns an Echo middleware enforcing the configured sliding-window quota.
func (rl *RateLimiter) Middleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			res := c.Response()

			ip := extractClientIP(req, rl.trustedNets, rl.config.EnforceTrustedProxies)
			now := time.Now()
			cutoff := now.Add(-rl.config.Window)

			rl.mu.Lock()
			if now.Sub(rl.lastSweep) >= rl.config.Window {
				rl.sweepExpiredLocked(now)
			}

			state, exists := rl.clients[ip]
			if !exists {
				state = &clientState{requests: make([]time.Time, 0, rl.config.Requests)}
				rl.clients[ip] = state
			}

			valid := state.requests[:0]
			for _, t := range state.requests {
				if t.After(cutoff) {
					valid = append(valid, t)
				}
			}
			state.requests = valid

			currentCount := len(state.requests)
			remaining := rl.config.Requests - currentCount - 1
			resetTime := now.Add(rl.config.Window).Unix()

			res.Header().Set("X-RateLimit-Limit", strconv.Itoa(rl.config.Requests))
			res.Header().Set("X-RateLimit-Remaining", strconv.Itoa(maxInt(0, remaining)))
			res.Header().Set("X-RateLimit-Reset", strconv.FormatInt(resetTime, 10))

			if currentCount >= rl.config.Requests {
				retryAfter := maxInt(1, int(rl.config.Window.Seconds()))
				res.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				rl.mu.Unlock()
				return c.JSON(http.StatusTooManyRequests, map[string]string{"message": "rate limit exceeded"})
			}

			state.requests = append(state.requests, now)
			rl.mu.Unlock()

			return next(c)
		}
	}
}

// RateLimiterMiddleware creates a rate limiting middleware using sliding window algorithm.
// Callers that manage server lifecycle should prefer NewRateLimiter(config) and defer Close().
// To prevent goroutine leaks when used standalone without a Close handle, stale entries are swept opportunistically.
func RateLimiterMiddleware(config RateLimiterConfig) echo.MiddlewareFunc {
	return newRateLimiter(config, false).Middleware()
}

func parseTrustedProxies(entries []string) []*net.IPNet {
	if len(entries) == 0 {
		return nil
	}
	nets := make([]*net.IPNet, 0, len(entries))
	for _, raw := range entries {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if strings.Contains(trimmed, "/") {
			if _, ipNet, err := net.ParseCIDR(trimmed); err == nil && ipNet != nil {
				nets = append(nets, ipNet)
			}
			continue
		}
		ip := net.ParseIP(trimmed)
		if ip == nil {
			continue
		}
		if ip4 := ip.To4(); ip4 != nil {
			nets = append(nets, &net.IPNet{IP: ip4, Mask: net.CIDRMask(32, 32)})
		} else {
			nets = append(nets, &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(128, 128)})
		}
	}
	return nets
}

func isTrustedProxyIP(host string, trustedNets []*net.IPNet) bool {
	if host == "" || len(trustedNets) == 0 {
		return false
	}
	parsed := net.ParseIP(host)
	if parsed == nil {
		return false
	}
	for _, ipNet := range trustedNets {
		if ipNet.Contains(parsed) {
			return true
		}
	}
	return false
}

// extractClientIP resolves the normalized client IP (IPv4 or IPv6) while guarding against X-Forwarded-For spoofing.
func extractClientIP(r *http.Request, trustedNets []*net.IPNet, enforceTrusted bool) string {
	remoteIP := normalizeHostIP(r.RemoteAddr)

	if enforceTrusted || len(trustedNets) > 0 {
		if !isTrustedProxyIP(remoteIP, trustedNets) {
			return remoteIP
		}

		if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
			parts := strings.Split(forwarded, ",")
			var fallbackHop string
			for i := len(parts) - 1; i >= 0; i-- {
				hopIP := normalizeHostIP(parts[i])
				if hopIP == "" {
					continue
				}
				fallbackHop = hopIP
				if !isTrustedProxyIP(hopIP, trustedNets) {
					return hopIP
				}
			}
			if fallbackHop != "" {
				return fallbackHop
			}
		}

		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			if ip := normalizeHostIP(realIP); ip != "" {
				return ip
			}
		}

		return remoteIP
	}

	if forwarded := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); forwarded != "" {
		first := forwarded
		if idx := strings.IndexByte(forwarded, ','); idx >= 0 {
			first = forwarded[:idx]
		}
		if ip := normalizeHostIP(first); ip != "" {
			return ip
		}
	}

	if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
		if ip := normalizeHostIP(realIP); ip != "" {
			return ip
		}
	}

	return remoteIP
}

func normalizeHostIP(raw string) string {
	candidate := strings.TrimSpace(raw)
	if candidate == "" {
		return ""
	}

	if host, _, err := net.SplitHostPort(candidate); err == nil {
		unbracketed := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(host), "["), "]")
		if parsed := net.ParseIP(unbracketed); parsed != nil {
			return parsed.String()
		}
		return unbracketed
	}

	// Handle bracketed IPv6 without port (e.g., "[::1]")
	unbracketed := strings.TrimSuffix(strings.TrimPrefix(candidate, "["), "]")
	if parsed := net.ParseIP(unbracketed); parsed != nil {
		return parsed.String()
	}

	return unbracketed
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
