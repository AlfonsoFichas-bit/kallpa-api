package services_test

import (
	"context"

	"kallpa-api/internal/domain"

	"github.com/stretchr/testify/mock"
)

// MockNotificationRepository implements notifications.Repository for testing
type MockNotificationRepository struct {
	mock.Mock
}

func (m *MockNotificationRepository) ListNotifications(ctx context.Context, storeID int64, unreadOnly bool) ([]domain.Notification, error) {
	args := m.Called(ctx, storeID, unreadOnly)
	if args.Get(0) != nil {
		return args.Get(0).([]domain.Notification), args.Error(1)
	}
	return nil, args.Error(1)
}

func (m *MockNotificationRepository) MarkAsRead(ctx context.Context, storeID, notificationID int64) error {
	args := m.Called(ctx, storeID, notificationID)
	return args.Error(0)
}

func (m *MockNotificationRepository) Create(ctx context.Context, notification *domain.Notification) error {
	args := m.Called(ctx, notification)
	return args.Error(0)
}
