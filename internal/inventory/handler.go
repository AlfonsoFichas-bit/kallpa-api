package inventory

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/platform/http/httputil"
)

// StockMovementRequest holds the payload for updating stock via delta.
type StockMovementRequest struct {
	VariantID int64 `json:"variant_id" validate:"required"`
	Delta     int   `json:"delta" validate:"required"`
}

// SetVariantStockRequest holds the payload for setting an exact non-negative stock quantity.
type SetVariantStockRequest struct {
	StockQuantity *int `json:"stock_quantity" validate:"required,min=0"`
}

// CreateVariantInput holds an initial variant specification when creating a product.
type CreateVariantInput struct {
	SKU             *string         `json:"sku,omitempty"`
	Size            *string         `json:"size,omitempty"`
	Color           *string         `json:"color,omitempty"`
	AdditionalPrice decimal.Decimal `json:"additional_price"`
	StockQuantity   int             `json:"stock_quantity" validate:"min=0"`
}

// CreateProductRequest holds the payload for POST /v1/products.
type CreateProductRequest struct {
	Name        string               `json:"name" validate:"required"`
	Description *string              `json:"description,omitempty"`
	BasePrice   decimal.Decimal      `json:"base_price"`
	Category    *string              `json:"category,omitempty"`
	Status      string               `json:"status,omitempty"`
	ImageURL    *string              `json:"image_url,omitempty"`
	Variants    []CreateVariantInput `json:"variants,omitempty" validate:"dive"`
}

// InventoryHandler groups inventory HTTP endpoints.
type InventoryHandler struct {
	service InventoryService
}

// NewInventoryHandler creates a new InventoryHandler.
func NewInventoryHandler(service InventoryService) *InventoryHandler {
	return &InventoryHandler{service: service}
}

// ListProducts handles GET /v1/products
func (h *InventoryHandler) ListProducts(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	search := c.QueryParam("search")
	status := c.QueryParam("status")

	var products []domain.Product
	if status == "" {
		products, err = h.service.SearchProducts(c.Request().Context(), storeID, search)
	} else {
		products, err = h.service.ListProducts(c.Request().Context(), storeID, ProductSearchQuery{
			Query:  search,
			Status: status,
		})
	}
	if err != nil {
		return httputil.WriteError(c, err, "error fetching products")
	}

	return c.JSON(http.StatusOK, products)
}

// CreateProduct handles POST /v1/products
func (h *InventoryHandler) CreateProduct(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req CreateProductRequest
	if ok, err := httputil.BindJSON(c, &req, "invalid request"); !ok {
		return err
	}
	req.Name = strings.TrimSpace(req.Name)
	if ok, err := httputil.ValidateStruct(c, &req); !ok {
		return err
	}
	if req.BasePrice.IsNegative() {
		return httputil.WriteError(c, domain.ErrValidation, "error creating product")
	}

	variants := make([]domain.ProductVariant, 0, len(req.Variants))
	for _, v := range req.Variants {
		if v.AdditionalPrice.IsNegative() {
			return httputil.WriteError(c, domain.ErrValidation, "error creating product")
		}
		variants = append(variants, domain.ProductVariant{
			SKU:             trimOptionalProductStr(v.SKU),
			Size:            trimOptionalProductStr(v.Size),
			Color:           trimOptionalProductStr(v.Color),
			AdditionalPrice: v.AdditionalPrice,
			StockQuantity:   v.StockQuantity,
		})
	}

	product := &domain.Product{
		Name:        req.Name,
		Description: trimOptionalProductStr(req.Description),
		BasePrice:   req.BasePrice,
		Category:    trimOptionalProductStr(req.Category),
		Status:      req.Status,
		ImageURL:    trimOptionalProductStr(req.ImageURL),
		Variants:    variants,
	}

	created, err := h.service.CreateProduct(c.Request().Context(), storeID, product)
	if err != nil {
		return httputil.WriteError(c, err, "error creating product")
	}

	return c.JSON(http.StatusCreated, created)
}

// GetProduct handles GET /v1/products/:id
func (h *InventoryHandler) GetProduct(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid product id")
	if !ok {
		return err
	}

	product, err := h.service.GetProduct(c.Request().Context(), storeID, id)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching product")
	}
	if product == nil {
		return httputil.WriteError(c, ErrProductNotFound, "error fetching product")
	}

	return c.JSON(http.StatusOK, product)
}

// AdjustStock handles POST /v1/stock-movements
func (h *InventoryHandler) AdjustStock(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	var req StockMovementRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}

	if err := h.service.AdjustStock(c.Request().Context(), storeID, req.VariantID, req.Delta); err != nil {
		return httputil.WriteError(c, err, "error updating stock")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "stock updated successfully"})
}

// SetVariantStock handles PATCH /v1/variants/:id/stock
func (h *InventoryHandler) SetVariantStock(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	variantID, ok, err := httputil.ParseIDParam(c, "id", "invalid variant id")
	if !ok {
		return err
	}

	var req SetVariantStockRequest
	if ok, err := httputil.BindAndValidate(c, &req, "invalid request"); !ok {
		return err
	}
	if req.StockQuantity == nil {
		return httputil.WriteError(c, domain.ErrValidation, "error updating variant stock")
	}

	variant, err := h.service.SetVariantStock(c.Request().Context(), storeID, variantID, *req.StockQuantity)
	if err != nil {
		if errors.Is(err, ErrInsufficientStock) {
			return c.JSON(http.StatusBadRequest, httputil.ErrorResponse{Message: err.Error()})
		}
		return httputil.WriteError(c, err, "error updating variant stock")
	}

	return c.JSON(http.StatusOK, variant)
}

// GetLowStock handles GET /v1/variants/low-stock
func (h *InventoryHandler) GetLowStock(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	thresholdStr := c.QueryParam("threshold")
	threshold := DefaultLowStockThreshold
	if thresholdStr != "" {
		if t, parseErr := strconv.Atoi(thresholdStr); parseErr == nil && t >= 0 {
			threshold = t
		}
	}

	variants, err := h.service.GetLowStock(c.Request().Context(), storeID, threshold)
	if err != nil {
		return httputil.WriteError(c, err, "error fetching low stock")
	}

	return c.JSON(http.StatusOK, variants)
}

// ToggleProduct handles PATCH /v1/products/:id/toggle
func (h *InventoryHandler) ToggleProduct(c *echo.Context) error {
	storeID, ok, err := httputil.RequireStoreID(c)
	if !ok {
		return err
	}

	id, ok, err := httputil.ParseIDParam(c, "id", "invalid product id")
	if !ok {
		return err
	}

	if err := h.service.ToggleProductStatus(c.Request().Context(), storeID, id); err != nil {
		return httputil.WriteError(c, err, "error toggling product")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "product status toggled successfully"})
}

func trimOptionalProductStr(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// RegisterHandlers mounts inventory routes to the given group.
func RegisterHandlers(g *echo.Group, h *InventoryHandler) {
	adminOnly := auth.RequireRole(domain.RoleSuperadmin, domain.RoleStoreOwner)

	g.GET("/products", h.ListProducts)
	g.POST("/products", h.CreateProduct, adminOnly)
	g.GET("/products/:id", h.GetProduct)
	g.PATCH("/products/:id/toggle", h.ToggleProduct, adminOnly)
	g.POST("/stock-movements", h.AdjustStock, adminOnly)
	g.PATCH("/variants/:id/stock", h.SetVariantStock, adminOnly)
	g.GET("/variants/low-stock", h.GetLowStock)
}
