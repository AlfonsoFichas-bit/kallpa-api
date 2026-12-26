package telegram_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/telegram"
)

func TestTelegramClient_SendMessage(t *testing.T) {
	var capturedPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&capturedPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	err := testClient.SendMessage(context.Background(), "test_token", 12345, "Hola *Kallpa*!")
	require.NoError(t, err)
	assert.Equal(t, float64(12345), capturedPayload["chat_id"])
	assert.Equal(t, "Hola *Kallpa*!", capturedPayload["text"])
	assert.Equal(t, "Markdown", capturedPayload["parse_mode"])
}

func TestTelegramClient_SendMessage_MarkdownFallbackOn400(t *testing.T) {
	var calls int32
	var payloads []map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		payloads = append(payloads, p)

		if n == 1 {
			// Simulate Telegram rejecting unescaped Markdown (e.g. "user_name") with HTTP 400
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"ok":false,"error_code":400,"description":"Bad Request: can't parse entities"}`))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	err := testClient.SendMessage(context.Background(), "test_token", 12345, "Hola cliente_con_guion_bajo *sin cerrar")
	require.NoError(t, err)
	assert.Equal(t, int32(2), atomic.LoadInt32(&calls))
	require.Len(t, payloads, 2)
	assert.Equal(t, "Markdown", payloads[0]["parse_mode"])
	_, hasParseModeOnRetry := payloads[1]["parse_mode"]
	assert.False(t, hasParseModeOnRetry, "plain-text fallback retry must omit parse_mode")
}

func TestTelegramClient_SendMessage_ErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	err := testClient.SendMessage(context.Background(), "test_token", 12345, "Hello, test!")
	assert.Error(t, err)
}

func TestTelegramClient_SendPhoto(t *testing.T) {
	var capturedPath string
	var capturedPayload map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		capturedPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&capturedPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	err := testClient.SendPhoto(
		context.Background(),
		"bot_tok_1",
		98765,
		"https://cdn.kallpa.bo/qr-1.png",
		"Escanea el QR para realizar tu pago",
	)
	require.NoError(t, err)
	assert.Equal(t, "/botbot_tok_1/sendPhoto", capturedPath)
	assert.Equal(t, float64(98765), capturedPayload["chat_id"])
	assert.Equal(t, "https://cdn.kallpa.bo/qr-1.png", capturedPayload["photo"])
	assert.Equal(t, "Escanea el QR para realizar tu pago", capturedPayload["caption"])
}

func TestTelegramClient_SendPhoto_ErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	err := testClient.SendPhoto(context.Background(), "bot_tok_1", 98765, "https://bad.url/missing.png", "")
	assert.Error(t, err)
}

func TestTelegramClient_GetFileURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok": true, "result": {"file_path": "test/file.jpg"}}`))
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	fileURL, err := testClient.GetFileURL(context.Background(), "test_token", "test_file_id")
	require.NoError(t, err)
	assert.NotEmpty(t, fileURL)
	assert.True(t, strings.Contains(fileURL, "test/file.jpg"))
}

func TestTelegramClient_GetFileURL_ErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	testClient := telegram.NewClientWithBaseURL(server.URL)

	_, err := testClient.GetFileURL(context.Background(), "test_token", "test_file_id")
	assert.Error(t, err)
}
