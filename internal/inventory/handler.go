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
	SKU             *string `json:"sku,omitempty"`
	Size            *string `json:"size,omitempty"`
	Color           *string `json:"color,omitempty"`
	AdditionalPrice float64 `json:"additional_price"`
	StockQuantity   int     `json:"stock_quantity" validate:"min=0"`
}

// CreateProductRequest holds the payload for POST /v1/products.
type CreateProductRequest struct {
	Name        string               `json:"name" validate:"required"`
	Description *string              `json:"description,omitempty"`
	BasePrice   float64              `json:"base_price" validate:"min=0"`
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
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	search := c.QueryParam("search")
	status := c.QueryParam("status")

	var (
		products []domain.Product
		err      error
	)
	if status == "" {
		products, err = h.service.SearchProducts(c.Request().Context(), *claims.StoreID, search)
	} else {
		products, err = h.service.ListProducts(c.Request().Context(), *claims.StoreID, ProductSearchQuery{
			Query:  search,
			Status: status,
		})
	}

	if err != nil {
		if errors.Is(err, ErrInvalidProductStatus) {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error fetching products"})
	}

	return c.JSON(http.StatusOK, products)
}

// CreateProduct handles POST /v1/products
func (h *InventoryHandler) CreateProduct(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	var req CreateProductRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid request"})
	}
	req.Name = strings.TrimSpace(req.Name)
	if c.Echo().Validator != nil {
		if err := c.Echo().Validator.Validate(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": "validation failed"})
		}
	}

	variants := make([]domain.ProductVariant, 0, len(req.Variants))
	for _, v := range req.Variants {
		variants = append(variants, domain.ProductVariant{
			SKU:             trimOptionalProductStr(v.SKU),
			Size:            trimOptionalProductStr(v.Size),
			Color:           trimOptionalProductStr(v.Color),
			AdditionalPrice: decimal.NewFromFloat(v.AdditionalPrice),
			StockQuantity:   v.StockQuantity,
		})
	}

	product := &domain.Product{
		Name:        req.Name,
		Description: trimOptionalProductStr(req.Description),
		BasePrice:   decimal.NewFromFloat(req.BasePrice),
		Category:    trimOptionalProductStr(req.Category),
		Status:      req.Status,
		ImageURL:    trimOptionalProductStr(req.ImageURL),
		Variants:    variants,
	}

	created, err := h.service.CreateProduct(c.Request().Context(), *claims.StoreID, product)
	if err != nil {
		if errors.Is(err, ErrInvalidProductStatus) {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error creating product"})
	}

	return c.JSON(http.StatusCreated, created)
}

// GetProduct handles GET /v1/products/:id
func (h *InventoryHandler) GetProduct(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid product id"})
	}

	product, err := h.service.GetProduct(c.Request().Context(), *claims.StoreID, id)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error fetching product"})
	}
	if product == nil {
		return c.JSON(http.StatusNotFound, map[string]string{"message": "product not found"})
	}

	return c.JSON(http.StatusOK, product)
}

// AdjustStock handles POST /v1/stock-movements
func (h *InventoryHandler) AdjustStock(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	var req StockMovementRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid request"})
	}
	if err := c.Echo().Validator.Validate(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "validation failed"})
	}

	err := h.service.AdjustStock(c.Request().Context(), *claims.StoreID, req.VariantID, req.Delta)
	if err != nil {
		if errors.Is(err, ErrInsufficientStock) {
			return c.JSON(http.StatusConflict, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": err.Error()})
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "stock updated successfully"})
}

// SetVariantStock handles PATCH /v1/variants/:id/stock
func (h *InventoryHandler) SetVariantStock(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	variantID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid variant id"})
	}

	var req SetVariantStockRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid request"})
	}
	if c.Echo().Validator != nil {
		if err := c.Echo().Validator.Validate(&req); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": "validation failed"})
		}
	}
	if req.StockQuantity == nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "validation failed"})
	}

	variant, err := h.service.SetVariantStock(c.Request().Context(), *claims.StoreID, variantID, *req.StockQuantity)
	if err != nil {
		if errors.Is(err, ErrVariantNotFound) {
			return c.JSON(http.StatusNotFound, map[string]string{"message": err.Error()})
		}
		if errors.Is(err, ErrInsufficientStock) {
			return c.JSON(http.StatusBadRequest, map[string]string{"message": err.Error()})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error updating variant stock"})
	}

	return c.JSON(http.StatusOK, variant)
}

// GetLowStock handles GET /v1/variants/low-stock
func (h *InventoryHandler) GetLowStock(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	thresholdStr := c.QueryParam("threshold")
	threshold := 5 // default
	if thresholdStr != "" {
		if t, err := strconv.Atoi(thresholdStr); err == nil {
			threshold = t
		}
	}

	variants, err := h.service.GetLowStock(c.Request().Context(), *claims.StoreID, threshold)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error fetching low stock"})
	}

	return c.JSON(http.StatusOK, variants)
}

// ToggleProduct handles PATCH /v1/products/:id/toggle
func (h *InventoryHandler) ToggleProduct(c *echo.Context) error {
	claims := auth.GetUserClaims(c)
	if claims == nil || claims.StoreID == nil {
		return c.JSON(http.StatusUnauthorized, map[string]string{"message": "store context required"})
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return c.JSON(http.StatusBadRequest, map[string]string{"message": "invalid product id"})
	}

	if err := h.service.ToggleProductStatus(c.Request().Context(), *claims.StoreID, id); err != nil {
		if err.Error() == "record not found" {
			return c.JSON(http.StatusNotFound, map[string]string{"message": "product not found"})
		}
		return c.JSON(http.StatusInternalServerError, map[string]string{"message": "error toggling product"})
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
	g.GET("/products", h.ListProducts)
	g.POST("/products", h.CreateProduct)
	g.GET("/products/:id", h.GetProduct)
	g.PATCH("/products/:id/toggle", h.ToggleProduct)
	g.POST("/stock-movements", h.AdjustStock)
	g.PATCH("/variants/:id/stock", h.SetVariantStock)
	g.GET("/variants/low-stock", h.GetLowStock)
}
