package stores

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
)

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
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "unauthorized"})
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid store id"})
	}

	// Security: users (except superadmin) can only query their own store
	if claims.Role != domain.RoleSuperadmin {
		if claims.StoreID == nil || *claims.StoreID != id {
			return c.JSON(http.StatusForbidden, map[string]string{"message": "forbidden to access this store"})
		}
	}

	store, err := h.service.GetStoreInfo(c.Request().Context(), id)
	if err != nil {
		if errors.Is(err, ErrStoreNotFound) || err.Error() == "store not found" {
			return c.JSON(http.StatusNotFound, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error fetching store"})
	}

	return c.JSON(http.StatusOK, store)
}

// UpdateStore handles PATCH /v1/stores/:id
func (h *Handler) UpdateStore(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "unauthorized"})
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid store id"})
	}

	// Only superadmin or the store_owner of this specific store can modify store settings
	switch claims.Role {
	case domain.RoleSuperadmin:
		// Allowed for any store
	case domain.RoleStoreOwner:
		if claims.StoreID == nil || *claims.StoreID != id {
			return c.JSON(http.StatusForbidden, map[string]string{"message": "forbidden to modify this store"})
		}
	default:
		return c.JSON(http.StatusForbidden, map[string]string{"message": "forbidden to modify store settings"})
	}

	var req UpdateStoreRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid request"})
	}
	if c.Echo().Validator != nil {
		if err := c.Echo().Validator.Validate(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": "validation failed"})
		}
	}

	updated, err := h.service.UpdateStore(c.Request().Context(), id, StoreUpdate(req))
	if err != nil {
		if errors.Is(err, ErrStoreNotFound) || err.Error() == "store not found" {
			return c.JSON(http.StatusNotFound, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error updating store"})
	}

	return c.JSON(http.StatusOK, updated)
}

// RegisterHandlers mounts store endpoints.
func RegisterHandlers(g *echo.Group, h *Handler) {
	g.GET("/stores/:id", h.GetStore)
	g.PATCH("/stores/:id", h.UpdateStore)
}
