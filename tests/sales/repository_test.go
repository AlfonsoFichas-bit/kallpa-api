package sales_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/sales"
	"kallpa-api/tests/repositories"

	"github.com/shopspring/decimal"
)

func TestOrderRepository_ListOrders(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Customer{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.Order{},
		&domain.OrderItem{},
	)
	repo := sales.NewOrderRepository(db)

	customerID := int64(1)
	customer := &domain.Customer{StoreID: customerID}
	err := db.Create(customer).Error
	assert.NoError(t, err)

	product := &domain.Product{Name: "Test Product", BasePrice: decimal.NewFromInt(100)}
	err = db.Create(product).Error
	assert.NoError(t, err)

	variant := &domain.ProductVariant{ProductID: product.ID, SKU: ptr("SKU001"), StockQuantity: 10}
	err = db.Create(variant).Error
	assert.NoError(t, err)

	// Create draft order
	draftOrder := &domain.Order{
		StoreID:       customerID,
		CustomerID:    customer.ID,
		Status:        domain.OrderStatusDraft,
		PaymentMethod: nil,
	}
	err = db.Create(draftOrder).Error
	assert.NoError(t, err)

	// Create pending payment order
	pendingOrder := &domain.Order{
		StoreID:       customerID,
		CustomerID:    customer.ID,
		Status:        domain.OrderStatusPendingPayment,
		PaymentMethod: nil,
	}
	err = db.Create(pendingOrder).Error
	assert.NoError(t, err)

	// List all orders (no filter)
	allOrders, err := repo.ListOrders(context.Background(), customerID, "")
	assert.NoError(t, err)
	assert.Len(t, allOrders, 2)

	// List by status draft
	draftOrders, err := repo.ListOrders(context.Background(), customerID, string(domain.OrderStatusDraft))
	assert.NoError(t, err)
	assert.Len(t, draftOrders, 1)
	assert.Equal(t, draftOrder.ID, draftOrders[0].ID)

	// List by status pending_payment
	pendingOrders, err := repo.ListOrders(context.Background(), customerID, string(domain.OrderStatusPendingPayment))
	assert.NoError(t, err)
	assert.Len(t, pendingOrders, 1)
	assert.Equal(t, pendingOrder.ID, pendingOrders[0].ID)
}

func TestOrderRepository_FindLatestDraftByCustomer(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Customer{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.Order{},
		&domain.OrderItem{},
	)
	repo := sales.NewOrderRepository(db)

	customerID := int64(1)
	customer := &domain.Customer{StoreID: customerID}
	err := db.Create(customer).Error
	assert.NoError(t, err)

	product := &domain.Product{Name: "Test Product", BasePrice: decimal.NewFromInt(100)}
	err = db.Create(product).Error
	assert.NoError(t, err)

	variant := &domain.ProductVariant{ProductID: product.ID, SKU: ptr("SKU001"), StockQuantity: 10}
	err = db.Create(variant).Error
	assert.NoError(t, err)

	// Create first draft (older)
	oldestDraft := &domain.Order{
		StoreID:    customerID,
		CustomerID: customer.ID,
		Status:     domain.OrderStatusDraft,
	}
	err = db.Create(oldestDraft).Error
	assert.NoError(t, err)

	// Create second draft (more recent)
	recentDraft := &domain.Order{
		StoreID:    customerID,
		CustomerID: customer.ID,
		Status:     domain.OrderStatusDraft,
	}
	err = db.Create(recentDraft).Error
	assert.NoError(t, err)

	// Find latest draft
	latest, err := repo.FindLatestDraftByCustomer(context.Background(), customerID, customer.ID)
	assert.NoError(t, err)
	assert.NotNil(t, latest)
	assert.Equal(t, recentDraft.ID, latest.ID) // should return the more recent one
}

func ptr(v string) *string {
	p := v
	return &p
}
