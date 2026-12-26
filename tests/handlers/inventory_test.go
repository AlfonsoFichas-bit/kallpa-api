package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

func TestInventoryHandler_ListProducts(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products?search=shirt", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		expectedProducts := []domain.Product{
			{ID: 1, Name: "Shirt"},
		}
		mockService.On("SearchProducts", mock.Anything, storeID, "shirt").Return(expectedProducts, nil)

		err := handler.ListProducts(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res []domain.Product
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Len(t, res, 1)

		mockService.AssertExpectations(t)
	})

	t.Run("unauthorized_no_store_context", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		// No store ID in context

		err := handler.ListProducts(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("internal_server_error", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("SearchProducts", mock.Anything, storeID, "").Return(nil, errors.New("db error"))

		err := handler.ListProducts(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "error fetching products", res["message"])
	})

	t.Run("success_with_status_filter_all", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products?status=all&search=jean", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		expectedProducts := []domain.Product{
			{ID: 1, Name: "Jean Activo", Status: "active"},
			{ID: 2, Name: "Jean Inactivo", Status: "inactive"},
		}
		mockService.On("ListProducts", mock.Anything, storeID, inventory.ProductSearchQuery{
			Query:  "jean",
			Status: "all",
		}).Return(expectedProducts, nil).Once()

		err := handler.ListProducts(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res []domain.Product
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Len(t, res, 2)

		mockService.AssertExpectations(t)
	})

	t.Run("bad_request_invalid_status_filter", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products?status=archived", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("ListProducts", mock.Anything, storeID, inventory.ProductSearchQuery{
			Status: "archived",
		}).Return(nil, inventory.ErrInvalidProductStatus).Once()

		err := handler.ListProducts(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, inventory.ErrInvalidProductStatus.Error(), res["message"])

		mockService.AssertExpectations(t)
	})
}

func TestInventoryHandler_GetProduct(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/products/:id", handler.GetProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		expectedProduct := &domain.Product{ID: 1, Name: "Shirt"}
		mockService.On("GetProduct", mock.Anything, storeID, int64(1)).Return(expectedProduct, nil)

		err := handler.GetProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockService.AssertExpectations(t)
	})

	t.Run("unauthorized_no_store_context", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/products/:id", handler.GetProduct)
		e.Router().Route(c)
		// No store ID in context

		err := handler.GetProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("not_found", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products/999", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/products/:id", handler.GetProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("GetProduct", mock.Anything, storeID, int64(999)).Return(nil, nil)

		err := handler.GetProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "product not found", res["message"])
	})

	t.Run("internal_server_error", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/products/:id", handler.GetProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("GetProduct", mock.Anything, storeID, int64(1)).Return(nil, errors.New("db error"))

		err := handler.GetProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "error fetching product", res["message"])
	})

	t.Run("invalid_product_id", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/products/invalid", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/products/:id", handler.GetProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.GetProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "invalid product id", res["message"])
	})
}

func TestInventoryHandler_AdjustStock(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{VariantID: 5, Delta: 10}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("AdjustStock", mock.Anything, storeID, int64(5), 10).Return(nil)

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockService.AssertExpectations(t)
	})

	t.Run("insufficient_stock", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{VariantID: 5, Delta: -100}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("AdjustStock", mock.Anything, storeID, int64(5), -100).Return(inventory.ErrInsufficientStock)

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusConflict, rec.Code)
	})

	t.Run("unauthorized_no_store_context", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{VariantID: 5, Delta: 10}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		// No store ID in context

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("validation_failed", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{} // Missing required fields
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("internal_server_error", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{VariantID: 5, Delta: 10}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("AdjustStock", mock.Anything, storeID, int64(5), 10).Return(errors.New("db error"))

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "error updating stock", res["message"])
	})

	t.Run("variant_not_found", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBody := inventory.StockMovementRequest{VariantID: 999, Delta: 5}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/stock-movements", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("AdjustStock", mock.Anything, storeID, int64(999), 5).Return(inventory.ErrVariantNotFound).Once()

		err := handler.AdjustStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "variant not found", res["message"])
		mockService.AssertExpectations(t)
	})
}

func TestInventoryHandler_GetLowStock(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/variants/low-stock?threshold=10", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		expectedVariants := []domain.ProductVariant{{ID: 5, StockQuantity: 2}}
		mockService.On("GetLowStock", mock.Anything, storeID, 10).Return(expectedVariants, nil)

		err := handler.GetLowStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockService.AssertExpectations(t)
	})

	t.Run("unauthorized_no_store_context", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/variants/low-stock", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		// No store ID in context

		err := handler.GetLowStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("internal_server_error", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodGet, "/variants/low-stock?threshold=10", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("GetLowStock", mock.Anything, storeID, 10).Return(nil, errors.New("db error"))

		err := handler.GetLowStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "error fetching low stock", res["message"])
	})
}

func TestInventoryHandler_ToggleProduct(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/products/1/toggle", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/products/:id/toggle", handler.ToggleProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("ToggleProductStatus", mock.Anything, storeID, int64(1)).Return(nil)

		err := handler.ToggleProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockService.AssertExpectations(t)
	})

	t.Run("unauthorized_no_store_context", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/products/1/toggle", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/products/:id/toggle", handler.ToggleProduct)
		e.Router().Route(c)
		// No store ID in context

		err := handler.ToggleProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("not_found", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/products/999/toggle", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/products/:id/toggle", handler.ToggleProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("ToggleProductStatus", mock.Anything, storeID, int64(999)).Return(inventory.ErrProductNotFound)

		err := handler.ToggleProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "product not found", res["message"])
	})

	t.Run("invalid_product_id", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/products/invalid/toggle", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/products/:id/toggle", handler.ToggleProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.ToggleProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "invalid product id", res["message"])
	})

	t.Run("internal_server_error", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/products/1/toggle", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/products/:id/toggle", handler.ToggleProduct)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("ToggleProductStatus", mock.Anything, storeID, int64(1)).Return(errors.New("db error"))

		err := handler.ToggleProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "error toggling product", res["message"])
	})
}

func TestInventoryHandler_CreateProduct(t *testing.T) {
	t.Run("success_with_variants", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		sku := "SKU-NEW-1"
		size := "M"
		color := "Negro"
		reqBody := inventory.CreateProductRequest{
			Name:      "Chompa Andina",
			BasePrice: decimal.RequireFromString("180.50"),
			Variants: []inventory.CreateVariantInput{
				{SKU: &sku, Size: &size, Color: &color, StockQuantity: 10, AdditionalPrice: decimal.RequireFromString("15.25")},
			},
		}
		reqBytes, _ := json.Marshal(reqBody)
		req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		createdProd := &domain.Product{
			ID:        25,
			Name:      "Chompa Andina",
			BasePrice: decimal.RequireFromString("180.50"),
			Status:    inventory.ProductStatusActive,
			Variants: []domain.ProductVariant{
				{ID: 55, SKU: &sku, StockQuantity: 10, AdditionalPrice: decimal.RequireFromString("15.25")},
			},
		}
		mockService.On("CreateProduct", mock.Anything, storeID, mock.MatchedBy(func(p *domain.Product) bool {
			return p.Name == "Chompa Andina" &&
				p.BasePrice.Equal(decimal.RequireFromString("180.50")) &&
				len(p.Variants) == 1 &&
				p.Variants[0].StockQuantity == 10 &&
				p.Variants[0].AdditionalPrice.Equal(decimal.RequireFromString("15.25"))
		})).Return(createdProd, nil).Once()

		err := handler.CreateProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		mockService.AssertExpectations(t)
	})

	t.Run("validation_failed_empty_name", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBytes, _ := json.Marshal(inventory.CreateProductRequest{Name: "   ", BasePrice: decimal.NewFromInt(50)})
		req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.CreateProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("validation_failed_negative_base_price", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBytes, _ := json.Marshal(inventory.CreateProductRequest{
			Name:      "Chompa Andina",
			BasePrice: decimal.RequireFromString("-10.00"),
		})
		req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.CreateProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("validation_failed_negative_variant_additional_price", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		reqBytes, _ := json.Marshal(inventory.CreateProductRequest{
			Name:      "Chompa Andina",
			BasePrice: decimal.RequireFromString("50.00"),
			Variants: []inventory.CreateVariantInput{
				{StockQuantity: 5, AdditionalPrice: decimal.RequireFromString("-1.50")},
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/products", bytes.NewReader(reqBytes))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		err := handler.CreateProduct(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestInventoryHandler_SetVariantStock(t *testing.T) {
	t.Run("success_zero_stock_allowed", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/variants/7/stock", bytes.NewReader([]byte(`{"stock_quantity":0}`)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/variants/:id/stock", handler.SetVariantStock)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("SetVariantStock", mock.Anything, storeID, int64(7), 0).
			Return(&domain.ProductVariant{ID: 7, StockQuantity: 0}, nil).Once()

		err := handler.SetVariantStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		mockService.AssertExpectations(t)
	})

	t.Run("bad_request_missing_or_negative_stock", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		for _, rawJSON := range []string{`{}`, `{"stock_quantity":-3}`} {
			req := httptest.NewRequest(http.MethodPatch, "/variants/7/stock", bytes.NewReader([]byte(rawJSON)))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			e.PATCH("/variants/:id/stock", handler.SetVariantStock)
			e.Router().Route(c)

			storeID := int64(1)
			c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

			err := handler.SetVariantStock(c)
			assert.NoError(t, err)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
		}
	})

	t.Run("not_found", func(t *testing.T) {
		e := setupEcho()
		mockService := new(MockInventoryService)
		handler := inventory.NewInventoryHandler(mockService)

		req := httptest.NewRequest(http.MethodPatch, "/variants/999/stock", bytes.NewReader([]byte(`{"stock_quantity":5}`)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/variants/:id/stock", handler.SetVariantStock)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID})

		mockService.On("SetVariantStock", mock.Anything, storeID, int64(999), 5).
			Return(nil, inventory.ErrVariantNotFound).Once()

		err := handler.SetVariantStock(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)
		mockService.AssertExpectations(t)
	})
}
