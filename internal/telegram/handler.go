package telegram

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
)

// HeaderTelegramSecretToken is the official Telegram header sent when setWebhook specifies secret_token.
const HeaderTelegramSecretToken = "X-Telegram-Bot-Api-Secret-Token" //nolint:gosec // HTTP header name, not a credential

// HandlerOption configures optional behavior on the Telegram webhook Handler.
type HandlerOption func(*Handler)

// WithWebhookSecret configures validation of the X-Telegram-Bot-Api-Secret-Token header when non-empty.
func WithWebhookSecret(secret string) HandlerOption {
	return func(h *Handler) {
		h.webhookSecret = strings.TrimSpace(secret)
	}
}

// Handler groups Telegram webhook endpoints.
type Handler struct {
	service       Service
	webhookSecret string
}

// NewHandler creates a new Telegram webhook Handler.
func NewHandler(service Service, opts ...HandlerOption) *Handler {
	h := &Handler{service: service}
	for _, opt := range opts {
		if opt != nil {
			opt(h)
		}
	}
	return h
}

// HandleWebhook processes POST /v1/webhook/telegram/:token
func (h *Handler) HandleWebhook(c *echo.Context) error {
	if h.webhookSecret != "" {
		provided := strings.TrimSpace(c.Request().Header.Get(HeaderTelegramSecretToken))
		if !constantTimeSecretEquals(provided, h.webhookSecret) {
			return c.JSON(http.StatusUnauthorized, map[string]string{"message": "invalid webhook secret token"})
		}
	}

	token := c.Param("token")
	if token == "" {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "bot token required"})
	}

	var update Update
	if err := c.Bind(&update); err != nil {
		// Telegram expects a 200 OK even if we can't parse it, otherwise it retries indefinitely.
		return c.JSON(http.StatusOK, map[string]string{"message": "ignored"})
	}

	_ = h.service.ProcessWebhook(c.Request().Context(), token, &update)

	return c.JSON(http.StatusOK, map[string]string{"message": "ok"})
}

func constantTimeSecretEquals(provided, expected string) bool {
	if provided == "" || expected == "" {
		return false
	}
	providedHash := sha256.Sum256([]byte(provided))
	expectedHash := sha256.Sum256([]byte(expected))
	return subtle.ConstantTimeCompare(providedHash[:], expectedHash[:]) == 1
}

// RegisterHandlers mounts webhook endpoints.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.POST("/webhook/telegram/:token", h.HandleWebhook)
}
