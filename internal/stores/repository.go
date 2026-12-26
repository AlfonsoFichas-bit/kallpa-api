package stores

import (
	"context"

	"kallpa-api/internal/domain"
)

// Repository defines data operations for stores.
type Repository interface {
	GetByID(ctx context.Context, storeID int64) (*domain.Store, error)
	GetActiveByBotToken(ctx context.Context, botToken string) (*domain.Store, error)
	ListAll(ctx context.Context) ([]domain.Store, error)
	Update(ctx context.Context, store *domain.Store) error
}
