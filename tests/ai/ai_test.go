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
		})
	}
}
