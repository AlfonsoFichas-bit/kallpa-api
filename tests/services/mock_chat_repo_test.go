package services_test

import (
	"context"

	"kallpa-api/internal/domain"

	"github.com/stretchr/testify/mock"
)

// MockChatRepository implements chat.Repository for testing
type MockChatRepository struct {
	mock.Mock
}

func (m *MockChatRepository) GetActiveSession(ctx context.Context, storeID, customerID int64) (*domain.ChatSession, error) {
	args := m.Called(ctx, storeID, customerID)
	if args.Get(0) != nil {
		return args.Get(0).(*domain.ChatSession), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockChatRepository) UpsertSession(ctx context.Context, session *domain.ChatSession) error {
	args := m.Called(ctx, session)
	return args.Error(0)
}

func (m *MockChatRepository) CreateLog(ctx context.Context, log *domain.AiLog) error {
	args := m.Called(ctx, log)
	return args.Error(0)
}
