package ai

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

const (
	// RoleSystem identifies system-level instructions in chat completions.
	RoleSystem = "system"
	// RoleUser identifies end-user messages in chat completions.
	RoleUser = "user"
	// RoleAssistant identifies assistant messages and injected memory in chat completions.
	RoleAssistant = "assistant"
)

var (
	// ErrMissingAPIKey indicates that a real LLM provider was initialized without credentials.
	ErrMissingAPIKey = errors.New("ai provider api key is required")
	// ErrUpstreamAPI indicates a non-2xx or transport error from the LLM API.
	ErrUpstreamAPI = errors.New("ai upstream api error")
	// ErrEmptyResponse indicates the LLM returned no completion choices.
	ErrEmptyResponse = errors.New("ai upstream returned empty choices")
	// ErrNilPromptInput indicates ProcessPrompt was called with a nil PromptInput.
	ErrNilPromptInput = errors.New("ai prompt input cannot be nil")
)

// ChatMessage represents a single turn in the conversation history sent to the LLM.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// RequestedOrderItem represents an item extracted from a <crear_pedido> tag.
type RequestedOrderItem struct {
	SKU         string `json:"sku"`
	ProductName string `json:"product_name"`
	Color       string `json:"color"`
	Size        string `json:"size"`
	Quantity    int    `json:"cantidad"`
}

// PromptInput encapsulates all store, customer, catalog, delivery, and history context for an LLM turn.
type PromptInput struct {
	StoreID               int64
	StoreName             string
	Currency              string
	CustomSystemPrompt    string
	CustomerID            int64
	CustomerName          string
	CustomerStatus        string
	CustomerPhone         string
	CustomerEmail         string
	CustomerAddress       string
	SessionContext        map[string]any
	ProductCatalogContext string
	DeliveryZonesContext  string
	History               []ChatMessage
	UserMessage           string
}

// ProcessResult is the structured, tag-parsed response from an AI provider.
type ProcessResult struct {
	Reply           string
	RawResponse     string
	Intent          string
	MemoryUpdates   map[string]any
	OrderItems      []RequestedOrderItem
	AssignZoneID    *int64
	RequestStaticQR bool
	InputTokens     int
	OutputTokens    int
	ModelUsed       string
	Score           float64
}

// Provider represents an interface for external AI services.
type Provider interface {
	ProcessMessage(ctx context.Context, storeID int64, message string, contextData map[string]interface{}) (*ProcessResult, error)
	ProcessPrompt(ctx context.Context, input *PromptInput) (*ProcessResult, error)
}

// ProviderConfig holds configuration parameters for selecting and initializing an AI Provider.
type ProviderConfig struct {
	ProviderName string
	APIKey       string
	BaseURL      string
	Model        string
	Timeout      time.Duration
}

// NewProvider builds the configured AI provider, falling back safely to DummyProvider when no API key is set.
func NewProvider(cfg ProviderConfig) Provider {
	providerName := strings.ToLower(strings.TrimSpace(cfg.ProviderName))
	if providerName == "deepseek" || (providerName == "" && strings.TrimSpace(cfg.APIKey) != "") {
		provider, err := NewDeepSeekProvider(DeepSeekConfig{
			APIKey:  cfg.APIKey,
			BaseURL: cfg.BaseURL,
			Model:   cfg.Model,
			Timeout: cfg.Timeout,
		})
		if err == nil {
			return provider
		}
		slog.Warn("Falling back to DummyProvider because DeepSeek provider could not be initialized", "reason", err.Error())
	}

	return NewDummyProvider()
}

// DummyProvider is a deterministic mock implementation of Provider for local development and tests.
type DummyProvider struct{}

// NewDummyProvider creates a new mock AI provider.
func NewDummyProvider() Provider {
	return &DummyProvider{}
}

// ProcessMessage simulates processing an AI request with simple keyword matching.
func (d *DummyProvider) ProcessMessage(ctx context.Context, storeID int64, message string, contextData map[string]interface{}) (*ProcessResult, error) {
	return d.ProcessPrompt(ctx, &PromptInput{
		StoreID:        storeID,
		SessionContext: contextData,
		UserMessage:    message,
	})
}

// ProcessPrompt simulates processing an enriched AI prompt deterministically.
func (d *DummyProvider) ProcessPrompt(_ context.Context, input *PromptInput) (*ProcessResult, error) {
	if input == nil {
		return nil, ErrNilPromptInput
	}

	intent := "unknown"
	reply := "Entiendo, gracias por tu mensaje."
	var orderItems []RequestedOrderItem

	switch input.UserMessage {
	case "Quiero 2 bolsas de quinua":
		intent = "add_to_cart"
		reply = "Tengo quinua real disponible. ¿Deseas 2 unidades?"
	case "Si":
		intent = "confirm_order"
		reply = "Pedido confirmado. Tu total es 100."
		sku := extractFirstCatalogSKU(input.ProductCatalogContext)
		orderItems = []RequestedOrderItem{
			{
				SKU:         sku,
				ProductName: "Quinoa",
				Quantity:    1,
			},
		}
	}

	return &ProcessResult{
		Reply:        reply,
		RawResponse:  reply,
		Intent:       intent,
		OrderItems:   orderItems,
		InputTokens:  10,
		OutputTokens: 20,
		ModelUsed:    "dummy-v1",
		Score:        0.9,
	}, nil
}

func extractFirstCatalogSKU(catalogContext string) string {
	const marker = "[CÓDIGO: "
	idx := strings.Index(catalogContext, marker)
	if idx < 0 {
		return ""
	}
	rest := catalogContext[idx+len(marker):]
	end := strings.IndexByte(rest, ']')
	if end <= 0 {
		return ""
	}
	sku := strings.TrimSpace(rest[:end])
	if sku == "" || strings.EqualFold(sku, "N/A") {
		return ""
	}
	return sku
}
