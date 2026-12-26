package dashboard

import (
	"context"

	"github.com/shopspring/decimal"
)

// MetricsResponse represents the calculated dashboard metrics.
type MetricsResponse struct {
	TotalIncome   decimal.Decimal `json:"total_income"`
	SalesToday    decimal.Decimal `json:"sales_today"`
	PendingOrders int64           `json:"pending_orders"`
	LowStockCount int64           `json:"low_stock_count"`
}

// Service defines business operations for the dashboard.
type Service interface {
	GetDashboardMetrics(ctx context.Context, storeID int64) (*MetricsResponse, error)
}

type service struct {
	repo Repository
}

// NewService creates a new dashboard service.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

// GetDashboardMetrics returns KPI metrics for a store.
func (s *service) GetDashboardMetrics(ctx context.Context, storeID int64) (*MetricsResponse, error) {
	result, err := s.repo.GetMetrics(ctx, storeID)
	if err != nil {
		return nil, err
	}

	return &MetricsResponse{
		TotalIncome:   decimal.NewFromFloat(result.TotalIncome),
		SalesToday:    decimal.NewFromFloat(result.SalesToday),
		PendingOrders: result.PendingOrders,
		LowStockCount: result.LowStockCount,
	}, nil
}
