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
			TotalIncome:   1234.56,
			SalesToday:    345.50,
			PendingOrders: 5,
			LowStockCount: 2,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.Equal(t, decimal.NewFromFloat(1234.56), metrics.TotalIncome)
		assert.Equal(t, decimal.NewFromFloat(345.50), metrics.SalesToday)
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
			TotalIncome:   0,
			PendingOrders: 0,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.Equal(t, decimal.NewFromFloat(0), metrics.TotalIncome)
		assert.Equal(t, int64(0), metrics.PendingOrders)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Large Numbers", func(t *testing.T) {
		expectedResult := &dashboard.MetricsResult{
			TotalIncome:   999999.99,
			PendingOrders: 1000,
		}

		mockRepo.On("GetMetrics", mock.Anything, int64(1)).Return(expectedResult, nil).Once()

		metrics, err := svc.GetDashboardMetrics(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, metrics)
		assert.Equal(t, decimal.NewFromFloat(999999.99), metrics.TotalIncome)
		assert.Equal(t, int64(1000), metrics.PendingOrders)

		mockRepo.AssertExpectations(t)
	})
}
