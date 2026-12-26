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
		&domain.TelegramIdentity{},
		&domain.Customer{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.Order{},
		&domain.OrderItem{},
	)
	repo := sales.NewOrderRepository(db)

	storeID := int64(1)
	tgID := int64(555123)
	username := "carlos_tg"
	identity := &domain.TelegramIdentity{
		TelegramID: tgID,
		FirstName:  ptr("Carlos"),
		Username:   &username,
	}
	assert.NoError(t, db.Create(identity).Error)

	customer := &domain.Customer{
		StoreID:    storeID,
		TelegramID: &tgID,
		FullName:   ptr("Carlos Mamani"),
	}
	err := db.Create(customer).Error
	assert.NoError(t, err)

	product := &domain.Product{StoreID: storeID, Name: "Test Product", BasePrice: decimal.NewFromInt(100)}
	err = db.Create(product).Error
	assert.NoError(t, err)

	variant := &domain.ProductVariant{ProductID: product.ID, SKU: ptr("SKU001"), StockQuantity: 10}
	err = db.Create(variant).Error
	assert.NoError(t, err)

	// Create draft order with an OrderItem
	draftOrder := &domain.Order{
		StoreID:       storeID,
		CustomerID:    customer.ID,
		Status:        domain.OrderStatusDraft,
		PaymentMethod: nil,
		Items: []domain.OrderItem{
			{
				ProductVariantID: &variant.ID,
				ProductName:      ptr("Test Product"),
				Quantity:         2,
				UnitPrice:        decimal.NewFromInt(100),
				TotalLine:        decimal.NewFromInt(200),
			},
		},
	}
	err = db.Create(draftOrder).Error
	assert.NoError(t, err)

	// Create pending payment order
	pendingOrder := &domain.Order{
		StoreID:       storeID,
		CustomerID:    customer.ID,
		Status:        domain.OrderStatusPendingPayment,
		PaymentMethod: nil,
	}
	err = db.Create(pendingOrder).Error
	assert.NoError(t, err)

	// List all orders (no filter & status=all)
	allOrders, err := repo.ListOrders(context.Background(), storeID, "")
	assert.NoError(t, err)
	assert.Len(t, allOrders, 2)

	allExplicit, err := repo.ListOrders(context.Background(), storeID, "all")
	assert.NoError(t, err)
	assert.Len(t, allExplicit, 2)

	// List by status draft and verify Items + Customer.TelegramIdentity are preloaded
	draftOrders, err := repo.ListOrders(context.Background(), storeID, string(domain.OrderStatusDraft))
	assert.NoError(t, err)
	if assert.Len(t, draftOrders, 1) {
		assert.Equal(t, draftOrder.ID, draftOrders[0].ID)
		assert.Len(t, draftOrders[0].Items, 1)
		if assert.NotNil(t, draftOrders[0].Customer) && assert.NotNil(t, draftOrders[0].Customer.TelegramIdentity) {
			assert.Equal(t, username, *draftOrders[0].Customer.TelegramIdentity.Username)
		}
	}

	// List by status pending_payment
	pendingOrders, err := repo.ListOrders(context.Background(), storeID, string(domain.OrderStatusPendingPayment))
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

func TestOrderRepository_FindLatestOpenByCustomer(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Customer{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.Order{},
		&domain.OrderItem{},
	)
	repo := sales.NewOrderRepository(db)

	customer := &domain.Customer{StoreID: 1}
	assert.NoError(t, db.Create(customer).Error)

	draftOrder := &domain.Order{StoreID: 1, CustomerID: customer.ID, Status: domain.OrderStatusDraft}
	assert.NoError(t, db.Create(draftOrder).Error)

	pendingOrder := &domain.Order{StoreID: 1, CustomerID: customer.ID, Status: domain.OrderStatusPendingPayment}
	assert.NoError(t, db.Create(pendingOrder).Error)

	paidOrder := &domain.Order{StoreID: 1, CustomerID: customer.ID, Status: domain.OrderStatusPaid}
	assert.NoError(t, db.Create(paidOrder).Error)

	// Must return pendingOrder (latest open order) and ignore paidOrder
	openOrder, err := repo.FindLatestOpenByCustomer(context.Background(), 1, customer.ID)
	assert.NoError(t, err)
	if assert.NotNil(t, openOrder) {
		assert.Equal(t, pendingOrder.ID, openOrder.ID)
	}

	// Even if a newer draft order exists, pending_payment takes priority
	newerDraft := &domain.Order{StoreID: 1, CustomerID: customer.ID, Status: domain.OrderStatusDraft}
	assert.NoError(t, db.Create(newerDraft).Error)

	prioritized, err := repo.FindLatestOpenByCustomer(context.Background(), 1, customer.ID)
	assert.NoError(t, err)
	if assert.NotNil(t, prioritized) {
		assert.Equal(t, pendingOrder.ID, prioritized.ID)
	}

	// Once pendingOrder becomes paid, fallback returns newerDraft
	assert.NoError(t, repo.UpdateStatus(context.Background(), 1, pendingOrder.ID, domain.OrderStatusPaid))
	fallbackDraft, err := repo.FindLatestOpenByCustomer(context.Background(), 1, customer.ID)
	assert.NoError(t, err)
	if assert.NotNil(t, fallbackDraft) {
		assert.Equal(t, newerDraft.ID, fallbackDraft.ID)
	}
}

func TestOrderRepository_ConfirmPayment(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Customer{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.Order{},
		&domain.OrderItem{},
	)
	repo := sales.NewOrderRepository(db)

	name := "Carlos Mamani"
	customer := &domain.Customer{
		StoreID:  1,
		FullName: &name,
		Status:   "lead",
		LTV:      decimal.NewFromInt(50),
	}
	assert.NoError(t, db.Create(customer).Error)

	order := &domain.Order{
		StoreID:    1,
		CustomerID: customer.ID,
		Status:     domain.OrderStatusPendingPayment,
		Subtotal:   decimal.NewFromInt(120),
		Total:      decimal.NewFromInt(135),
	}
	assert.NoError(t, db.Create(order).Error)

	proofURL := "https://api.telegram.org/file/bottoken/receipt_1.jpg"
	confirmed, err := repo.ConfirmPayment(context.Background(), 1, order.ID, proofURL)
	assert.NoError(t, err)
	if assert.NotNil(t, confirmed) {
		assert.Equal(t, domain.OrderStatusPaid, confirmed.Status)
		if assert.NotNil(t, confirmed.PaymentProofURL) {
			assert.Equal(t, proofURL, *confirmed.PaymentProofURL)
		}
		if assert.NotNil(t, confirmed.PaymentMethod) {
			assert.Equal(t, domain.PaymentMethodQRTransfer, *confirmed.PaymentMethod)
		}
		if assert.NotNil(t, confirmed.Customer) {
			assert.Equal(t, "active", confirmed.Customer.Status)
			assert.True(t, confirmed.Customer.LTV.Equal(decimal.NewFromInt(185)), "expected LTV 185, got %s", confirmed.Customer.LTV)
		}
	}

	// Idempotent re-confirmation must not double-count LTV
	reconfirmed, err := repo.ConfirmPayment(context.Background(), 1, order.ID, proofURL)
	assert.NoError(t, err)
	if assert.NotNil(t, reconfirmed) && assert.NotNil(t, reconfirmed.Customer) {
		assert.True(t, reconfirmed.Customer.LTV.Equal(decimal.NewFromInt(185)))
	}
}

func ptr(v string) *string {
	p := v
	return &p
}
