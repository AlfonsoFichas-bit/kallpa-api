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
	"kallpa-api/internal/stores"
)

func TestGetStore(t *testing.T) {
	e := echo.New()

	t.Run("Success", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1)
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		expectedStore := &domain.Store{ID: 1, Name: "Test Store"}
		mockSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(expectedStore, nil)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res domain.Store
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, expectedStore.Name, res.Name)

		mockSvc.AssertExpectations(t)
	})

	t.Run("Success - Superadmin Accessing Any Store", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/2", nil) // Requesting store 2
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1) // Admin belongs to store 1
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleSuperadmin}
		c.Set(auth.ContextKeyUser, claims)

		expectedStore := &domain.Store{ID: 2, Name: "Another Store"}
		mockSvc.On("GetStoreInfo", mock.Anything, int64(2)).Return(expectedStore, nil)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockSvc.AssertExpectations(t)
	})

	t.Run("Unauthorized - No Claims", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, rec.Code)
	})

	t.Run("Invalid ID", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/abc", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1)
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Forbidden - Accessing Another Store", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/2", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1) // Admin belongs to store 1
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("Forbidden - No StoreID set for regular user", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		claims := &auth.CustomClaims{StoreID: nil, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1)
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		mockSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(nil, stores.ErrStoreNotFound)

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusNotFound, rec.Code)

		mockSvc.AssertExpectations(t)
	})

	t.Run("Internal Server Error", func(t *testing.T) {
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)

		storeID := int64(1)
		claims := &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner}
		c.Set(auth.ContextKeyUser, claims)

		mockSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(nil, errors.New("db error"))

		err := h.GetStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)

		mockSvc.AssertExpectations(t)
	})
}

func TestUpdateStore(t *testing.T) {
	t.Run("Success - StoreOwner Updating Own Store", func(t *testing.T) {
		e := setupEcho()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		qr := "https://cdn.kallpa.bo/qr.png"
		ownerID := int64(987654)
		body, _ := json.Marshal(stores.UpdateStoreRequest{
			QRImageURL:      &qr,
			OwnerTelegramID: &ownerID,
		})
		req := httptest.NewRequest(http.MethodPatch, "/stores/1", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/stores/:id", h.UpdateStore)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner})

		expected := &domain.Store{ID: 1, Name: "Kallpa", QRImageURL: &qr, OwnerTelegramID: &ownerID}
		mockSvc.On("UpdateStore", mock.Anything, int64(1), mock.MatchedBy(func(u stores.StoreUpdate) bool {
			return u.QRImageURL != nil && *u.QRImageURL == qr && u.OwnerTelegramID != nil && *u.OwnerTelegramID == ownerID
		})).Return(expected, nil).Once()

		err := h.UpdateStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		mockSvc.AssertExpectations(t)
	})

	t.Run("Forbidden - SalesAgent Cannot Modify Store Settings", func(t *testing.T) {
		e := setupEcho()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodPatch, "/stores/1", bytes.NewReader([]byte(`{"name":"Hack"}`)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/stores/:id", h.UpdateStore)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleSalesAgent})

		err := h.UpdateStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("Forbidden - StoreOwner Cannot Modify Another Store", func(t *testing.T) {
		e := setupEcho()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodPatch, "/stores/2", bytes.NewReader([]byte(`{"name":"Other"}`)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/stores/:id", h.UpdateStore)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner})

		err := h.UpdateStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	t.Run("Validation Failed - Invalid Currency Length", func(t *testing.T) {
		e := setupEcho()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodPatch, "/stores/1", bytes.NewReader([]byte(`{"currency":"BO"}`)))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.PATCH("/stores/:id", h.UpdateStore)
		e.Router().Route(c)

		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleSuperadmin})

		err := h.UpdateStore(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestStoreResponse_MasksBotTokenByRole(t *testing.T) {
	rawBotToken := "123456789:AAHdqTcvCH1vGWJxfSeofSAs0K5PALDsaw"
	storeWithSecret := &domain.Store{
		ID:       1,
		Name:     "Kallpa Secret Store",
		Slug:     "kallpa-secret",
		BotToken: &rawBotToken,
		Currency: "BOB",
		IsActive: true,
	}

	t.Run("StoreOwner sees has_bot_token and masked preview, never plaintext bot_token", func(t *testing.T) {
		e := echo.New()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)
		stores.RegisterHandlers(e.Group("/v1"), h)

		mockSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(storeWithSecret, nil).Once()

		req := httptest.NewRequest(http.MethodGet, "/v1/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.Router().Route(c)
		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleStoreOwner})

		assert.NoError(t, h.GetStore(c))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), rawBotToken, "plaintext bot_token must never appear in response")
		assert.NotContains(t, rec.Body.String(), `"bot_token"`, "bot_token JSON key must not appear in response")

		var resp stores.StoreResponse
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.HasBotToken)
		if assert.NotNil(t, resp.BotTokenPreview) {
			assert.Equal(t, "***...Dsaw", *resp.BotTokenPreview)
		}
	})

	t.Run("SalesAgent sees has_bot_token without bot_token_preview or plaintext", func(t *testing.T) {
		e := echo.New()
		mockSvc := new(MockStoresService)
		h := stores.NewHandler(mockSvc)

		mockSvc.On("GetStoreInfo", mock.Anything, int64(1)).Return(storeWithSecret, nil).Once()

		req := httptest.NewRequest(http.MethodGet, "/stores/1", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		e.GET("/stores/:id", h.GetStore)
		e.Router().Route(c)
		storeID := int64(1)
		c.Set(auth.ContextKeyUser, &auth.CustomClaims{StoreID: &storeID, Role: domain.RoleSalesAgent})

		assert.NoError(t, h.GetStore(c))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), rawBotToken)
		assert.NotContains(t, rec.Body.String(), "bot_token_preview")

		var resp stores.StoreResponse
		assert.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.HasBotToken)
		assert.Nil(t, resp.BotTokenPreview)
	})
}
