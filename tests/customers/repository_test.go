package customers_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
	"kallpa-api/tests/repositories"
)

func int64Ptr(v int64) *int64 { return &v }
func strPtr(v string) *string { return &v }

func TestCustomerRepository_FindByTelegramID(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.TelegramIdentity{}, &domain.Customer{})
	repo := customers.NewCustomerRepository(db)

	tgID := int64(12345)
	cust := &domain.Customer{StoreID: 1, TelegramID: &tgID, FullName: strPtr("John")}
	err := db.Create(cust).Error
	assert.NoError(t, err)

	got, err := repo.FindByTelegramID(context.Background(), 1, 12345)
	assert.NoError(t, err)
	assert.NotNil(t, got)
	assert.Equal(t, cust.ID, got.ID)

	// not found
	got, err = repo.FindByTelegramID(context.Background(), 1, 99999)
	assert.NoError(t, err)
	assert.Nil(t, got)

	// different store
	got, err = repo.FindByTelegramID(context.Background(), 2, 12345)
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestCustomerRepository_UpsertByTelegramID(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.TelegramIdentity{}, &domain.Customer{})
	repo := customers.NewCustomerRepository(db)

	c1, err := repo.UpsertByTelegramID(context.Background(), 1, 12345, "John Doe")
	assert.NoError(t, err)
	assert.NotNil(t, c1)
	assert.Equal(t, "John Doe", *c1.FullName)

	c2, err := repo.UpsertByTelegramID(context.Background(), 1, 12345, "John Updated")
	assert.NoError(t, err)
	assert.NotNil(t, c2)
	assert.Equal(t, c1.ID, c2.ID)
	assert.Equal(t, "John Updated", *c2.FullName)
}
