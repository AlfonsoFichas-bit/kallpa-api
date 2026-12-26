package stores

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

// GormRepository implements Repository via GORM.
type GormRepository struct {
	db *gorm.DB
}

// NewRepository initializes a new store repository.
func NewRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

// GetByID retrieves a specific store by ID.
func (r *GormRepository) GetByID(ctx context.Context, storeID int64) (*domain.Store, error) {
	var store domain.Store
	err := r.db.WithContext(ctx).First(&store, storeID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &store, nil
}

// GetActiveByBotToken retrieves an active store matching the exact Telegram bot token using the bot_token index.
func (r *GormRepository) GetActiveByBotToken(ctx context.Context, botToken string) (*domain.Store, error) {
	trimmed := strings.TrimSpace(botToken)
	if trimmed == "" {
		return nil, nil
	}

	var store domain.Store
	err := r.db.WithContext(ctx).
		Where("bot_token = ? AND is_active = ?", trimmed, true).
		First(&store).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &store, nil
}

// ListAll retrieves all active stores (primarily for superadmin dashboard).
func (r *GormRepository) ListAll(ctx context.Context) ([]domain.Store, error) {
	var stores []domain.Store
	err := r.db.WithContext(ctx).Where("is_active = ?", true).Find(&stores).Error
	return stores, err
}

// Update persists configuration updates on an existing store.
func (r *GormRepository) Update(ctx context.Context, store *domain.Store) error {
	return r.db.WithContext(ctx).Save(store).Error
}
