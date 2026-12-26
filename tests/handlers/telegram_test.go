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

	"kallpa-api/internal/telegram"
)

func TestHandleWebhook(t *testing.T) {
	e := echo.New()

	t.Run("Success", func(t *testing.T) {
		mockSvc := new(MockTelegramService)
		h := telegram.NewHandler(mockSvc)

		update := telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				Text:      "Hello",
			},
		}
		jsonBody, _ := json.Marshal(update)

		req := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		e.POST("/webhook/telegram/:token", h.HandleWebhook)
		e.Router().Route(c)

		mockSvc.On("ProcessWebhook", mock.Anything, "my-token", &update).Return(nil)

		err := h.HandleWebhook(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		mockSvc.AssertExpectations(t)
	})

	t.Run("Missing Bot Token", func(t *testing.T) {
		mockSvc := new(MockTelegramService)
		h := telegram.NewHandler(mockSvc)

		req := httptest.NewRequest(http.MethodPost, "/webhook/telegram/", bytes.NewReader([]byte("{}")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		e.POST("/webhook/telegram/:token", h.HandleWebhook)
		e.Router().Route(c)

		err := h.HandleWebhook(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("Invalid Payload - Returns 200 OK (Ignored)", func(t *testing.T) {
		mockSvc := new(MockTelegramService)
		h := telegram.NewHandler(mockSvc)

		// Invalid JSON
		req := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader([]byte("{invalid json}")))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		e.POST("/webhook/telegram/:token", h.HandleWebhook)
		e.Router().Route(c)

		err := h.HandleWebhook(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "ignored", res["message"])
	})

	t.Run("Service Error - Still Returns 200 OK (Ignored to prevent retries)", func(t *testing.T) {
		mockSvc := new(MockTelegramService)
		h := telegram.NewHandler(mockSvc)

		update := telegram.Update{
			UpdateID: 1,
			Message: &telegram.Message{
				MessageID: 1,
				Text:      "Hello",
			},
		}
		jsonBody, _ := json.Marshal(update)

		req := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		e.POST("/webhook/telegram/:token", h.HandleWebhook)
		e.Router().Route(c)

		mockSvc.On("ProcessWebhook", mock.Anything, "my-token", &update).Return(errors.New("service error"))

		err := h.HandleWebhook(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var res map[string]string
		err = json.Unmarshal(rec.Body.Bytes(), &res)
		assert.NoError(t, err)
		assert.Equal(t, "ok", res["message"])
	})

	t.Run("Webhook Secret Configured - Rejects Missing Or Wrong Header With 401", func(t *testing.T) {
		mockSvc := new(MockTelegramService)
		h := telegram.NewHandler(mockSvc, telegram.WithWebhookSecret("super-secret-tg-header"))

		// 1. Missing header -> 401
		reqMissing := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader([]byte(`{"update_id":1}`)))
		reqMissing.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recMissing := httptest.NewRecorder()
		cMissing := e.NewContext(reqMissing, recMissing)
		e.POST("/webhook/telegram/:token", h.HandleWebhook)
		e.Router().Route(cMissing)

		assert.NoError(t, h.HandleWebhook(cMissing))
		assert.Equal(t, http.StatusUnauthorized, recMissing.Code)

		// 2. Wrong header -> 401
		reqWrong := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader([]byte(`{"update_id":1}`)))
		reqWrong.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqWrong.Header.Set(telegram.HeaderTelegramSecretToken, "wrong-secret")
		recWrong := httptest.NewRecorder()
		cWrong := e.NewContext(reqWrong, recWrong)
		e.Router().Route(cWrong)

		assert.NoError(t, h.HandleWebhook(cWrong))
		assert.Equal(t, http.StatusUnauthorized, recWrong.Code)
		mockSvc.AssertNotCalled(t, "ProcessWebhook", mock.Anything, mock.Anything, mock.Anything)

		// 3. Valid header -> 200 OK and delegates to service
		update := telegram.Update{UpdateID: 99}
		body, _ := json.Marshal(update)
		reqValid := httptest.NewRequest(http.MethodPost, "/webhook/telegram/my-token", bytes.NewReader(body))
		reqValid.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		reqValid.Header.Set(telegram.HeaderTelegramSecretToken, "super-secret-tg-header")
		recValid := httptest.NewRecorder()
		cValid := e.NewContext(reqValid, recValid)
		e.Router().Route(cValid)

		mockSvc.On("ProcessWebhook", mock.Anything, "my-token", &update).Return(nil).Once()
		assert.NoError(t, h.HandleWebhook(cValid))
		assert.Equal(t, http.StatusOK, recValid.Code)
		mockSvc.AssertExpectations(t)
	})
}
