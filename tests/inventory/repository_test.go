package inventory_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
	"kallpa-api/tests/repositories"
)

func TestProductRepository_LowStockQuery(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	// Create a product with store ID 1
	product := &domain.Product{Name: "Low Stock Product", BasePrice: decimal.NewFromInt(50), Status: "active", StoreID: 1}
	err := db.Create(product).Error
	assert.NoError(t, err)

	// Create variants with low stock
	variant1 := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU001"),
		StockQuantity: 2, // below threshold
	}
	err = db.Create(variant1).Error
	assert.NoError(t, err)

	variant2 := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU002"),
		StockQuantity: 15, // above threshold
	}
	err = db.Create(variant2).Error
	assert.NoError(t, err)

	// Query low stock with threshold 10
	lowStock, err := repo.LowStockQuery(context.Background(), 1, 10)
	assert.NoError(t, err)
	assert.Len(t, lowStock, 1)
	assert.Equal(t, variant1.ID, lowStock[0].ID)
}

func TestProductRepository_ToggleProductStatus(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	// Create a product with store ID 1
	product := &domain.Product{Name: "Toggle Product", Status: "active", StoreID: 1}
	err := db.Create(product).Error
	assert.NoError(t, err)

	// Create variant
	variant := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU001"),
		StockQuantity: 10,
	}
	err = db.Create(variant).Error
	assert.NoError(t, err)

	// Toggle to inactive
	err = repo.ToggleProductStatus(context.Background(), 1, product.ID)
	assert.NoError(t, err)

	// Verify toggled - check product status
	var updatedProduct domain.Product
	db.First(&updatedProduct, product.ID)
	// The ToggleProductStatus flips the product status
	assert.Equal(t, "inactive", updatedProduct.Status)

	// Toggle back to active
	err = repo.ToggleProductStatus(context.Background(), 1, product.ID)
	assert.NoError(t, err)

	// Verify toggled back to active
	db.First(&updatedProduct, product.ID)
	assert.Equal(t, "active", updatedProduct.Status)
}

func ptr(v string) *string {
	p := v
	return &p
}
