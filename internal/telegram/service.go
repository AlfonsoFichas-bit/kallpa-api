package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"kallpa-api/internal/chat"
	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/sales"
	"kallpa-api/internal/stores"
)

const (
	qrPhotoCaption      = "Escanea el QR para realizar tu pago"
	maxTrackedUpdateIDs = 4096
)

// Service defines operations for processing incoming Telegram webhooks.
type Service interface {
	ProcessWebhook(ctx context.Context, token string, update *Update) error
}

type updateDedupKey struct {
	botToken string
	updateID int
}

type service struct {
	client      Client
	storeSvc    stores.Service
	chatSvc     chat.Service
	salesSvc    sales.SalesService
	customerSvc customers.CustomerService

	dedupMu     sync.Mutex
	seenUpdates map[updateDedupKey]struct{}
	seenRing    []updateDedupKey
	ringHead    int
}

// NewService creates a new webhook service decoupled from chat.Repository and dynamic type assertions.
func NewService(
	client Client,
	storeSvc stores.Service,
	chatSvc chat.Service,
	salesSvc sales.SalesService,
	customerSvc customers.CustomerService,
) Service {
	return &service{
		client:      client,
		storeSvc:    storeSvc,
		chatSvc:     chatSvc,
		salesSvc:    salesSvc,
		customerSvc: customerSvc,
		seenUpdates: make(map[updateDedupKey]struct{}),
		seenRing:    make([]updateDedupKey, 0, 128),
	}
}

// ProcessWebhook interprets the telegram update and executes appropriate logic idempotently per (botToken, UpdateID).
func (s *service) ProcessWebhook(ctx context.Context, botToken string, update *Update) (retErr error) {
	if update == nil || update.Message == nil || update.Message.From == nil || update.Message.Chat == nil {
		return nil // Ignore non-message updates
	}

	if update.UpdateID > 0 {
		if !s.tryClaimUpdate(botToken, update.UpdateID) {
			slog.Info("Ignoring duplicate Telegram webhook update", "update_id", update.UpdateID)
			return nil
		}
		defer func() {
			if retErr != nil {
				s.releaseUpdate(botToken, update.UpdateID)
			}
		}()
	}

	// 1. Identify Store by Bot Token
	store, err := s.getStoreByToken(ctx, botToken)
	if err != nil {
		slog.Error("Webhook received for unknown token", "error", err)
		return err
	}
	if store == nil {
		return stores.ErrStoreNotFound
	}

	msg := update.Message
	text := strings.TrimSpace(msg.Text)
	chatID := msg.Chat.ID
	telegramUserID := msg.From.ID
	userName := msg.From.FirstName
	if userName == "" {
		userName = "Usuario"
	}

	if s.customerSvc != nil {
		if syncErr := s.customerSvc.SyncTelegramIdentity(ctx, telegramUserID, userName, msg.From.Username, msg.From.LanguageCode); syncErr != nil {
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
		hadActive, resetErr := s.chatSvc.ResetSession(ctx, store.ID, telegramUserID)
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

// getStoreByToken locates the active store matching bot_token via indexed lookup.
func (s *service) getStoreByToken(ctx context.Context, token string) (*domain.Store, error) {
	store, err := s.storeSvc.GetActiveByBotToken(ctx, token)
	if err != nil {
		if errors.Is(err, stores.ErrStoreNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return store, nil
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

func (s *service) tryClaimUpdate(botToken string, updateID int) bool {
	key := updateDedupKey{botToken: botToken, updateID: updateID}

	s.dedupMu.Lock()
	defer s.dedupMu.Unlock()

	if _, exists := s.seenUpdates[key]; exists {
		return false
	}

	if len(s.seenRing) < maxTrackedUpdateIDs {
		s.seenRing = append(s.seenRing, key)
	} else {
		evicted := s.seenRing[s.ringHead]
		delete(s.seenUpdates, evicted)
		s.seenRing[s.ringHead] = key
		s.ringHead = (s.ringHead + 1) % maxTrackedUpdateIDs
	}

	s.seenUpdates[key] = struct{}{}
	return true
}

func (s *service) releaseUpdate(botToken string, updateID int) {
	key := updateDedupKey{botToken: botToken, updateID: updateID}

	s.dedupMu.Lock()
	delete(s.seenUpdates, key)
	s.dedupMu.Unlock()
}
