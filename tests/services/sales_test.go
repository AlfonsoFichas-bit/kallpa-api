package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/sales"
)

func TestSalesService_ListOrders(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Success", func(t *testing.T) {
		expectedOrders := []domain.Order{
			{ID: 1, StoreID: 1, Status: domain.OrderStatusPaid},
		}

		mockRepo.On("ListOrders", mock.Anything, int64(1), string(domain.OrderStatusPaid)).Return(expectedOrders, nil).Once()

		orders, err := svc.ListOrders(context.Background(), 1, string(domain.OrderStatusPaid))
		assert.NoError(t, err)
		assert.Len(t, orders, 1)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ListOrders", mock.Anything, int64(1), string(domain.OrderStatusPaid)).Return(nil, errors.New("db error")).Once()

		orders, err := svc.ListOrders(context.Background(), 1, string(domain.OrderStatusPaid))
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, orders)
	})
}

func TestSalesService_CreateOrder(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Success", func(t *testing.T) {
		variantID := int64(10)
		order := &domain.Order{
			CustomerID: 20,
			Items: []domain.OrderItem{
				{ProductVariantID: &variantID, Quantity: 2},
			},
		}

		// Mock Customer
		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()

		// Mock Variant
		variant := &domain.ProductVariant{
			ID:              10,
			AdditionalPrice: decimal.NewFromFloat(5.0),
			Product: &domain.Product{
				ID: 100, StoreID: 1, BasePrice: decimal.NewFromFloat(10.0), Name: "Test Product",
			},
		}
		mockInvRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(variant, nil).Once()

		// Mock Create
		mockRepo.On("CreateOrder", mock.Anything, mock.MatchedBy(func(o *domain.Order) bool {
			return o.Subtotal.Equal(decimal.NewFromFloat(30.0)) // 2 * (10 + 5)
		})).Return(nil).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.NoError(t, err)
		assert.NotNil(t, createdOrder)
		assert.True(t, createdOrder.Subtotal.Equal(decimal.NewFromFloat(30.0)))
	})

	t.Run("Idempotency Success", func(t *testing.T) {
		key := "unique-key"
		order := &domain.Order{
			CustomerID:     20,
			IdempotencyKey: &key,
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()

		existingOrder := &domain.Order{ID: 99, IdempotencyKey: &key}
		mockRepo.On("FindByIdempotencyKey", mock.Anything, int64(1), key).Return(existingOrder, nil).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.NoError(t, err)
		assert.Equal(t, int64(99), createdOrder.ID)
		// It should bypass creating the order again
	})

	t.Run("Customer Not Found", func(t *testing.T) {
		order := &domain.Order{CustomerID: 20}
		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(nil, nil).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.ErrorContains(t, err, "customer 20 not found")
		assert.Nil(t, createdOrder)
	})

	t.Run("Variant Belongs to Another Store", func(t *testing.T) {
		variantID := int64(10)
		order := &domain.Order{
			CustomerID: 20,
			Items: []domain.OrderItem{
				{ProductVariantID: &variantID, Quantity: 2},
			},
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()

		variant := &domain.ProductVariant{
			ID: 10,
			Product: &domain.Product{
				ID: 100, StoreID: 99, // Wrong store ID
			},
		}
		mockInvRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(variant, nil).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.ErrorContains(t, err, "does not belong to this store")
		assert.Nil(t, createdOrder)
	})

	t.Run("Repository Error on FindByIdempotencyKey", func(t *testing.T) {
		key := "unique-key"
		order := &domain.Order{
			CustomerID:     20,
			IdempotencyKey: &key,
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()
		mockRepo.On("FindByIdempotencyKey", mock.Anything, int64(1), key).Return(nil, errors.New("db error")).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, createdOrder)
	})

	t.Run("Repository Error on CreateOrder", func(t *testing.T) {
		variantID := int64(10)
		order := &domain.Order{
			CustomerID: 20,
			Items: []domain.OrderItem{
				{ProductVariantID: &variantID, Quantity: 2},
			},
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()

		variant := &domain.ProductVariant{
			ID:              10,
			AdditionalPrice: decimal.NewFromFloat(5.0),
			Product: &domain.Product{
				ID: 100, StoreID: 1, BasePrice: decimal.NewFromFloat(10.0), Name: "Test Product",
			},
		}
		mockInvRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(variant, nil).Once()

		mockRepo.On("CreateOrder", mock.Anything, mock.AnythingOfType("*domain.Order")).Return(errors.New("db error")).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, createdOrder)
	})

	t.Run("Variant Not Found", func(t *testing.T) {
		variantID := int64(10)
		order := &domain.Order{
			CustomerID: 20,
			Items: []domain.OrderItem{
				{ProductVariantID: &variantID, Quantity: 2},
			},
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()
		mockInvRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(nil, nil).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.ErrorContains(t, err, "variant 10 not found")
		assert.Nil(t, createdOrder)
	})

	t.Run("Customer Repository Error", func(t *testing.T) {
		order := &domain.Order{CustomerID: 20}
		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(nil, errors.New("db error")).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, createdOrder)
	})

	t.Run("Inventory Repository Error on GetVariantByID", func(t *testing.T) {
		variantID := int64(10)
		order := &domain.Order{
			CustomerID: 20,
			Items: []domain.OrderItem{
				{ProductVariantID: &variantID, Quantity: 2},
			},
		}

		mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()
		mockInvRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(nil, errors.New("db error")).Once()

		createdOrder, err := svc.CreateOrder(context.Background(), 1, order)

		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, createdOrder)
	})
}

func TestSalesService_GetOrder(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Success", func(t *testing.T) {
		expectedOrder := &domain.Order{ID: 1, StoreID: 1}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(expectedOrder, nil).Once()

		order, err := svc.GetOrder(context.Background(), 1, 1)
		assert.NoError(t, err)
		assert.Equal(t, int64(1), order.ID)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(99)).Return(nil, nil).Once()

		order, err := svc.GetOrder(context.Background(), 1, 99)
		assert.NoError(t, err) // Repo returns nil, not error
		assert.Nil(t, order)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		order, err := svc.GetOrder(context.Background(), 1, 1)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, order)
	})
}

func TestSalesService_UpdateOrderStatus(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Valid Transition", func(t *testing.T) {
		order := &domain.Order{ID: 1, Status: domain.OrderStatusDraft}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(order, nil).Once()
		mockRepo.On("UpdateStatus", mock.Anything, int64(1), int64(1), domain.OrderStatusPendingPayment).Return(nil).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 1, domain.OrderStatusPendingPayment)
		assert.NoError(t, err)
	})

	t.Run("Valid Direct Transition Paid To Shipped", func(t *testing.T) {
		order := &domain.Order{ID: 2, Status: domain.OrderStatusPaid}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(2)).Return(order, nil).Once()
		mockRepo.On("UpdateStatus", mock.Anything, int64(1), int64(2), domain.OrderStatusShipped).Return(nil).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 2, domain.OrderStatusShipped)
		assert.NoError(t, err)
	})

	t.Run("Valid Direct Transition Draft To Paid Executes Atomic ConfirmPayment", func(t *testing.T) {
		draft := &domain.Order{ID: 3, StoreID: 1, CustomerID: 5, Status: domain.OrderStatusDraft}
		paid := &domain.Order{ID: 3, StoreID: 1, CustomerID: 5, Status: domain.OrderStatusPaid}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(3)).Return(draft, nil).Once()
		mockRepo.On("ConfirmPayment", mock.Anything, int64(1), int64(3), "").Return(paid, nil).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 3, domain.OrderStatusPaid)
		assert.NoError(t, err)
	})

	t.Run("Invalid Transition", func(t *testing.T) {
		order := &domain.Order{ID: 1, Status: domain.OrderStatusDelivered}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(order, nil).Once()

		// Attempting to move from delivered back to paid is illegal
		err := svc.UpdateOrderStatus(context.Background(), 1, 1, domain.OrderStatusPaid)
		assert.ErrorIs(t, err, sales.ErrInvalidStatusTransition)
	})

	t.Run("Order Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, nil).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 1, domain.OrderStatusPendingPayment)
		assert.ErrorContains(t, err, "order not found")
	})

	t.Run("Repository Error on GetByID", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 1, domain.OrderStatusPendingPayment)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})

	t.Run("Repository Error on UpdateStatus", func(t *testing.T) {
		order := &domain.Order{ID: 1, Status: domain.OrderStatusDraft}
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(order, nil).Once()
		mockRepo.On("UpdateStatus", mock.Anything, int64(1), int64(1), domain.OrderStatusPendingPayment).Return(errors.New("db error")).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 1, domain.OrderStatusPendingPayment)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})
}

func TestSalesService_RecalculateOrderTotal(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Success", func(t *testing.T) {
		order := &domain.Order{
			ID:           1,
			Subtotal:     decimal.NewFromFloat(50.0),
			DeliveryCost: decimal.NewFromFloat(0.0),
		}

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(order, nil).Once()

		mockRepo.On("Update", mock.Anything, mock.MatchedBy(func(o *domain.Order) bool {
			return o.DeliveryCost.Equal(decimal.NewFromFloat(15.0)) && o.Total.Equal(decimal.NewFromFloat(65.0))
		})).Return(nil).Once()

		err := svc.RecalculateOrderTotal(context.Background(), 1, 1, decimal.NewFromFloat(15.0))
		assert.NoError(t, err)
	})

	t.Run("Order Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, nil).Once()

		err := svc.RecalculateOrderTotal(context.Background(), 1, 1, decimal.NewFromFloat(15.0))
		assert.ErrorContains(t, err, "order not found")
	})

	t.Run("Repository Error on GetByID", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		err := svc.RecalculateOrderTotal(context.Background(), 1, 1, decimal.NewFromFloat(15.0))
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})

	t.Run("Repository Error on Update", func(t *testing.T) {
		order := &domain.Order{
			ID:           1,
			Subtotal:     decimal.NewFromFloat(50.0),
			DeliveryCost: decimal.NewFromFloat(0.0),
		}

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(order, nil).Once()
		mockRepo.On("Update", mock.Anything, mock.AnythingOfType("*domain.Order")).Return(errors.New("db error")).Once()

		err := svc.RecalculateOrderTotal(context.Background(), 1, 1, decimal.NewFromFloat(15.0))
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})
}

func TestSalesService_CreateOrder_Totals(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	vid1 := int64(1)
	vid2 := int64(2)
	order := &domain.Order{
		CustomerID: 20,
		Items: []domain.OrderItem{
			{ProductVariantID: &vid1, Quantity: 2}, // Price will be 10 + 0 = 10
			{ProductVariantID: &vid2, Quantity: 1}, // Price will be 10 + 5 = 15
		},
		DeliveryCost: decimal.NewFromInt(10),
	}

	mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(20)).Return(&domain.Customer{ID: 20, StoreID: 1}, nil).Once()

	mockInvRepo.On("GetVariantByID", mock.Anything, int64(1)).Return(&domain.ProductVariant{
		ID:              1,
		ProductID:       1,
		Product:         &domain.Product{ID: 1, StoreID: 1, BasePrice: decimal.NewFromInt(10)},
		AdditionalPrice: decimal.NewFromInt(0),
	}, nil).Once()
	mockInvRepo.On("GetVariantByID", mock.Anything, int64(2)).Return(&domain.ProductVariant{
		ID:              2,
		ProductID:       1,
		Product:         &domain.Product{ID: 1, StoreID: 1, BasePrice: decimal.NewFromInt(10)},
		AdditionalPrice: decimal.NewFromInt(5),
	}, nil).Once()

	mockRepo.On("CreateOrder", mock.Anything, mock.AnythingOfType("*domain.Order")).Return(nil).Once()

	created, err := svc.CreateOrder(context.Background(), 1, order)
	assert.NoError(t, err)
	assert.NotNil(t, created)

	expectedSubtotal := decimal.NewFromInt(35) // (2*10) + (1*15) = 20 + 15 = 35
	expectedTotal := decimal.NewFromInt(45)    // 35 + 10 = 45

	assert.True(t, created.Subtotal.Equal(expectedSubtotal), "expected subtotal %s, got %s", expectedSubtotal, created.Subtotal)
	assert.True(t, created.Total.Equal(expectedTotal), "expected total %s, got %s", expectedTotal, created.Total)
}

func TestSalesService_GetLatestOpenOrderByCustomer(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	t.Run("Success", func(t *testing.T) {
		openOrder := &domain.Order{
			ID:         42,
			StoreID:    1,
			CustomerID: 10,
			Status:     domain.OrderStatusPendingPayment,
		}
		mockRepo.On("FindLatestOpenByCustomer", mock.Anything, int64(1), int64(10)).Return(openOrder, nil).Once()

		got, err := svc.GetLatestOpenOrderByCustomer(context.Background(), 1, 10)
		assert.NoError(t, err)
		assert.NotNil(t, got)
		assert.Equal(t, int64(42), got.ID)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockRepo.On("FindLatestOpenByCustomer", mock.Anything, int64(1), int64(10)).Return(nil, nil).Once()

		got, err := svc.GetLatestOpenOrderByCustomer(context.Background(), 1, 10)
		assert.NoError(t, err)
		assert.Nil(t, got)
		mockRepo.AssertExpectations(t)
	})
}

func TestSalesService_ConfirmPaymentProof(t *testing.T) {
	t.Run("Confirms PendingPayment Order and Publishes Sale Alert", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		mockPublisher := new(MockSaleAlertPublisher)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo, sales.WithSaleAlertPublisher(mockPublisher))

		openOrder := &domain.Order{
			ID:         50,
			StoreID:    1,
			CustomerID: 7,
			Status:     domain.OrderStatusPendingPayment,
			Total:      decimal.NewFromInt(200),
		}
		proof := "https://api.telegram.org/file/bot1/proof.jpg"
		paidOrder := &domain.Order{
			ID:              50,
			StoreID:         1,
			CustomerID:      7,
			Status:          domain.OrderStatusPaid,
			Total:           decimal.NewFromInt(200),
			PaymentProofURL: &proof,
		}

		mockRepo.On("FindLatestOpenByCustomer", mock.Anything, int64(1), int64(7)).Return(openOrder, nil).Once()
		mockRepo.On("ConfirmPayment", mock.Anything, int64(1), int64(50), proof).Return(paidOrder, nil).Once()
		mockPublisher.On("PublishSaleConfirmed", mock.Anything, paidOrder).Return(nil).Once()

		got, err := svc.ConfirmPaymentProof(context.Background(), 1, 7, proof)
		assert.NoError(t, err)
		assert.Equal(t, paidOrder, got)

		mockRepo.AssertExpectations(t)
		mockPublisher.AssertExpectations(t)
	})

	t.Run("Confirms Draft Order via Controlled Fallback and Ignores Non-Fatal Alert Error", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		mockPublisher := new(MockSaleAlertPublisher)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo, sales.WithSaleAlertPublisher(mockPublisher))

		draftOrder := &domain.Order{
			ID:         51,
			StoreID:    1,
			CustomerID: 7,
			Status:     domain.OrderStatusDraft,
			Total:      decimal.NewFromInt(90),
		}
		proof := "https://api.telegram.org/file/bot1/proof2.jpg"
		paidOrder := &domain.Order{
			ID:              51,
			StoreID:         1,
			CustomerID:      7,
			Status:          domain.OrderStatusPaid,
			Total:           decimal.NewFromInt(90),
			PaymentProofURL: &proof,
		}

		mockRepo.On("FindLatestOpenByCustomer", mock.Anything, int64(1), int64(7)).Return(draftOrder, nil).Once()
		mockRepo.On("ConfirmPayment", mock.Anything, int64(1), int64(51), proof).Return(paidOrder, nil).Once()
		mockPublisher.On("PublishSaleConfirmed", mock.Anything, paidOrder).Return(errors.New("telegram owner offline")).Once()

		got, err := svc.ConfirmPaymentProof(context.Background(), 1, 7, proof)
		assert.NoError(t, err)
		assert.Equal(t, paidOrder, got)

		mockRepo.AssertExpectations(t)
		mockPublisher.AssertExpectations(t)
	})

	t.Run("Returns ErrNoPendingOrder When Customer Has No Open Order", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

		mockRepo.On("FindLatestOpenByCustomer", mock.Anything, int64(1), int64(7)).Return(nil, nil).Once()

		got, err := svc.ConfirmPaymentProof(context.Background(), 1, 7, "https://example.com/p.jpg")
		assert.ErrorIs(t, err, sales.ErrNoPendingOrder)
		assert.Nil(t, got)
	})

	t.Run("UpdateOrderStatus PendingPayment To Paid Executes Atomic ConfirmPayment and Publishes Alert", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		mockPublisher := new(MockSaleAlertPublisher)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo, sales.WithSaleAlertPublisher(mockPublisher))

		pending := &domain.Order{ID: 60, StoreID: 1, CustomerID: 9, Status: domain.OrderStatusPendingPayment}
		paid := &domain.Order{ID: 60, StoreID: 1, CustomerID: 9, Status: domain.OrderStatusPaid}

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(60)).Return(pending, nil).Once()
		mockRepo.On("ConfirmPayment", mock.Anything, int64(1), int64(60), "").Return(paid, nil).Once()
		mockPublisher.On("PublishSaleConfirmed", mock.Anything, paid).Return(nil).Once()

		err := svc.UpdateOrderStatus(context.Background(), 1, 60, domain.OrderStatusPaid)
		assert.NoError(t, err)

		mockRepo.AssertExpectations(t)
		mockPublisher.AssertExpectations(t)
	})
}

func TestSalesService_ApplyOrderShipping(t *testing.T) {
	t.Run("Pickup Zone Clears DeliveryZoneID And Sets Recojo En Tienda", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

		prevZone := int64(3)
		order := &domain.Order{
			ID:             10,
			StoreID:        1,
			Subtotal:       decimal.NewFromInt(120),
			DeliveryCost:   decimal.NewFromInt(15),
			DeliveryZoneID: &prevZone,
		}

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(10)).Return(order, nil).Once()
		mockRepo.On("Update", mock.Anything, mock.MatchedBy(func(o *domain.Order) bool {
			return o.DeliveryZoneID == nil &&
				o.ShippingAddress != nil &&
				*o.ShippingAddress == "Recojo en Tienda" &&
				o.DeliveryCost.Equal(decimal.NewFromInt(0)) &&
				o.Total.Equal(decimal.NewFromInt(120))
		})).Return(nil).Once()

		err := svc.ApplyOrderShipping(context.Background(), 1, 10, nil, decimal.NewFromInt(0), nil)
		assert.NoError(t, err)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Delivery Zone Persists ZoneID And Uses Customer Address Fallback", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

		custAddr := "Av. Arce #2140, Sopocachi"
		pickup := "Recojo en Tienda"
		order := &domain.Order{
			ID:              11,
			StoreID:         1,
			Subtotal:        decimal.NewFromInt(100),
			ShippingAddress: &pickup,
			Customer:        &domain.Customer{ID: 5, Address: &custAddr},
		}

		zoneID := int64(4)
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(11)).Return(order, nil).Once()
		mockRepo.On("Update", mock.Anything, mock.MatchedBy(func(o *domain.Order) bool {
			return o.DeliveryZoneID != nil &&
				*o.DeliveryZoneID == 4 &&
				o.ShippingAddress != nil &&
				*o.ShippingAddress == custAddr &&
				o.DeliveryCost.Equal(decimal.NewFromInt(20)) &&
				o.Total.Equal(decimal.NewFromInt(120))
		})).Return(nil).Once()

		err := svc.ApplyOrderShipping(context.Background(), 1, 11, &zoneID, decimal.NewFromInt(20), nil)
		assert.NoError(t, err)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Delivery Zone With Explicit Address Overrides Existing Address", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

		oldAddr := "Dirección antigua"
		newAddr := " Calle 21 de Calacoto #100 "
		order := &domain.Order{
			ID:              12,
			StoreID:         1,
			Subtotal:        decimal.NewFromInt(80),
			ShippingAddress: &oldAddr,
		}

		zoneID := int64(7)
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(12)).Return(order, nil).Once()
		mockRepo.On("Update", mock.Anything, mock.MatchedBy(func(o *domain.Order) bool {
			return o.DeliveryZoneID != nil &&
				*o.DeliveryZoneID == 7 &&
				o.ShippingAddress != nil &&
				*o.ShippingAddress == "Calle 21 de Calacoto #100" &&
				o.Total.Equal(decimal.NewFromInt(95))
		})).Return(nil).Once()

		err := svc.ApplyOrderShipping(context.Background(), 1, 12, &zoneID, decimal.NewFromInt(15), &newAddr)
		assert.NoError(t, err)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Order Not Found", func(t *testing.T) {
		mockRepo := new(MockOrderRepository)
		mockInvRepo := new(MockProductRepository)
		mockCustRepo := new(MockCustomerRepository)
		svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(999)).Return(nil, nil).Once()

		err := svc.ApplyOrderShipping(context.Background(), 1, 999, nil, decimal.NewFromInt(0), nil)
		assert.ErrorContains(t, err, "order not found")
	})
}

func TestSalesService_CreateOrder_IdempotencyRaceFallback(t *testing.T) {
	mockRepo := new(MockOrderRepository)
	mockInvRepo := new(MockProductRepository)
	mockCustRepo := new(MockCustomerRepository)
	svc := sales.NewService(mockRepo, mockInvRepo, mockCustRepo)

	rawKey := "  idem-race-123  "
	cleanKey := "idem-race-123"
	vid := int64(10)

	order := &domain.Order{
		CustomerID:     5,
		IdempotencyKey: &rawKey,
		Items:          []domain.OrderItem{{ProductVariantID: &vid, Quantity: 1}},
	}
	winnerOrder := &domain.Order{
		ID:             88,
		StoreID:        1,
		CustomerID:     5,
		IdempotencyKey: &cleanKey,
		Total:          decimal.NewFromInt(50),
	}

	mockCustRepo.On("GetByID", mock.Anything, int64(1), int64(5)).Return(&domain.Customer{ID: 5, StoreID: 1}, nil).Once()
	// First pre-check misses due to concurrent in-flight transaction
	mockRepo.On("FindByIdempotencyKey", mock.Anything, int64(1), cleanKey).Return(nil, nil).Once()
	mockInvRepo.On("GetVariantByID", mock.Anything, vid).Return(&domain.ProductVariant{
		ID:      vid,
		Product: &domain.Product{ID: 1, StoreID: 1, Name: "Quinoa", BasePrice: decimal.NewFromInt(50)},
	}, nil).Once()
	// CreateOrder hits unique constraint error because the concurrent winner just committed
	mockRepo.On("CreateOrder", mock.Anything, mock.AnythingOfType("*domain.Order")).Return(errors.New("UNIQUE constraint failed: orders.store_id, orders.idempotency_key")).Once()
	// Fallback lookup returns the winning order instead of propagating 500
	mockRepo.On("FindByIdempotencyKey", mock.Anything, int64(1), cleanKey).Return(winnerOrder, nil).Once()

	got, err := svc.CreateOrder(context.Background(), 1, order)
	assert.NoError(t, err)
	if assert.NotNil(t, got) {
		assert.Equal(t, int64(88), got.ID)
	}
	mockRepo.AssertExpectations(t)
}
