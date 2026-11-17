package auth_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"gorm.io/gorm"

	"kallpa-api/internal/auth"
	"kallpa-api/internal/domain"
	"kallpa-api/tests/repositories"
)

func TestUserRepository_Create(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.User{})
	repo := auth.NewUserRepository(db)

	user := &domain.User{
		Name:         "Test User",
		Email:        "test@example.com",
		PasswordHash: "hashed",
		Role:         domain.RoleStoreOwner,
	}
	err := repo.Create(context.Background(), user)
	assert.NoError(t, err)
	assert.NotZero(t, user.ID)

	// Verify retrieval
	got, err := repo.FindByID(context.Background(), user.ID)
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, "test@example.com", got.Email)

	byEmail, err := repo.FindByEmail(context.Background(), "test@example.com")
	assert.NoError(t, err)
	assert.NotNil(t, byEmail)
	assert.Equal(t, user.ID, byEmail.ID)
}

func TestUserRepository_Create_DBError(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.User{})
	repo := auth.NewUserRepository(db)

	sqlDB, err := db.DB()
	assert.NoError(t, err)
	sqlDB.Close()

	user := &domain.User{Name: "X", Email: "x@example.com", PasswordHash: "h", Role: domain.RoleStoreOwner}
	err = repo.Create(context.Background(), user)
	assert.Error(t, err)
	_ = gorm.ErrRecordNotFound
}

func TestUserRepository_FindByEmail_NotFound(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.User{})
	repo := auth.NewUserRepository(db)

	got, err := repo.FindByEmail(context.Background(), "nope@example.com")
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestUserRepository_FindByID_NotFound(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.User{})
	repo := auth.NewUserRepository(db)

	got, err := repo.FindByID(context.Background(), 9999)
	assert.NoError(t, err)
	assert.Nil(t, got)
}
