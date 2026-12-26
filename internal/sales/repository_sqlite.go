package sales

import (
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

// OrderGormRepository handles database operations for orders.
type OrderGormRepository struct {
	db *gorm.DB
}

// NewOrderRepository creates a new instance of OrderGormRepository.
func NewOrderRepository(db *gorm.DB) *OrderGormRepository {
	return &OrderGormRepository{db: db}
}

// ListOrders retrieves orders for a store with items and customer identity preloaded, optionally filtering by status.
func (r *OrderGormRepository) ListOrders(ctx context.Context, storeID int64, status string) ([]domain.Order, error) {
	var orders []domain.Order
	q := r.db.WithContext(ctx).
		Preload("Items").
		Preload("Customer.TelegramIdentity").
		Where("store_id = ?", storeID)
	trimmedStatus := strings.TrimSpace(status)
	if trimmedStatus != "" && !strings.EqualFold(trimmedStatus, "all") {
		q = q.Where("status = ?", trimmedStatus)
	}
	err := q.Order("created_at DESC, id DESC").Find(&orders).Error
	return orders, err
}

// CreateOrder safely deduces stock and creates an order transactionally.
func (r *OrderGormRepository) CreateOrder(ctx context.Context, order *domain.Order) error {
	order.IdempotencyKey = normalizeIdempotencyKey(order.IdempotencyKey)

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if order.IdempotencyKey != nil {
			var existing domain.Order
			err := tx.Preload("Items").
				Preload("Customer").
				Where("store_id = ? AND idempotency_key = ?", order.StoreID, *order.IdempotencyKey).
				First(&existing).Error
			if err == nil {
				*order = existing
				return nil
			}
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		// 1. Deduct stock for all items
		for _, item := range order.Items {
			if item.ProductVariantID == nil {
				continue
			}

			var currentStock int
			err := tx.Model(&domain.ProductVariant{}).
				Select("stock_quantity").
				Where("id = ?", *item.ProductVariantID).
				Scan(&currentStock).Error

			if err != nil {
				return err
			}

			if currentStock-item.Quantity < 0 {
				return inventory.ErrInsufficientStock
			}

			res := tx.Model(&domain.ProductVariant{}).
				Where("id = ? AND stock_quantity - ? >= 0", *item.ProductVariantID, item.Quantity).
				Update("stock_quantity", gorm.Expr("stock_quantity - ?", item.Quantity))

			if res.Error != nil {
				return res.Error
			}

			if res.RowsAffected == 0 {
				return inventory.ErrInsufficientStock
			}
		}

		// 2. Create Order
		if err := tx.Create(order).Error; err != nil {
			return err
		}

		return nil
	})
}

// GetByID retrieves a specific order with its items and customer identity.
func (r *OrderGormRepository) GetByID(ctx context.Context, storeID, orderID int64) (*domain.Order, error) {
	var order domain.Order
	err := r.db.WithContext(ctx).
		Preload("Items").
		Preload("Customer.TelegramIdentity").
		Where("store_id = ? AND id = ?", storeID, orderID).
		First(&order).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &order, nil
}

// UpdateStatus changes the status of an order transactionally, restoring variant stock and customer LTV
// when an active order transitions into cancelled or returned.
func (r *OrderGormRepository) UpdateStatus(ctx context.Context, storeID, orderID int64, newStatus domain.OrderStatus) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Preload("Items").Where("store_id = ? AND id = ?", storeID, orderID).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrOrderNotFound
			}
			return err
		}

		prevStatus := order.Status
		if prevStatus == newStatus {
			return nil
		}

		restoresInventory := (newStatus == domain.OrderStatusCancelled || newStatus == domain.OrderStatusReturned) &&
			prevStatus != domain.OrderStatusCancelled &&
			prevStatus != domain.OrderStatusReturned

		if restoresInventory {
			for _, item := range order.Items {
				if item.ProductVariantID == nil || item.Quantity <= 0 {
					continue
				}
				if err := tx.Model(&domain.ProductVariant{}).
					Where("id = ?", *item.ProductVariantID).
					Update("stock_quantity", gorm.Expr("stock_quantity + ?", item.Quantity)).Error; err != nil {
					return err
				}
			}

			if isPaidOrderLifecycleStatus(prevStatus) {
				var customer domain.Customer
				err := tx.Where("store_id = ? AND id = ?", storeID, order.CustomerID).First(&customer).Error
				if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				if err == nil {
					adjustedLTV := customer.LTV.Sub(order.Total)
					if adjustedLTV.IsNegative() {
						adjustedLTV = decimal.Zero
					}
					if err := tx.Model(&customer).Update("ltv", adjustedLTV).Error; err != nil {
						return err
					}
				}
			}
		}

		return tx.Model(&order).Update("status", newStatus).Error
	})
}

func isPaidOrderLifecycleStatus(status domain.OrderStatus) bool {
	return status == domain.OrderStatusPaid ||
		status == domain.OrderStatusProcessing ||
		status == domain.OrderStatusShipped ||
		status == domain.OrderStatusDelivered
}

func normalizeIdempotencyKey(key *string) *string {
	if key == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*key)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// Update saves an existing order's scalar columns without cascading into preloaded associations.
func (r *OrderGormRepository) Update(ctx context.Context, order *domain.Order) error {
	return r.db.WithContext(ctx).Omit("Items", "Customer").Save(order).Error
}

// FindLatestDraftByCustomer finds the most recent draft order for a given customer.
func (r *OrderGormRepository) FindLatestDraftByCustomer(ctx context.Context, storeID, customerID int64) (*domain.Order, error) {
	var order domain.Order
	err := r.db.WithContext(ctx).
		Where("store_id = ? AND customer_id = ? AND status = ?", storeID, customerID, domain.OrderStatusDraft).
		Order("created_at DESC, id DESC").
		First(&order).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &order, nil
}

// FindLatestOpenByCustomer finds the most recent open order for a customer in a store,
// prioritizing pending_payment orders first with fallback to draft orders.
func (r *OrderGormRepository) FindLatestOpenByCustomer(ctx context.Context, storeID, customerID int64) (*domain.Order, error) {
	var order domain.Order
	err := r.db.WithContext(ctx).
		Preload("Items").
		Preload("Customer").
		Where(
			"store_id = ? AND customer_id = ? AND status IN ?",
			storeID,
			customerID,
			[]domain.OrderStatus{domain.OrderStatusDraft, domain.OrderStatusPendingPayment},
		).
		Order("CASE WHEN status = 'pending_payment' THEN 0 ELSE 1 END ASC, created_at DESC, id DESC").
		First(&order).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &order, nil
}

// ConfirmPayment atomically marks an order as paid, stores an optional payment proof URL,
// increments the customer's LTV by the order total, and promotes the customer status to "active".
func (r *OrderGormRepository) ConfirmPayment(ctx context.Context, storeID, orderID int64, proofURL string) (*domain.Order, error) {
	var confirmed *domain.Order

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Preload("Items").Where("store_id = ? AND id = ?", storeID, orderID).First(&order).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrOrderNotFound
			}
			return err
		}

		alreadyPaid := order.Status == domain.OrderStatusPaid
		order.Status = domain.OrderStatusPaid
		if proofURL != "" {
			order.PaymentProofURL = &proofURL
		}
		if order.PaymentMethod == nil {
			pm := domain.PaymentMethodQRTransfer
			order.PaymentMethod = &pm
		}

		if err := tx.Save(&order).Error; err != nil {
			return err
		}

		var customer domain.Customer
		if err := tx.Where("store_id = ? AND id = ?", storeID, order.CustomerID).First(&customer).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		} else {
			if !alreadyPaid {
				customer.LTV = customer.LTV.Add(order.Total)
			}
			customer.Status = "active"
			if err := tx.Save(&customer).Error; err != nil {
				return err
			}
			order.Customer = &customer
		}

		confirmed = &order
		return nil
	})
	if err != nil {
		return nil, err
	}

	return confirmed, nil
}

// FindByIdempotencyKey checks if an order already exists with the given key.
func (r *OrderGormRepository) FindByIdempotencyKey(ctx context.Context, storeID int64, key string) (*domain.Order, error) {
	var order domain.Order
	err := r.db.WithContext(ctx).
		Preload("Items").
		Preload("Customer").
		Where("store_id = ? AND idempotency_key = ?", storeID, key).
		First(&order).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &order, nil
}
