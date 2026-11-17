package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

func TestChatService_ProcessMessage(t *testing.T) {
	// Common setup helpers
	createCustomer := func(id int64, telegramID int64, name string) *domain.Customer {
		return &domain.Customer{
			ID:         id,
			StoreID:    1,
			TelegramID: ptrInt64(telegramID),
			FullName:   ptrString(name),
		}
	}

	createSession := func(id int64, storeID, customerID int64) *domain.ChatSession {
		return &domain.ChatSession{
			ID:         id,
			StoreID:    storeID,
			CustomerID: customerID,
			IsActive:   true,
		}
	}

	createAIResult := func(reply, intent string) *ai.ProcessResult {
		return &ai.ProcessResult{
			Reply:        reply,
			Intent:       intent,
			InputTokens:  10,
			OutputTokens: 20,
			ModelUsed:    "test-model",
			Score:        0.9,
		}
	}

	createOrder := func(id int64, customerID int64) *domain.Order {
		return &domain.Order{
			ID:         id,
			StoreID:    1,
			CustomerID: customerID,
			Status:     domain.OrderStatusDraft,
			Subtotal:   decimal.NewFromFloat(100),
			Total:      decimal.NewFromFloat(100),
		}
	}

	t.Run("Intent Unknown - Success", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("I don't understand", "unknown")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Hello", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "unknown"
		})).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "I don't understand", res.Reply)
		assert.Equal(t, "unknown", res.Intent)
		assert.False(t, res.RequiresConfirmation)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("Intent Add To Cart - Success", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Added to cart", "add_to_cart")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Quiero 2 bolsas de quinua", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "add_to_cart"
		})).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Quiero 2 bolsas de quinua",
		})

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Added to cart", res.Reply)
		assert.Equal(t, "add_to_cart", res.Intent)
		assert.True(t, res.RequiresConfirmation)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("Intent Confirm Order - Success", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Order confirmed", "confirm_order")
		createdOrder := createOrder(100, 1)

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Si", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "confirm_order"
		})).Return(nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.MatchedBy(func(o *domain.Order) bool {
			return o.CustomerID == 1 && len(o.Items) == 1 && o.Items[0].Quantity == 1
		})).Return(createdOrder, nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Si",
		})

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Order confirmed", res.Reply)
		assert.Equal(t, "confirm_order", res.Intent)
		assert.NotNil(t, res.OrderID)
		assert.Equal(t, int64(100), *res.OrderID)
		assert.NotNil(t, res.QRURL)
		assert.Equal(t, "https://example.com/qr", *res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("Intent Confirm Order - ErrInsufficientStock", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Order confirmed", "confirm_order")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Si", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "confirm_order"
		})).Return(nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.AnythingOfType("*domain.Order")).Return(nil, inventory.ErrInsufficientStock).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Si",
		})

		assert.NoError(t, err) // Chat service doesn't return error for stock issues, just changes intent
		assert.NotNil(t, res)
		assert.Equal(t, "Lo siento, no hay suficiente stock disponible para tu pedido.", res.Reply)
		assert.Equal(t, "order_failed", res.Intent)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("Intent Confirm Order - Generic Sales Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Order confirmed", "confirm_order")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Si", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "confirm_order"
		})).Return(nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.AnythingOfType("*domain.Order")).Return(nil, errors.New("database error")).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Si",
		})

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Lo siento, ocurrió un error al procesar tu pedido.", res.Reply)
		assert.Equal(t, "order_failed", res.Intent)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("Customer Upsert Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(nil, errors.New("db error")).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "db error")

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("GetActiveSession Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "db error")

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("AI Provider Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Hello", mock.Anything).Return(nil, errors.New("ai service unavailable")).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "ai service unavailable")

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("UpsertSession Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Hello", "unknown")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Hello", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.AnythingOfType("*domain.ChatSession")).Return(errors.New("db error")).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "db error")

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("CreateLog Fails - Does Not Abort Request", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := createAIResult("Hello", "unknown")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Hello", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "unknown"
		})).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(errors.New("log db error")).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		// Should succeed even though logging failed
		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Hello", res.Reply)
		assert.Equal(t, "unknown", res.Intent)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("New Session Created When None Exists", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		aiResult := createAIResult("Hello", "unknown")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(nil, nil).Once() // Returns nil, nil for no session
		mockAIProvider.On("ProcessMessage", mock.Anything, int64(1), "Hello", mock.Anything).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.StoreID == 1 && s.CustomerID == 1 && s.IsActive && s.CurrentStep != nil && *s.CurrentStep == "unknown"
		})).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Hello",
		})

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Hello", res.Reply)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})
}
