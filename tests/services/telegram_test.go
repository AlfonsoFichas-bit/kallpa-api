package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/chat"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/telegram"
)

func TestTelegramService_ProcessWebhook(t *testing.T) {
	// Common setup helpers
	createStore := func(id int64, botToken string) *domain.Store {
		return &domain.Store{
			ID:       id,
			Name:     "Test Store",
			BotToken: &botToken,
		}
	}

	createCustomer := func(id int64, telegramID int64) *domain.Customer {
		return &domain.Customer{
			ID:         id,
			StoreID:    1,
			TelegramID: &telegramID,
		}
	}

	createOrder := func(id int64, customerID int64, status domain.OrderStatus) *domain.Order {
		return &domain.Order{
			ID:         id,
			StoreID:    1,
			CustomerID: customerID,
			Status:     status,
		}
	}

	createSession := func(id int64, storeID, customerID int64, isActive bool) *domain.ChatSession {
		return &domain.ChatSession{
			ID:         id,
			StoreID:    storeID,
			CustomerID: customerID,
			IsActive:   isActive,
		}
	}

	t.Run("Update_Without_Message_Returns_Nil", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		update := &telegram.Update{
			UpdateID: 1,
			Message:  nil,
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Update_Without_From_Returns_Nil", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				Chat:      &telegram.Chat{ID: 123},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Update_Without_Chat_Returns_Nil", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Store_Not_Found_Returns_Error", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		// ListActiveStores returns empty list - no matching token
		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{}, nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Hello",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "unknown_token", update)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "store not found for token")

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("ListActiveStores_Error_Returns_Error", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return(nil, errors.New("db error")).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Hello",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "db error")

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Command_Start_Success", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), mock.AnythingOfType("string")).Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "/start",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Command_Reset_Success", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		customer := createCustomer(1, 12345)
		session := createSession(1, 1, 1, true)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockCustomerSvc.On("GetCustomers", mock.Anything, int64(1), "").Return([]domain.Customer{*customer}, nil).Once()
		mockChatRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockChatRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.IsActive == false
		})).Return(nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Contexto reiniciado.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "/reset",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Command_Reset_Customer_Not_Found", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		// Customer with different telegram ID
		otherCustomer := createCustomer(1, 99999)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockCustomerSvc.On("GetCustomers", mock.Anything, int64(1), "").Return([]domain.Customer{*otherCustomer}, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Hubo un problema reiniciando el contexto.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "/reset",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err) // Returns nil but sends error message

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Photo_GetFileURL_Error", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("", errors.New("file error")).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No se pudo procesar la imagen.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo: []telegram.PhotoSize{
					{FileID: "photo_file_id", FileSize: 1000},
				},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "file error")

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Photo_Customer_With_PendingPayment_Order_Updates_To_Paid", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		customer := createCustomer(1, 12345)
		pendingOrder := createOrder(100, 1, domain.OrderStatusPendingPayment)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("https://example.com/photo.jpg", nil).Once()
		mockCustomerSvc.On("GetCustomers", mock.Anything, int64(1), "").Return([]domain.Customer{*customer}, nil).Once()
		mockSalesSvc.On("ListOrders", mock.Anything, int64(1), string(domain.OrderStatusPendingPayment)).Return([]domain.Order{*pendingOrder}, nil).Once()
		mockSalesSvc.On("UpdateOrderStatus", mock.Anything, int64(1), int64(100), domain.OrderStatusPaid).Return(nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Imagen recibida. Pago confirmado y pedido actualizado exitosamente.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo: []telegram.PhotoSize{
					{FileID: "photo_file_id", FileSize: 1000},
				},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Photo_No_Customer_Or_Pending_Order", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		// Customer with different telegram ID
		otherCustomer := createCustomer(1, 99999)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("https://example.com/photo.jpg", nil).Once()
		mockCustomerSvc.On("GetCustomers", mock.Anything, int64(1), "").Return([]domain.Customer{*otherCustomer}, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Imagen recibida. Verificaremos tu comprobante pronto.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo: []telegram.PhotoSize{
					{FileID: "photo_file_id", FileSize: 1000},
				},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Photo_Customer_Exists_No_Pending_Order", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		customer := createCustomer(1, 12345)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("https://example.com/photo.jpg", nil).Once()
		mockCustomerSvc.On("GetCustomers", mock.Anything, int64(1), "").Return([]domain.Customer{*customer}, nil).Once()
		mockSalesSvc.On("ListOrders", mock.Anything, int64(1), string(domain.OrderStatusPendingPayment)).Return([]domain.Order{}, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Imagen recibida. Verificaremos tu comprobante pronto.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo: []telegram.PhotoSize{
					{FileID: "photo_file_id", FileSize: 1000},
				},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Text_Chat_Service_Error_Sends_Technical_Message", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockChatSvc.On("ProcessMessage", mock.Anything, mock.AnythingOfType("*chat.MessageRequest")).Return(nil, errors.New("chat error")).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Lo siento, estoy teniendo problemas técnicos en este momento.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Hello",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "chat error")

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Text_Success_Without_QRURL", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		chatRes := &chat.MessageResponse{
			Reply:  "Hello! How can I help?",
			Intent: "unknown",
			QRURL:  nil,
		}

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockChatSvc.On("ProcessMessage", mock.Anything, mock.MatchedBy(func(r *chat.MessageRequest) bool {
			return r.Message == "Hello"
		})).Return(chatRes, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Hello! How can I help?").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Hello",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Text_Success_With_QRURL", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		qrURL := "https://example.com/qr/123"
		chatRes := &chat.MessageResponse{
			Reply:  "Order created",
			Intent: "confirm_order",
			QRURL:  &qrURL,
		}

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockChatSvc.On("ProcessMessage", mock.Anything, mock.MatchedBy(func(r *chat.MessageRequest) bool {
			return r.Message == "Confirm order"
		})).Return(chatRes, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Order created\n\nPor favor realiza el pago usando este link/QR: https://example.com/qr/123").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Confirm order",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Text_Empty_No_Photo_Returns_Nil", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "   ",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)

		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
		mockChatSvc.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})
}
