package customers_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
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
	assert.NoError(t, db.Create(&domain.TelegramIdentity{TelegramID: tgID, FirstName: strPtr("John")}).Error)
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

	// When FullName still matches the previous Telegram FirstName, updating Telegram FirstName updates FullName
	c2, err := repo.UpsertByTelegramID(context.Background(), 1, 12345, "John Updated")
	assert.NoError(t, err)
	assert.NotNil(t, c2)
	assert.Equal(t, c1.ID, c2.ID)
	assert.Equal(t, "John Updated", *c2.FullName)

	// Once FullName is enriched (e.g., via <memoria> or PATCH), subsequent Telegram messages with the shorter FirstName must NOT clobber it
	_, err = repo.UpdateProfile(context.Background(), 1, c1.ID, customers.ProfileUpdate{
		FullName: strPtr("John Doe Quispe"),
	})
	assert.NoError(t, err)

	c3, err := repo.UpsertByTelegramID(context.Background(), 1, 12345, "John Updated")
	assert.NoError(t, err)
	if assert.NotNil(t, c3) && assert.NotNil(t, c3.FullName) {
		assert.Equal(t, "John Doe Quispe", *c3.FullName)
	}
}

func TestCustomerRepository_SyncTelegramIdentity(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.TelegramIdentity{}, &domain.Customer{})
	repo := customers.NewCustomerRepository(db)

	err := repo.SyncTelegramIdentity(context.Background(), 888999, "Ana", "@ana_quispe", "es")
	assert.NoError(t, err)

	var identity domain.TelegramIdentity
	assert.NoError(t, db.Where("telegram_id = ?", 888999).First(&identity).Error)
	if assert.NotNil(t, identity.FirstName) {
		assert.Equal(t, "Ana", *identity.FirstName)
	}
	if assert.NotNil(t, identity.Username) {
		assert.Equal(t, "ana_quispe", *identity.Username)
	}
	if assert.NotNil(t, identity.LanguageCode) {
		assert.Equal(t, "es", *identity.LanguageCode)
	}

	// Subsequent sync updates username without clearing existing language_code
	err = repo.SyncTelegramIdentity(context.Background(), 888999, "Ana", "ana_vip", "")
	assert.NoError(t, err)
	assert.NoError(t, db.Where("telegram_id = ?", 888999).First(&identity).Error)
	if assert.NotNil(t, identity.Username) {
		assert.Equal(t, "ana_vip", *identity.Username)
	}
	if assert.NotNil(t, identity.LanguageCode) {
		assert.Equal(t, "es", *identity.LanguageCode)
	}
}

func TestCustomerRepository_UpdateProfile(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.TelegramIdentity{}, &domain.Customer{})
	repo := customers.NewCustomerRepository(db)

	cust, err := repo.UpsertByTelegramID(context.Background(), 1, 777, "Almir")
	assert.NoError(t, err)

	// Cross-tenant update attempt must return nil and not mutate store 1 customer
	crossStore, err := repo.UpdateProfile(context.Background(), 2, cust.ID, customers.ProfileUpdate{
		Phone: strPtr("00000000"),
	})
	assert.NoError(t, err)
	assert.Nil(t, crossStore)

	// Valid store-scoped update persists non-nil fields
	updated, err := repo.UpdateProfile(context.Background(), 1, cust.ID, customers.ProfileUpdate{
		FullName: strPtr("Almir Villca"),
		Phone:    strPtr("77712345"),
		Email:    strPtr("almir@example.com"),
		Address:  strPtr("Av. Arce, Sopocachi"),
	})
	assert.NoError(t, err)
	if assert.NotNil(t, updated) {
		assert.Equal(t, "Almir Villca", *updated.FullName)
		assert.Equal(t, "77712345", *updated.Phone)
		assert.Equal(t, "almir@example.com", *updated.Email)
		assert.Equal(t, "Av. Arce, Sopocachi", *updated.Address)
	}
}

func TestCustomerRepository_ListByStore_OrderByLTVAndPreloadIdentity(t *testing.T) {
	db := repositories.SetupRepoDB(t, &domain.TelegramIdentity{}, &domain.Customer{})
	repo := customers.NewCustomerRepository(db)

	assert.NoError(t, db.Create(&domain.TelegramIdentity{
		TelegramID: 1001,
		FirstName:  strPtr("Ana"),
		Username:   strPtr("ana_vip"),
	}).Error)

	lead := &domain.Customer{
		StoreID:  1,
		FullName: strPtr("Lead Buyer"),
		Status:   "lead",
		LTV:      decimal.NewFromInt(0),
	}
	vip := &domain.Customer{
		StoreID:    1,
		TelegramID: int64Ptr(1001),
		FullName:   strPtr("Ana VIP"),
		Status:     "active",
		LTV:        decimal.NewFromInt(450),
	}
	regular := &domain.Customer{
		StoreID:  1,
		FullName: strPtr("Regular Buyer"),
		Status:   "active",
		LTV:      decimal.NewFromInt(120),
	}
	assert.NoError(t, db.Create(lead).Error)
	assert.NoError(t, db.Create(vip).Error)
	assert.NoError(t, db.Create(regular).Error)

	allCustomers, err := repo.ListByStore(context.Background(), 1, "all")
	assert.NoError(t, err)
	if assert.Len(t, allCustomers, 3) {
		assert.Equal(t, vip.ID, allCustomers[0].ID)
		assert.Equal(t, regular.ID, allCustomers[1].ID)
		assert.Equal(t, lead.ID, allCustomers[2].ID)
		if assert.NotNil(t, allCustomers[0].TelegramIdentity) {
			assert.Equal(t, "ana_vip", *allCustomers[0].TelegramIdentity.Username)
		}
	}

	activeOnly, err := repo.ListByStore(context.Background(), 1, "active")
	assert.NoError(t, err)
	assert.Len(t, activeOnly, 2)

	// Python parity alias: status=customer matches active buyers
	customerAlias, err := repo.ListByStore(context.Background(), 1, "customer")
	assert.NoError(t, err)
	assert.Len(t, customerAlias, 2)
}
