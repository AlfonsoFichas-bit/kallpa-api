package customers

import (
	"context"

	"kallpa-api/internal/domain"
)

// ErrCustomerNotFound indicates the requested customer does not exist in the store.
var ErrCustomerNotFound = domain.NewNotFound("customer not found")

// ProfileUpdate holds optional customer profile fields captured from conversation memory or REST updates.
type ProfileUpdate struct {
	FullName *string
	Phone    *string
	Email    *string
	Address  *string
}

// IsEmpty reports whether no profile fields are populated.
func (u ProfileUpdate) IsEmpty() bool {
	return u.FullName == nil && u.Phone == nil && u.Email == nil && u.Address == nil
}

// CustomerRepository defines operations for the customer module.
type CustomerRepository interface {
	FindByTelegramID(ctx context.Context, storeID, telegramID int64) (*domain.Customer, error)
	UpsertByTelegramID(ctx context.Context, storeID, telegramID int64, name string) (*domain.Customer, error)
	SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error
	ListByStore(ctx context.Context, storeID int64, status string) ([]domain.Customer, error)
	GetByID(ctx context.Context, storeID, customerID int64) (*domain.Customer, error)
	UpdateProfile(ctx context.Context, storeID, customerID int64, update ProfileUpdate) (*domain.Customer, error)
}
