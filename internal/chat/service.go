package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/shipping"
)

// MessageRequest is the incoming conversational payload.
type MessageRequest struct {
	StoreID        int64  `json:"store_id" validate:"required"`
	ChatID         string `json:"chat_id" validate:"required"`
	TelegramUserID int64  `json:"telegram_user_id" validate:"required"`
	UserName       string `json:"user_name" validate:"required"`
	Message        string `json:"message" validate:"required"`
}

// MessageResponse is the outbound conversational payload.
type MessageResponse struct {
	Reply                string  `json:"reply"`
	Intent               string  `json:"intent"`
	OrderID              *int64  `json:"order_id,omitempty"`
	RequiresConfirmation bool    `json:"requires_confirmation"`
	QRURL                *string `json:"qr_url,omitempty"`
}

// CatalogSearcher defines the inventory capabilities required by conversational orchestration.
type CatalogSearcher interface {
	SearchProductsForAssistant(ctx context.Context, storeID int64, message string) ([]domain.Product, error)
	ResolveVariantForOrder(ctx context.Context, storeID int64, params inventory.VariantMatchParams) (*domain.ProductVariant, error)
}

// ZoneCoordinator defines the shipping zone capabilities required by conversational orchestration.
type ZoneCoordinator interface {
	ListStoreZones(ctx context.Context, storeID int64) ([]domain.DeliveryZone, error)
	AssignZoneToOrder(ctx context.Context, storeID, orderID, zoneID int64) error
}

// StoreReader defines the store metadata lookup required to parameterize prompts and payment QRs per tenant.
type StoreReader interface {
	GetStoreInfo(ctx context.Context, storeID int64) (*domain.Store, error)
}

// Service defines business operations for conversational flow.
type Service interface {
	ProcessMessage(ctx context.Context, req *MessageRequest) (*MessageResponse, error)
	ResetSession(ctx context.Context, storeID, telegramUserID int64) (bool, error)
}

// ServiceOption configures optional collaborators on the chat Service.
type ServiceOption func(*service)

// WithInventoryService wires catalog search and variant resolution into the chat orchestrator.
func WithInventoryService(inv CatalogSearcher) ServiceOption {
	return func(s *service) {
		s.inventorySvc = inv
	}
}

// WithShippingService wires delivery zone listing and order shipping assignment into the chat orchestrator.
func WithShippingService(ship ZoneCoordinator) ServiceOption {
	return func(s *service) {
		s.shippingSvc = ship
	}
}

// WithStoreService wires multi-tenant store metadata (name, currency, QR URL, custom prompt) into the chat orchestrator.
func WithStoreService(stores StoreReader) ServiceOption {
	return func(s *service) {
		s.storeSvc = stores
	}
}

type service struct {
	repo         Repository
	customerSvc  customers.CustomerService
	aiProvider   ai.Provider
	salesSvc     sales.SalesService
	inventorySvc CatalogSearcher
	shippingSvc  ZoneCoordinator
	storeSvc     StoreReader
}

// NewService creates a new conversational orchestration Service.
func NewService(
	repo Repository,
	customerSvc customers.CustomerService,
	aiProvider ai.Provider,
	salesSvc sales.SalesService,
	opts ...ServiceOption,
) Service {
	svc := &service{
		repo:        repo,
		customerSvc: customerSvc,
		aiProvider:  aiProvider,
		salesSvc:    salesSvc,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(svc)
		}
	}
	return svc
}

// ProcessMessage orchestrates customer upsert, session/history hydration, LLM prompt execution, memory updates, order creation, and zone assignment.
func (s *service) ProcessMessage(ctx context.Context, req *MessageRequest) (*MessageResponse, error) {
	// 1. Idempotently get/create customer from Telegram identity
	customer, err := s.customerSvc.UpsertCustomerFromTelegram(ctx, req.StoreID, req.TelegramUserID, req.UserName)
	if err != nil {
		return nil, err
	}

	// 2. Fetch or initialize active ChatSession with CurrentFlow = "GENERAL"
	session, err := s.repo.GetActiveSession(ctx, req.StoreID, customer.ID)
	if err != nil {
		return nil, err
	}
	if session == nil {
		flow := DefaultChatFlow
		session = &domain.ChatSession{
			StoreID:     req.StoreID,
			CustomerID:  customer.ID,
			CurrentFlow: &flow,
			IsActive:    true,
		}
	} else if session.CurrentFlow == nil || strings.TrimSpace(*session.CurrentFlow) == "" {
		flow := DefaultChatFlow
		session.CurrentFlow = &flow
	}

	// 3. Hydrate session context, recent history (last 6 turns), store metadata, catalog, and delivery zones
	contextData := make(map[string]any)
	if len(session.ContextData) > 0 {
		_ = json.Unmarshal(session.ContextData, &contextData)
	}

	var history []ai.ChatMessage
	if session.ID > 0 {
		logs, histErr := s.repo.ListRecentLogs(ctx, session.ID, DefaultHistoryLimit)
		if histErr != nil {
			slog.Warn("failed to fetch recent AI logs for session", "session_id", session.ID, "error", histErr)
		} else {
			history = BuildChatHistoryFromLogs(logs)
		}
	}

	var (
		storeName          string
		storeCurrency      string
		storeQRURL         string
		customSystemPrompt string
	)
	if s.storeSvc != nil {
		store, storeErr := s.storeSvc.GetStoreInfo(ctx, req.StoreID)
		if storeErr == nil && store != nil {
			storeName = store.Name
			storeCurrency = store.Currency
			if store.QRImageURL != nil {
				storeQRURL = strings.TrimSpace(*store.QRImageURL)
			}
			customSystemPrompt = extractCustomSystemPrompt(store.Settings)
		}
	}

	var catalogContext string
	if s.inventorySvc != nil {
		products, invErr := s.inventorySvc.SearchProductsForAssistant(ctx, req.StoreID, req.Message)
		if invErr != nil {
			slog.Warn("failed to search catalog for assistant", "store_id", req.StoreID, "error", invErr)
		} else {
			catalogContext = FormatCatalogForLLM(products)
		}
	}

	var deliveryContext string
	if s.shippingSvc != nil {
		zones, shipErr := s.shippingSvc.ListStoreZones(ctx, req.StoreID)
		if shipErr != nil {
			slog.Warn("failed to list delivery zones for assistant", "store_id", req.StoreID, "error", shipErr)
		} else {
			deliveryContext = FormatDeliveryZonesForLLM(zones)
		}
	}

	customerName := req.UserName
	if customer.FullName != nil && strings.TrimSpace(*customer.FullName) != "" {
		customerName = strings.TrimSpace(*customer.FullName)
	}

	// 4. Invoke AI Provider with full conversational context
	promptInput := &ai.PromptInput{
		StoreID:               req.StoreID,
		StoreName:             storeName,
		Currency:              storeCurrency,
		CustomSystemPrompt:    customSystemPrompt,
		CustomerID:            customer.ID,
		CustomerName:          customerName,
		CustomerStatus:        customer.Status,
		CustomerPhone:         derefString(customer.Phone),
		CustomerEmail:         derefString(customer.Email),
		CustomerAddress:       derefString(customer.Address),
		SessionContext:        contextData,
		ProductCatalogContext: catalogContext,
		DeliveryZonesContext:  deliveryContext,
		History:               history,
		UserMessage:           req.Message,
	}

	aiResult, err := s.aiProvider.ProcessPrompt(ctx, promptInput)
	if err != nil {
		return nil, err
	}

	// 5. Apply <memoria> updates: split known customer fields vs arbitrary session context keys
	if len(aiResult.MemoryUpdates) > 0 {
		profileUpdate, extraContext := splitMemoryUpdates(aiResult.MemoryUpdates)
		if !profileUpdate.IsEmpty() {
			updatedCustomer, updErr := s.customerSvc.UpdateProfile(ctx, req.StoreID, customer.ID, profileUpdate)
			if updErr != nil {
				slog.Warn("failed to persist customer profile update from memory tag", "customer_id", customer.ID, "error", updErr)
			} else if updatedCustomer != nil {
				customer = updatedCustomer
			}
		}

		if len(extraContext) > 0 {
			for k, v := range extraContext {
				contextData[k] = v
			}
			if encoded, marshalErr := json.Marshal(contextData); marshalErr == nil {
				session.ContextData = domain.JSON(encoded)
			}
		}
	}

	// 6. Process <crear_pedido> and <qr>
	finalReply := aiResult.Reply
	intent := strings.TrimSpace(aiResult.Intent)
	if intent == "" {
		intent = "unknown"
	}

	var (
		requiresConfirmation bool
		activeOrder          *domain.Order
		orderID              *int64
		qrURL                *string
	)
	currencyLabel := formatPriceCurrency(storeCurrency)

	if intent == "add_to_cart" {
		requiresConfirmation = true
	}

	if len(aiResult.OrderItems) > 0 {
		createdOrder, orderMsg, failed := s.createOrderFromRequestedItems(ctx, req.StoreID, customer.ID, aiResult.OrderItems, currencyLabel)
		finalReply += orderMsg
		if failed {
			intent = "order_failed"
		} else if createdOrder != nil {
			intent = "confirm_order"
			activeOrder = createdOrder
			orderID = &createdOrder.ID
			if storeQRURL != "" {
				qrCopy := storeQRURL
				qrURL = &qrCopy
			} else {
				finalReply += "\n\n(Solicita el QR de pago al vendedor)"
			}
		}
	} else if intent == "confirm_order" {
		slog.Warn("AI returned confirm_order intent without order items; skipping order creation", "store_id", req.StoreID, "customer_id", customer.ID)
	}

	if aiResult.RequestStaticQR && qrURL == nil && intent != "order_failed" {
		if storeQRURL != "" {
			qrCopy := storeQRURL
			qrURL = &qrCopy
		} else {
			finalReply += "\n\n(Solicita el QR de pago al vendedor)"
		}
	}

	// 7. Process <asignar_zona> against the newly created or latest open (draft / pending_payment) order
	if aiResult.AssignZoneID != nil {
		updatedOrder, zoneMsg := s.assignDeliveryZone(ctx, req.StoreID, customer.ID, *aiResult.AssignZoneID, activeOrder, currencyLabel)
		finalReply += zoneMsg
		if updatedOrder != nil {
			if orderID == nil {
				idCopy := updatedOrder.ID
				orderID = &idCopy
			}
			if intent == "unknown" {
				intent = "assign_shipping"
			}
		}
	}

	// 8. Persist updated ChatSession and record AI interaction audit log with RawResponse
	session.CurrentStep = &intent
	if err := s.repo.UpsertSession(ctx, session); err != nil {
		return nil, err
	}

	rawResponse := aiResult.RawResponse
	if strings.TrimSpace(rawResponse) == "" {
		rawResponse = aiResult.Reply
	}

	aiLog := &domain.AiLog{
		StoreID:        &req.StoreID,
		ChatSessionID:  &session.ID,
		InputTokens:    &aiResult.InputTokens,
		OutputTokens:   &aiResult.OutputTokens,
		ModelUsed:      &aiResult.ModelUsed,
		UserMessage:    &req.Message,
		AiResponse:     &rawResponse,
		SentimentScore: &aiResult.Score,
	}
	if err := s.repo.CreateLog(ctx, aiLog); err != nil {
		slog.Error("failed to create AI log", "error", err)
	}

	return &MessageResponse{
		Reply:                finalReply,
		Intent:               intent,
		OrderID:              orderID,
		RequiresConfirmation: requiresConfirmation,
		QRURL:                qrURL,
	}, nil
}

// ResetSession deactivates all active chat sessions for a Telegram customer in the store.
// Returns (true, nil) if an active session existed and was deactivated, or (false, nil) if none existed.
func (s *service) ResetSession(ctx context.Context, storeID, telegramUserID int64) (bool, error) {
	customer, err := s.customerSvc.FindByTelegramID(ctx, storeID, telegramUserID)
	if err != nil {
		return false, err
	}
	if customer == nil {
		return false, nil
	}

	session, err := s.repo.GetActiveSession(ctx, storeID, customer.ID)
	if err != nil {
		return false, err
	}
	if session == nil {
		return false, nil
	}

	if err := s.repo.DeactivateActiveSessions(ctx, storeID, customer.ID); err != nil {
		return false, err
	}

	return true, nil
}

//nolint:misspell // Spanish user-facing messages
func (s *service) createOrderFromRequestedItems(
	ctx context.Context,
	storeID, customerID int64,
	requested []ai.RequestedOrderItem,
	currencyLabel string,
) (createdOrder *domain.Order, messageSuffix string, failed bool) {
	if s.inventorySvc == nil {
		return nil, "\n\n(Error técnico al consultar el inventario para tu pedido)", true
	}

	orderItems := make([]domain.OrderItem, 0, len(requested))
	for _, reqItem := range requested {
		qty := reqItem.Quantity
		if qty <= 0 {
			qty = 1
		}

		variant, err := s.inventorySvc.ResolveVariantForOrder(ctx, storeID, inventory.VariantMatchParams{
			SKU:         reqItem.SKU,
			ProductName: reqItem.ProductName,
			Color:       reqItem.Color,
			Size:        reqItem.Size,
		})
		if err != nil {
			slog.Warn("failed resolving variant for conversational order", "store_id", storeID, "error", err)
			return nil, "\n\n(Error técnico al generar el pedido, por favor intenta de nuevo)", true
		}
		if variant == nil {
			return nil, fmt.Sprintf(
				"\n\n⚠️ No pudimos procesar tu pedido: producto o variante no encontrada (%s).",
				describeRequestedItem(reqItem),
			), true
		}

		variantID := variant.ID
		orderItems = append(orderItems, domain.OrderItem{
			ProductVariantID: &variantID,
			Quantity:         qty,
		})
	}

	orderReq := &domain.Order{
		CustomerID: customerID,
		Status:     domain.OrderStatusPendingPayment,
		Items:      orderItems,
	}

	order, err := s.salesSvc.CreateOrder(ctx, storeID, orderReq)
	if err != nil {
		if errors.Is(err, inventory.ErrInsufficientStock) {
			return nil, "\n\n⚠️ No pudimos procesar tu pedido: stock insuficiente para la cantidad solicitada.", true
		}
		slog.Warn("failed creating order from conversational flow", "store_id", storeID, "error", err)
		return nil, "\n\n(Error técnico al generar el pedido, por favor intenta de nuevo)", true
	}

	return order, fmt.Sprintf(
		"\n\n✅ ¡Pedido #%d creado con éxito!\nTotal a Pagar: %s %s",
		order.ID,
		order.Total.String(),
		currencyLabel,
	), false
}

//nolint:gocritic,misspell // Spanish user-facing messages
func (s *service) assignDeliveryZone(
	ctx context.Context,
	storeID, customerID, zoneID int64,
	currentOrder *domain.Order,
	currencyLabel string,
) (*domain.Order, string) {
	if s.shippingSvc == nil {
		return nil, "\n\n(Error al calcular envío)"
	}

	targetOrder := currentOrder
	if targetOrder == nil {
		var err error
		targetOrder, err = s.salesSvc.GetLatestOpenOrderByCustomer(ctx, storeID, customerID)
		if err != nil {
			slog.Warn("failed finding latest open order for shipping assignment", "customer_id", customerID, "error", err)
			return nil, "\n\n(Error al calcular envío)"
		}
	}

	if targetOrder == nil {
		return nil, "\n\n⚠️ No encontré un pedido activo para asignarle envío."
	}

	if err := s.shippingSvc.AssignZoneToOrder(ctx, storeID, targetOrder.ID, zoneID); err != nil {
		if errors.Is(err, shipping.ErrZoneNotFound) {
			return nil, "\n\n⚠️ La zona de envío seleccionada no es válida."
		}
		slog.Warn("failed assigning delivery zone to order", "order_id", targetOrder.ID, "zone_id", zoneID, "error", err)
		return nil, "\n\n(Error al calcular envío)"
	}

	updatedOrder, err := s.salesSvc.GetOrder(ctx, storeID, targetOrder.ID)
	if err == nil && updatedOrder != nil {
		targetOrder = updatedOrder
	}

	return targetOrder, fmt.Sprintf(
		"\n\n🚚 Envío actualizado. Nuevo Total: %s %s",
		targetOrder.Total.String(),
		currencyLabel,
	)
}

//nolint:gocritic,misspell // Spanish field aliases such as "direccion" and "telefono"
func splitMemoryUpdates(updates map[string]any) (customers.ProfileUpdate, map[string]any) {
	var profile customers.ProfileUpdate
	extra := make(map[string]any)

	for rawKey, rawVal := range updates {
		normKey := inventory.FoldAccents(strings.ToLower(strings.TrimSpace(rawKey)))
		switch normKey {
		case "full_name", "nombre", "nombre_completo":
			if val, ok := memoryValueToString(rawVal); ok {
				profile.FullName = &val
			}
		case "phone", "telefono", "celular":
			if val, ok := memoryValueToString(rawVal); ok {
				profile.Phone = &val
			}
		case "email", "correo":
			if val, ok := memoryValueToString(rawVal); ok {
				profile.Email = &val
			}
		case "address", "direccion":
			if val, ok := memoryValueToString(rawVal); ok {
				profile.Address = &val
			}
		default:
			if trimmedKey := strings.TrimSpace(rawKey); trimmedKey != "" {
				extra[trimmedKey] = rawVal
			}
		}
	}

	return profile, extra
}

func memoryValueToString(v any) (string, bool) {
	switch typed := v.(type) {
	case string:
		trimmed := strings.TrimSpace(typed)
		return trimmed, trimmed != ""
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return "", false
		}
		if typed == math.Trunc(typed) {
			return strconv.FormatInt(int64(typed), 10), true
		}
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	case json.Number:
		trimmed := strings.TrimSpace(typed.String())
		return trimmed, trimmed != ""
	default:
		return "", false
	}
}

func extractCustomSystemPrompt(settings domain.JSON) string {
	if len(settings) == 0 {
		return ""
	}
	var parsed map[string]any
	if err := json.Unmarshal(settings, &parsed); err != nil {
		return ""
	}
	if prompt, ok := parsed["system_prompt"].(string); ok {
		return strings.TrimSpace(prompt)
	}
	return ""
}

func derefString(ptr *string) string {
	if ptr == nil {
		return ""
	}
	return strings.TrimSpace(*ptr)
}

func formatPriceCurrency(currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == "BOB" {
		return "Bs."
	}
	return code
}

//nolint:misspell // Spanish user-facing messages
func describeRequestedItem(item ai.RequestedOrderItem) string {
	var parts []string
	if name := strings.TrimSpace(item.ProductName); name != "" {
		parts = append(parts, name)
	}
	if color := strings.TrimSpace(item.Color); color != "" {
		parts = append(parts, color)
	}
	if size := strings.TrimSpace(item.Size); size != "" {
		parts = append(parts, "Talla "+size)
	}
	if len(parts) > 0 {
		return strings.Join(parts, " / ")
	}
	if sku := strings.TrimSpace(item.SKU); sku != "" {
		return "SKU " + sku
	}
	return "producto desconocido"
}
