package customers

import (
	"context"

	"kallpa-api/internal/domain"
)

// CustomerService defines business operations for customers.
type CustomerService interface {
	FindByTelegramID(ctx context.Context, storeID, telegramID int64) (*domain.Customer, error)
	UpsertCustomerFromTelegram(ctx context.Context, storeID, telegramID int64, name string) (*domain.Customer, error)
	GetCustomers(ctx context.Context, storeID int64, status string) ([]domain.Customer, error)
	GetCustomer(ctx context.Context, storeID, id int64) (*domain.Customer, error)
	UpdateProfile(ctx context.Context, storeID, customerID int64, update ProfileUpdate) (*domain.Customer, error)
}

type service struct {
	repo CustomerRepository
}

// NewService creates a new CustomerService.
func NewService(repo CustomerRepository) CustomerService {
	return &service{repo: repo}
}

// FindByTelegramID looks up an existing customer in the store by their Telegram user ID.
func (s *service) FindByTelegramID(ctx context.Context, storeID, telegramID int64) (*domain.Customer, error) {
	return s.repo.FindByTelegramID(ctx, storeID, telegramID)
}

// UpsertCustomerFromTelegram creates or retrieves a customer idempotently.
func (s *service) UpsertCustomerFromTelegram(ctx context.Context, storeID, telegramID int64, name string) (*domain.Customer, error) {
	return s.repo.UpsertByTelegramID(ctx, storeID, telegramID, name)
}

// GetCustomers returns a list of customers, optionally filtered.
func (s *service) GetCustomers(ctx context.Context, storeID int64, status string) ([]domain.Customer, error) {
	return s.repo.ListByStore(ctx, storeID, status)
}

// GetCustomer returns a single customer by ID.
func (s *service) GetCustomer(ctx context.Context, storeID, id int64) (*domain.Customer, error) {
	return s.repo.GetByID(ctx, storeID, id)
}

// UpdateProfile persists partial customer profile updates scoped to the store.
func (s *service) UpdateProfile(ctx context.Context, storeID, customerID int64, update ProfileUpdate) (*domain.Customer, error) {
	if update.IsEmpty() {
		return s.repo.GetByID(ctx, storeID, customerID)
	}
	return s.repo.UpdateProfile(ctx, storeID, customerID, update)
}

type telegramIdentitySyncRepo interface {
	SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error
}

// SyncTelegramIdentity updates Telegram user metadata (first_name, username, language_code) when supported by the underlying repository.
func (s *service) SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error {
	if syncer, ok := s.repo.(telegramIdentitySyncRepo); ok {
		return syncer.SyncTelegramIdentity(ctx, telegramID, firstName, username, languageCode)
	}
	return nil
}
