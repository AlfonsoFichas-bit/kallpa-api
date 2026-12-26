package dashboard

import (
	"context"
	"time"

	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

const defaultLowStockThreshold = 5

// Repository defines data operations for the dashboard.
type Repository interface {
	GetMetrics(ctx context.Context, storeID int64) (*MetricsResult, error)
}

// MetricsResult defines the raw database metrics result.
type MetricsResult struct {
	TotalIncome   float64
	SalesToday    float64
	PendingOrders int64
	LowStockCount int64
}

// PGRepository implements Repository via Gorm.
type PGRepository struct {
	db *gorm.DB
}

// NewRepository creates a new instance.
func NewRepository(db *gorm.DB) *PGRepository {
	return &PGRepository{db: db}
}

// GetMetrics calculates the core dashboard KPIs.
func (r *PGRepository) GetMetrics(ctx context.Context, storeID int64) (*MetricsResult, error) {
	var metrics MetricsResult

	paidStatuses := []domain.OrderStatus{
		domain.OrderStatusPaid,
		domain.OrderStatusProcessing,
		domain.OrderStatusShipped,
		domain.OrderStatusDelivered,
	}

	// Get total income (sum of all paid/processing/shipped/delivered orders)
	err := r.db.WithContext(ctx).Model(&domain.Order{}).
		Where("store_id = ? AND status IN ?", storeID, paidStatuses).
		Select("COALESCE(SUM(total), 0) as total_income").
		Scan(&metrics.TotalIncome).Error
	if err != nil {
		return nil, err
	}

	// Get today's confirmed sales (created_at >= start of current UTC day)
	nowUTC := time.Now().UTC()
	startOfTodayUTC := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)

	err = r.db.WithContext(ctx).Model(&domain.Order{}).
		Where("store_id = ? AND status IN ? AND julianday(created_at) >= julianday(?)", storeID, paidStatuses, startOfTodayUTC).
		Select("COALESCE(SUM(total), 0) as sales_today").
		Scan(&metrics.SalesToday).Error
	if err != nil {
		return nil, err
	}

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
			"active",
			defaultLowStockThreshold,
		).
		Count(&metrics.LowStockCount).Error
	if err != nil {
		return nil, err
	}

	return &metrics, nil
}
