package services_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/shipping"
)

func TestChatService_ProcessMessage(t *testing.T) {
	// Common setup helpers
	createCustomer := func(id int64, telegramID int64, name string) *domain.Customer {
		return &domain.Customer{
			ID:         id,
			StoreID:    1,
			TelegramID: ptrInt64(telegramID),
			FullName:   ptrString(name),
			Status:     "lead",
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
			RawResponse:  reply,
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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.MatchedBy(func(in *ai.PromptInput) bool {
			return in.StoreID == 1 && in.UserMessage == "Hello" && in.CustomerID == 1
		})).Return(aiResult, nil).Once()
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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.MatchedBy(func(in *ai.PromptInput) bool {
			return in.StoreID == 1 && in.UserMessage == "Quiero 2 bolsas de quinua"
		})).Return(aiResult, nil).Once()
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

	t.Run("Intent Confirm Order Without OrderItems Does Not Fabricate Variant 1 Or Fake QR", func(t *testing.T) {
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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "confirm_order"
		})).Return(nil).Once()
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
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockSalesSvc.AssertNotCalled(t, "CreateOrder", mock.Anything, mock.Anything, mock.Anything)
		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
	})

	t.Run("OrderItems Creation - ErrInsufficientStock", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockCatalog := new(MockCatalogSearcher)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithInventoryService(mockCatalog),
		)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := &ai.ProcessResult{
			Reply:     "Procesando tu pedido.",
			Intent:    "confirm_order",
			ModelUsed: "test-model",
			OrderItems: []ai.RequestedOrderItem{
				{SKU: "SKU-1", ProductName: "Quinoa", Quantity: 5},
			},
		}
		prod := domain.Product{ID: 1, StoreID: 1, Name: "Quinoa", BasePrice: decimal.NewFromInt(50)}
		resolved := &domain.ProductVariant{ID: 10, SKU: ptrString("SKU-1"), Product: &prod}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockCatalog.On("SearchProductsForAssistant", mock.Anything, int64(1), "Si").Return([]domain.Product{prod}, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockCatalog.On("ResolveVariantForOrder", mock.Anything, int64(1), inventory.VariantMatchParams{
			SKU:         "SKU-1",
			ProductName: "Quinoa",
		}).Return(resolved, nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.AnythingOfType("*domain.Order")).Return(nil, inventory.ErrInsufficientStock).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "order_failed"
		})).Return(nil).Once()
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
		assert.Contains(t, res.Reply, "stock insuficiente")
		assert.Equal(t, "order_failed", res.Intent)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockCatalog.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("OrderItems Creation - Generic Sales Error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockCatalog := new(MockCatalogSearcher)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithInventoryService(mockCatalog),
		)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := &ai.ProcessResult{
			Reply:     "Procesando tu pedido.",
			Intent:    "confirm_order",
			ModelUsed: "test-model",
			OrderItems: []ai.RequestedOrderItem{
				{SKU: "SKU-1", ProductName: "Quinoa", Quantity: 1},
			},
		}
		prod := domain.Product{ID: 1, StoreID: 1, Name: "Quinoa", BasePrice: decimal.NewFromInt(50)}
		resolved := &domain.ProductVariant{ID: 10, SKU: ptrString("SKU-1"), Product: &prod}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockCatalog.On("SearchProductsForAssistant", mock.Anything, int64(1), "Si").Return([]domain.Product{prod}, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockCatalog.On("ResolveVariantForOrder", mock.Anything, int64(1), inventory.VariantMatchParams{
			SKU:         "SKU-1",
			ProductName: "Quinoa",
		}).Return(resolved, nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.AnythingOfType("*domain.Order")).Return(nil, errors.New("database error")).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.ID == 1 && s.CurrentStep != nil && *s.CurrentStep == "order_failed"
		})).Return(nil).Once()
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
		assert.Contains(t, res.Reply, "Error técnico al generar el pedido")
		assert.Equal(t, "order_failed", res.Intent)
		assert.Nil(t, res.OrderID)
		assert.Nil(t, res.QRURL)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockCatalog.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	_ = createOrder

	t.Run("Fase 3 Full Orchestration: History + Catalog/Zones + <memoria> + <crear_pedido> + Store QR", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockCatalog := new(MockCatalogSearcher)
		mockZones := new(MockZoneCoordinator)
		mockStoreSvc := new(MockStoreService)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithInventoryService(mockCatalog),
			chat.WithShippingService(mockZones),
			chat.WithStoreService(mockStoreSvc),
		)

		customer := createCustomer(7, 888999, "Almir")
		session := &domain.ChatSession{
			ID:          42,
			StoreID:     1,
			CustomerID:  7,
			ContextData: domain.JSON(`{"origen":"telegram"}`),
			IsActive:    true,
		}

		storeQR := "https://cdn.kallpa.bo/qr-tienda-1.png"
		store := &domain.Store{
			ID:         1,
			Name:       "Kallpa Boutique Sur",
			Currency:   "BOB",
			QRImageURL: &storeQR,
			Settings:   domain.JSON(`{"system_prompt":"Eres el vendedor oficial de Kallpa Sur."}`),
		}

		products := []domain.Product{
			{
				ID:        10,
				StoreID:   1,
				Name:      "Jean Clásico Stonewash",
				BasePrice: decimal.NewFromInt(150),
				Variants: []domain.ProductVariant{
					{ID: 101, SKU: ptrString("JEAN-AZ-38"), Size: ptrString("38"), Color: ptrString("Azul Clásico"), StockQuantity: 5},
				},
			},
		}
		zones := []domain.DeliveryZone{
			{ID: -1, StoreID: 1, Name: "Recojo en tienda", Price: decimal.Zero, IsActive: true},
			{ID: 1, StoreID: 1, Name: "Sopocachi", Price: decimal.NewFromInt(10), EstimatedTime: ptrString("30 min"), IsActive: true},
		}
		pastLogs := []domain.AiLog{
			{
				UserMessage: ptrString("¿Tienes jeans?"),
				AiResponse:  ptrString("Sí, tenemos Jean Clásico Stonewash a 150 Bs."),
			},
		}

		rawLLM := `¡Perfecto Almir! Ya registré tu pedido. <memoria>{"full_name":"Almir Villca","phone":77712345,"address":"Sopocachi","talla_preferida":"38"}</memoria><crear_pedido>[{"sku":"JEAN-FAKE-99","product_name":"Jean Clásico Stonewash","color":"Azul","size":"38","cantidad":2}]</crear_pedido>`
		aiResult := &ai.ProcessResult{
			Reply:       "¡Perfecto Almir! Ya registré tu pedido.",
			RawResponse: rawLLM,
			Intent:      "confirm_order",
			MemoryUpdates: map[string]any{
				"full_name":       "Almir Villca",
				"phone":           float64(77712345),
				"address":         "Sopocachi",
				"talla_preferida": "38",
			},
			OrderItems: []ai.RequestedOrderItem{
				{
					SKU:         "JEAN-FAKE-99",
					ProductName: "Jean Clásico Stonewash",
					Color:       "Azul",
					Size:        "38",
					Quantity:    2,
				},
			},
			InputTokens:  120,
			OutputTokens: 65,
			ModelUsed:    "deepseek-chat",
		}

		resolvedVariant := &domain.ProductVariant{
			ID:      101,
			SKU:     ptrString("JEAN-AZ-38"),
			Size:    ptrString("38"),
			Color:   ptrString("Azul Clásico"),
			Product: &products[0],
		}
		createdOrder := &domain.Order{
			ID:         55,
			StoreID:    1,
			CustomerID: 7,
			Status:     domain.OrderStatusPendingPayment,
			Subtotal:   decimal.NewFromInt(300),
			Total:      decimal.NewFromInt(300),
		}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(888999), "Almir").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(7)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(42), chat.DefaultHistoryLimit).Return(pastLogs, nil).Once()
		mockStoreSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(store, nil).Once()
		mockCatalog.On("SearchProductsForAssistant", mock.Anything, int64(1), "Me llamo Almir Villca, mi cel es 77712345, dame 2 jeans azules talla 38").Return(products, nil).Once()
		mockZones.On("ListStoreZones", mock.Anything, int64(1)).Return(zones, nil).Once()

		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.MatchedBy(func(in *ai.PromptInput) bool {
			return in.StoreName == "Kallpa Boutique Sur" &&
				in.Currency == "BOB" &&
				in.CustomSystemPrompt == "Eres el vendedor oficial de Kallpa Sur." &&
				len(in.History) == 2 &&
				in.History[0].Content == "¿Tienes jeans?" &&
				strings.Contains(in.ProductCatalogContext, "[CÓDIGO: JEAN-AZ-38]") &&
				strings.Contains(in.DeliveryZonesContext, "ID: 1 | Zona: Sopocachi")
		})).Return(aiResult, nil).Once()

		mockCustomerSvc.On("UpdateProfile", mock.Anything, int64(1), int64(7), mock.MatchedBy(func(u customers.ProfileUpdate) bool {
			return u.FullName != nil && *u.FullName == "Almir Villca" &&
				u.Phone != nil && *u.Phone == "77712345" &&
				u.Address != nil && *u.Address == "Sopocachi" &&
				u.Email == nil
		})).Return(customer, nil).Once()

		mockCatalog.On("ResolveVariantForOrder", mock.Anything, int64(1), inventory.VariantMatchParams{
			SKU:         "JEAN-FAKE-99",
			ProductName: "Jean Clásico Stonewash",
			Color:       "Azul",
			Size:        "38",
		}).Return(resolvedVariant, nil).Once()

		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.MatchedBy(func(o *domain.Order) bool {
			return o.CustomerID == 7 &&
				o.Status == domain.OrderStatusPendingPayment &&
				len(o.Items) == 1 &&
				o.Items[0].ProductVariantID != nil &&
				*o.Items[0].ProductVariantID == 101 &&
				o.Items[0].Quantity == 2
		})).Return(createdOrder, nil).Once()

		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			var ctxMap map[string]any
			_ = json.Unmarshal(s.ContextData, &ctxMap)
			return s.CurrentFlow != nil && *s.CurrentFlow == "GENERAL" &&
				s.CurrentStep != nil && *s.CurrentStep == "confirm_order" &&
				ctxMap["origen"] == "telegram" &&
				ctxMap["talla_preferida"] == "38"
		})).Return(nil).Once()

		mockRepo.On("CreateLog", mock.Anything, mock.MatchedBy(func(l *domain.AiLog) bool {
			return l.AiResponse != nil && *l.AiResponse == rawLLM &&
				l.ModelUsed != nil && *l.ModelUsed == "deepseek-chat"
		})).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat-7",
			TelegramUserID: 888999,
			UserName:       "Almir",
			Message:        "Me llamo Almir Villca, mi cel es 77712345, dame 2 jeans azules talla 38",
		})

		require.NoError(t, err)
		require.NotNil(t, res)
		assert.Equal(t, "confirm_order", res.Intent)
		require.NotNil(t, res.OrderID)
		assert.Equal(t, int64(55), *res.OrderID)
		require.NotNil(t, res.QRURL)
		assert.Equal(t, storeQR, *res.QRURL)
		assert.Contains(t, res.Reply, "✅ ¡Pedido #55 creado con éxito!")
		assert.Contains(t, res.Reply, "Total a Pagar: 300 Bs.")

		mockRepo.AssertExpectations(t)
		mockCustomerSvc.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
		mockCatalog.AssertExpectations(t)
		mockZones.AssertExpectations(t)
		mockStoreSvc.AssertExpectations(t)
	})

	t.Run("Fase 3 <crear_pedido> Unresolved Variant Appends Warning Without HTTP 500", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockCatalog := new(MockCatalogSearcher)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithInventoryService(mockCatalog),
		)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		aiResult := &ai.ProcessResult{
			Reply:  "Te preparo tu pedido.",
			Intent: "confirm_order",
			OrderItems: []ai.RequestedOrderItem{
				{SKU: "NO-EXISTE", ProductName: "Zapatos Voladores", Quantity: 1},
			},
			ModelUsed: "deepseek-chat",
		}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockCatalog.On("SearchProductsForAssistant", mock.Anything, int64(1), "Quiero zapatos voladores").Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockCatalog.On("ResolveVariantForOrder", mock.Anything, int64(1), inventory.VariantMatchParams{
			SKU:         "NO-EXISTE",
			ProductName: "Zapatos Voladores",
		}).Return(nil, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.CurrentStep != nil && *s.CurrentStep == "order_failed"
		})).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Quiero zapatos voladores",
		})

		require.NoError(t, err)
		assert.Equal(t, "order_failed", res.Intent)
		assert.Nil(t, res.OrderID)
		assert.Contains(t, res.Reply, "⚠️ No pudimos procesar tu pedido")
		mockSalesSvc.AssertNotCalled(t, "CreateOrder", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("Fase 3 <asignar_zona> Updates Latest Open PendingPayment Order", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockZones := new(MockZoneCoordinator)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithShippingService(mockZones),
		)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		zoneID := int64(2)
		aiResult := &ai.ProcessResult{
			Reply:        "Perfecto, envío a Zona Sur.",
			Intent:       "assign_shipping",
			AssignZoneID: &zoneID,
			ModelUsed:    "deepseek-chat",
		}

		openOrder := &domain.Order{
			ID:         77,
			StoreID:    1,
			CustomerID: 1,
			Status:     domain.OrderStatusPendingPayment,
			Subtotal:   decimal.NewFromInt(150),
			Total:      decimal.NewFromInt(150),
		}
		updatedOrder := &domain.Order{
			ID:           77,
			StoreID:      1,
			CustomerID:   1,
			Status:       domain.OrderStatusPendingPayment,
			Subtotal:     decimal.NewFromInt(150),
			DeliveryCost: decimal.NewFromInt(15),
			Total:        decimal.NewFromInt(165),
		}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockZones.On("ListStoreZones", mock.Anything, int64(1)).Return([]domain.DeliveryZone{
			{ID: 2, StoreID: 1, Name: "Zona Sur", Price: decimal.NewFromInt(15), IsActive: true},
		}, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()

		mockSalesSvc.On("GetLatestOpenOrderByCustomer", mock.Anything, int64(1), int64(1)).Return(openOrder, nil).Once()
		mockZones.On("AssignZoneToOrder", mock.Anything, int64(1), int64(77), int64(2)).Return(nil).Once()
		mockSalesSvc.On("GetOrder", mock.Anything, int64(1), int64(77)).Return(updatedOrder, nil).Once()

		mockRepo.On("UpsertSession", mock.Anything, mock.AnythingOfType("*domain.ChatSession")).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Envío a Zona Sur por favor",
		})

		require.NoError(t, err)
		assert.Equal(t, "assign_shipping", res.Intent)
		require.NotNil(t, res.OrderID)
		assert.Equal(t, int64(77), *res.OrderID)
		assert.Contains(t, res.Reply, "🚚 Envío actualizado. Nuevo Total: 165 Bs.")

		mockSalesSvc.AssertExpectations(t)
		mockZones.AssertExpectations(t)
	})

	t.Run("Fase 3 <asignar_zona> Handles Invalid Zone Gracefully", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockZones := new(MockZoneCoordinator)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithShippingService(mockZones),
		)

		customer := createCustomer(1, 12345, "John Doe")
		session := createSession(1, 1, 1)
		zoneID := int64(999)
		aiResult := &ai.ProcessResult{
			Reply:        "Calculando envío.",
			Intent:       "assign_shipping",
			AssignZoneID: &zoneID,
			ModelUsed:    "deepseek-chat",
		}
		openOrder := &domain.Order{ID: 77, StoreID: 1, CustomerID: 1, Status: domain.OrderStatusPendingPayment}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockZones.On("ListStoreZones", mock.Anything, int64(1)).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockSalesSvc.On("GetLatestOpenOrderByCustomer", mock.Anything, int64(1), int64(1)).Return(openOrder, nil).Once()
		mockZones.On("AssignZoneToOrder", mock.Anything, int64(1), int64(77), int64(999)).Return(shipping.ErrZoneNotFound).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.AnythingOfType("*domain.ChatSession")).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat123",
			TelegramUserID: 12345,
			UserName:       "John Doe",
			Message:        "Envío a Marte",
		})

		require.NoError(t, err)
		assert.Contains(t, res.Reply, "⚠️ La zona de envío seleccionada no es válida.")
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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(nil, errors.New("ai service unavailable")).Once()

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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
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
		mockRepo.On("ListRecentLogs", mock.Anything, int64(1), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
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

		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Hello", res.Reply)
		assert.Equal(t, "unknown", res.Intent)

		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
		mockAIProvider.AssertExpectations(t)
		mockSalesSvc.AssertExpectations(t)
	})

	t.Run("New Session Created With GENERAL Flow When None Exists", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)

		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := createCustomer(1, 12345, "John Doe")
		aiResult := createAIResult("Hello", "unknown")

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(12345), "John Doe").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(1)).Return(nil, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.MatchedBy(func(s *domain.ChatSession) bool {
			return s.StoreID == 1 && s.CustomerID == 1 && s.IsActive &&
				s.CurrentFlow != nil && *s.CurrentFlow == chat.DefaultChatFlow &&
				s.CurrentStep != nil && *s.CurrentStep == "unknown"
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

	t.Run("Fase 3 <crear_pedido> Without Configured Store QR Appends Seller Prompt", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockCatalog := new(MockCatalogSearcher)
		mockStoreSvc := new(MockStoreService)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithInventoryService(mockCatalog),
			chat.WithStoreService(mockStoreSvc),
		)

		customer := createCustomer(3, 555111, "Lucia")
		session := createSession(9, 1, 3)
		store := &domain.Store{ID: 1, Name: "Tienda Sin QR", Currency: "BOB", QRImageURL: nil}
		prod := domain.Product{ID: 2, StoreID: 1, Name: "Polera Básica", BasePrice: decimal.NewFromInt(80)}
		variant := &domain.ProductVariant{ID: 22, SKU: ptrString("POL-M"), Product: &prod}
		createdOrder := &domain.Order{
			ID:         91,
			StoreID:    1,
			CustomerID: 3,
			Status:     domain.OrderStatusPendingPayment,
			Subtotal:   decimal.NewFromInt(80),
			Total:      decimal.NewFromInt(80),
		}

		aiResult := &ai.ProcessResult{
			Reply:  "Pedido registrado.",
			Intent: "confirm_order",
			OrderItems: []ai.RequestedOrderItem{
				{SKU: "POL-M", Quantity: 1},
			},
			ModelUsed: "deepseek-chat",
		}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(555111), "Lucia").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(3)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(9), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockStoreSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(store, nil).Once()
		mockCatalog.On("SearchProductsForAssistant", mock.Anything, int64(1), "Quiero 1 polera M").Return([]domain.Product{prod}, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockCatalog.On("ResolveVariantForOrder", mock.Anything, int64(1), inventory.VariantMatchParams{SKU: "POL-M"}).Return(variant, nil).Once()
		mockSalesSvc.On("CreateOrder", mock.Anything, int64(1), mock.AnythingOfType("*domain.Order")).Return(createdOrder, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.AnythingOfType("*domain.ChatSession")).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat-3",
			TelegramUserID: 555111,
			UserName:       "Lucia",
			Message:        "Quiero 1 polera M",
		})

		require.NoError(t, err)
		require.NotNil(t, res.OrderID)
		assert.Equal(t, int64(91), *res.OrderID)
		assert.Nil(t, res.QRURL)
		assert.Contains(t, res.Reply, "(Solicita el QR de pago al vendedor)")
	})

	t.Run("Fase 3 Standalone <qr> Tag Returns Store Static QR", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		mockStoreSvc := new(MockStoreService)

		svc := chat.NewService(
			mockRepo,
			mockCustomerSvc,
			mockAIProvider,
			mockSalesSvc,
			chat.WithStoreService(mockStoreSvc),
		)

		customer := createCustomer(4, 777222, "Marco")
		session := createSession(12, 1, 4)
		qr := "https://cdn.kallpa.bo/qr-static.png"
		store := &domain.Store{ID: 1, Name: "Kallpa", Currency: "BOB", QRImageURL: &qr}

		aiResult := &ai.ProcessResult{
			Reply:           "Aquí tienes nuestro QR de pago.",
			Intent:          "request_qr",
			RequestStaticQR: true,
			ModelUsed:       "deepseek-chat",
		}

		mockCustomerSvc.On("UpsertCustomerFromTelegram", mock.Anything, int64(1), int64(777222), "Marco").Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(4)).Return(session, nil).Once()
		mockRepo.On("ListRecentLogs", mock.Anything, int64(12), chat.DefaultHistoryLimit).Return(nil, nil).Once()
		mockStoreSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(store, nil).Once()
		mockAIProvider.On("ProcessPrompt", mock.Anything, mock.AnythingOfType("*ai.PromptInput")).Return(aiResult, nil).Once()
		mockRepo.On("UpsertSession", mock.Anything, mock.AnythingOfType("*domain.ChatSession")).Return(nil).Once()
		mockRepo.On("CreateLog", mock.Anything, mock.AnythingOfType("*domain.AiLog")).Return(nil).Once()

		res, err := svc.ProcessMessage(context.Background(), &chat.MessageRequest{
			StoreID:        1,
			ChatID:         "chat-4",
			TelegramUserID: 777222,
			UserName:       "Marco",
			Message:        "Pásame tu QR por favor",
		})

		require.NoError(t, err)
		assert.Equal(t, "request_qr", res.Intent)
		assert.Nil(t, res.OrderID)
		require.NotNil(t, res.QRURL)
		assert.Equal(t, qr, *res.QRURL)
	})
}

func TestChatFormatters(t *testing.T) {
	t.Run("FormatCatalogForLLM and FormatDeliveryZonesForLLM", func(t *testing.T) {
		assert.Equal(t, "No se encontraron productos específicos relacionados con la consulta en el inventario.", chat.FormatCatalogForLLM(nil))
		assert.Equal(t, "No hay zonas de delivery configuradas.", chat.FormatDeliveryZonesForLLM(nil))

		desc := "Algodón Pima"
		products := []domain.Product{
			{
				ID:          1,
				Name:        "Camisa Oxford",
				Description: &desc,
				BasePrice:   decimal.NewFromFloat(120.5),
				Variants: []domain.ProductVariant{
					{ID: 10, SKU: ptrString("CAM-M-BL"), Size: ptrString("M"), Color: ptrString("Blanco"), StockQuantity: 3},
				},
			},
		}
		catText := chat.FormatCatalogForLLM(products)
		assert.Contains(t, catText, "Producto: Camisa Oxford")
		assert.Contains(t, catText, "Descripción: Algodón Pima")
		assert.Contains(t, catText, "Precio Base: 120.5 Bs.")
		assert.Contains(t, catText, "  - [CÓDIGO: CAM-M-BL] | Talla: M | Color: Blanco | Precio: 120.5 Bs. | Stock: 3 unidades")

		est := "45 min"
		zones := []domain.DeliveryZone{
			{ID: -1, Name: "Recojo en tienda", Price: decimal.Zero, IsActive: true},
			{ID: 5, Name: "Calacoto", Price: decimal.NewFromInt(15), EstimatedTime: &est, IsActive: true},
		}
		zoneText := chat.FormatDeliveryZonesForLLM(zones)
		assert.Contains(t, zoneText, "ID: -1 | Zona: Recojo en tienda | Costo: 0 Bs. | Tiempo: Inmediato")
		assert.Contains(t, zoneText, "ID: 5 | Zona: Calacoto | Costo: 15 Bs. | Tiempo: 45 min")
	})

	t.Run("BuildChatHistoryFromLogs Strips Internal Action Tags From Stored AiResponse", func(t *testing.T) {
		logs := []domain.AiLog{
			{
				UserMessage: ptrString("Hola, soy Ana"),
				AiResponse:  ptrString(`¡Hola Ana! <memoria>{"full_name":"Ana"}</memoria>`),
			},
		}
		history := chat.BuildChatHistoryFromLogs(logs)
		require.Len(t, history, 2)
		assert.Equal(t, "user", history[0].Role)
		assert.Equal(t, "Hola, soy Ana", history[0].Content)
		assert.Equal(t, "assistant", history[1].Role)
		assert.Equal(t, "¡Hola Ana!", history[1].Content)
	})
}

func TestChatService_ResetSession(t *testing.T) {
	t.Run("Active session exists -> deactivates and returns true", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := &domain.Customer{ID: 7, StoreID: 1, TelegramID: ptrInt64(12345)}
		session := &domain.ChatSession{ID: 11, StoreID: 1, CustomerID: 7, IsActive: true}

		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(7)).Return(session, nil).Once()
		mockRepo.On("DeactivateActiveSessions", mock.Anything, int64(1), int64(7)).Return(nil).Once()

		reset, err := svc.ResetSession(context.Background(), 1, 12345)
		require.NoError(t, err)
		assert.True(t, reset)
		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Customer not found -> returns false without error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(nil, nil).Once()

		reset, err := svc.ResetSession(context.Background(), 1, 12345)
		require.NoError(t, err)
		assert.False(t, reset)
		mockCustomerSvc.AssertExpectations(t)
	})

	t.Run("No active session -> returns false without error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := &domain.Customer{ID: 7, StoreID: 1, TelegramID: ptrInt64(12345)}
		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(7)).Return(nil, nil).Once()

		reset, err := svc.ResetSession(context.Background(), 1, 12345)
		require.NoError(t, err)
		assert.False(t, reset)
		mockCustomerSvc.AssertExpectations(t)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository error -> returns false and error", func(t *testing.T) {
		mockRepo := new(MockChatRepository)
		mockCustomerSvc := new(MockCustomerService)
		mockAIProvider := new(MockAIProvider)
		mockSalesSvc := new(MockSalesService)
		svc := chat.NewService(mockRepo, mockCustomerSvc, mockAIProvider, mockSalesSvc)

		customer := &domain.Customer{ID: 7, StoreID: 1, TelegramID: ptrInt64(12345)}
		session := &domain.ChatSession{ID: 11, StoreID: 1, CustomerID: 7, IsActive: true}

		mockCustomerSvc.On("FindByTelegramID", mock.Anything, int64(1), int64(12345)).Return(customer, nil).Once()
		mockRepo.On("GetActiveSession", mock.Anything, int64(1), int64(7)).Return(session, nil).Once()
		mockRepo.On("DeactivateActiveSessions", mock.Anything, int64(1), int64(7)).Return(errors.New("db fail")).Once()

		reset, err := svc.ResetSession(context.Background(), 1, 12345)
		require.Error(t, err)
		assert.False(t, reset)
		assert.Contains(t, err.Error(), "db fail")
	})
}
