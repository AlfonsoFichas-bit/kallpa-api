package stores

import (
	"context"
	"encoding/json"
	"strings"

	"kallpa-api/internal/domain"
)

// ErrStoreNotFound indicates a store with the requested ID or token does not exist.
var ErrStoreNotFound = domain.NewNotFound("store not found")

// StoreUpdate holds optional configuration updates for a Store.
type StoreUpdate struct {
	Name            *string
	BotToken        *string
	Currency        *string
	QRImageURL      *string
	OwnerTelegramID *int64
	Settings        map[string]any
	IsActive        *bool
}

// Service defines business operations for stores.
type Service interface {
	GetStoreInfo(ctx context.Context, storeID int64) (*domain.Store, error)
	GetActiveByBotToken(ctx context.Context, botToken string) (*domain.Store, error)
	ListActiveStores(ctx context.Context) ([]domain.Store, error)
	UpdateStore(ctx context.Context, storeID int64, update StoreUpdate) (*domain.Store, error)
}

type service struct {
	repo Repository
}

// NewService creates a new store service.
func NewService(repo Repository) Service {
	return &service{repo: repo}
}

// GetStoreInfo returns information about a specific store.
func (s *service) GetStoreInfo(ctx context.Context, storeID int64) (*domain.Store, error) {
	store, err := s.repo.GetByID(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrStoreNotFound
	}
	return store, nil
}

// GetActiveByBotToken locates the active store bound to the given Telegram bot token.
func (s *service) GetActiveByBotToken(ctx context.Context, botToken string) (*domain.Store, error) {
	trimmed := strings.TrimSpace(botToken)
	if trimmed == "" {
		return nil, ErrStoreNotFound
	}
	store, err := s.repo.GetActiveByBotToken(ctx, trimmed)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrStoreNotFound
	}
	return store, nil
}

// ListActiveStores returns all active stores across the platform.
func (s *service) ListActiveStores(ctx context.Context) ([]domain.Store, error) {
	return s.repo.ListAll(ctx)
}

// UpdateStore applies partial configuration updates (QR URL, owner Telegram ID, bot token, currency, settings) to a store.
func (s *service) UpdateStore(ctx context.Context, storeID int64, update StoreUpdate) (*domain.Store, error) {
	store, err := s.repo.GetByID(ctx, storeID)
	if err != nil {
		return nil, err
	}
	if store == nil {
		return nil, ErrStoreNotFound
	}

	if update.Name != nil {
		if trimmed := strings.TrimSpace(*update.Name); trimmed != "" {
			store.Name = trimmed
		}
	}
	if update.BotToken != nil {
		trimmed := strings.TrimSpace(*update.BotToken)
		if trimmed == "" {
			store.BotToken = nil
		} else {
			store.BotToken = &trimmed
		}
	}
	if update.Currency != nil {
		if trimmed := strings.ToUpper(strings.TrimSpace(*update.Currency)); trimmed != "" {
			store.Currency = trimmed
		}
	}
	if update.QRImageURL != nil {
		trimmed := strings.TrimSpace(*update.QRImageURL)
		if trimmed == "" {
			store.QRImageURL = nil
		} else {
			store.QRImageURL = &trimmed
		}
	}
	if update.OwnerTelegramID != nil {
		if *update.OwnerTelegramID == 0 {
			store.OwnerTelegramID = nil
		} else {
			ownerID := *update.OwnerTelegramID
			store.OwnerTelegramID = &ownerID
		}
	}
	if update.Settings != nil {
		encoded, marshalErr := json.Marshal(update.Settings)
		if marshalErr != nil {
			return nil, marshalErr
		}
		store.Settings = domain.JSON(encoded)
	}
	if update.IsActive != nil {
		store.IsActive = *update.IsActive
	}

	if err := s.repo.Update(ctx, store); err != nil {
		return nil, err
	}
	return store, nil
}
