package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/stores"
)

func TestStoreService_GetStoreInfo(t *testing.T) {
	mockRepo := new(MockStoreRepository)
	svc := stores.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedStore := &domain.Store{
			ID:   1,
			Name: "Test Store",
		}

		mockRepo.On("GetByID", mock.Anything, int64(1)).Return(expectedStore, nil).Once()

		store, err := svc.GetStoreInfo(context.Background(), 1)
		assert.NoError(t, err)
		assert.NotNil(t, store)
		assert.Equal(t, "Test Store", store.Name)
		assert.Equal(t, int64(1), store.ID)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(1)).Return(nil, errors.New("db error")).Once()

		store, err := svc.GetStoreInfo(context.Background(), 1)
		assert.Error(t, err)
		assert.Nil(t, store)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})

	t.Run("Store Not Found", func(t *testing.T) {
		mockRepo.On("GetByID", mock.Anything, int64(999)).Return(nil, nil).Once()

		store, err := svc.GetStoreInfo(context.Background(), 999)
		assert.Error(t, err)
		assert.Nil(t, store)
		assert.Contains(t, err.Error(), "store not found")

		mockRepo.AssertExpectations(t)
	})
}

func TestStoreService_ListActiveStores(t *testing.T) {
	mockRepo := new(MockStoreRepository)
	svc := stores.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedStores := []domain.Store{
			{ID: 1, Name: "Store 1"},
			{ID: 2, Name: "Store 2"},
		}

		mockRepo.On("ListAll", mock.Anything).Return(expectedStores, nil).Once()

		storesList, err := svc.ListActiveStores(context.Background())
		assert.NoError(t, err)
		assert.NotNil(t, storesList)
		assert.Len(t, storesList, 2)
		assert.Equal(t, "Store 1", storesList[0].Name)
		assert.Equal(t, "Store 2", storesList[1].Name)

		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ListAll", mock.Anything).Return(nil, errors.New("db error")).Once()

		storesList, err := svc.ListActiveStores(context.Background())
		assert.Error(t, err)
		assert.Nil(t, storesList)
		assert.Contains(t, err.Error(), "db error")

		mockRepo.AssertExpectations(t)
	})

	t.Run("Empty List", func(t *testing.T) {
		mockRepo.On("ListAll", mock.Anything).Return([]domain.Store{}, nil).Once()

		storesList, err := svc.ListActiveStores(context.Background())
		assert.NoError(t, err)
		assert.NotNil(t, storesList)
		assert.Len(t, storesList, 0)

		mockRepo.AssertExpectations(t)
	})
}

func TestStoreService_UpdateStore(t *testing.T) {
	t.Run("Success - Partial Update Normalizes Currency And Persists Settings", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		existing := &domain.Store{
			ID:       1,
			Name:     "Kallpa Boutique",
			Currency: "BOB",
			IsActive: true,
		}
		newName := "  Kallpa Flagship  "
		newCurrency := " usd "
		newQR := "https://cdn.kallpa.bo/new-qr.png"
		ownerTG := int64(123456789)

		mockRepo.On("GetByID", mock.Anything, int64(1)).Return(existing, nil).Once()
		mockRepo.On("Update", mock.Anything, mock.MatchedBy(func(s *domain.Store) bool {
			return s.Name == "Kallpa Flagship" &&
				s.Currency == "USD" &&
				s.QRImageURL != nil && *s.QRImageURL == newQR &&
				s.OwnerTelegramID != nil && *s.OwnerTelegramID == ownerTG &&
				len(s.Settings) > 0
		})).Return(nil).Once()

		updated, err := svc.UpdateStore(context.Background(), 1, stores.StoreUpdate{
			Name:            &newName,
			Currency:        &newCurrency,
			QRImageURL:      &newQR,
			OwnerTelegramID: &ownerTG,
			Settings:        map[string]any{"system_prompt": "Vendedor experto"},
		})
		assert.NoError(t, err)
		if assert.NotNil(t, updated) {
			assert.Equal(t, "Kallpa Flagship", updated.Name)
			assert.Equal(t, "USD", updated.Currency)
		}
		mockRepo.AssertExpectations(t)
	})

	t.Run("Store Not Found", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		mockRepo.On("GetByID", mock.Anything, int64(404)).Return(nil, nil).Once()

		updated, err := svc.UpdateStore(context.Background(), 404, stores.StoreUpdate{})
		assert.ErrorIs(t, err, stores.ErrStoreNotFound)
		assert.Nil(t, updated)
		mockRepo.AssertExpectations(t)
	})
}

func TestStoreService_GetActiveByBotToken(t *testing.T) {
	t.Run("Success - Trims Token And Returns Active Store", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		tok := "123456:ABC-DEF"
		expected := &domain.Store{ID: 7, Name: "Kallpa Bot Store", BotToken: &tok, IsActive: true}
		mockRepo.On("GetActiveByBotToken", mock.Anything, tok).Return(expected, nil).Once()

		store, err := svc.GetActiveByBotToken(context.Background(), "  123456:ABC-DEF  ")
		assert.NoError(t, err)
		assert.Equal(t, expected, store)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Empty Token Returns ErrStoreNotFound Without Hitting Repo", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		store, err := svc.GetActiveByBotToken(context.Background(), "   ")
		assert.ErrorIs(t, err, stores.ErrStoreNotFound)
		assert.Nil(t, store)
		mockRepo.AssertNotCalled(t, "GetActiveByBotToken", mock.Anything, mock.Anything)
	})

	t.Run("Unknown Token Returns ErrStoreNotFound", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		mockRepo.On("GetActiveByBotToken", mock.Anything, "unknown").Return(nil, nil).Once()

		store, err := svc.GetActiveByBotToken(context.Background(), "unknown")
		assert.ErrorIs(t, err, stores.ErrStoreNotFound)
		assert.Nil(t, store)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Repository Error Propagated", func(t *testing.T) {
		mockRepo := new(MockStoreRepository)
		svc := stores.NewService(mockRepo)

		mockRepo.On("GetActiveByBotToken", mock.Anything, "tok").Return(nil, errors.New("db fail")).Once()

		store, err := svc.GetActiveByBotToken(context.Background(), "tok")
		assert.Error(t, err)
		assert.Nil(t, store)
		mockRepo.AssertExpectations(t)
	})
}
