package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/customers"
	"kallpa-api/internal/domain"
)

func TestCustomerService_UpsertCustomerFromTelegram(t *testing.T) {
	mockRepo := new(MockCustomerRepository)
	svc := customers.NewService(mockRepo)

	t.Run("Success - New Customer", func(t *testing.T) {
		expectedCustomer := &domain.Customer{
			ID:         1,
			StoreID:    1,
			TelegramID: ptrInt64(12345),
			FullName:   ptrString("John Doe"),
		}

		mockRepo.On("UpsertByTelegramID", mock.Anything, int64(1), int64(12345), "John Doe").Return(expectedCustomer, nil).Once()

		customer, err := svc.UpsertCustomerFromTelegram(context.Background(), 1, 12345, "John Doe")
		assert.NoError(t, err)
		assert.NotNil(t, customer)
		assert.Equal(t, "John Doe", *customer.FullName)
		assert.Equal(t, int64(12345), *customer.TelegramID)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - Existing Customer", func(t *testing.T) {
		existingCustomer := &domain.Customer{
			ID:         2,
			StoreID:    1,
			TelegramID: ptrInt64(12345),
			FullName:   ptrString("John Doe"),
		}

		mockRepo.On("UpsertByTelegramID", mock.Anything, int64(1), int64(12345), "John Doe").Return(existingCustomer, nil).Once()

		customer, err := svc.UpsertCustomerFromTelegram(context.Background(), 1, 12345, "John Doe")
		assert.NoError(t, err)
		assert.NotNil(t, customer)
		assert.Equal(t, int64(2), customer.ID)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("UpsertByTelegramID", mock.Anything, int64(1), int64(12345), "John Doe").Return(nil, errors.New("db error")).Once()

		customer, err := svc.UpsertCustomerFromTelegram(context.Background(), 1, 12345, "John Doe")
		assert.Error(t, err)
		assert.Nil(t, customer)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})
}

func TestCustomerService_GetCustomers(t *testing.T) {
	mockRepo := new(MockCustomerRepository)
	svc := customers.NewService(mockRepo)

	t.Run("Success - With Status Filter", func(t *testing.T) {
		expectedCustomers := []domain.Customer{
			{ID: 1, StoreID: 1, FullName: ptrString("Customer 1"), TelegramID: ptrInt64(111)},
			{ID: 2, StoreID: 1, FullName: ptrString("Customer 2"), TelegramID: ptrInt64(222)},
		}

		mockRepo.On("ListByStore", mock.Anything, int64(1), "active").Return(expectedCustomers, nil).Once()

		customersList, err := svc.GetCustomers(context.Background(), 1, "active")
		assert.NoError(t, err)
		assert.NotNil(t, customersList)
		assert.Len(t, customersList, 2)
		assert.Equal(t, "Customer 1", *customersList[0].FullName)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Success - Empty Status Filter", func(t *testing.T) {
		expectedCustomers := []domain.Customer{
			{ID: 1, StoreID: 1, FullName: ptrString("Customer 1"), TelegramID: ptrInt64(111)},
		}

		mockRepo.On("ListByStore", mock.Anything, int64(1), "").Return(expectedCustomers, nil).Once()

		customersList, err := svc.GetCustomers(context.Background(), 1, "")
		assert.NoError(t, err)
		assert.NotNil(t, customersList)
		assert.Len(t, customersList, 1)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ListByStore", mock.Anything, int64(1), "active").Return(nil, errors.New("db error")).Once()

		customersList, err := svc.GetCustomers(context.Background(), 1, "active")
		assert.Error(t, err)
		assert.Nil(t, customersList)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})

	t.Run("Empty List", func(t *testing.T) {
		mockRepo.On("ListByStore", mock.Anything, int64(1), "active").Return([]domain.Customer{}, nil).Once()

		customersList, err := svc.GetCustomers(context.Background(), 1, "active")
		assert.NoError(t, err)
		assert.NotNil(t, customersList)
		assert.Len(t, customersList, 0)

		mockRepo.AssertExpectations(t)
	})
}

func TestCustomerService_GetCustomer(t *testing.T) {
	mockRepo := new(MockCustomerRepository)
	svc := customers.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedCustomer := &domain.Customer{
			ID:         1,
			StoreID:    1,
			FullName:   ptrString("John Doe"),
			TelegramID: ptrInt64(12345),
		}

		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(expectedCustomer, nil).Once()

		customer, err := svc.GetCustomer(context.Background(), 1, 1)
		assert.NoError(t, err)
		assert.NotNil(t, customer)
		assert.Equal(t, "John Doe", *customer.FullName)
		assert.Equal(t, int64(1), customer.ID)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		customer, err := svc.GetCustomer(context.Background(), 1, 1)
		assert.Error(t, err)
		assert.Nil(t, customer)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})

	t.Run("Customer Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1), int64(999)).Return(nil, nil).Once()

		customer, err := svc.GetCustomer(context.Background(), 1, 999)
		assert.NoError(t, err)
		assert.Nil(t, customer)

		mockRepo.AssertExpectations(t)
	})
}

func TestCustomerService_UpdateProfile(t *testing.T) {
	mockRepo := new(MockCustomerRepository)
	svc := customers.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		update := customers.ProfileUpdate{
			FullName: ptrString("Ana Gomez"),
			Phone:    ptrString("70011223"),
		}
		updated := &domain.Customer{
			ID:       5,
			StoreID:  1,
			FullName: ptrString("Ana Gomez"),
			Phone:    ptrString("70011223"),
		}

		mockRepo.On("UpdateProfile", mock.Anything, int64(1), int64(5), update).Return(updated, nil).Once()

		res, err := svc.UpdateProfile(context.Background(), 1, 5, update)
		assert.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, "Ana Gomez", *res.FullName)
		assert.Equal(t, "70011223", *res.Phone)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		update := customers.ProfileUpdate{Address: ptrString("Zona Sur")}
		mockRepo.On("UpdateProfile", mock.Anything, int64(1), int64(5), update).Return(nil, errors.New("db error")).Once()

		res, err := svc.UpdateProfile(context.Background(), 1, 5, update)
		assert.Error(t, err)
		assert.Nil(t, res)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})
}

func TestCustomerService_SyncTelegramIdentity(t *testing.T) {
	mockRepo := new(MockCustomerRepository)
	svc := customers.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		mockRepo.On("SyncTelegramIdentity", mock.Anything, int64(12345), "Ana", "ana_q", "es").Return(nil).Once()

		err := svc.SyncTelegramIdentity(context.Background(), 12345, "Ana", "ana_q", "es")
		assert.NoError(t, err)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("SyncTelegramIdentity", mock.Anything, int64(12345), "Ana", "ana_q", "es").Return(errors.New("db error")).Once()

		err := svc.SyncTelegramIdentity(context.Background(), 12345, "Ana", "ana_q", "es")
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "db error")
		mockRepo.AssertExpectations(t)
	})
}

// Helper function to create int64 pointer
func ptrInt64(i int64) *int64 {
	return &i
}

// Helper function to create string pointer
func ptrString(s string) *string {
	return &s
}
