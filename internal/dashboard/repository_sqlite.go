package dashboard

import (
	"context"
	"time"

	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

// GormRepository implements Repository via GORM.
type GormRepository struct {
	db *gorm.DB
}

// NewRepository creates a new instance of GormRepository.
func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

// GetMetrics calculates the core dashboard KPIs.
func (r *GormRepository) GetMetrics(ctx context.Context, storeID int64) (*MetricsResult, error) {
	var metrics MetricsResult

	paidStatuses := []domain.OrderStatus{
		domain.OrderStatusPaid,
		domain.OrderStatusProcessing,
		domain.OrderStatusShipped,
		domain.OrderStatusDelivered,
	}

	// Get total income (exact decimal sum of all paid/processing/shipped/delivered orders)
	totalIncome, err := sumOrderTotals(
		r.db.WithContext(ctx).Model(&domain.Order{}).
			Where("store_id = ? AND status IN ?", storeID, paidStatuses),
	)
	if err != nil {
		return nil, err
	}
	metrics.TotalIncome = totalIncome

	// Get today's confirmed sales (created_at >= start of current UTC day)
	nowUTC := time.Now().UTC()
	startOfTodayUTC := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)

	salesToday, err := sumOrderTotals(
		r.db.WithContext(ctx).Model(&domain.Order{}).
			Where("store_id = ? AND status IN ? AND created_at >= ?", storeID, paidStatuses, startOfTodayUTC),
	)
	if err != nil {
		return nil, err
	}
	metrics.SalesToday = salesToday

	// Get pending orders count (paid or processing awaiting shipment)
	err = r.db.WithContext(ctx).Model(&domain.Order{}).
		Where("store_id = ? AND status IN ?", storeID, []domain.OrderStatus{domain.OrderStatusPaid, domain.OrderStatusProcessing}).
		Count(&metrics.PendingOrders).Error
	if err != nil {
		return nil, err
	}

	// Get low stock variants count scoped to active products of this store
	err = r.db.WithContext(ctx).Model(&domain.ProductVariant{}).
		Joins("JOIN products ON products.id = product_variants.product_id").
		Where(
			"products.store_id = ? AND products.status = ? AND product_variants.stock_quantity < ?",
			storeID,
			inventory.ProductStatusActive,
			inventory.DefaultLowStockThreshold,
		).
		Count(&metrics.LowStockCount).Error
	if err != nil {
		return nil, err
	}

	return &metrics, nil
}

func sumOrderTotals(query *gorm.DB) (decimal.Decimal, error) {
	var totals []decimal.Decimal
	if err := query.Pluck("total", &totals).Error; err != nil {
		return decimal.Zero, err
	}
	sum := decimal.Zero
	for _, total := range totals {
		sum = sum.Add(total)
	}
	return sum, nil
}
