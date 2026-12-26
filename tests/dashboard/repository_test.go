package dashboard_test

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/domain"
	"kallpa-api/tests/repositories"
)

func TestDashboardRepository_GetMetrics(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Customer{},
		&domain.Order{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.DeliveryZone{},
	)
	repo := dashboard.NewRepository(db)

	customer := &domain.Customer{StoreID: 1}
	assert.NoError(t, db.Create(customer).Error)

	// Create 3 paid orders today with fractional cents (19.99 * 3 = 59.97 exact, which drifts in float64)
	for i := 0; i < 3; i++ {
		order := &domain.Order{
			StoreID:    1,
			CustomerID: customer.ID,
			Status:     domain.OrderStatusPaid,
			Total:      decimal.RequireFromString("19.99"),
		}
		assert.NoError(t, db.Create(order).Error)
	}

	// Create 1 historical paid order from 2 days ago (counts in TotalIncome & PendingOrders, NOT in SalesToday)
	historicalOrder := &domain.Order{
		StoreID:    1,
		CustomerID: customer.ID,
		Status:     domain.OrderStatusPaid,
		Total:      decimal.RequireFromString("100.03"),
		CreatedAt:  time.Now().UTC().Add(-48 * time.Hour),
	}
	assert.NoError(t, db.Create(historicalOrder).Error)

	// Create a pending payment order (excluded from TotalIncome, SalesToday, and PendingOrders)
	pendingOrder := &domain.Order{
		StoreID:    1,
		CustomerID: customer.ID,
		Status:     domain.OrderStatusPendingPayment,
		Total:      decimal.NewFromInt(75),
	}
	assert.NoError(t, db.Create(pendingOrder).Error)

	// Active product in store 1 with 2 low-stock variants (< 5) and 1 healthy variant (>= 5)
	activeProd := &domain.Product{StoreID: 1, Name: "Polera Kallpa", Status: "active", BasePrice: decimal.NewFromInt(80)}
	assert.NoError(t, db.Create(activeProd).Error)
	assert.NoError(t, db.Create(&domain.ProductVariant{ProductID: activeProd.ID, StockQuantity: 0}).Error)
	assert.NoError(t, db.Create(&domain.ProductVariant{ProductID: activeProd.ID, StockQuantity: 4}).Error)
	assert.NoError(t, db.Create(&domain.ProductVariant{ProductID: activeProd.ID, StockQuantity: 5}).Error)

	// Inactive product in store 1 and active product in store 2 must NOT pollute store 1 low_stock_count
	inactiveProd := &domain.Product{StoreID: 1, Name: "Archived", Status: "inactive", BasePrice: decimal.NewFromInt(50)}
	assert.NoError(t, db.Create(inactiveProd).Error)
	assert.NoError(t, db.Create(&domain.ProductVariant{ProductID: inactiveProd.ID, StockQuantity: 1}).Error)

	otherStoreProd := &domain.Product{StoreID: 2, Name: "Other Store", Status: "active", BasePrice: decimal.NewFromInt(50)}
	assert.NoError(t, db.Create(otherStoreProd).Error)
	assert.NoError(t, db.Create(&domain.ProductVariant{ProductID: otherStoreProd.ID, StockQuantity: 2}).Error)

	metrics, err := repo.GetMetrics(context.Background(), 1)
	assert.NoError(t, err)
	if assert.NotNil(t, metrics) {
		assert.Equal(t, int64(4), metrics.PendingOrders)
		assert.True(t, metrics.TotalIncome.Equal(decimal.RequireFromString("160.00")), "expected TotalIncome 160.00, got %s", metrics.TotalIncome)
		assert.True(t, metrics.SalesToday.Equal(decimal.RequireFromString("59.97")), "expected SalesToday 59.97, got %s", metrics.SalesToday)
		assert.Equal(t, int64(2), metrics.LowStockCount)
	}
}
