package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/shipping"
)

func TestShippingService_ListStoreZones(t *testing.T) {
	mockRepo := new(MockDeliveryZoneRepository)
	mockSales := new(MockSalesService)
	svc := shipping.NewService(mockRepo, mockSales)

	t.Run("Success with Virtual Pickup", func(t *testing.T) {
		zones := []domain.DeliveryZone{
			{ID: 1, Name: "Downtown", Price: decimal.NewFromFloat(15.0)},
		}

		mockRepo.On("ListZones", mock.Anything, int64(1)).Return(zones, nil).Once()

		result, err := svc.ListStoreZones(context.Background(), 1)
		assert.NoError(t, err)
		assert.Len(t, result, 2)
		assert.Equal(t, int64(-1), result[0].ID) // Pickup zone added automatically
		assert.Equal(t, "Recojo en tienda", result[0].Name)
		if assert.NotNil(t, result[0].EstimatedTime) {
			assert.Equal(t, "Inmediato", *result[0].EstimatedTime)
		}
		assert.Equal(t, int64(1), result[1].ID) // Actual DB zone
	})

	t.Run("DB Error", func(t *testing.T) {
		mockRepo.On("ListZones", mock.Anything, int64(1)).Return(nil, errors.New("db error")).Once()

		result, err := svc.ListStoreZones(context.Background(), 1)
		assert.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestShippingService_AssignZoneToOrder(t *testing.T) {
	mockRepo := new(MockDeliveryZoneRepository)
	mockSales := new(MockSalesService)
	svc := shipping.NewService(mockRepo, mockSales)

	t.Run("Assign Virtual Pickup", func(t *testing.T) {
		mockSales.On(
			"ApplyOrderShipping",
			mock.Anything,
			int64(1),
			int64(2),
			(*int64)(nil),
			mock.MatchedBy(func(d decimal.Decimal) bool {
				return d.Equal(decimal.NewFromInt(0))
			}),
			(*string)(nil),
		).Return(nil).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, -1) // -1 is Pickup
		assert.NoError(t, err)
	})

	t.Run("Assign Valid Zone", func(t *testing.T) {
		zone := &domain.DeliveryZone{ID: 10, IsActive: true, Price: decimal.NewFromFloat(20.5)}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(zone, nil).Once()

		mockSales.On(
			"ApplyOrderShipping",
			mock.Anything,
			int64(1),
			int64(2),
			mock.MatchedBy(func(id *int64) bool {
				return id != nil && *id == 10
			}),
			mock.MatchedBy(func(d decimal.Decimal) bool {
				return d.Equal(decimal.NewFromFloat(20.5))
			}),
			(*string)(nil),
		).Return(nil).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, 10)
		assert.NoError(t, err)
	})

	t.Run("Assign Valid Zone With Explicit Address", func(t *testing.T) {
		zone := &domain.DeliveryZone{ID: 10, IsActive: true, Price: decimal.NewFromFloat(20.5)}
		addr := "Av. Arce #2140"
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(zone, nil).Once()

		mockSales.On(
			"ApplyOrderShipping",
			mock.Anything,
			int64(1),
			int64(2),
			mock.MatchedBy(func(id *int64) bool {
				return id != nil && *id == 10
			}),
			mock.MatchedBy(func(d decimal.Decimal) bool {
				return d.Equal(decimal.NewFromFloat(20.5))
			}),
			mock.MatchedBy(func(a *string) bool {
				return a != nil && *a == addr
			}),
		).Return(nil).Once()

		err := svc.AssignZoneToOrderWithAddress(context.Background(), 1, 2, 10, &addr)
		assert.NoError(t, err)
	})

	t.Run("Zone Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(nil, nil).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, 10)
		assert.ErrorIs(t, err, shipping.ErrZoneNotFound)
	})

	t.Run("Zone Inactive", func(t *testing.T) {
		zone := &domain.DeliveryZone{ID: 10, IsActive: false, Price: decimal.NewFromFloat(20.5)}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(zone, nil).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, 10)
		assert.ErrorIs(t, err, shipping.ErrZoneNotFound)
	})

	t.Run("Repository Error on GetByID", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(nil, errors.New("db error")).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, 10)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})

	t.Run("Sales Service Error on ApplyOrderShipping", func(t *testing.T) {
		zone := &domain.DeliveryZone{ID: 10, IsActive: true, Price: decimal.NewFromFloat(20.5)}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(zone, nil).Once()

		mockSales.On(
			"ApplyOrderShipping",
			mock.Anything,
			int64(1),
			int64(2),
			mock.Anything,
			mock.AnythingOfType("decimal.Decimal"),
			(*string)(nil),
		).Return(errors.New("sales service error")).Once()

		err := svc.AssignZoneToOrder(context.Background(), 1, 2, 10)
		assert.Error(t, err)
		assert.Equal(t, "sales service error", err.Error())
	})
}

func TestShippingService_CreateZone(t *testing.T) {
	mockRepo := new(MockDeliveryZoneRepository)
	mockSales := new(MockSalesService)
	svc := shipping.NewService(mockRepo, mockSales)

	t.Run("Success With EstimatedTime", func(t *testing.T) {
		eta := " 30-45 min "
		mockRepo.On("CreateZone", mock.Anything, mock.MatchedBy(func(z *domain.DeliveryZone) bool {
			return z.Name == "North" && z.EstimatedTime != nil && *z.EstimatedTime == "30-45 min"
		})).Return(nil).Once()

		zone, err := svc.CreateZone(context.Background(), 1, "North", decimal.NewFromFloat(15.0), &eta)
		assert.NoError(t, err)
		assert.NotNil(t, zone)
		assert.Equal(t, "North", zone.Name)
		if assert.NotNil(t, zone.EstimatedTime) {
			assert.Equal(t, "30-45 min", *zone.EstimatedTime)
		}
		assert.True(t, zone.IsActive)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("CreateZone", mock.Anything, mock.AnythingOfType("*domain.DeliveryZone")).Return(errors.New("db error")).Once()

		zone, err := svc.CreateZone(context.Background(), 1, "North", decimal.NewFromFloat(15.0), nil)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, zone)
	})
}

func TestShippingService_DeleteZone(t *testing.T) {
	mockRepo := new(MockDeliveryZoneRepository)
	mockSales := new(MockSalesService)
	svc := shipping.NewService(mockRepo, mockSales)

	t.Run("Success", func(t *testing.T) {
		mockRepo.On("DeleteZone", mock.Anything, int64(1), int64(2)).Return(nil).Once()

		err := svc.DeleteZone(context.Background(), 1, 2)
		assert.NoError(t, err)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockRepo.On("DeleteZone", mock.Anything, int64(1), int64(2)).Return(errors.New("record not found")).Once()

		err := svc.DeleteZone(context.Background(), 1, 2)
		assert.ErrorIs(t, err, shipping.ErrZoneNotFound)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("DeleteZone", mock.Anything, int64(1), int64(2)).Return(errors.New("db error")).Once()

		err := svc.DeleteZone(context.Background(), 1, 2)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})
}
