package handlers_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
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
		assert.Equal(t, "db error", res["message"])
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

		mockService.On("ToggleProductStatus", mock.Anything, storeID, int64(999)).Return(errors.New("record not found"))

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
