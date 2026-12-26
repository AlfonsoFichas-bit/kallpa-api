package stores

import (
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/platform/http/httputil"
)

// StoreResponse represents the public REST representation of a Store without exposing plaintext BotToken.
type StoreResponse struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	Slug            string      `json:"slug"`
	HasBotToken     bool        `json:"has_bot_token"`
	BotTokenPreview *string     `json:"bot_token_preview,omitempty"`
	Currency        string      `json:"currency"`
	QRImageURL      *string     `json:"qr_image_url"`
	OwnerTelegramID *int64      `json:"owner_telegram_id"`
	Settings        domain.JSON `json:"settings"`
	IsActive        bool        `json:"is_active"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
}

// NewStoreResponse builds a sanitized StoreResponse, providing a masked preview only for store_owner and superadmin.
func NewStoreResponse(store *domain.Store, viewerRole domain.UserRole) StoreResponse {
	if store == nil {
		return StoreResponse{}
	}

	hasToken := store.BotToken != nil && strings.TrimSpace(*store.BotToken) != ""
	var preview *string
	if hasToken && (viewerRole == domain.RoleStoreOwner || viewerRole == domain.RoleSuperadmin) {
		masked := maskBotToken(*store.BotToken)
		preview = &masked
	}

	return StoreResponse{
		ID:              store.ID,
		Name:            store.Name,
		Slug:            store.Slug,
		HasBotToken:     hasToken,
		BotTokenPreview: preview,
		Currency:        store.Currency,
		QRImageURL:      store.QRImageURL,
		OwnerTelegramID: store.OwnerTelegramID,
		Settings:        store.Settings,
		IsActive:        store.IsActive,
		CreatedAt:       store.CreatedAt,
		UpdatedAt:       store.UpdatedAt,
	}
}

func maskBotToken(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) <= 6 {
		return "***"
	}
	return "***..." + trimmed[len(trimmed)-4:]
}

// UpdateStoreRequest holds optional configuration fields for PATCH /v1/stores/:id.
type UpdateStoreRequest struct {
	Name            *string        `json:"name,omitempty"`
	BotToken        *string        `json:"bot_token,omitempty"`
	Currency        *string        `json:"currency,omitempty" validate:"omitempty,len=3"`
	QRImageURL      *string        `json:"qr_image_url,omitempty"`
	OwnerTelegramID *int64         `json:"owner_telegram_id,omitempty"`
	Settings        map[string]any `json:"settings,omitempty"`
	IsActive        *bool          `json:"is_active,omitempty"`
}

// Handler groups store endpoints.
type Handler struct {
	service Service
}

// NewHandler creates a new store Handler.
func NewHandler(service Service) *Handler {
	return &Handler{service: service}
}

// GetStore handles GET /v1/stores/:id
func (h *Handler) GetStore(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil {
		return httputil.WriteError(c, domain.ErrUnauthorized, "error fetching store")
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid store id")
	if !ok {
		return err
	}

	// Security: users (except superadmin) can only query their own store
	if claims.Role != domain.RoleSuperadmin {
		if claims.StoreID == nil || *claims.StoreID != id {
			return httputil.WriteError(c, domain.NewForbidden("forbidden to access this store"), "error fetching store")
		}
	}

	store, err := h.service.GetStoreInfo(c.Request().Context(), id)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching store")
	}

	return c.JSON(http.StatusOK, NewStoreResponse(store, claims.Role))
}

// UpdateStore handles PATCH /v1/stores/:id
func (h *Handler) UpdateStore(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil {
		return httputil.WriteError(c, domain.ErrUnauthorized, "error updating store")
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid store id")
	if !ok {
		return err
	}

	// Only superadmin or the store_owner of this specific store can modify store settings
	switch claims.Role {
	case domain.RoleSuperadmin:
		// Allowed for any store
	case domain.RoleStoreOwner:
		if claims.StoreID == nil || *claims.StoreID != id {
			return httputil.WriteError(c, domain.NewForbidden("forbidden to modify this store"), "error updating store")
		}
	default:
		return httputil.WriteError(c, domain.NewForbidden("forbidden to modify store settings"), "error updating store")
	}

	var req UpdateStoreRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	updated, err := h.service.UpdateStore(c.Request().Context(), id, StoreUpdate(req))
	if err != nil {
		return httputil.WriteError(c, err, "error updating store")
	}

	return c.JSON(http.StatusOK, NewStoreResponse(updated, claims.Role))
}

// RegisterHandlers mounts store endpoints.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.GET("/stores/:id", h.GetStore)
	g.PATCH("/stores/:id", h.UpdateStore, auth.RequireRole(domain.RoleSuperadmin, domain.RoleStoreOwner))
}
