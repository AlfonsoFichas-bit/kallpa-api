package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"gorm.io/gorm"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/auth"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/config"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/notifications"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/shipping"
	"kallpa-api/internal/stores"
	"kallpa-api/internal/telegram"
)

// CustomValidator wraps the standard validator for Echo.
type CustomValidator struct {
	validator *validator.Validate
}

// Validate executes the validation rules defined in the structs.
func (cv *CustomValidator) Validate(i interface{}) error {
	return cv.validator.Struct(i)
}

// NewRouter initializes and configures the Echo web framework.
func NewRouter(db *gorm.DB, cfg *config.Config) *echo.Echo {
	e := echo.New()
	e.Validator = &CustomValidator{validator: validator.New()}

	// Middlewares
	e.Use(middleware.RequestID())
	e.Use(middleware.Recover())

	corsConfig := middleware.CORSConfig{
		AllowOrigins: []string{"*"},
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
		},
	}
	e.Use(middleware.CORSWithConfig(corsConfig))

	e.Use(SecurityHeadersMiddleware())

	// Rate limiting middleware
	rateLimitConfig := RateLimiterConfig{
		Requests: cfg.RateLimitRequests,
		Window:   cfg.RateLimitWindow,
	}
	e.Use(RateLimiterMiddleware(rateLimitConfig))

	e.Use(SlogMiddleware())

	// Basic routes
	e.GET("/health", func(c *echo.Context) error {
		return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
	})

	e.GET("/ready", func(c *echo.Context) error {
		sqlDB, err := db.DB()
		if err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "error", "message": "database unavailable"})
		}
		if err := sqlDB.Ping(); err != nil {
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "error", "message": "database not responding"})
		}
		return c.JSON(http.StatusOK, map[string]string{"status": "ready"})
	})

	// Auth module
	userRepo := auth.NewUserRepository(db)
	authService := auth.NewService(userRepo, cfg.JWTSecret)
	authHandler := auth.NewAuthHandler(authService)

	v1 := e.Group("/v1")
	authGroup := v1.Group("/auth")
	auth.RegisterHandlers(authGroup, authHandler)

	// Protected routes
	protected := v1.Group("")
	protected.Use(auth.AuthMiddleware(authService, cfg.ServiceToken))

	// Inventory module
	inventoryRepo := inventory.NewProductRepository(db)
	inventoryService := inventory.NewService(inventoryRepo)
	inventoryHandler := inventory.NewInventoryHandler(inventoryService)
	inventory.RegisterHandlers(protected, inventoryHandler)

	// Customers module
	customerRepo := customers.NewCustomerRepository(db)
	customerService := customers.NewService(customerRepo)
	customerHandler := customers.NewCustomerHandler(customerService)
	customers.RegisterHandlers(protected, customerHandler)

	// Stores module
	storeRepo := stores.NewRepository(db)
	storeService := stores.NewService(storeRepo)
	storeHandler := stores.NewHandler(storeService)
	stores.RegisterHandlers(protected, storeHandler)

	// Notifications module
	notificationRepo := notifications.NewRepository(db)
	notificationService := notifications.NewService(notificationRepo)
	notificationHandler := notifications.NewHandler(notificationService)
	notifications.RegisterHandlers(protected, notificationHandler)

	// Telegram client & sale alert publisher
	telegramClient := telegram.NewClient()
	if trimmedTelegramURL := strings.TrimRight(strings.TrimSpace(cfg.TelegramBaseURL), "/"); trimmedTelegramURL != "" {
		telegramClient = telegram.NewClientWithBaseURL(trimmedTelegramURL)
	}
	saleAlertDispatcher := notifications.NewSaleAlertDispatcher(
		notificationService,
		storeService,
		customerService,
		telegramClient,
	)

	// Sales module
	salesRepo := sales.NewOrderRepository(db)
	salesService := sales.NewService(
		salesRepo,
		inventoryRepo,
		customerRepo,
		sales.WithSaleAlertPublisher(saleAlertDispatcher),
	)
	salesHandler := sales.NewSalesHandler(salesService)
	sales.RegisterHandlers(protected, salesHandler)

	// Shipping module
	shippingRepo := shipping.NewDeliveryZoneRepository(db)
	shippingService := shipping.NewService(shippingRepo, salesService)
	shippingHandler := shipping.NewShippingHandler(shippingService)
	shipping.RegisterHandlers(protected, shippingHandler)

	// AI and Chat Module
	aiProvider := ai.NewProvider(ai.ProviderConfig{
		ProviderName: cfg.AIProvider,
		APIKey:       cfg.AIAPIKey,
		BaseURL:      cfg.AIBaseURL,
		Model:        cfg.AIModel,
		Timeout:      cfg.AITimeout,
	})
	chatRepo := chat.NewRepository(db)
	chatService := chat.NewService(
		chatRepo,
		customerService,
		aiProvider,
		salesService,
		chat.WithInventoryService(inventoryService),
		chat.WithShippingService(shippingService),
		chat.WithStoreService(storeService),
	)
	chatHandler := chat.NewHandler(chatService)
	chat.RegisterHandlers(protected, chatHandler)

	// Dashboard module
	dashboardRepo := dashboard.NewRepository(db)
	dashboardService := dashboard.NewService(dashboardRepo)
	dashboardHandler := dashboard.NewHandler(dashboardService)
	dashboard.RegisterHandlers(protected, dashboardHandler)

	// Public Webhook endpoints
	telegramService := telegram.NewService(telegramClient, storeService, chatService, salesService, chatRepo, customerService)
	telegramHandler := telegram.NewHandler(telegramService)
	telegram.RegisterHandlers(v1, telegramHandler)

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

			// Get status code
			var status int
			if eRes, ok := c.Response().(*echo.Response); ok {
				status = eRes.Status
			}

			if err != nil {
				var he *echo.HTTPError
				if errors.As(err, &he) {
					status = he.Code
				} else if status == 0 {
					status = http.StatusInternalServerError
				}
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
