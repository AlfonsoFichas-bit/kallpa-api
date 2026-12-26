package inventory_test

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

func TestAnalyzeAssistantQuery(t *testing.T) {
	t.Run("broad intent without specific terms", func(t *testing.T) {
		cases := []string{
			"que tienes?",
			"¿Qué tienes?", // "qué" is 3 runes (4 UTF-8 bytes) and must NOT become a specific search term
			"ver catalogo",
			"muéstrame tu catálogo!",
			"qué vendes?",
		}

		for _, msg := range cases {
			plan := inventory.AnalyzeAssistantQuery(msg)
			assert.True(t, plan.IsBroadIntent, "expected broad intent for %q", msg)
			assert.Empty(t, plan.SearchTerms, "expected no specific search terms for %q, got %v", msg, plan.SearchTerms)
			assert.True(t, plan.ShouldQuery(), "expected ShouldQuery() true for %q", msg)
		}
	})

	t.Run("short greetings or unrelated short tokens do not query DB", func(t *testing.T) {
		for _, msg := range []string{"", "   ", "hola!", "ok", "sí"} {
			plan := inventory.AnalyzeAssistantQuery(msg)
			assert.False(t, plan.IsBroadIntent, "unexpected broad intent for %q", msg)
			assert.Empty(t, plan.SearchTerms, "unexpected terms for %q", msg)
			assert.False(t, plan.ShouldQuery(), "expected ShouldQuery() false for %q", msg)
		}
	})

	t.Run("plural stemming and Bolivian clothing synonyms", func(t *testing.T) {
		jeansPlan := inventory.AnalyzeAssistantQuery("tienes jeans?")
		assert.True(t, jeansPlan.IsBroadIntent)
		assert.Contains(t, jeansPlan.SearchTerms, "jeans")
		assert.Contains(t, jeansPlan.SearchTerms, "jean")

		camisasPlan := inventory.AnalyzeAssistantQuery("busco camisas blancas")
		assert.True(t, camisasPlan.IsBroadIntent)
		assert.Contains(t, camisasPlan.SearchTerms, "camisas")
		assert.Contains(t, camisasPlan.SearchTerms, "camisa")
		assert.Contains(t, camisasPlan.SearchTerms, "camiseta")
		assert.Contains(t, camisasPlan.SearchTerms, "blanca")

		polerasPlan := inventory.AnalyzeAssistantQuery("quiero poleras negras")
		assert.Contains(t, polerasPlan.SearchTerms, "poleras")
		assert.Contains(t, polerasPlan.SearchTerms, "polera")
		assert.Contains(t, polerasPlan.SearchTerms, "camiseta")

		typoPlan := inventory.AnalyzeAssistantQuery("pols")
		assert.Contains(t, typoPlan.SearchTerms, "pols")
		assert.Contains(t, typoPlan.SearchTerms, "polo")

		esPluralPlan := inventory.AnalyzeAssistantQuery("colores")
		assert.Contains(t, esPluralPlan.SearchTerms, "colores")
		assert.Contains(t, esPluralPlan.SearchTerms, "color")
	})

	t.Run("preserves ñ and hyphenated SKU tokens", func(t *testing.T) {
		plan := inventory.AnalyzeAssistantQuery("Tienes diseño JEAN-AZ-38?")
		assert.Contains(t, plan.SearchTerms, "diseño")
		assert.Contains(t, plan.SearchTerms, "jean-az-38")
	})
}

func TestFormatProductsForLLM(t *testing.T) {
	t.Run("empty list returns explicit Spanish fallback message", func(t *testing.T) {
		out := inventory.FormatProductsForLLM(nil)
		assert.Equal(t, "No se encontraron productos específicos relacionados con la consulta en el inventario.", out)
	})

	t.Run("formats products with variants, additional prices, defaults, and AGOTADO stock", func(t *testing.T) {
		products := []domain.Product{
			{
				ID:          1,
				Name:        "Jean Clásico Stonewash",
				Description: ptr("Pantalón jean corte recto."),
				BasePrice:   decimal.NewFromInt(150),
				Variants: []domain.ProductVariant{
					{
						SKU:             ptr("JEAN-AZ-38"),
						Size:            ptr("38"),
						Color:           ptr("Azul Clásico"),
						AdditionalPrice: decimal.Zero,
						StockQuantity:   5,
					},
					{
						SKU:             ptr("JEAN-AZ-42"),
						Size:            ptr("42"),
						Color:           ptr("Azul Clásico"),
						AdditionalPrice: decimal.NewFromInt(15),
						StockQuantity:   0,
					},
					{
						SKU:             nil,
						Size:            nil,
						Color:           nil,
						AdditionalPrice: decimal.Zero,
						StockQuantity:   2,
					},
				},
			},
			{
				ID:        2,
				Name:      "Gorra Andina",
				BasePrice: decimal.NewFromInt(45),
			},
		}

		formatted := inventory.FormatProductsForLLM(products)
		require.NotEmpty(t, formatted)

		assert.Contains(t, formatted, "Producto: Jean Clásico Stonewash")
		assert.Contains(t, formatted, "Descripción: Pantalón jean corte recto.")
		assert.Contains(t, formatted, "Precio Base: 150 Bs.")
		assert.Contains(t, formatted, "Variantes Disponibles:")
		assert.Contains(t, formatted, "  - [CÓDIGO: JEAN-AZ-38] | Talla: 38 | Color: Azul Clásico | Precio: 150 Bs. | Stock: 5 unidades")
		assert.Contains(t, formatted, "  - [CÓDIGO: JEAN-AZ-42] | Talla: 42 | Color: Azul Clásico | Precio: 165 Bs. | Stock: AGOTADO")
		assert.Contains(t, formatted, "  - [CÓDIGO: N/A] | Talla: Única | Color: Único | Precio: 150 Bs. | Stock: 2 unidades")
		assert.Contains(t, formatted, "Producto: Gorra Andina")
		assert.Contains(t, formatted, "Variantes: No especificadas (Consultar stock general)")
	})
}
