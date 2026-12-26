package ai_test

import (
	"context"
	"testing"

	"kallpa-api/internal/ai"
)

func TestDummyProviderProcessMessage(t *testing.T) {
	tests := []struct {
		name           string
		message        string
		expectedIntent string
	}{
		{
			name:           "unknown intent",
			message:        "hello",
			expectedIntent: "unknown",
		},
		{
			name:           "add_to_cart intent",
			message:        "Quiero 2 bolsas de quinua",
			expectedIntent: "add_to_cart",
		},
		{
			name:           "confirm_order intent",
			message:        "Si",
			expectedIntent: "confirm_order",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := ai.NewDummyProvider()
			ctx := context.Background()
			result, err := provider.ProcessMessage(ctx, 1, tt.message, nil)
			if err != nil {
				t.Fatalf("ProcessMessage returned unexpected error: %v", err)
			}
			if result.Intent != tt.expectedIntent {
				t.Errorf("Expected intent %q, got %q", tt.expectedIntent, result.Intent)
			}
			if tt.expectedIntent == "confirm_order" && len(result.OrderItems) != 1 {
				t.Errorf("Expected 1 deterministic OrderItem for confirm_order, got %d", len(result.OrderItems))
			}
		})
	}

	t.Run("extracts first catalog SKU on confirm_order when catalog context is provided", func(t *testing.T) {
		provider := ai.NewDummyProvider()
		res, err := provider.ProcessPrompt(context.Background(), &ai.PromptInput{
			StoreID:               1,
			ProductCatalogContext: "Producto: Test Quinoa\n  - [CÓDIGO: SKU-1] | Stock: 10 unidades",
			UserMessage:           "Si",
		})
		if err != nil {
			t.Fatalf("ProcessPrompt failed: %v", err)
		}
		if len(res.OrderItems) != 1 || res.OrderItems[0].SKU != "SKU-1" {
			t.Errorf("Expected OrderItem SKU 'SKU-1', got %+v", res.OrderItems)
		}
	})
}
