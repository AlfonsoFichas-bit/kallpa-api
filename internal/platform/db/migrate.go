package db

import (
	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

// Migrate runs GORM AutoMigrate for every domain model required by the API.
func Migrate(database *gorm.DB) error {
	return database.AutoMigrate(
		&domain.User{},
		&domain.Product{},
		&domain.ProductVariant{},
		&domain.TelegramIdentity{},
		&domain.Customer{},
		&domain.Order{},
		&domain.OrderItem{},
		&domain.DeliveryZone{},
		&domain.ChatSession{},
		&domain.AiLog{},
		&domain.Notification{},
		&domain.Store{},
	)
}
