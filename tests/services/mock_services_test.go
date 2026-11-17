package services_test

import (
	"context"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/domain"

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

func (m *MockStoreService) ListActiveStores(ctx context.Context) ([]domain.Store, error) {
	args := m.Called(ctx)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Store), args.Error(1)
	}
	return nil, args.Error(1)
}

// MockCustomerService implements customers.CustomerService for testing
type MockCustomerService struct {
	mock.Mock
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

// MockTelegramClient implements telegram.Client for testing
type MockTelegramClient struct {
	mock.Mock
}

func (m *MockTelegramClient) SendMessage(ctx context.Context, botToken string, chatID int64, text string) error {
	args := m.Called(ctx, botToken, chatID, text)
	return args.Error(0)
}

func (m *MockTelegramClient) GetFileURL(ctx context.Context, botToken, fileID string) (string, error) {
	args := m.Called(ctx, botToken, fileID)
	if args.Get(0) != nil {
		return args.Get(0).(string), args.Error(1)
	}
	return "", args.Error(1)
}
