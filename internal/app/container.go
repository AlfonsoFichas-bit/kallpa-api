package app

import (
	"context"
	"errors"
	"strings"

	"github.com/labstack/echo/v5"
	"gorm.io/gorm"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/auth"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/config"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/notifications"
	kallpahttp "kallpa-api/internal/platform/http"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/shipping"
	"kallpa-api/internal/stores"
	"kallpa-api/internal/telegram"
)

// Container acts as the application Composition Root, wiring repositories, external clients,
// domain services, HTTP handlers, and lifecycle cleanup hooks in one place.
type Container struct {
	Config        *config.Config
	DB            *gorm.DB
	Router        *echo.Echo
	routerCleanup func()
}

// NewContainer constructs the full dependency graph alongside a lifecycle-managed Echo router.
func NewContainer(database *gorm.DB, cfg *config.Config) *Container {
	deps := buildRouterDeps(database, cfg)
	router, cleanup := kallpahttp.NewRouterWithCleanup(deps)
	return &Container{
		Config:        cfg,
		DB:            database,
		Router:        router,
		routerCleanup: cleanup,
	}
}

// Close releases background HTTP middleware goroutines and closes the underlying SQL connection pool.
func (c *Container) Close() error {
	if c == nil {
		return nil
	}
	if c.routerCleanup != nil {
		c.routerCleanup()
	}
	if c.DB != nil {
		sqlDB, err := c.DB.DB()
		if err != nil {
			return err
		}
		return sqlDB.Close()
	}
	return nil
}

// NewRouter constructs the fully wired Echo router without spawning background rate-limiter goroutines.
func NewRouter(database *gorm.DB, cfg *config.Config) *echo.Echo {
	return kallpahttp.NewRouter(buildRouterDeps(database, cfg))
}

// NewRouterWithCleanup constructs the fully wired Echo router and returns its rate-limiter cleanup callback.
func NewRouterWithCleanup(database *gorm.DB, cfg *config.Config) (router *echo.Echo, cleanup func()) {
	router, cleanup = kallpahttp.NewRouterWithCleanup(buildRouterDeps(database, cfg))
	return router, cleanup
}

func buildRouterDeps(database *gorm.DB, cfg *config.Config) *kallpahttp.RouterDeps {
	if cfg == nil {
		cfg = &config.Config{}
	}

	// Repositories
	userRepo := auth.NewUserRepository(database)
	inventoryRepo := inventory.NewProductRepository(database)
	customerRepo := customers.NewCustomerRepository(database)
	storeRepo := stores.NewRepository(database)
	notificationRepo := notifications.NewRepository(database)
	salesRepo := sales.NewOrderRepository(database)
	shippingRepo := shipping.NewDeliveryZoneRepository(database)
	chatRepo := chat.NewRepository(database)
	dashboardRepo := dashboard.NewRepository(database)

	// External clients
	telegramClient := telegram.NewClient()
	if trimmedTelegramURL := strings.TrimRight(strings.TrimSpace(cfg.TelegramBaseURL), "/"); trimmedTelegramURL != "" {
		telegramClient = telegram.NewClientWithBaseURL(trimmedTelegramURL)
	}

	aiProvider := ai.NewProvider(ai.ProviderConfig{
		ProviderName: cfg.AIProvider,
		APIKey:       cfg.AIAPIKey,
		BaseURL:      cfg.AIBaseURL,
		Model:        cfg.AIModel,
		Timeout:      cfg.AITimeout,
	})

	// Domain services
	authService := auth.NewService(userRepo, cfg.JWTSecret)
	inventoryService := inventory.NewService(inventoryRepo)
	customerService := customers.NewService(customerRepo)
	storeService := stores.NewService(storeRepo)
	notificationService := notifications.NewService(notificationRepo)

	saleAlertDispatcher := notifications.NewSaleAlertDispatcher(
		notificationService,
		storeService,
		customerService,
		telegramClient,
	)

	salesService := sales.NewService(
		salesRepo,
		inventoryRepo,
		customerRepo,
		sales.WithSaleAlertPublisher(saleAlertDispatcher),
	)
	shippingService := shipping.NewService(shippingRepo, salesService)

	chatService := chat.NewService(
		chatRepo,
		customerService,
		aiProvider,
		salesService,
		chat.WithInventoryService(inventoryService),
		chat.WithShippingService(shippingService),
		chat.WithStoreService(storeService),
	)

	dashboardService := dashboard.NewService(dashboardRepo)
	telegramService := telegram.NewService(telegramClient, storeService, chatService, salesService, customerService)

	// HTTP handlers
	return &kallpahttp.RouterDeps{
		Config:              cfg,
		ReadinessCheck:      databaseReadinessChecker(database),
		AuthService:         authService,
		AuthHandler:         auth.NewAuthHandler(authService),
		InventoryHandler:    inventory.NewInventoryHandler(inventoryService),
		CustomerHandler:     customers.NewCustomerHandler(customerService),
		StoreHandler:        stores.NewHandler(storeService),
		NotificationHandler: notifications.NewHandler(notificationService),
		SalesHandler:        sales.NewSalesHandler(salesService),
		ShippingHandler:     shipping.NewShippingHandler(shippingService),
		ChatHandler:         chat.NewHandler(chatService),
		DashboardHandler:    dashboard.NewHandler(dashboardService),
		TelegramHandler:     telegram.NewHandler(telegramService, telegram.WithWebhookSecret(cfg.TelegramWebhookSecret)),
	}
}

func databaseReadinessChecker(database *gorm.DB) kallpahttp.ReadinessChecker {
	return func(ctx context.Context) error {
		if database == nil {
			return errors.New("database unavailable")
		}
		sqlDB, err := database.DB()
		if err != nil {
			return err
		}
		return sqlDB.PingContext(ctx)
	}
}
