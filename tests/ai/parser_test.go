package ai_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/ai"
)

func TestParseResponse_AllTagsAndCleanText(t *testing.T) {
	raw := `¡Claro caserito! Ya registré tu dirección y creé tu pedido.
<memoria>{"full_name": "Carlos Mamani", "address": "Av. Arce 2140"}</memoria>
<crear_pedido>
[
  {"sku": "JEAN-AZ-38", "product_name": "Jean Clásico Stonewash", "color": "Azul Clásico", "size": "38", "cantidad": 2},
  {"product_name": "Camiseta Oversize Kallpa", "color": "Negro", "size": "M"}
]
</crear_pedido>
<asignar_zona>3</asignar_zona>
<qr>
Te paso el QR enseguida.`

	parsed := ai.ParseResponse(raw)

	assert.Equal(t, "confirm_order", parsed.Intent)
	assert.Equal(t, "¡Claro caserito! Ya registré tu dirección y creé tu pedido.\n\nTe paso el QR enseguida.", parsed.CleanText)
	assert.True(t, parsed.RequestStaticQR)

	require.NotNil(t, parsed.MemoryUpdates)
	assert.Equal(t, "Carlos Mamani", parsed.MemoryUpdates["full_name"])
	assert.Equal(t, "Av. Arce 2140", parsed.MemoryUpdates["address"])

	require.Len(t, parsed.OrderItems, 2)
	assert.Equal(t, "JEAN-AZ-38", parsed.OrderItems[0].SKU)
	assert.Equal(t, "Jean Clásico Stonewash", parsed.OrderItems[0].ProductName)
	assert.Equal(t, "Azul Clásico", parsed.OrderItems[0].Color)
	assert.Equal(t, "38", parsed.OrderItems[0].Size)
	assert.Equal(t, 2, parsed.OrderItems[0].Quantity)

	// Default quantity = 1 when omitted
	assert.Equal(t, "", parsed.OrderItems[1].SKU)
	assert.Equal(t, "Camiseta Oversize Kallpa", parsed.OrderItems[1].ProductName)
	assert.Equal(t, 1, parsed.OrderItems[1].Quantity)

	require.NotNil(t, parsed.AssignZoneID)
	assert.Equal(t, int64(3), *parsed.AssignZoneID)
}

func TestParseZoneTag_PickupNegativeOne(t *testing.T) {
	raw := `Perfecto, te esperamos en la tienda. <asignar_zona>-1</asignar_zona>`
	parsed := ai.ParseResponse(raw)

	assert.Equal(t, "assign_zone", parsed.Intent)
	assert.Equal(t, "Perfecto, te esperamos en la tienda.", parsed.CleanText)
	require.NotNil(t, parsed.AssignZoneID)
	assert.Equal(t, int64(-1), *parsed.AssignZoneID)
}

func TestParseOrderTags_SingleObjectAndQuantityAlias(t *testing.T) {
	raw := `Listo! <crear_pedido>{"sku": "TSHIRT-BL-L", "product_name": "Camiseta", "quantity": 3}</crear_pedido>`
	items := ai.ParseOrderTags(raw)

	require.Len(t, items, 1)
	assert.Equal(t, "TSHIRT-BL-L", items[0].SKU)
	assert.Equal(t, 3, items[0].Quantity)
}

func TestParseResponse_MalformedAndUnclosedTagsDoNotLeakOrPanic(t *testing.T) {
	raw := `Hola caserito, revisando tu consulta.
<memoria>{bad json}</memoria>
<asignar_zona>no-es-numero</asignar_zona>
<crear_pedido>[{"sku": "TRUNCATED"`

	parsed := ai.ParseResponse(raw)

	assert.Equal(t, "chat", parsed.Intent)
	assert.Nil(t, parsed.MemoryUpdates)
	assert.Empty(t, parsed.OrderItems)
	assert.Nil(t, parsed.AssignZoneID)
	assert.Equal(t, "Hola caserito, revisando tu consulta.", parsed.CleanText)
}
