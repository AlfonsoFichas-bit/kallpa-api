package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/dashboard"
)

func TestDashboardService_GetDashboardMetrics(t *testing.T) {
	mockRepo := new(MockDashboardRepository)
	svc := dashboard.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedResult := &dashboard.MetricsResult{
			TotalIncome:   decimal.RequireFromString("1234.56"),
			SalesToday:    decimal.RequireFromString("345.50"),
			PendingOrders: 5,
			LowStockCount: 2,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.True(t, metrics.TotalIncome.Equal(decimal.RequireFromString("1234.56")))
		assert.True(t, metrics.SalesToday.Equal(decimal.RequireFromString("345.50")))
		assert.Equal(t, int64(5), metrics.PendingOrders)
		assert.Equal(t, int64(2), metrics.LowStockCount)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(nil, errors.New("db error")).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.Error(t, err)
		assert.Nil(t, metrics)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})

	t.Run("Zero Values", func(t *testing.T) {
		expectedResult := &dashboard.MetricsResult{
			TotalIncome:   decimal.Zero,
			SalesToday:    decimal.Zero,
			PendingOrders: 0,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.True(t, metrics.TotalIncome.Equal(decimal.Zero))
		assert.Equal(t, int64(0), metrics.PendingOrders)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Large Numbers", func(t *testing.T) {
		expectedResult := &dashboard.MetricsResult{
			TotalIncome:   decimal.RequireFromString("999999.99"),
			PendingOrders: 1000,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.True(t, metrics.TotalIncome.Equal(decimal.RequireFromString("999999.99")))
		assert.Equal(t, int64(1000), metrics.PendingOrders)

		mockRepo.AssertExpectations(t)
	})
}
