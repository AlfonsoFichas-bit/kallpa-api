package ai_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/ai"
)

func TestNewDeepSeekProvider_Validation(t *testing.T) {
	_, err := ai.NewDeepSeekProvider(ai.DeepSeekConfig{APIKey: "   "})
	assert.ErrorIs(t, err, ai.ErrMissingAPIKey)

	_, err = ai.NewDeepSeekProvider(ai.DeepSeekConfig{
		APIKey:  "test-key",
		BaseURL: "://bad-url",
	})
	assert.Error(t, err)
}

func TestNewProvider_FactoryFallback(t *testing.T) {
	// Missing API key falls back safely to DummyProvider
	p := ai.NewProvider(ai.ProviderConfig{
		ProviderName: "deepseek",
		APIKey:       "",
	})
	res, err := p.ProcessMessage(context.Background(), 1, "hello", nil)
	require.NoError(t, err)
	assert.Equal(t, "dummy-v1", res.ModelUsed)
}

func TestDeepSeekProvider_ProcessPrompt_SuccessAndURLNormalization(t *testing.T) {
	var capturedPath string
	var capturedAuth string
	var capturedBody struct {
		Model    string           `json:"model"`
		Messages []ai.ChatMessage `json:"messages"`
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&capturedBody)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model": "deepseek-chat",
			"choices": [{
				"message": {
					"role": "assistant",
					"content": "¡Excelente elección! Te separo la polera.\n<memoria>{\"color_preferido\":\"Blanco\"}</memoria>\n<crear_pedido>[{\"sku\":\"TSHIRT-BL-M\",\"product_name\":\"Camiseta Oversize Kallpa\",\"color\":\"Blanco\",\"size\":\"M\",\"cantidad\":2}]</crear_pedido>"
				}
			}],
			"usage": {
				"prompt_tokens": 145,
				"completion_tokens": 58
			}
		}`))
	}))
	defer srv.Close()

	// Pass root server URL (without /v1) to verify Python-style DEEPSEEK_BASE_URL normalization
	provider, err := ai.NewDeepSeekProvider(ai.DeepSeekConfig{
		APIKey:  "sk-deepseek-test",
		BaseURL: srv.URL,
		Model:   "deepseek-chat",
		Timeout: 5 * time.Second,
	})
	require.NoError(t, err)

	res, err := provider.ProcessPrompt(context.Background(), &ai.PromptInput{
		StoreID:               1,
		StoreName:             "Andes Urbano",
		Currency:              "BOB",
		CustomerID:            42,
		CustomerName:          "Lucía Quispe",
		CustomerStatus:        "lead",
		SessionContext:        map[string]any{"talla": "M"},
		ProductCatalogContext: "Producto: Camiseta Oversize Kallpa | [CÓDIGO: TSHIRT-BL-M]",
		DeliveryZonesContext:  "ID: 1 | Zona: Sopocachi | Costo: 10 Bs.",
		History: []ai.ChatMessage{
			{Role: ai.RoleUser, Content: "Hola, ¿tienes poleras blancas?"},
			{Role: ai.RoleAssistant, Content: "Sí caserita, tenemos la Camiseta Oversize Kallpa en talla M."},
		},
		UserMessage: "Dame dos en talla M por favor",
	})
	require.NoError(t, err)

	assert.Equal(t, "/v1/chat/completions", capturedPath)
	assert.Equal(t, "Bearer sk-deepseek-test", capturedAuth)
	assert.Equal(t, "deepseek-chat", capturedBody.Model)

	// Expect: [0] system, [1] assistant (Memoria del sistema), [2..3] history, [4] current user message
	require.Len(t, capturedBody.Messages, 5)
	assert.Equal(t, ai.RoleSystem, capturedBody.Messages[0].Role)
	assert.True(t, strings.Contains(capturedBody.Messages[0].Content, "Andes Urbano"))
	assert.Equal(t, ai.RoleAssistant, capturedBody.Messages[1].Role)
	assert.True(t, strings.Contains(capturedBody.Messages[1].Content, "Lucía Quispe"))
	assert.True(t, strings.Contains(capturedBody.Messages[1].Content, "TSHIRT-BL-M"))
	assert.Equal(t, "Dame dos en talla M por favor", capturedBody.Messages[4].Content)

	assert.Equal(t, "¡Excelente elección! Te separo la polera.", res.Reply)
	assert.Contains(t, res.RawResponse, "<crear_pedido>")
	assert.Equal(t, "confirm_order", res.Intent)
	assert.Equal(t, 145, res.InputTokens)
	assert.Equal(t, 58, res.OutputTokens)
	assert.Equal(t, "deepseek-chat", res.ModelUsed)
	assert.Equal(t, "Blanco", res.MemoryUpdates["color_preferido"])
	require.Len(t, res.OrderItems, 1)
	assert.Equal(t, "TSHIRT-BL-M", res.OrderItems[0].SKU)
	assert.Equal(t, 2, res.OrderItems[0].Quantity)
}

func TestDeepSeekProvider_UpstreamErrorsAndTimeout(t *testing.T) {
	t.Run("non-2xx status returns ErrUpstreamAPI", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"message":"rate limited"}}`))
		}))
		defer srv.Close()

		provider, err := ai.NewDeepSeekProvider(ai.DeepSeekConfig{
			APIKey:  "sk-test",
			BaseURL: srv.URL + "/v1",
		})
		require.NoError(t, err)

		_, err = provider.ProcessMessage(context.Background(), 1, "Hola", nil)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ai.ErrUpstreamAPI))
	})

	t.Run("empty choices returns ErrEmptyResponse", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"model":"deepseek-chat","choices":[]}`))
		}))
		defer srv.Close()

		provider, err := ai.NewDeepSeekProvider(ai.DeepSeekConfig{
			APIKey:  "sk-test",
			BaseURL: srv.URL + "/v1/chat/completions",
		})
		require.NoError(t, err)

		_, err = provider.ProcessMessage(context.Background(), 1, "Hola", nil)
		assert.ErrorIs(t, err, ai.ErrEmptyResponse)
	})

	t.Run("context timeout cancels request", func(t *testing.T) {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-release:
			}
			w.WriteHeader(http.StatusGatewayTimeout)
		}))
		defer srv.Close()

		provider, err := ai.NewDeepSeekProvider(ai.DeepSeekConfig{
			APIKey:  "sk-test",
			BaseURL: srv.URL + "/v1",
			Timeout: 2 * time.Second,
		})
		require.NoError(t, err)

		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()

		_, err = provider.ProcessMessage(ctx, 1, "Hola", nil)
		require.Error(t, err)
		assert.True(t, errors.Is(err, ai.ErrUpstreamAPI))
		close(release)
	})

	t.Run("nil prompt input returns ErrNilPromptInput", func(t *testing.T) {
		provider := ai.NewDummyProvider()
		_, err := provider.ProcessPrompt(context.Background(), nil)
		assert.ErrorIs(t, err, ai.ErrNilPromptInput)
	})
}
