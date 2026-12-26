package customers

import (
	"context"
	"errors"
	"strings"

	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

// CustomerGormRepository handles database operations for customers.
type CustomerGormRepository struct {
	db *gorm.DB
}

// NewCustomerRepository creates a new instance of CustomerGormRepository.
func NewCustomerRepository(db *gorm.DB) *CustomerGormRepository {
	return &CustomerGormRepository{db: db}
}

// FindByTelegramID retrieves a customer for a given store by their Telegram ID.
func (r *CustomerGormRepository) FindByTelegramID(ctx context.Context, storeID, telegramID int64) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).Preload("TelegramIdentity").
		Where("store_id = ? AND telegram_id = ?", storeID, telegramID).
		First(&customer).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &customer, nil
}

// UpsertByTelegramID creates or updates a customer linked to a Telegram ID idempotently.
// It preserves an already-enriched customer FullName (e.g., learned via <memoria> or PATCH)
// while still updating FullName when it matched the previous Telegram FirstName or was empty.
func (r *CustomerGormRepository) UpsertByTelegramID(ctx context.Context, storeID, telegramID int64, name string) (*domain.Customer, error) {
	var customer *domain.Customer
	trimmedName := strings.TrimSpace(name)

	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var (
			identity          domain.TelegramIdentity
			prevIdentityFirst string
		)
		err := tx.Where("telegram_id = ?", telegramID).First(&identity).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				identity = domain.TelegramIdentity{
					TelegramID: telegramID,
					FirstName:  &trimmedName,
				}
				if err := tx.Create(&identity).Error; err != nil {
					return err
				}
			} else {
				return err
			}
		} else {
			if identity.FirstName != nil {
				prevIdentityFirst = strings.TrimSpace(*identity.FirstName)
			}
			if trimmedName != "" && prevIdentityFirst != trimmedName {
				identity.FirstName = &trimmedName
				if err := tx.Save(&identity).Error; err != nil {
					return err
				}
			}
		}

		// Find or Create Customer
		var cust domain.Customer
		err = tx.Where("store_id = ? AND telegram_id = ?", storeID, telegramID).First(&cust).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				cust = domain.Customer{
					StoreID:    storeID,
					TelegramID: &telegramID,
					FullName:   &trimmedName,
					Status:     "lead",
				}
				if err := tx.Create(&cust).Error; err != nil {
					return err
				}
			} else {
				return err
			}
		} else if trimmedName != "" {
			currFull := ""
			if cust.FullName != nil {
				currFull = strings.TrimSpace(*cust.FullName)
			}
			if currFull == "" || (prevIdentityFirst != "" && currFull == prevIdentityFirst && currFull != trimmedName) {
				cust.FullName = &trimmedName
				if err := tx.Save(&cust).Error; err != nil {
					return err
				}
			}
		}
		cust.TelegramIdentity = &identity
		customer = &cust
		return nil
	})

	return customer, err
}

// SyncTelegramIdentity upserts a Telegram user's identity metadata (first_name, username, language_code)
// without overwriting an existing customer's profile fields.
func (r *CustomerGormRepository) SyncTelegramIdentity(ctx context.Context, telegramID int64, firstName, username, languageCode string) error {
	if telegramID == 0 {
		return nil
	}
	cleanFirst := strings.TrimSpace(firstName)
	cleanUser := strings.TrimPrefix(strings.TrimSpace(username), "@")
	cleanLang := strings.TrimSpace(languageCode)

	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var identity domain.TelegramIdentity
		err := tx.Where("telegram_id = ?", telegramID).First(&identity).Error
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			identity = domain.TelegramIdentity{TelegramID: telegramID}
			if cleanFirst != "" {
				identity.FirstName = &cleanFirst
			}
			if cleanUser != "" {
				identity.Username = &cleanUser
			}
			if cleanLang != "" {
				identity.LanguageCode = &cleanLang
			}
			return tx.Create(&identity).Error
		}

		changed := false
		if cleanFirst != "" && (identity.FirstName == nil || *identity.FirstName != cleanFirst) {
			identity.FirstName = &cleanFirst
			changed = true
		}
		if cleanUser != "" && (identity.Username == nil || *identity.Username != cleanUser) {
			identity.Username = &cleanUser
			changed = true
		}
		if cleanLang != "" && (identity.LanguageCode == nil || *identity.LanguageCode != cleanLang) {
			identity.LanguageCode = &cleanLang
			changed = true
		}
		if changed {
			return tx.Save(&identity).Error
		}
		return nil
	})
}

// ListByStore retrieves customers for a given store ordered by highest LTV first, optionally filtered by status.
func (r *CustomerGormRepository) ListByStore(ctx context.Context, storeID int64, status string) ([]domain.Customer, error) {
	var customers []domain.Customer
	q := r.db.WithContext(ctx).Preload("TelegramIdentity").Where("store_id = ?", storeID)
	trimmedStatus := strings.ToLower(strings.TrimSpace(status))
	switch trimmedStatus {
	case "", "all":
		// Return all customers for the store
	case "active", "customer":
		q = q.Where("status IN ?", []string{"active", "customer"})
	default:
		q = q.Where("status = ?", trimmedStatus)
	}
	err := q.Order("ltv DESC, created_at DESC, id DESC").Find(&customers).Error
	return customers, err
}

// GetByID retrieves a customer by ID.
func (r *CustomerGormRepository) GetByID(ctx context.Context, storeID, customerID int64) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).
		Preload("TelegramIdentity").
		Where("store_id = ? AND id = ?", storeID, customerID).
		First(&customer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &customer, nil
}

// UpdateProfile updates non-nil profile fields on an existing customer scoped to the given store.
func (r *CustomerGormRepository) UpdateProfile(ctx context.Context, storeID, customerID int64, update ProfileUpdate) (*domain.Customer, error) {
	var customer domain.Customer
	err := r.db.WithContext(ctx).
		Preload("TelegramIdentity").
		Where("store_id = ? AND id = ?", storeID, customerID).
		First(&customer).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	if update.FullName != nil {
		customer.FullName = update.FullName
	}
	if update.Phone != nil {
		customer.Phone = update.Phone
	}
	if update.Email != nil {
		customer.Email = update.Email
	}
	if update.Address != nil {
		customer.Address = update.Address
	}

	if err := r.db.WithContext(ctx).Omit("TelegramIdentity").Save(&customer).Error; err != nil {
		return nil, err
	}

	return &customer, nil
}
