package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"kallpa-api/internal/chat"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/stores"
)

const qrPhotoCaption = "Escanea el QR para realizar tu pago"

// Service defines operations for processing incoming Telegram webhooks.
type Service interface {
	ProcessWebhook(ctx context.Context, token string, update *Update) error
}

type telegramIdentitySyncer interface {
	SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error
}

type service struct {
	client      Client
	storeSvc    stores.Service
	chatSvc     chat.Service
	salesSvc    sales.SalesService
	chatRepo    chat.Repository
	customerSvc customers.CustomerService
}

// NewService creates a new webhook service.
func NewService(
	client Client,
	storeSvc stores.Service,
	chatSvc chat.Service,
	salesSvc sales.SalesService,
	chatRepo chat.Repository,
	customerSvc customers.CustomerService,
) Service {
	return &service{
		client:      client,
		storeSvc:    storeSvc,
		chatSvc:     chatSvc,
		salesSvc:    salesSvc,
		chatRepo:    chatRepo,
		customerSvc: customerSvc,
	}
}

// ProcessWebhook interprets the telegram update and executes appropriate logic.
func (s *service) ProcessWebhook(ctx context.Context, botToken string, update *Update) error {
	if update.Message == nil || update.Message.From == nil || update.Message.Chat == nil {
		return nil // Ignore non-message updates
	}

	// 1. Identify Store by Bot Token
	store, err := s.getStoreByToken(ctx, botToken)
	if err != nil {
		slog.Error("Webhook received for unknown token", "error", err)
		return err
	}
	if store == nil {
		return fmt.Errorf("store not found for token")
	}

	msg := update.Message
	text := strings.TrimSpace(msg.Text)
	chatID := msg.Chat.ID
	telegramUserID := msg.From.ID
	userName := msg.From.FirstName
	if userName == "" {
		userName = "Usuario"
	}

	if syncer, ok := s.customerSvc.(telegramIdentitySyncer); ok {
		if syncErr := syncer.SyncTelegramIdentity(ctx, telegramUserID, userName, msg.From.Username, msg.From.LanguageCode); syncErr != nil {
			slog.Warn("Failed to sync Telegram identity metadata", "telegram_id", telegramUserID, "error", syncErr)
		}
	}

	// 2. Handle Commands
	cmdToken := extractBotCommand(text)
	if cmdToken == "/start" {
		reply := "¡Hola! Soy Kallpa Sales AI v2. ¿En qué puedo ayudarte?"
		_ = s.client.SendMessage(ctx, botToken, chatID, reply)
		return nil
	}

	if cmdToken == "/reset" {
		hadActive, resetErr := s.resetChatSession(ctx, store.ID, telegramUserID)
		var reply string
		switch {
		case resetErr != nil:
			reply = "Hubo un problema reiniciando el contexto." //nolint:misspell // "problema" is Spanish
		case !hadActive:
			reply = "No tienes una sesión activa para reiniciar."
		default:
			reply = "🔄 Sesión reiniciada. He olvidado nuestra conversación anterior. ¿En qué puedo ayudarte ahora?"
		}
		_ = s.client.SendMessage(ctx, botToken, chatID, reply)
		return nil
	}

	// 3. Handle Photos (Payment proofs)
	if len(msg.Photo) > 0 {
		return s.handlePhoto(ctx, store.ID, botToken, telegramUserID, chatID, msg.Photo)
	}

	// 4. Handle Standard Text (Chat Orchestration)
	if text != "" {
		req := &chat.MessageRequest{
			StoreID:        store.ID,
			ChatID:         strconv.FormatInt(chatID, 10),
			TelegramUserID: telegramUserID,
			UserName:       userName,
			Message:        text,
		}

		res, err := s.chatSvc.ProcessMessage(ctx, req)
		if err != nil {
			slog.Error("Failed to process message with AI", "error", err)
			_ = s.client.SendMessage(ctx, botToken, chatID, "Lo siento, estoy teniendo problemas técnicos en este momento.") //nolint:misspell // "problemas" is Spanish
			return err
		}

		if strings.TrimSpace(res.Reply) != "" {
			_ = s.client.SendMessage(ctx, botToken, chatID, res.Reply)
		}

		if res.QRURL != nil && strings.TrimSpace(*res.QRURL) != "" {
			qrURL := strings.TrimSpace(*res.QRURL)
			if err := s.client.SendPhoto(ctx, botToken, chatID, qrURL, qrPhotoCaption); err != nil {
				slog.Warn("Failed to send QR photo via Telegram, falling back to link",
					"store_id", store.ID,
					"qr_url", qrURL,
					"error", err,
				)
				_ = s.client.SendMessage(ctx, botToken, chatID, "No se pudo cargar la imagen del QR. Puedes verlo aquí: "+qrURL)
			}
		}

		return nil
	}

	return nil
}

func extractBotCommand(text string) string {
	if !strings.HasPrefix(text, "/") {
		return ""
	}
	firstWord := strings.Fields(text)[0]
	if idx := strings.IndexByte(firstWord, '@'); idx != -1 {
		firstWord = firstWord[:idx]
	}
	return strings.ToLower(firstWord)
}

// getStoreByToken locates the active store matching bot_token.
func (s *service) getStoreByToken(ctx context.Context, token string) (*domain.Store, error) {
	storesList, err := s.storeSvc.ListActiveStores(ctx)
	if err != nil {
		return nil, err
	}
	for i := range storesList {
		if storesList[i].BotToken != nil && *storesList[i].BotToken == token {
			return &storesList[i], nil
		}
	}
	return nil, nil
}

// resetChatSession deactivates all active chat sessions for a Telegram customer in the store.
// Returns (true, nil) if an active session existed and was deactivated, or (false, nil) if none existed.
func (s *service) resetChatSession(ctx context.Context, storeID, customerTelegramID int64) (bool, error) {
	customer, err := s.customerSvc.FindByTelegramID(ctx, storeID, customerTelegramID)
	if err != nil {
		return false, err
	}
	if customer == nil {
		return false, nil
	}

	session, err := s.chatRepo.GetActiveSession(ctx, storeID, customer.ID)
	if err != nil {
		return false, err
	}
	if session == nil {
		return false, nil
	}

	if err := s.chatRepo.DeactivateActiveSessions(ctx, storeID, customer.ID); err != nil {
		return false, err
	}

	return true, nil
}

func (s *service) handlePhoto(
	ctx context.Context,
	storeID int64,
	botToken string,
	customerTelegramID, chatID int64,
	photos []PhotoSize,
) error {
	// Get highest resolution photo (last in array)
	bestPhoto := photos[len(photos)-1]

	fileURL, err := s.client.GetFileURL(ctx, botToken, bestPhoto.FileID)
	if err != nil {
		slog.Error("Failed to get file URL", "error", err)
		_ = s.client.SendMessage(ctx, botToken, chatID, "No se pudo procesar la imagen.")
		return err
	}

	customer, err := s.customerSvc.FindByTelegramID(ctx, storeID, customerTelegramID)
	if err != nil {
		slog.Error("Failed to find customer by Telegram ID during receipt verification",
			"store_id", storeID,
			"telegram_id", customerTelegramID,
			"error", err,
		)
		_ = s.client.SendMessage(ctx, botToken, chatID, "Hubo un problema verificando tu cuenta.") //nolint:misspell // "problema" is Spanish
		return err
	}
	if customer == nil {
		_ = s.client.SendMessage(ctx, botToken, chatID, "No estás registrado en nuestra base de datos.")
		return nil
	}

	confirmedOrder, err := s.salesSvc.ConfirmPaymentProof(ctx, storeID, customer.ID, fileURL)
	if err != nil {
		if errors.Is(err, sales.ErrNoPendingOrder) {
			_ = s.client.SendMessage(ctx, botToken, chatID, "No tienes pedidos pendientes para verificar.")
			return nil
		}
		slog.Error("Failed to confirm payment proof for order",
			"store_id", storeID,
			"customer_id", customer.ID,
			"error", err,
		)
		_ = s.client.SendMessage(ctx, botToken, chatID, "Imagen recibida. Verificaremos tu comprobante pronto.")
		return err
	}

	reply := fmt.Sprintf(
		"✅ ¡Pago verificado! Tu pedido #%d está confirmado. Pronto gestionaremos el envío.",
		confirmedOrder.ID,
	)
	_ = s.client.SendMessage(ctx, botToken, chatID, reply)
	return nil
}
