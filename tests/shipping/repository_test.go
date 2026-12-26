package shipping_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/shipping"
	"kallpa-api/tests/repositories"

	"github.com/shopspring/decimal"
)

func TestDeliveryZoneRepository_CreateZone(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.DeliveryZone{},
	)
	repo := shipping.NewDeliveryZoneRepository(db)

	// Create zone
	zone := &domain.DeliveryZone{
		StoreID: 1,
		Name:    "Zone A",
		Price:   decimal.NewFromInt(500),
	}
	err := repo.CreateZone(context.Background(), zone)
	assert.NoError(t, err)
	assert.NotZero(t, zone.ID)

	// List zones
	zones, err := repo.ListZones(context.Background(), 1)
	assert.NoError(t, err)
	assert.Len(t, zones, 1)
	assert.Equal(t, "Zone A", zones[0].Name)
	assert.Equal(t, decimal.NewFromInt(500), zones[0].Price)
}

func TestDeliveryZoneRepository_DeleteZone(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.DeliveryZone{},
	)
	repo := shipping.NewDeliveryZoneRepository(db)

	// Create zone to delete
	zone := &domain.DeliveryZone{
		StoreID: 1,
		Name:    "Zone to delete",
		Price:   decimal.NewFromInt(300),
	}
	err := repo.CreateZone(context.Background(), zone)
	assert.NoError(t, err)

	// Delete existing zone - should succeed (OK)
	err = repo.DeleteZone(context.Background(), zone.StoreID, zone.ID)
	assert.NoError(t, err) // delete existente → OK

	// Verify deletion - GetByID returns nil, nil when record not found
	got, err := repo.GetByID(context.Background(), zone.StoreID, zone.ID)
	assert.NoError(t, err)
	assert.Nil(t, got)
}

func TestDeliveryZoneRepository_DeleteZone_NotFound(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.DeliveryZone{},
	)
	repo := shipping.NewDeliveryZoneRepository(db)

	// Try to delete non-existent zone - should return shipping.ErrZoneNotFound (domain.ErrNotFound)
	err := repo.DeleteZone(context.Background(), 1, 9999)
	assert.ErrorIs(t, err, shipping.ErrZoneNotFound)
	assert.ErrorIs(t, err, domain.ErrNotFound)
}
