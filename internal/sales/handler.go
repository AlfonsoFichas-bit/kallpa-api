package sales

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/platform/http/httputil"
)

// CreateOrderRequest is the payload to create an order.
type CreateOrderRequest struct {
	CustomerID int64             `json:"customer_id" validate:"required"`
	Items      []CreateOrderItem `json:"items" validate:"required,min=1,dive"`
}

// CreateOrderItem represents a single line in a new order.
type CreateOrderItem struct {
	ProductVariantID int64 `json:"product_variant_id" validate:"required"`
	Quantity         int   `json:"quantity" validate:"required,min=1"`
}

// UpdateOrderStatusRequest is the payload to update an order's status.
type UpdateOrderStatusRequest struct {
	Status string `json:"status" validate:"required"`
}

// SalesHandler groups HTTP endpoints for sales.
type SalesHandler struct {
	service SalesService
}

// NewSalesHandler creates a new SalesHandler.
func NewSalesHandler(service SalesService) *SalesHandler {
	return &SalesHandler{service: service}
}

// ListOrders handles GET /v1/orders
func (h *SalesHandler) ListOrders(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	status := c.QueryParam("status")
	orders, err := h.service.ListOrders(c.Request().Context(), storeID, status)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching orders")
	}

	return c.JSON(http.StatusOK, orders)
}

// CreateOrder handles POST /v1/orders
func (h *SalesHandler) CreateOrder(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req CreateOrderRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	idempotencyKey := c.Request().Header.Get("Idempotency-Key")

	order := &domain.Order{
		CustomerID: req.CustomerID,
		Items:      make([]domain.OrderItem, len(req.Items)),
	}

	if idempotencyKey != "" {
		order.IdempotencyKey = &idempotencyKey
	}

	for i, item := range req.Items {
		variantID := item.ProductVariantID
		order.Items[i] = domain.OrderItem{
			ProductVariantID: &variantID,
			Quantity:         item.Quantity,
		}
	}

	createdOrder, err := h.service.CreateOrder(c.Request().Context(), storeID, order)
	if err != nil {
		return httputil.WriteError(c, err, "error creating order")
	}

	return c.JSON(http.StatusCreated, createdOrder)
}

// GetOrder handles GET /v1/orders/:id
func (h *SalesHandler) GetOrder(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid order id")
	if !ok {
		return err
	}

	order, err := h.service.GetOrder(c.Request().Context(), storeID, id)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching order")
	}
	if order == nil {
		return httputil.WriteError(c, ErrOrderNotFound, "error fetching order")
	}

	return c.JSON(http.StatusOK, order)
}

// UpdateOrderStatus handles PATCH /v1/orders/:id/status
func (h *SalesHandler) UpdateOrderStatus(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid order id")
	if !ok {
		return err
	}

	var req UpdateOrderStatusRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	status := domain.OrderStatus(req.Status)
	if err := h.service.UpdateOrderStatus(c.Request().Context(), storeID, id, status); err != nil {
		return httputil.WriteError(c, err, "error updating status")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "status updated successfully"})
}

// RegisterHandlers mounts sales routes to the given group.
func RegisterHandlers(g *echo.Group, h *SalesHandler) {
	g.GET("/orders", h.ListOrders)
	g.POST("/orders", h.CreateOrder)
	g.GET("/orders/:id", h.GetOrder)
	g.PATCH("/orders/:id/status", h.UpdateOrderStatus)
}
