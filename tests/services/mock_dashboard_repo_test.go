package services_test

import (
	"context"

	"kallpa-api/internal/dashboard"

	"github.com/stretchr/testify/mock"
)

// MockDashboardRepository implements dashboard.Repository for testing
type MockDashboardRepository struct {
	mock.Mock
}

func (m *MockDashboardRepository) GetMetrics(ctx context.Context, storeID int64) (*dashboard.MetricsResult, error) {
	args := m.Called(ctx, storeID)
	if args.Get(0) != nil {
		return args.Get(0).(*dashboard.MetricsResult), args.Error(1)
	}
	return nil, args.Error(1)
}
