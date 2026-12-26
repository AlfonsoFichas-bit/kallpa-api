package services_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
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

func TestSaleAlertDispatcher_PublishSaleConfirmed(t *testing.T) {
	t.Run("Emits Dashboard Sale Notification and Sends Owner Telegram Alert", func(t *testing.T) {
		mockNotifSvc := new(MockNotificationService)
		mockStoreSvc := new(MockStoreService)
		mockCustSvc := new(MockCustomerService)
		mockTg := new(MockTelegramClient)

		dispatcher := notifications.NewSaleAlertDispatcher(mockNotifSvc, mockStoreSvc, mockCustSvc, mockTg)

		botToken := "store-1-bot-token"
		ownerTgID := int64(999888777)
		store := &domain.Store{
			ID:              1,
			Name:            "Kallpa Sur",
			Currency:        "BOB",
			BotToken:        &botToken,
			OwnerTelegramID: &ownerTgID,
		}
		custName := "Almir Villca"
		order := &domain.Order{
			ID:         44,
			StoreID:    1,
			CustomerID: 7,
			Total:      decimal.NewFromInt(265),
			Customer:   &domain.Customer{ID: 7, FullName: &custName},
		}

		mockStoreSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(store, nil).Once()
		mockNotifSvc.On(
			"EmitNotification",
			mock.Anything,
			int64(1),
			domain.NotificationTypeSale,
			"Nueva Venta #44: Almir Villca pagó 265 Bs.",
			mock.MatchedBy(func(id *int64) bool { return id != nil && *id == 44 }),
		).Return(nil).Once()

		mockTg.On(
			"SendMessage",
			mock.Anything,
			botToken,
			ownerTgID,
			mock.MatchedBy(func(msg string) bool {
				return strings.Contains(msg, "💰 *¡NUEVA VENTA CONFIRMADA!*") &&
					strings.Contains(msg, "🔢 Pedido: #44") &&
					strings.Contains(msg, "👤 Cliente: Almir Villca") &&
					strings.Contains(msg, "💵 Monto: 265 Bs.")
			}),
		).Return(nil).Once()

		err := dispatcher.PublishSaleConfirmed(context.Background(), order)
		assert.NoError(t, err)

		mockStoreSvc.AssertExpectations(t)
		mockNotifSvc.AssertExpectations(t)
		mockTg.AssertExpectations(t)
	})

	t.Run("Skips Telegram When OwnerTelegramID Not Configured and Resolves Customer Fallback", func(t *testing.T) {
		mockNotifSvc := new(MockNotificationService)
		mockStoreSvc := new(MockStoreService)
		mockCustSvc := new(MockCustomerService)
		mockTg := new(MockTelegramClient)

		dispatcher := notifications.NewSaleAlertDispatcher(mockNotifSvc, mockStoreSvc, mockCustSvc, mockTg)

		store := &domain.Store{
			ID:              2,
			Name:            "Kallpa Export",
			Currency:        "USD",
			OwnerTelegramID: nil,
		}
		custName := "Maria"
		order := &domain.Order{
			ID:         12,
			StoreID:    2,
			CustomerID: 3,
			Total:      decimal.NewFromInt(80),
		}

		mockStoreSvc.On("GetStoreInfo", mock.Anything, int64(2)).Return(store, nil).Once()
		mockCustSvc.On("GetCustomer", mock.Anything, int64(2), int64(3)).Return(&domain.Customer{ID: 3, FullName: &custName}, nil).Once()
		mockNotifSvc.On(
			"EmitNotification",
			mock.Anything,
			int64(2),
			domain.NotificationTypeSale,
			"Nueva Venta #12: Maria pagó 80 USD",
			mock.MatchedBy(func(id *int64) bool { return id != nil && *id == 12 }),
		).Return(nil).Once()

		err := dispatcher.PublishSaleConfirmed(context.Background(), order)
		assert.NoError(t, err)

		mockTg.AssertNotCalled(t, "SendMessage", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		mockNotifSvc.AssertExpectations(t)
		mockCustSvc.AssertExpectations(t)
	})
}
