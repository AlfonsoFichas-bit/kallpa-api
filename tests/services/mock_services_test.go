package services_test

import (
	"context"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/stores"

	"github.com/stretchr/testify/mock"
)

// MockStoreService implements stores.Service for testing
type MockStoreService struct {
	mock.Mock
}

func (m *MockStoreService) GetStoreInfo(ctx context.Context, storeID int64) (*domain.Store, error) {
	args := m.Called(ctx, storeID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Store), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockStoreService) GetActiveByBotToken(ctx context.Context, botToken string) (*domain.Store, error) {
	args := m.Called(ctx, botToken)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Store), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockStoreService) ListActiveStores(ctx context.Context) ([]domain.Store, error) {
	args := m.Called(ctx)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Store), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockStoreService) UpdateStore(ctx context.Context, storeID int64, update stores.StoreUpdate) (*domain.Store, error) {
	args := m.Called(ctx, storeID, update)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Store), args.Error(1)
	}
	return nil, args.Error(1)
}

// MockCustomerService implements customers.CustomerService for testing
type MockCustomerService struct {
	mock.Mock
}

func (m *MockCustomerService) FindByTelegramID(ctx context.Context, storeID, telegramID int64) (*domain.Customer, error) {
	args := m.Called(ctx, storeID, telegramID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Customer), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCustomerService) UpsertCustomerFromTelegram(ctx context.Context, storeID, telegramID int64, name string) (*domain.Customer, error) {
	args := m.Called(ctx, storeID, telegramID, name)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Customer), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCustomerService) GetCustomers(ctx context.Context, storeID int64, status string) ([]domain.Customer, error) {
	args := m.Called(ctx, storeID, status)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Customer), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCustomerService) GetCustomer(ctx context.Context, storeID, id int64) (*domain.Customer, error) {
	args := m.Called(ctx, storeID, id)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Customer), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCustomerService) UpdateProfile(ctx context.Context, storeID, customerID int64, update customers.ProfileUpdate) (*domain.Customer, error) {
	args := m.Called(ctx, storeID, customerID, update)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.Customer), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCustomerService) SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error {
	args := m.Called(ctx, telegramID, firstName, username, languageCode)
	return args.Error(0)
}

// MockChatService implements chat.Service for testing
type MockChatService struct {
	mock.Mock
}

func (m *MockChatService) ProcessMessage(ctx context.Context, req *chat.MessageRequest) (*chat.MessageResponse, error) {
	args := m.Called(ctx, req)
	if args.Get(0) != nil {
		return args.Get(0).(*chat.MessageResponse), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockChatService) ResetSession(ctx context.Context, storeID, telegramUserID int64) (bool, error) {
	args := m.Called(ctx, storeID, telegramUserID)
	return args.Bool(0), args.Error(1)
}

// MockAIProvider implements ai.Provider for testing
type MockAIProvider struct {
	mock.Mock
}

func (m *MockAIProvider) ProcessMessage(ctx context.Context, storeID int64, message string, contextData map[string]interface{}) (*ai.ProcessResult, error) {
	args := m.Called(ctx, storeID, message, contextData)
	if args.Get(0) != nil {
		return args.Get(0).(*ai.ProcessResult), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockAIProvider) ProcessPrompt(ctx context.Context, input *ai.PromptInput) (*ai.ProcessResult, error) {
	args := m.Called(ctx, input)
	if args.Get(0) != nil {
		return args.Get(0).(*ai.ProcessResult), args.Error(1)
	}
	return nil, args.Error(1)
}

// MockTelegramClient implements telegram.Client for testing
type MockTelegramClient struct {
	mock.Mock
}

func (m *MockTelegramClient) SendMessage(ctx context.Context, botToken string, chatID int64, text string) error {
	args := m.Called(ctx, botToken, chatID, text)
	return args.Error(0)
}

func (m *MockTelegramClient) SendPhoto(ctx context.Context, botToken string, chatID int64, photoURL string, caption string) error {
	args := m.Called(ctx, botToken, chatID, photoURL, caption)
	return args.Error(0)
}

func (m *MockTelegramClient) GetFileURL(ctx context.Context, botToken, fileID string) (string, error) {
	args := m.Called(ctx, botToken, fileID)
	if args.Get(0) != nil {
		return args.Get(0).(string), args.Error(1)
	}
	return "", args.Error(1)
}

// MockCatalogSearcher implements chat.CatalogSearcher for testing
type MockCatalogSearcher struct {
	mock.Mock
}

func (m *MockCatalogSearcher) SearchProductsForAssistant(ctx context.Context, storeID int64, message string) ([]domain.Product, error) {
	args := m.Called(ctx, storeID, message)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Product), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockCatalogSearcher) ResolveVariantForOrder(ctx context.Context, storeID int64, params inventory.VariantMatchParams) (*domain.ProductVariant, error) {
	args := m.Called(ctx, storeID, params)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.ProductVariant), args.Error(1)
	}
	return nil, args.Error(1)
}

// MockZoneCoordinator implements chat.ZoneCoordinator for testing
type MockZoneCoordinator struct {
	mock.Mock
}

func (m *MockZoneCoordinator) ListStoreZones(ctx context.Context, storeID int64) ([]domain.DeliveryZone, error) {
	args := m.Called(ctx, storeID)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.DeliveryZone), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockZoneCoordinator) AssignZoneToOrder(ctx context.Context, storeID, orderID, zoneID int64) error {
	args := m.Called(ctx, storeID, orderID, zoneID)
	return args.Error(0)
}

// MockSaleAlertPublisher implements sales.SaleAlertPublisher for testing
type MockSaleAlertPublisher struct {
	mock.Mock
}

func (m *MockSaleAlertPublisher) PublishSaleConfirmed(ctx context.Context, order *domain.Order) error {
	args := m.Called(ctx, order)
	return args.Error(0)
}

// MockNotificationService implements notifications.Service for testing
type MockNotificationService struct {
	mock.Mock
}

func (m *MockNotificationService) GetNotifications(ctx context.Context, storeID int64, unreadOnly bool) ([]domain.Notification, error) {
	args := m.Called(ctx, storeID, unreadOnly)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Notification), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockNotificationService) MarkNotificationAsRead(ctx context.Context, storeID, notificationID int64) error {
	args := m.Called(ctx, storeID, notificationID)
	return args.Error(0)
}

func (m *MockNotificationService) EmitNotification(ctx context.Context, storeID int64, nType domain.NotificationType, msg string, orderID *int64) error {
	args := m.Called(ctx, storeID, nType, msg, orderID)
	return args.Error(0)
}
