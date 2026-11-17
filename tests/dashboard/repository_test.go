package dashboard_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/dashboard"
	"kallpa-api/internal/domain"
	"kallpa-api/tests/repositories"

	"github.com/shopspring/decimal"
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

	// Insert test data with StoreID=1
	customerID := int64(1)
	customer := &domain.Customer{StoreID: customerID}
	err := db.Create(customer).Error
	assert.NoError(t, err)

	// Create 3 paid orders with total income of 300
	for i := 0; i < 3; i++ {
		order := &domain.Order{
			StoreID:        1, // Use store ID 1
			CustomerID:     customer.ID,
			Status:         domain.OrderStatusPaid,
			DeliveryZoneID: nil,
			Total:          decimal.NewFromInt(100), // Set total explicitly
		}
		err = db.Create(order).Error
		assert.NoError(t, err)
	}

	// Create a pending payment order
	pendingOrder := &domain.Order{
		StoreID:        1,
		CustomerID:     customer.ID,
		Status:         domain.OrderStatusPendingPayment,
		DeliveryZoneID: nil,
		Total:          decimal.NewFromInt(0),
	}
	err = db.Create(pendingOrder).Error
	assert.NoError(t, err)

	// Act
	metrics, err := repo.GetMetrics(context.Background(), 1) // use storeID 1
	assert.NoError(t, err)
	assert.NotNil(t, metrics)

	// Assert totals - GetMetrics counts Paid+Processing as pending,
	// and sums total for Paid/Processing/Shipped/Delivered
	assert.Equal(t, int64(3), metrics.PendingOrders)   // 3 paid orders counted as pending
	assert.Equal(t, float64(300), metrics.TotalIncome) // 3 paid orders * 100 base price
}
