package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/config"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/notifications"
	"kallpa-api/internal/platform/http/httputil"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/shipping"
	"kallpa-api/internal/stores"
	"kallpa-api/internal/telegram"
)

// ReadinessChecker probes external infrastructure (such as the SQL database) for /ready checks.
type ReadinessChecker func(ctx context.Context) error

// RouterDeps aggregates pre-built HTTP handlers, authentication dependencies, configuration,
// and the readiness probe injected by the application composition root (internal/app).
type RouterDeps struct {
	Config              *config.Config
	ReadinessCheck      ReadinessChecker
	AuthService         auth.AuthService
	AuthHandler         *auth.AuthHandler
	InventoryHandler    *inventory.InventoryHandler
	CustomerHandler     *customers.CustomerHandler
	StoreHandler        *stores.Handler
	NotificationHandler *notifications.Handler
	SalesHandler        *sales.SalesHandler
	ShippingHandler     *shipping.ShippingHandler
	ChatHandler         *chat.Handler
	DashboardHandler    *dashboard.Handler
	TelegramHandler     *telegram.Handler
}

// CustomValidator wraps the standard validator for Echo.
type CustomValidator struct {
	validator *validator.Validate
}

// Validate executes the validation rules defined in the structs.
func (cv *CustomValidator) Validate(i interface{}) error {
	return cv.validator.Struct(i)
}

// NewRouter initializes and configures Echo from pre-wired RouterDeps without spawning unmanaged background goroutines.
func NewRouter(deps *RouterDeps) *echo.Echo {
	cfg := ensureConfig(deps.Config)
	rateLimitConfig := RateLimiterConfig{
		Requests:              cfg.RateLimitRequests,
		Window:                cfg.RateLimitWindow,
		TrustedProxies:        cfg.TrustedProxies,
		EnforceTrustedProxies: true,
	}
	return buildRouter(deps, RateLimiterMiddleware(rateLimitConfig))
}

// NewRouterWithCleanup initializes the Echo router from pre-wired RouterDeps alongside a lifecycle-managed RateLimiter.
func NewRouterWithCleanup(deps *RouterDeps) (router *echo.Echo, cleanup func()) {
	cfg := ensureConfig(deps.Config)
	limiter := NewRateLimiter(RateLimiterConfig{
		Requests:              cfg.RateLimitRequests,
		Window:                cfg.RateLimitWindow,
		TrustedProxies:        cfg.TrustedProxies,
		EnforceTrustedProxies: true,
	})
	return buildRouter(deps, limiter.Middleware()), limiter.Close
}

func ensureConfig(cfg *config.Config) *config.Config {
	if cfg != nil {
		return cfg
	}
	return &config.Config{}
}

func buildRouter(deps *RouterDeps, rateLimitMW echo.MiddlewareFunc) *echo.Echo {
	cfg := ensureConfig(deps.Config)

	e := echo.New()
	e.Validator = &CustomValidator{validator: validator.New()}
	e.HTTPErrorHandler = CustomHTTPErrorHandler

	// Middlewares
	e.Use(middleware.RequestID())
	e.Use(middleware.Recover())

	allowedOrigins := cfg.CORSAllowedOrigins
	if len(allowedOrigins) == 0 && !cfg.IsProduction() {
		allowedOrigins = []string{"*"}
	}
	if len(allowedOrigins) > 0 {
		corsConfig := middleware.CORSConfig{
			AllowOrigins: allowedOrigins,
			AllowMethods: []string{
				http.MethodGet,
				http.MethodPut,
				http.MethodPost,
				http.MethodPatch,
				http.MethodDelete,
				http.MethodOptions,
			},
			AllowHeaders: []string{
				"Origin",
				"Content-Type",
				"Accept",
				"Authorization",
				"Idempotency-Key",
				auth.HeaderStoreID,
			},
		}
		e.Use(middleware.CORSWithConfig(corsConfig))
	}

	e.Use(SecurityHeadersMiddleware())
	e.Use(SlogMiddleware())
	e.Use(rateLimitMW)

	// Health & Readiness probes
	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	e.GET("/ready", func(c *echo.Context) error {
		if deps.ReadinessCheck != nil {
			if err := deps.ReadinessCheck(c.Request().Context()); err != nil {
				return c.JSON(http.StatusServiceUnavailable, map[string]string{
					"status":  "error",
					"message": "database not responding",
				})
			}
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	v1 := e.Group("/v1")
	if deps.AuthHandler != nil {
		authGroup := v1.Group("/auth")
		auth.RegisterHandlers(authGroup, deps.AuthHandler)
	}

	// Protected routes
	protected := v1.Group("")
	if deps.AuthService != nil {
		protected.Use(auth.AuthMiddleware(deps.AuthService, cfg.ServiceToken))
	}

	if deps.InventoryHandler != nil {
		inventory.RegisterHandlers(protected, deps.InventoryHandler)
	}
	if deps.CustomerHandler != nil {
		customers.RegisterHandlers(protected, deps.CustomerHandler)
	}
	if deps.StoreHandler != nil {
		stores.RegisterHandlers(protected, deps.StoreHandler)
	}
	if deps.NotificationHandler != nil {
		notifications.RegisterHandlers(protected, deps.NotificationHandler)
	}
	if deps.SalesHandler != nil {
		sales.RegisterHandlers(protected, deps.SalesHandler)
	}
	if deps.ShippingHandler != nil {
		shipping.RegisterHandlers(protected, deps.ShippingHandler)
	}
	if deps.ChatHandler != nil {
		chat.RegisterHandlers(protected, deps.ChatHandler)
	}
	if deps.DashboardHandler != nil {
		dashboard.RegisterHandlers(protected, deps.DashboardHandler)
	}

	// Public Webhook endpoints
	if deps.TelegramHandler != nil {
		telegram.RegisterHandlers(v1, deps.TelegramHandler)
	}

	return e
}

// SlogMiddleware logs each request with method, uri, status, latency and request id.
func SlogMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			start := time.Now()
			req := c.Request()
			reqID := req.Header.Get(echo.HeaderXRequestID)

			err := next(c)

			var status int
			if eRes, ok := c.Response().(*echo.Response); ok {
				status = eRes.Status
			}

			if err != nil && status == 0 {
				status, _ = httputil.ResolveError(err, httputil.DefaultInternalErrorMessage)
			}

			slog.Info("Request",
				"method", req.Method,
				"uri", req.RequestURI,
				"status", status,
				"latency", time.Since(start).String(),
				"request_id", reqID,
			)

			return err
		}
	}
}
