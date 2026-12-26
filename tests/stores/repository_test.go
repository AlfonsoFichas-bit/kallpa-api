package stores_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/stores"
	"kallpa-api/tests/repositories"
)

func TestStoreRepository_GetActiveByBotToken(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.Store{})
	repo := stores.NewRepository(db)

	activeToken := "111222:ACTIVE-BOT-TOKEN"
	inactiveToken := "333444:INACTIVE-BOT-TOKEN"

	activeStore := &domain.Store{
		Name:     "Active Boutique",
		Slug:     "active-boutique",
		BotToken: &activeToken,
		Currency: "BOB",
		IsActive: true,
	}
	require.NoError(t, db.Create(activeStore).Error)

	inactiveStore := &domain.Store{
		Name:     "Disabled Boutique",
		Slug:     "disabled-boutique",
		BotToken: &inactiveToken,
		Currency: "BOB",
		IsActive: false,
	}
	require.NoError(t, db.Create(inactiveStore).Error)
	// GORM default:true ignores false on zero-value bool during Create unless updated explicitly
	require.NoError(t, db.Model(inactiveStore).Update("is_active", false).Error)

	ctx := context.Background()

	found, err := repo.GetActiveByBotToken(ctx, activeToken)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, activeStore.ID, found.ID)
	assert.Equal(t, "Active Boutique", found.Name)

	notActive, err := repo.GetActiveByBotToken(ctx, inactiveToken)
	require.NoError(t, err)
	assert.Nil(t, notActive, "inactive store must not be resolved for incoming Telegram webhooks")

	unknown, err := repo.GetActiveByBotToken(ctx, "999999:UNKNOWN")
	require.NoError(t, err)
	assert.Nil(t, unknown)

	empty, err := repo.GetActiveByBotToken(ctx, "   ")
	require.NoError(t, err)
	assert.Nil(t, empty)
}
