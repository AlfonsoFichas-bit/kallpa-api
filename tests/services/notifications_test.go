package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/notifications"
)

func TestNotificationService_GetNotifications(t *testing.T) {
	mockRepo := new(MockNotificationRepository)
	svc := notifications.NewService(mockRepo)

	t.Run("Success - Unread Only True", func(t *testing.T) {
		expectedNotifications := []domain.Notification{
			{
				ID:      1,
				StoreID: 1,
				Type:    domain.NotificationTypeSale,
				Message: "New sale completed",
				IsRead:  false,
				OrderID: ptrInt64(100),
			},
			{
				ID:      2,
				StoreID: 1,
				Type:    domain.NotificationTypeAlert,
				Message: "Low stock alert",
				IsRead:  false,
				OrderID: nil,
			},
		}

		mockRepo.On("ListNotifications", mock.Anything, int64(1), true).Return(expectedNotifications, nil).Once()

		notifs, err := svc.GetNotifications(context.Background(), 1, true)
		assert.NoError(t, err)
		assert.NotNil(t, notifs)
		assert.Len(t, notifs, 2)
		assert.Equal(t, domain.NotificationTypeSale, notifs[0].Type)
		assert.Equal(t, domain.NotificationTypeAlert, notifs[1].Type)
		assert.False(t, notifs[0].IsRead)
		assert.False(t, notifs[1].IsRead)
		assert.Equal(t, int64(100), *notifs[0].OrderID)
		assert.Nil(t, notifs[1].OrderID)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - Unread Only False", func(t *testing.T) {
		expectedNotifications := []domain.Notification{
			{
				ID:      1,
				StoreID: 1,
				Type:    domain.NotificationTypeSale,
				Message: "New sale completed",
				IsRead:  false,
				OrderID: ptrInt64(100),
			},
			{
				ID:      2,
				StoreID: 1,
				Type:    domain.NotificationTypeStockLow,
				Message: "Stock low",
				IsRead:  true,
				OrderID: nil,
			},
		}

		mockRepo.On("ListNotifications", mock.Anything, int64(1), false).Return(expectedNotifications, nil).Once()

		notifs, err := svc.GetNotifications(context.Background(), 1, false)
		assert.NoError(t, err)
		assert.NotNil(t, notifs)
		assert.Len(t, notifs, 2)
		assert.True(t, notifs[1].IsRead)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - Empty List", func(t *testing.T) {
		mockRepo.On("ListNotifications", mock.Anything, int64(1), true).Return([]domain.Notification{}, nil).Once()

		notifs, err := svc.GetNotifications(context.Background(), 1, true)
		assert.NoError(t, err)
		assert.NotNil(t, notifs)
		assert.Len(t, notifs, 0)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ListNotifications", mock.Anything, int64(1), true).Return(nil, errors.New("db error")).Once()

		notifs, err := svc.GetNotifications(context.Background(), 1, true)
		assert.Error(t, err)
		assert.Nil(t, notifs)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})
}

func TestNotificationService_MarkNotificationAsRead(t *testing.T) {
	mockRepo := new(MockNotificationRepository)
	svc := notifications.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		mockRepo.On("MarkAsRead", mock.Anything, int64(1), int64(5)).Return(nil).Once()

		err := svc.MarkNotificationAsRead(context.Background(), 1, 5)
		assert.NoError(t, err)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("MarkAsRead", mock.Anything, int64(1), int64(5)).Return(errors.New("db error")).Once()

		err := svc.MarkNotificationAsRead(context.Background(), 1, 5)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})
}

func TestNotificationService_EmitNotification(t *testing.T) {
	mockRepo := new(MockNotificationRepository)
	svc := notifications.NewService(mockRepo)

	t.Run("Success - Sale Notification with OrderID", func(t *testing.T) {
		orderID := int64(200)
		mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(n *domain.Notification) bool {
			return n.StoreID == 1 &&
				n.Type == domain.NotificationTypeSale &&
				n.Message == "Order completed" &&
				n.OrderID != nil &&
				*n.OrderID == orderID
		})).Return(nil).Once()

		err := svc.EmitNotification(context.Background(), 1, domain.NotificationTypeSale, "Order completed", &orderID)
		assert.NoError(t, err)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - Alert Notification without OrderID", func(t *testing.T) {
		mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(n *domain.Notification) bool {
			return n.StoreID == 1 &&
				n.Type == domain.NotificationTypeAlert &&
				n.Message == "System alert" &&
				n.OrderID == nil
		})).Return(nil).Once()

		err := svc.EmitNotification(context.Background(), 1, domain.NotificationTypeAlert, "System alert", nil)
		assert.NoError(t, err)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - StockLow Notification with OrderID", func(t *testing.T) {
		orderID := int64(300)
		mockRepo.On("Create", mock.Anything, mock.MatchedBy(func(n *domain.Notification) bool {
			return n.StoreID == 2 &&
				n.Type == domain.NotificationTypeStockLow &&
				n.Message == "Low stock for product" &&
				n.OrderID != nil &&
				*n.OrderID == orderID
		})).Return(nil).Once()

		err := svc.EmitNotification(context.Background(), 2, domain.NotificationTypeStockLow, "Low stock for product", &orderID)
		assert.NoError(t, err)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		orderID := int64(400)
		mockRepo.On("Create", mock.Anything, mock.Anything).Return(errors.New("db error")).Once()

		err := svc.EmitNotification(context.Background(), 1, domain.NotificationTypeSale, "Failed", &orderID)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})
}
