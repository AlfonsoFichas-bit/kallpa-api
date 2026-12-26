package shipping

import (
	"errors"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/platform/http/httputil"
)

// AssignZoneRequest is the payload to assign shipping to an order.
type AssignZoneRequest struct {
	ZoneID          int64   `json:"zone_id" validate:"required"`
	ShippingAddress *string `json:"shipping_address,omitempty"`
}

// CreateZoneRequest is the payload for a new zone.
type CreateZoneRequest struct {
	Name          string          `json:"name" validate:"required"`
	Price         decimal.Decimal `json:"price"`
	EstimatedTime *string         `json:"estimated_time,omitempty"`
}

// ShippingHandler groups HTTP endpoints for shipping.
type ShippingHandler struct {
	service ShippingService
}

// NewShippingHandler creates a new ShippingHandler.
func NewShippingHandler(service ShippingService) *ShippingHandler {
	return &ShippingHandler{service: service}
}

// ListZones handles GET /v1/delivery-zones
func (h *ShippingHandler) ListZones(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	zones, err := h.service.ListStoreZones(c.Request().Context(), storeID)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching zones")
	}

	return c.JSON(http.StatusOK, zones)
}

// AssignZone handles POST /v1/orders/:id/shipping
func (h *ShippingHandler) AssignZone(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	orderID, ok, err := httputil.ParseIDParam(c, "id", "invalid order id")
	if !ok {
		return err
	}

	var req AssignZoneRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	if err := h.service.AssignZoneToOrderWithAddress(c.Request().Context(), storeID, orderID, req.ZoneID, req.ShippingAddress); err != nil {
		if errors.Is(err, ErrZoneNotFound) {
			return c.JSON(http.StatusBadRequest, httputil.ErrorResponse{Message: err.Error()})
		}
		return httputil.WriteError(c, err, "error assigning zone")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "shipping assigned successfully"})
}

// CreateZone handles POST /v1/delivery-zones
func (h *ShippingHandler) CreateZone(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req CreateZoneRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}
	if req.Price.IsNegative() {
		return httputil.WriteError(c, domain.ErrValidation, "error creating delivery zone")
	}

	zone, err := h.service.CreateZone(
		c.Request().Context(),
		storeID,
		req.Name,
		req.Price,
		req.EstimatedTime,
	)
	if err != nil {
		return httputil.WriteError(c, err, "error creating delivery zone")
	}

	return c.JSON(http.StatusCreated, zone)
}

// DeleteZone handles DELETE /v1/delivery-zones/:id
func (h *ShippingHandler) DeleteZone(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid zone id")
	if !ok {
		return err
	}

	if err := h.service.DeleteZone(c.Request().Context(), storeID, id); err != nil {
		return httputil.WriteError(c, err, "error deleting delivery zone")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "delivery zone deleted successfully"})
}

// RegisterHandlers mounts shipping routes to the given group.
func RegisterHandlers(g *echo.Group, h *ShippingHandler) {
	adminOnly := auth.RequireRole(domain.RoleSuperadmin, domain.RoleStoreOwner)

	g.GET("/delivery-zones", h.ListZones)
	g.POST("/orders/:id/shipping", h.AssignZone)
	g.POST("/delivery-zones", h.CreateZone, adminOnly)
	g.DELETE("/delivery-zones/:id", h.DeleteZone, adminOnly)
}
