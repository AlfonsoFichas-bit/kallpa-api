package notifications_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/notifications"
	"kallpa-api/tests/repositories"
)

func TestNotificationRepository_Create(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Order{},
		&domain.Customer{},
		&domain.Notification{},
	)
	repo := notifications.NewRepository(db)

	customer := &domain.Customer{StoreID: 1}
	assert.NoError(t, db.Create(customer).Error)

	order := &domain.Order{StoreID: 1, CustomerID: customer.ID, Status: domain.OrderStatusPaid}
	err := db.Create(order).Error
	assert.NoError(t, err)

	notification := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		OrderID: &order.ID,
		Message: "Test notification",
		IsRead:  false,
	}
	err = repo.Create(context.Background(), notification)
	assert.NoError(t, err)

	// Verify retrieval
	got, err := repo.ListNotifications(context.Background(), 1, false)
	assert.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Equal(t, notification.ID, got[0].ID)
	assert.False(t, got[0].IsRead)
}

func TestNotificationRepository_ListNotifications_UnreadOnlyTrue(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Order{},
		&domain.Customer{},
		&domain.Notification{},
	)
	repo := notifications.NewRepository(db)

	// Create unread notification
	unread := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		Message: "Unread notification",
		IsRead:  false,
	}
	err := db.Create(unread).Error
	assert.NoError(t, err)

	// Create read notification
	read := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		Message: "Read notification",
		IsRead:  true,
	}
	err = db.Create(read).Error
	assert.NoError(t, err)

	// List unread only
	unreadOnly, err := repo.ListNotifications(context.Background(), 1, true)
	assert.NoError(t, err)
	assert.Len(t, unreadOnly, 1)
	assert.Equal(t, unread.ID, unreadOnly[0].ID)
	assert.False(t, unreadOnly[0].IsRead)
}

func TestNotificationRepository_ListNotifications_UnreadOnlyFalse(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Order{},
		&domain.Customer{},
		&domain.Notification{},
	)
	repo := notifications.NewRepository(db)

	// Create unread notification
	unread := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		Message: "Unread notification",
		IsRead:  false,
	}
	err := db.Create(unread).Error
	assert.NoError(t, err)

	// Create read notification
	read := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		Message: "Read notification",
		IsRead:  true,
	}
	err = db.Create(read).Error
	assert.NoError(t, err)

	// List all (unreadOnly false)
	all, err := repo.ListNotifications(context.Background(), 1, false)
	assert.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestNotificationRepository_MarkAsRead(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Order{},
		&domain.Customer{},
		&domain.Notification{},
	)
	repo := notifications.NewRepository(db)

	notification := &domain.Notification{
		StoreID: 1,
		Type:    domain.NotificationTypeSale,
		Message: "To mark as read",
		IsRead:  false,
	}
	err := db.Create(notification).Error
	assert.NoError(t, err)

	// Mark as read
	err = repo.MarkAsRead(context.Background(), 1, notification.ID)
	assert.NoError(t, err)

	// Verify - listing unread only should return 0 items since notification is now read
	updated, err := repo.ListNotifications(context.Background(), 1, true)
	assert.NoError(t, err)
	assert.Len(t, updated, 0) // no unread notifications remain
}
