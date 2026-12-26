package dashboard

import (
	"context"

	"github.com/shopspring/decimal"
)

// Repository defines data operations for the dashboard.
type Repository interface {
	GetMetrics(ctx context.Context, storeID int64) (*MetricsResult, error)
}

// MetricsResult defines the raw database metrics result with exact decimal precision.
type MetricsResult struct {
	TotalIncome   decimal.Decimal
	SalesToday    decimal.Decimal
	PendingOrders int64
	LowStockCount int64
}
