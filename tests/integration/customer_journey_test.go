package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/auth"
	"kallpa-api/internal/config"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/domain"
	kallpahttp "kallpa-api/internal/platform/http"
	"kallpa-api/internal/telegram"
	"kallpa-api/tests/repositories"
)

type recordedTelegramCall struct {
	Endpoint  string
	ChatID    int64
	Text      string
	ParseMode string
	Photo     string
	Caption   string
}

type recordedLLMRequest struct {
	Model    string           `json:"model"`
	Messages []ai.ChatMessage `json:"messages"`
}

func TestIntegration_EndToEndCustomerJourney(t *testing.T) {
	journeyDB := repositories.SetupRepoDB(t,
		&domain.User{},
		&domain.Store{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.TelegramIdentity{},
		&domain.Customer{},
		&domain.Order{},
		&domain.OrderItem{},
		&domain.DeliveryZone{},
		&domain.ChatSession{},
		&domain.AiLog{},
		&domain.Notification{},
	)

	const (
		storeID         = int64(1)
		botToken        = "journey-bot-token-123"
		buyerTelegramID = int64(700800)
		buyerChatID     = int64(700800)
		ownerTelegramID = int64(999111)
		storeQRURL      = "https://cdn.kallpa.bo/qr/store-1.png"
	)

	// 1. Stand up mock Telegram Bot API server (sendMessage, sendPhoto, getFile)
	var (
		tgMu          sync.Mutex
		tgCalls       []recordedTelegramCall
		failFirstMD   = true
		sopocachiZone *domain.DeliveryZone
	)

	telegramServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case strings.HasSuffix(r.URL.Path, "/sendMessage"):
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)

			chatID, _ := payload["chat_id"].(float64)
			text, _ := payload["text"].(string)
			parseMode, _ := payload["parse_mode"].(string)

			tgMu.Lock()
			tgCalls = append(tgCalls, recordedTelegramCall{
				Endpoint:  "sendMessage",
				ChatID:    int64(chatID),
				Text:      text,
				ParseMode: parseMode,
			})
			shouldFailMD := failFirstMD && parseMode == "Markdown" && strings.Contains(text, "Polera_Kallpa")
			if shouldFailMD {
				failFirstMD = false
			}
			tgMu.Unlock()

			if shouldFailMD {
				// Simulate Telegram 400 Bad Request on unescaped Markdown to verify automatic plain-text fallback
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities"}`))
				return
			}

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))

		case strings.HasSuffix(r.URL.Path, "/sendPhoto"):
			var payload map[string]any
			_ = json.NewDecoder(r.Body).Decode(&payload)

			chatID, _ := payload["chat_id"].(float64)
			photo, _ := payload["photo"].(string)
			caption, _ := payload["caption"].(string)

			tgMu.Lock()
			tgCalls = append(tgCalls, recordedTelegramCall{
				Endpoint: "sendPhoto",
				ChatID:   int64(chatID),
				Photo:    photo,
				Caption:  caption,
			})
			tgMu.Unlock()

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))

		case strings.HasSuffix(r.URL.Path, "/getFile"):
			fileID := r.URL.Query().Get("file_id")
			w.WriteHeader(http.StatusOK)
			_, _ = fmt.Fprintf(w, `{"ok":true,"result":{"file_path":"receipts/%s.jpg"}}`, fileID)

		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer telegramServer.Close()

	// 2. Stand up mock DeepSeek OpenAI-compatible Chat Completions server
	var (
		llmMu       sync.Mutex
		llmRequests []recordedLLMRequest
	)

	deepseekServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-deepseek-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}

		var req recordedLLMRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		llmMu.Lock()
		llmRequests = append(llmRequests, req)
		turn := len(llmRequests)
		llmMu.Unlock()

		var assistantContent string
		switch turn {
		case 1:
			// Turn 1: Catalog inquiry (includes unescaped underscore to exercise Telegram 400 Markdown fallback!)
			assistantContent = "¡Hola! Tenemos la Polera_Kallpa Oversize en talla M color Negro a 80 Bs."
		case 2:
			// Turn 2: Memory extraction + Order creation with a hallucinated SKU (resolved via FindBestMatchVariant) + QR request
			assistantContent = "¡Perfecto Ana! Registré tus datos y armé tu pedido de 2 poleras.\n" +
				`<memoria>{"nombre":"Ana Quispe","telefono":"77712345","email":"ana@kallpa.bo","direccion":"Av. Arce 2140"}</memoria>` +
				`<crear_pedido>[{"sku":"HALLUCINATED-SKU-999","product_name":"Polera Kallpa Oversize","size":"M","color":"Negro","cantidad":2}]</crear_pedido>` +
				`<qr/>`
		case 3:
			// Turn 3: Delivery zone assignment + QR request
			assistantContent = fmt.Sprintf(
				"¡Listo! Asignamos el envío a Sopocachi. Te reenvío el QR para el pago total.\n<asignar_zona>%d</asignar_zona><qr/>",
				sopocachiZone.ID,
			)
		default:
			assistantContent = "¿En qué más puedo ayudarte?"
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		resp := map[string]any{
			"model": "deepseek-chat",
			"choices": []map[string]any{
				{
					"message": map[string]string{
						"role":    "assistant",
						"content": assistantContent,
					},
				},
			},
			"usage": map[string]int{
				"prompt_tokens":     120,
				"completion_tokens": 45,
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer deepseekServer.Close()

	// 3. Seed Store, Admin User, Catalog Product/Variants, and Delivery Zone
	botTok := botToken
	qrURL := storeQRURL
	ownerTG := ownerTelegramID
	store := &domain.Store{
		ID:              storeID,
		Name:            "Kallpa Moda",
		Slug:            "kallpa-moda",
		BotToken:        &botTok,
		Currency:        "BOB",
		QRImageURL:      &qrURL,
		OwnerTelegramID: &ownerTG,
		IsActive:        true,
	}
	require.NoError(t, journeyDB.Create(store).Error)

	authSvc := auth.NewService(auth.NewUserRepository(journeyDB), "journey-jwt-secret")
	pwHash, err := authSvc.HashPassword("owner-secret")
	require.NoError(t, err)
	storeIDCopy := storeID
	adminUser := &domain.User{
		StoreID:      &storeIDCopy,
		Name:         "Store Owner",
		Email:        "owner@kallpa.bo",
		PasswordHash: pwHash,
		Role:         domain.RoleStoreOwner,
	}
	require.NoError(t, journeyDB.Create(adminUser).Error)

	skuBlackM := "SKU-POL-M-NEG"
	skuWhiteL := "SKU-POL-L-BLA"
	sizeM, sizeL := "M", "L"
	colorBlack, colorWhite := "Negro", "Blanco"
	category := "Poleras"
	product := &domain.Product{
		StoreID:   storeID,
		Name:      "Polera Kallpa Oversize",
		Category:  &category,
		BasePrice: decimal.NewFromInt(80),
		Status:    "active",
		Variants: []domain.ProductVariant{
			{
				SKU:             &skuBlackM,
				Size:            &sizeM,
				Color:           &colorBlack,
				StockQuantity:   4, // Buying 2 leaves 2 (< 5 -> low_stock_count = 1)
				AdditionalPrice: decimal.NewFromInt(0),
			},
			{
				SKU:             &skuWhiteL,
				Size:            &sizeL,
				Color:           &colorWhite,
				StockQuantity:   12, // Healthy stock (>= 5)
				AdditionalPrice: decimal.NewFromInt(0),
			},
		},
	}
	require.NoError(t, journeyDB.Create(product).Error)

	eta := "30-45 min"
	sopocachiZone = &domain.DeliveryZone{
		StoreID:       storeID,
		Name:          "Sopocachi",
		Price:         decimal.NewFromInt(15),
		EstimatedTime: &eta,
		IsActive:      true,
	}
	require.NoError(t, journeyDB.Create(sopocachiZone).Error)

	// 4. Build full production router pointing at DeepSeek and Telegram test servers
	journeyCfg := &config.Config{
		JWTSecret:         "journey-jwt-secret",
		ServiceToken:      "journey-service-token",
		RateLimitRequests: 200,
		RateLimitWindow:   time.Minute,
		AIProvider:        "deepseek",
		AIAPIKey:          "test-deepseek-key",
		AIBaseURL:         deepseekServer.URL,
		AIModel:           "deepseek-chat",
		AITimeout:         10 * time.Second,
		TelegramBaseURL:   telegramServer.URL,
	}
	router := kallpahttp.NewRouter(journeyDB, journeyCfg)

	postTelegramUpdate := func(upd telegram.Update) {
		t.Helper()
		payload, marshalErr := json.Marshal(upd)
		require.NoError(t, marshalErr)
		req := httptest.NewRequest(http.MethodPost, "/v1/webhook/telegram/"+botToken, bytes.NewReader(payload))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code, "webhook body: %s", rec.Body.String())
	}

	// --- STEP A: /start command ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 1,
		Message: &telegram.Message{
			MessageID: 10,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana", Username: "ana_q"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "/start",
		},
	})

	tgMu.Lock()
	require.NotEmpty(t, tgCalls)
	assert.Contains(t, tgCalls[len(tgCalls)-1].Text, "Kallpa Sales AI v2")
	tgMu.Unlock()

	// --- STEP B: NLP Catalog inquiry ("Hola, ¿qué poleras tienen?") ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 2,
		Message: &telegram.Message{
			MessageID: 11,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana", Username: "ana_q"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "Hola, ¿qué poleras tienen?",
		},
	})

	llmMu.Lock()
	require.Len(t, llmRequests, 1)
	assert.Contains(t, llmRequests[0].Messages[1].Content, "Polera Kallpa Oversize")
	assert.Contains(t, llmRequests[0].Messages[1].Content, skuBlackM)
	assert.Contains(t, llmRequests[0].Messages[1].Content, "Sopocachi")
	llmMu.Unlock()

	// Verify Markdown 400 retry happened transparently (1 failed Markdown + 1 plain-text retry)
	tgMu.Lock()
	require.GreaterOrEqual(t, len(tgCalls), 3)
	assert.Equal(t, "Markdown", tgCalls[1].ParseMode)
	assert.Equal(t, "", tgCalls[2].ParseMode)
	tgMu.Unlock()

	// --- STEP C: Customer provides profile + orders 2 Poleras M Negro (<memoria> + <crear_pedido> + <qr/>) ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 3,
		Message: &telegram.Message{
			MessageID: 12,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana", Username: "ana_q"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "Soy Ana Quispe, cel 77712345, correo ana@kallpa.bo, vivo en Av. Arce 2140. Quiero 2 poleras talla M negro",
		},
	})

	// Verify stock deducted via FindBestMatchVariant despite hallucinated SKU (4 - 2 = 2)
	var blackVariant domain.ProductVariant
	require.NoError(t, journeyDB.First(&blackVariant, product.Variants[0].ID).Error)
	assert.Equal(t, 2, blackVariant.StockQuantity)

	// Verify QR photo was sent via sendPhoto and internal XML tags were stripped from user message
	tgMu.Lock()
	var sawQRPhoto bool
	for _, call := range tgCalls {
		if call.Endpoint == "sendMessage" {
			assert.NotContains(t, call.Text, "<memoria>")
			assert.NotContains(t, call.Text, "<crear_pedido>")
			assert.NotContains(t, call.Text, "<qr")
		}
		if call.Endpoint == "sendPhoto" && call.Photo == storeQRURL {
			sawQRPhoto = true
		}
	}
	tgMu.Unlock()
	assert.True(t, sawQRPhoto, "expected store QR photo to be sent via Telegram sendPhoto")

	// --- STEP D: Customer chooses delivery zone Sopocachi (<asignar_zona> + <qr/>) ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 4,
		Message: &telegram.Message{
			MessageID: 13,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana", Username: "ana_q"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "Envíenlo a Sopocachi por favor",
		},
	})

	// Verify Turn 3 prompt included prior conversation history and captured customer profile
	llmMu.Lock()
	require.Len(t, llmRequests, 3)
	assert.GreaterOrEqual(t, len(llmRequests[2].Messages), 6, "expected system + context + 4 history messages + user message")
	assert.Contains(t, llmRequests[2].Messages[1].Content, "Ana Quispe")
	assert.Contains(t, llmRequests[2].Messages[1].Content, "Av. Arce 2140")
	llmMu.Unlock()

	var openOrder domain.Order
	require.NoError(t, journeyDB.Where("store_id = ?", storeID).First(&openOrder).Error)
	assert.Equal(t, domain.OrderStatusPendingPayment, openOrder.Status)
	require.NotNil(t, openOrder.DeliveryZoneID)
	assert.Equal(t, sopocachiZone.ID, *openOrder.DeliveryZoneID)
	require.NotNil(t, openOrder.ShippingAddress)
	assert.Equal(t, "Av. Arce 2140", *openOrder.ShippingAddress)
	assert.True(t, openOrder.Total.Equal(decimal.NewFromInt(175)), "expected 160 subtotal + 15 delivery = 175, got %s", openOrder.Total)

	// --- STEP E: Customer uploads photo payment receipt ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 5,
		Message: &telegram.Message{
			MessageID: 14,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana", Username: "ana_q"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Photo: []telegram.PhotoSize{
				{FileID: "thumb_1", Width: 90, Height: 90, FileSize: 1200},
				{FileID: "full_receipt_42", Width: 1080, Height: 1920, FileSize: 98000},
			},
		},
	})

	// Verify order is now paid with payment_proof_url, owner received Telegram alert, and buyer received confirmation
	var paidOrder domain.Order
	require.NoError(t, journeyDB.First(&paidOrder, openOrder.ID).Error)
	assert.Equal(t, domain.OrderStatusPaid, paidOrder.Status)
	require.NotNil(t, paidOrder.PaymentProofURL)
	assert.Contains(t, *paidOrder.PaymentProofURL, "receipts/full_receipt_42.jpg")

	tgMu.Lock()
	var ownerAlerted, buyerConfirmed bool
	for _, call := range tgCalls {
		if call.Endpoint == "sendMessage" && call.ChatID == ownerTelegramID && strings.Contains(call.Text, "NUEVA VENTA CONFIRMADA") {
			ownerAlerted = true
			assert.Contains(t, call.Text, "Ana Quispe")
			assert.Contains(t, call.Text, "175")
		}
		if call.Endpoint == "sendMessage" && call.ChatID == buyerChatID && strings.Contains(call.Text, "¡Pago verificado!") {
			buyerConfirmed = true
		}
	}
	tgMu.Unlock()
	assert.True(t, ownerAlerted, "expected owner to receive Telegram sale alert")
	assert.True(t, buyerConfirmed, "expected buyer to receive payment confirmation message")

	// --- STEP F: Verify Admin REST APIs via JWT login ---
	loginPayload, _ := json.Marshal(map[string]string{
		"email":    "owner@kallpa.bo",
		"password": "owner-secret",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/v1/auth/login", bytes.NewReader(loginPayload))
	loginReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	require.Equal(t, http.StatusOK, loginRec.Code)

	var tokens map[string]string
	require.NoError(t, json.Unmarshal(loginRec.Body.Bytes(), &tokens))
	accessToken := tokens["access_token"]
	require.NotEmpty(t, accessToken)

	// F1. GET /v1/dashboard/metrics
	metricsReq := httptest.NewRequest(http.MethodGet, "/v1/dashboard/metrics", nil)
	metricsReq.Header.Set("Authorization", "Bearer "+accessToken)
	metricsRec := httptest.NewRecorder()
	router.ServeHTTP(metricsRec, metricsReq)
	require.Equal(t, http.StatusOK, metricsRec.Code)

	var metrics dashboard.MetricsResponse
	require.NoError(t, json.Unmarshal(metricsRec.Body.Bytes(), &metrics))
	assert.True(t, metrics.TotalIncome.Equal(decimal.NewFromInt(175)))
	assert.True(t, metrics.SalesToday.Equal(decimal.NewFromInt(175)))
	assert.Equal(t, int64(1), metrics.PendingOrders)
	assert.Equal(t, int64(1), metrics.LowStockCount)

	// F2. GET /v1/orders (Items and Customer.TelegramIdentity preloaded)
	ordersReq := httptest.NewRequest(http.MethodGet, "/v1/orders", nil)
	ordersReq.Header.Set("Authorization", "Bearer "+accessToken)
	ordersRec := httptest.NewRecorder()
	router.ServeHTTP(ordersRec, ordersReq)
	require.Equal(t, http.StatusOK, ordersRec.Code)

	var listedOrders []domain.Order
	require.NoError(t, json.Unmarshal(ordersRec.Body.Bytes(), &listedOrders))
	require.Len(t, listedOrders, 1)
	assert.Len(t, listedOrders[0].Items, 1)
	require.NotNil(t, listedOrders[0].Customer)
	require.NotNil(t, listedOrders[0].Customer.TelegramIdentity)
	require.NotNil(t, listedOrders[0].Customer.TelegramIdentity.Username)
	assert.Equal(t, "ana_q", *listedOrders[0].Customer.TelegramIdentity.Username)

	// F3. GET /v1/customers?filter_status=customer & PATCH /v1/customers/:id
	custsReq := httptest.NewRequest(http.MethodGet, "/v1/customers?filter_status=customer", nil)
	custsReq.Header.Set("Authorization", "Bearer "+accessToken)
	custsRec := httptest.NewRecorder()
	router.ServeHTTP(custsRec, custsReq)
	require.Equal(t, http.StatusOK, custsRec.Code)

	var listedCustomers []domain.Customer
	require.NoError(t, json.Unmarshal(custsRec.Body.Bytes(), &listedCustomers))
	require.Len(t, listedCustomers, 1)
	assert.Equal(t, "active", listedCustomers[0].Status)
	assert.True(t, listedCustomers[0].LTV.Equal(decimal.NewFromInt(175)))
	require.NotNil(t, listedCustomers[0].FullName)
	assert.Equal(t, "Ana Quispe", *listedCustomers[0].FullName)

	newAddr := "Av. Arce #2140, Edif. Illimani Piso 4"
	patchBody, _ := json.Marshal(customers.CustomerProfileUpdateRequest{Address: &newAddr})
	patchReq := httptest.NewRequest(
		http.MethodPatch,
		"/v1/customers/"+strconv.FormatInt(listedCustomers[0].ID, 10),
		bytes.NewReader(patchBody),
	)
	patchReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	patchReq.Header.Set("Authorization", "Bearer "+accessToken)
	patchRec := httptest.NewRecorder()
	router.ServeHTTP(patchRec, patchReq)
	require.Equal(t, http.StatusOK, patchRec.Code)

	// F4. GET /v1/notifications?unread=true
	notifsReq := httptest.NewRequest(http.MethodGet, "/v1/notifications?unread=true", nil)
	notifsReq.Header.Set("Authorization", "Bearer "+accessToken)
	notifsRec := httptest.NewRecorder()
	router.ServeHTTP(notifsRec, notifsReq)
	require.Equal(t, http.StatusOK, notifsRec.Code)

	var unreadNotifs []domain.Notification
	require.NoError(t, json.Unmarshal(notifsRec.Body.Bytes(), &unreadNotifs))
	require.Len(t, unreadNotifs, 1)
	assert.Equal(t, domain.NotificationTypeSale, unreadNotifs[0].Type)
	require.NotNil(t, unreadNotifs[0].OrderID)
	assert.Equal(t, paidOrder.ID, *unreadNotifs[0].OrderID)

	// F5. Direct paid -> shipped transition via PATCH /v1/orders/:id/status
	shipReq := httptest.NewRequest(
		http.MethodPatch,
		"/v1/orders/"+strconv.FormatInt(paidOrder.ID, 10)+"/status",
		bytes.NewReader([]byte(`{"status":"shipped"}`)),
	)
	shipReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	shipReq.Header.Set("Authorization", "Bearer "+accessToken)
	shipRec := httptest.NewRecorder()
	router.ServeHTTP(shipRec, shipReq)
	require.Equal(t, http.StatusOK, shipRec.Code)

	// F6. Admin inventory creation (POST /v1/products) & exact stock conciliation (PATCH /v1/variants/:id/stock)
	createProdReq := httptest.NewRequest(
		http.MethodPost,
		"/v1/products",
		bytes.NewReader([]byte(`{"name":"Gorro Andino","base_price":45,"variants":[{"sku":"GOR-UN-1","size":"Única","color":"Rojo","stock_quantity":6}]}`)),
	)
	createProdReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	createProdReq.Header.Set("Authorization", "Bearer "+accessToken)
	createProdRec := httptest.NewRecorder()
	router.ServeHTTP(createProdRec, createProdReq)
	require.Equal(t, http.StatusCreated, createProdRec.Code)

	var createdProd domain.Product
	require.NoError(t, json.Unmarshal(createProdRec.Body.Bytes(), &createdProd))
	require.Len(t, createdProd.Variants, 1)

	setStockReq := httptest.NewRequest(
		http.MethodPatch,
		"/v1/variants/"+strconv.FormatInt(createdProd.Variants[0].ID, 10)+"/stock",
		bytes.NewReader([]byte(`{"stock_quantity":0}`)),
	)
	setStockReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	setStockReq.Header.Set("Authorization", "Bearer "+accessToken)
	setStockRec := httptest.NewRecorder()
	router.ServeHTTP(setStockRec, setStockReq)
	require.Equal(t, http.StatusOK, setStockRec.Code)

	// F7. Store settings update via PATCH /v1/stores/:id
	updateStoreReq := httptest.NewRequest(
		http.MethodPatch,
		"/v1/stores/"+strconv.FormatInt(storeID, 10),
		bytes.NewReader([]byte(`{"qr_image_url":"https://cdn.kallpa.bo/qr/store-1-v2.png"}`)),
	)
	updateStoreReq.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	updateStoreReq.Header.Set("Authorization", "Bearer "+accessToken)
	updateStoreRec := httptest.NewRecorder()
	router.ServeHTTP(updateStoreRec, updateStoreReq)
	require.Equal(t, http.StatusOK, updateStoreRec.Code)

	// --- STEP G: /reset command deactivates active session, second /reset reports no active session ---
	postTelegramUpdate(telegram.Update{
		UpdateID: 6,
		Message: &telegram.Message{
			MessageID: 15,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "/reset",
		},
	})

	var activeSessions int64
	journeyDB.Model(&domain.ChatSession{}).Where("store_id = ? AND is_active = ?", storeID, true).Count(&activeSessions)
	assert.Equal(t, int64(0), activeSessions)

	postTelegramUpdate(telegram.Update{
		UpdateID: 7,
		Message: &telegram.Message{
			MessageID: 16,
			From:      &telegram.User{ID: buyerTelegramID, FirstName: "Ana"},
			Chat:      &telegram.Chat{ID: buyerChatID},
			Text:      "/reset",
		},
	})

	tgMu.Lock()
	require.GreaterOrEqual(t, len(tgCalls), 2)
	assert.Contains(t, tgCalls[len(tgCalls)-2].Text, "Sesión reiniciada")
	assert.Equal(t, "No tienes una sesión activa para reiniciar.", tgCalls[len(tgCalls)-1].Text)
	tgMu.Unlock()
}
