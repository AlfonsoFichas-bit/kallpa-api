package chat_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/chat"
	"kallpa-api/internal/domain"
	"kallpa-api/tests/repositories"
)

func strPtr(s string) *string { return &s }
func i64Ptr(v int64) *int64   { return &v }

func TestChatRepository_ListRecentLogsAndDeactivate(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.ChatSession{},
		&domain.AiLog{},
	)
	repo := chat.NewRepository(db)
	ctx := context.Background()

	flow := chat.DefaultChatFlow
	s1 := &domain.ChatSession{StoreID: 1, CustomerID: 10, CurrentFlow: &flow, IsActive: true}
	s2 := &domain.ChatSession{StoreID: 1, CustomerID: 10, CurrentFlow: &flow, IsActive: true}
	otherStoreSession := &domain.ChatSession{StoreID: 2, CustomerID: 10, CurrentFlow: &flow, IsActive: true}

	require.NoError(t, repo.UpsertSession(ctx, s1))
	require.NoError(t, repo.UpsertSession(ctx, s2))
	require.NoError(t, repo.UpsertSession(ctx, otherStoreSession))

	// GetActiveSession returns the latest active session for store 1, customer 10
	active, err := repo.GetActiveSession(ctx, 1, 10)
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, s2.ID, active.ID)

	// Insert 8 interaction logs into s2; ListRecentLogs(limit=6) must return turns 3..8 chronologically (oldest -> newest)
	for i := 1; i <= 8; i++ {
		uMsg := fmt.Sprintf("user turn %d", i)
		aMsg := fmt.Sprintf("assistant turn %d", i)
		require.NoError(t, repo.CreateLog(ctx, &domain.AiLog{
			StoreID:       i64Ptr(1),
			ChatSessionID: &s2.ID,
			UserMessage:   &uMsg,
			AiResponse:    &aMsg,
		}))
	}

	recent, err := repo.ListRecentLogs(ctx, s2.ID, 6)
	require.NoError(t, err)
	require.Len(t, recent, 6)
	assert.Equal(t, "user turn 3", *recent[0].UserMessage)
	assert.Equal(t, "user turn 4", *recent[1].UserMessage)
	assert.Equal(t, "user turn 8", *recent[5].UserMessage)

	// DeactivateActiveSessions deactivates all active sessions for (store=1, customer=10) without touching store=2
	require.NoError(t, repo.DeactivateActiveSessions(ctx, 1, 10))

	afterReset, err := repo.GetActiveSession(ctx, 1, 10)
	require.NoError(t, err)
	assert.Nil(t, afterReset)

	stillActiveOtherStore, err := repo.GetActiveSession(ctx, 2, 10)
	require.NoError(t, err)
	require.NotNil(t, stillActiveOtherStore)
	assert.Equal(t, otherStoreSession.ID, stillActiveOtherStore.ID)
}

func TestFormatDeliveryZonesForLLMAndBuildChatHistory(t *testing.T) {
	t.Run("formats delivery zones including virtual pickup ID -1", func(t *testing.T) {
		assert.Equal(t, "No hay zonas de delivery configuradas.", chat.FormatDeliveryZonesForLLM(nil))

		zones := []domain.DeliveryZone{
			{ID: -1, StoreID: 1, Name: "Recojo en tienda", Price: decimal.Zero, IsActive: true},
			{ID: 1, StoreID: 1, Name: "Sopocachi / Centro", Price: decimal.NewFromInt(10), EstimatedTime: strPtr("30-45 min"), IsActive: true},
			{ID: 2, StoreID: 1, Name: "Zona Sur", Price: decimal.NewFromInt(15), IsActive: true},
		}

		formatted := chat.FormatDeliveryZonesForLLM(zones)
		assert.Contains(t, formatted, "ID: -1 | Zona: Recojo en tienda | Costo: 0 Bs. | Tiempo: Inmediato")
		assert.Contains(t, formatted, "ID: 1 | Zona: Sopocachi / Centro | Costo: 10 Bs. | Tiempo: 30-45 min")
		assert.Contains(t, formatted, "ID: 2 | Zona: Zona Sur | Costo: 15 Bs. | Tiempo: N/A")
	})

	t.Run("builds clean chat history stripping internal XML tags from saved raw responses", func(t *testing.T) {
		logs := []domain.AiLog{
			{
				UserMessage: strPtr("Me llamo Almir y busco jeans"),
				AiResponse:  strPtr("¡Claro Almir! <memoria>{\"full_name\":\"Almir\"}</memoria> Tenemos Jean Clásico."),
			},
			{
				UserMessage: strPtr("Dame uno talla 38"),
				AiResponse:  strPtr("¡Anotado! <crear_pedido>[{\"sku\":\"JEAN-AZ-38\",\"cantidad\":1}]</crear_pedido>"),
			},
		}

		history := chat.BuildChatHistoryFromLogs(logs)
		require.Len(t, history, 4)
		assert.Equal(t, ai.ChatMessage{Role: ai.RoleUser, Content: "Me llamo Almir y busco jeans"}, history[0])
		assert.Equal(t, ai.ChatMessage{Role: ai.RoleAssistant, Content: "¡Claro Almir!  Tenemos Jean Clásico."}, history[1])
		assert.Equal(t, ai.ChatMessage{Role: ai.RoleUser, Content: "Dame uno talla 38"}, history[2])
		assert.Equal(t, ai.ChatMessage{Role: ai.RoleAssistant, Content: "¡Anotado!"}, history[3])
	})
}
