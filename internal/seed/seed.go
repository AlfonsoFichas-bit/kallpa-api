package seed

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

const (
	// DefaultStoreName is the default demo store name created by the seeder.
	DefaultStoreName = "Tienda Demo"
	// DefaultStoreSlug is the default demo store slug created by the seeder.
	DefaultStoreSlug = "demo"
	// DefaultUserName is the default demo account display name.
	DefaultUserName = "Administrador Demo"
	// DefaultUserEmail is the default demo account email.
	DefaultUserEmail = "admin@kallpa.local"
	// DefaultUserPassword is the default demo account password (override via SEED_ADMIN_PASSWORD).
	DefaultUserPassword = "admin1234" //nolint:gosec // Explicit development seeder default, overridable by env var.
)

// Options configures the demo store and account created by Run.
type Options struct {
	StoreName    string
	StoreSlug    string
	UserName     string
	UserEmail    string
	UserPassword string
	UserPhone    string
}

// Result reports the seeded entities and whether they were newly created.
type Result struct {
	Store        *domain.Store
	User         *domain.User
	StoreCreated bool
	UserCreated  bool
}

// DefaultOptions returns the default demo store/account configuration.
func DefaultOptions() Options {
	return Options{
		StoreName:    DefaultStoreName,
		StoreSlug:    DefaultStoreSlug,
		UserName:     DefaultUserName,
		UserEmail:    DefaultUserEmail,
		UserPassword: DefaultUserPassword,
	}
}

// Run idempotently creates a demo store and its store_owner account inside a transaction.
// Existing records matched by store slug or user email are preserved untouched.
// Passing nil opts uses DefaultOptions().
func Run(ctx context.Context, database *gorm.DB, opts *Options) (*Result, error) {
	if database == nil {
		return nil, errors.New("database is required")
	}

	normalized := withDefaults(opts)
	normalized.StoreName = strings.TrimSpace(normalized.StoreName)
	normalized.StoreSlug = strings.ToLower(strings.TrimSpace(normalized.StoreSlug))
	normalized.UserName = strings.TrimSpace(normalized.UserName)
	normalized.UserEmail = strings.ToLower(strings.TrimSpace(normalized.UserEmail))
	normalized.UserPhone = strings.TrimSpace(normalized.UserPhone)

	if normalized.StoreName == "" || normalized.StoreSlug == "" || normalized.UserName == "" || normalized.UserEmail == "" || normalized.UserPassword == "" {
		return nil, fmt.Errorf("invalid seed options: store name/slug, user name/email and password are required")
	}

	result := &Result{}
	err := database.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var store domain.Store
		err := tx.Where("slug = ?", normalized.StoreSlug).First(&store).Error
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			store = domain.Store{
				Name:     normalized.StoreName,
				Slug:     normalized.StoreSlug,
				Currency: "BOB",
				IsActive: true,
			}
			if err := tx.Create(&store).Error; err != nil {
				return err
			}
			result.StoreCreated = true
		}
		result.Store = &store

		var user domain.User
		err = tx.Where("email = ?", normalized.UserEmail).First(&user).Error
		if err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if len(normalized.UserPassword) < 8 || len(normalized.UserPassword) > 72 {
				return fmt.Errorf("invalid seed options: password must be between 8 and 72 characters")
			}
			hash, hashErr := bcrypt.GenerateFromPassword([]byte(normalized.UserPassword), bcrypt.DefaultCost)
			if hashErr != nil {
				return hashErr
			}
			storeID := store.ID
			user = domain.User{
				StoreID:      &storeID,
				Name:         normalized.UserName,
				Email:        normalized.UserEmail,
				PasswordHash: string(hash),
				Role:         domain.RoleStoreOwner,
			}
			if normalized.UserPhone != "" {
				phone := normalized.UserPhone
				user.Phone = &phone
			}
			if err := tx.Create(&user).Error; err != nil {
				return err
			}
			result.UserCreated = true
		}
		result.User = &user
		return nil
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func withDefaults(opts *Options) Options {
	result := DefaultOptions()
	if opts == nil {
		return result
	}
	if strings.TrimSpace(opts.StoreName) != "" {
		result.StoreName = opts.StoreName
	}
	if strings.TrimSpace(opts.StoreSlug) != "" {
		result.StoreSlug = opts.StoreSlug
	}
	if strings.TrimSpace(opts.UserName) != "" {
		result.UserName = opts.UserName
	}
	if strings.TrimSpace(opts.UserEmail) != "" {
		result.UserEmail = opts.UserEmail
	}
	if opts.UserPassword != "" {
		result.UserPassword = opts.UserPassword
	}
	result.UserPhone = opts.UserPhone
	return result
}
