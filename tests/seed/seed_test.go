package seed_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/seed"
	"kallpa-api/tests/repositories"
)

func TestSeed_Run_CreatesDemoStoreAndAccount(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.Store{}, &domain.User{})

	opts := seed.DefaultOptions()
	opts.UserEmail = "Demo@Example.com "
	opts.UserPhone = "70012345"

	result, err := seed.Run(context.Background(), db, &opts)
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.StoreCreated)
	assert.True(t, result.UserCreated)
	assert.Equal(t, seed.DefaultStoreName, result.Store.Name)
	assert.Equal(t, seed.DefaultStoreSlug, result.Store.Slug)
	assert.Equal(t, "BOB", result.Store.Currency)
	assert.True(t, result.Store.IsActive)

	assert.Equal(t, "demo@example.com", result.User.Email)
	assert.Equal(t, seed.DefaultUserName, result.User.Name)
	assert.Equal(t, domain.RoleStoreOwner, result.User.Role)
	require.NotNil(t, result.User.StoreID)
	assert.Equal(t, result.Store.ID, *result.User.StoreID)
	require.NotNil(t, result.User.Phone)
	assert.Equal(t, "70012345", *result.User.Phone)
	assert.NoError(t, bcrypt.CompareHashAndPassword([]byte(result.User.PasswordHash), []byte(seed.DefaultUserPassword)))

	// The seeded account can log in through the real auth service.
	authSvc := auth.NewService(auth.NewUserRepository(db), "test-secret")
	tokens, err := authSvc.Login(context.Background(), "demo@example.com", seed.DefaultUserPassword)
	require.NoError(t, err)
	assert.NotEmpty(t, tokens.AccessToken)
	assert.NotEmpty(t, tokens.RefreshToken)
}

func TestSeed_Run_IsIdempotent(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.Store{}, &domain.User{})

	first, err := seed.Run(context.Background(), db, nil)
	require.NoError(t, err)
	require.True(t, first.UserCreated)

	secondOpts := seed.DefaultOptions()
	secondOpts.UserPassword = "differentpass123"
	second, err := seed.Run(context.Background(), db, &secondOpts)
	require.NoError(t, err)
	assert.False(t, second.StoreCreated)
	assert.False(t, second.UserCreated)
	assert.Equal(t, first.Store.ID, second.Store.ID)
	assert.Equal(t, first.User.ID, second.User.ID)
	assert.Equal(t, first.User.PasswordHash, second.User.PasswordHash)

	var storeCount, userCount int64
	require.NoError(t, db.Model(&domain.Store{}).Count(&storeCount).Error)
	require.NoError(t, db.Model(&domain.User{}).Count(&userCount).Error)
	assert.Equal(t, int64(1), storeCount)
	assert.Equal(t, int64(1), userCount)
}

func TestSeed_Run_RejectsInvalidOptions(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.Store{}, &domain.User{})

	t.Run("nil database", func(t *testing.T) {
		_, err := seed.Run(context.Background(), nil, nil)
		assert.Error(t, err)
	})

	t.Run("short password", func(t *testing.T) {
		opts := seed.DefaultOptions()
		opts.UserPassword = "short"
		_, err := seed.Run(context.Background(), db, &opts)
		assert.Error(t, err)
	})
}
