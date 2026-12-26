package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/chat"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/telegram"
)

func TestTelegramService_ProcessWebhook(t *testing.T) {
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

		err := svc.ProcessWebhook(context.Background(), "test_token", &telegram.Update{UpdateID: 1, Message: nil})
		assert.NoError(t, err)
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
			Message:  &telegram.Message{MessageID: 1, Chat: &telegram.Chat{ID: 123}},
		}
		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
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
			Message:  &telegram.Message{MessageID: 1, From: &telegram.User{ID: 12345}},
		}
		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
	})

	t.Run("Store_Not_Found_Returns_Error", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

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
		mockStoreSvc.AssertExpectations(t)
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
		mockStoreSvc.AssertExpectations(t)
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
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "¡Hola! Soy Kallpa Sales AI v2. ¿En qué puedo ayudarte?").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "/start@kallpa_bot",
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.NoError(t, err)
		mockClient.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
	})

	t.Run("Command_Reset_With_Active_Session_Deactivates_And_Confirms", func(t *testing.T) {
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
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockChatRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockChatRepo.On("DeactivateActiveSessions", mock.Anything, int64(1), int64(1)).Return(nil).Once()
		mockClient.On(
			"SendMessage",
			mock.Anything,
			"test_token",
			int64(123),
			"🔄 Sesión reiniciada. He olvidado nuestra conversación anterior. ¿En qué puedo ayudarte ahora?",
		).Return(nil).Once()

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
		mockChatRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Command_Reset_Customer_Or_Active_Session_Not_Found", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(nil, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No tienes una sesión activa para reiniciar.").Return(nil).Once()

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
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Command_Reset_DB_Error_Sends_Error_Message", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(nil, errors.New("db fail")).Once()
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

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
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
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_hi_res").Return("", errors.New("file error")).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No se pudo procesar la imagen.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo: []telegram.PhotoSize{
					{FileID: "photo_low_res", FileSize: 300},
					{FileID: "photo_hi_res", FileSize: 1000},
				},
			},
		}

		err := svc.ProcessWebhook(context.Background(), "test_token", update)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "file error")
		mockClient.AssertExpectations(t)
	})

	t.Run("Photo_Customer_With_Open_Order_Confirms_Payment_And_Saves_ProofURL", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		customer := createCustomer(1, 12345)
		paidOrder := createOrder(100, 1, domain.OrderStatusPaid)

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("https://example.com/photo.jpg", nil).Once()
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockSalesSvc.On("ConfirmPaymentProof", mock.Anything, int64(1), int64(1), "https://example.com/photo.jpg").Return(paidOrder, nil).Once()
		mockClient.On(
			"SendMessage",
			mock.Anything,
			"test_token",
			int64(123),
			"✅ ¡Pago verificado! Tu pedido #100 está confirmado. Pronto gestionaremos el envío.",
		).Return(nil).Once()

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
		mockSalesSvc.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("Photo_Unregistered_Customer", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockClient.On("GetFileURL", mock.Anything, "test_token", "photo_file_id").Return("https://example.com/photo.jpg", nil).Once()
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(nil, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No estás registrado en nuestra base de datos.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo:     []telegram.PhotoSize{{FileID: "photo_file_id", FileSize: 1000}},
			},
		}

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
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
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockSalesSvc.On("ConfirmPaymentProof", mock.Anything, int64(1), int64(1), "https://example.com/photo.jpg").Return(nil, sales.ErrNoPendingOrder).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No tienes pedidos pendientes para verificar.").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Photo:     []telegram.PhotoSize{{FileID: "photo_file_id", FileSize: 1000}},
			},
		}

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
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

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
	})

	t.Run("Text_Success_With_QRURL_Sends_Text_Then_SendPhoto", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		qrURL := "https://cdn.kallpa.bo/qr/123.png"
		chatRes := &chat.MessageResponse{
			Reply:  "✅ ¡Pedido #15 creado con éxito!\nTotal a Pagar: 150 Bs.",
			Intent: "confirm_order",
			QRURL:  &qrURL,
		}

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockChatSvc.On("ProcessMessage", mock.Anything, mock.MatchedBy(func(r *chat.MessageRequest) bool {
			return r.Message == "Confirm order"
		})).Return(chatRes, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), chatRes.Reply).Return(nil).Once()
		mockClient.On("SendPhoto", mock.Anything, "test_token", int64(123), qrURL, "Escanea el QR para realizar tu pago").Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Confirm order",
			},
		}

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
	})

	t.Run("Text_With_QRURL_Falls_Back_To_Text_Link_When_SendPhoto_Fails", func(t *testing.T) {
		mockClient := new(MockTelegramClient)
		mockStoreSvc := new(MockStoreService)
		mockChatSvc := new(MockChatService)
		mockSalesSvc := new(MockSalesService)
		mockChatRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)

		svc := telegram.NewService(mockClient, mockStoreSvc, mockChatSvc, mockSalesSvc, mockChatRepo, mockCustomerSvc)

		store := createStore(1, "test_token")
		qrURL := "https://cdn.kallpa.bo/qr/broken.png"
		chatRes := &chat.MessageResponse{
			Reply:  "Aquí tienes tu pedido.",
			Intent: "confirm_order",
			QRURL:  &qrURL,
		}

		mockStoreSvc.On("ListActiveStores", mock.Anything).Return([]domain.Store{*store}, nil).Once()
		mockChatSvc.On("ProcessMessage", mock.Anything, mock.AnythingOfType("*chat.MessageRequest")).Return(chatRes, nil).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "Aquí tienes tu pedido.").Return(nil).Once()
		mockClient.On("SendPhoto", mock.Anything, "test_token", int64(123), qrURL, "Escanea el QR para realizar tu pago").Return(errors.New("400 bad photo url")).Once()
		mockClient.On("SendMessage", mock.Anything, "test_token", int64(123), "No se pudo cargar la imagen del QR. Puedes verlo aquí: "+qrURL).Return(nil).Once()

		update := &telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				From:      &telegram.User{ID: 12345, FirstName: "John"},
				Chat:      &telegram.Chat{ID: 123},
				Text:      "Confirm order",
			},
		}

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockClient.AssertExpectations(t)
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

		assert.NoError(t, svc.ProcessWebhook(context.Background(), "test_token", update))
		mockStoreSvc.AssertExpectations(t)
	})
}
