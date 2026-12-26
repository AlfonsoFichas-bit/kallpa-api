package services_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

func TestInventoryService_SearchProducts(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedProducts := []domain.Product{
			{ID: 1, StoreID: 1, Name: "Shoes"},
		}

		mockRepo.On("ListProducts", mock.Anything, int64(1), inventory.ProductSearchQuery{Query: "shoe"}).Return(expectedProducts, nil).Once()

		products, err := svc.SearchProducts(context.Background(), 1, "shoe")
		assert.NoError(t, err)
		assert.Len(t, products, 1)
		assert.Equal(t, "Shoes", products[0].Name)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ListProducts", mock.Anything, int64(1), inventory.ProductSearchQuery{Query: "error"}).Return(nil, errors.New("db error")).Once()

		products, err := svc.SearchProducts(context.Background(), 1, "error")
		assert.Error(t, err)
		assert.Nil(t, products)
	})
}

func TestInventoryService_GetProduct(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedProduct := &domain.Product{ID: 1, StoreID: 1, Name: "Shoes"}

		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(1)).Return(expectedProduct, nil).Once()

		product, err := svc.GetProduct(context.Background(), 1, 1)
		assert.NoError(t, err)
		assert.NotNil(t, product)
		assert.Equal(t, "Shoes", product.Name)
	})

	t.Run("Not Found", func(t *testing.T) {
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(99)).Return(nil, nil).Once()

		product, err := svc.GetProduct(context.Background(), 1, 99)
		assert.NoError(t, err) // Repo returns nil, not error
		assert.Nil(t, product)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(1)).Return(nil, errors.New("db error")).Once()

		product, err := svc.GetProduct(context.Background(), 1, 1)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, product)
	})
}

func TestInventoryService_AdjustStock(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		variant := &domain.ProductVariant{ID: 1, ProductID: 2}
		product := &domain.Product{ID: 2, StoreID: 1}

		mockRepo.On("GetVariantByID", mock.Anything, int64(1)).Return(variant, nil).Once()
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(2)).Return(product, nil).Once()
		mockRepo.On("UpdateStock", mock.Anything, int64(1), -5).Return(nil).Once()

		err := svc.AdjustStock(context.Background(), 1, 1, -5)
		assert.NoError(t, err)
	})

	t.Run("Variant Not Found", func(t *testing.T) {
		mockRepo.On("GetVariantByID", mock.Anything, int64(1)).Return(nil, nil).Once()

		err := svc.AdjustStock(context.Background(), 1, 1, -5)
		assert.ErrorContains(t, err, "variant not found")
	})

	t.Run("Product Belongs To Another Store", func(t *testing.T) {
		variant := &domain.ProductVariant{ID: 1, ProductID: 2}
		product := &domain.Product{ID: 2, StoreID: 99} // Different store

		mockRepo.On("GetVariantByID", mock.Anything, int64(1)).Return(variant, nil).Once()
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(2)).Return(product, nil).Once()

		err := svc.AdjustStock(context.Background(), 1, 1, -5)
		assert.ErrorContains(t, err, "variant does not belong to this store")
	})

	t.Run("Product Not Found", func(t *testing.T) {
		variant := &domain.ProductVariant{ID: 1, ProductID: 2}

		mockRepo.On("GetVariantByID", mock.Anything, int64(1)).Return(variant, nil).Once()
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(2)).Return(nil, nil).Once()

		err := svc.AdjustStock(context.Background(), 1, 1, -5)
		assert.ErrorContains(t, err, "variant does not belong to this store")
	})
}

func TestInventoryService_GetLowStock(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		expectedVariants := []domain.ProductVariant{
			{ID: 1, StockQuantity: 2},
		}

		mockRepo.On("LowStockQuery", mock.Anything, int64(1), 5).Return(expectedVariants, nil).Once()

		variants, err := svc.GetLowStock(context.Background(), 1, 5)
		assert.NoError(t, err)
		assert.Len(t, variants, 1)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("LowStockQuery", mock.Anything, int64(1), 5).Return(nil, errors.New("db error")).Once()

		variants, err := svc.GetLowStock(context.Background(), 1, 5)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
		assert.Nil(t, variants)
	})
}

func TestInventoryService_ToggleProductStatus(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Success", func(t *testing.T) {
		mockRepo.On("ToggleProductStatus", mock.Anything, int64(1), int64(1)).Return(nil).Once()

		err := svc.ToggleProductStatus(context.Background(), 1, 1)
		assert.NoError(t, err)
	})

	t.Run("Repository Error", func(t *testing.T) {
		mockRepo.On("ToggleProductStatus", mock.Anything, int64(1), int64(1)).Return(errors.New("db error")).Once()

		err := svc.ToggleProductStatus(context.Background(), 1, 1)
		assert.Error(t, err)
		assert.Equal(t, "db error", err.Error())
	})
}

func TestInventoryService_ListProducts(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Normalizes Valid Status All", func(t *testing.T) {
		expected := []domain.Product{{ID: 1, Name: "Active"}, {ID: 2, Name: "Inactive", Status: "inactive"}}
		mockRepo.On("ListProducts", mock.Anything, int64(1), inventory.ProductSearchQuery{
			Query:  "jean",
			Status: inventory.ProductStatusAll,
		}).Return(expected, nil).Once()

		res, err := svc.ListProducts(context.Background(), 1, inventory.ProductSearchQuery{
			Query:  "jean",
			Status: " ALL ",
		})
		assert.NoError(t, err)
		assert.Len(t, res, 2)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Rejects Invalid Status Without Calling Repository", func(t *testing.T) {
		res, err := svc.ListProducts(context.Background(), 1, inventory.ProductSearchQuery{Status: "deleted"})
		assert.ErrorIs(t, err, inventory.ErrInvalidProductStatus)
		assert.Nil(t, res)
	})
}

func TestInventoryService_SearchProductsForAssistant(t *testing.T) {
	mockRepo := new(MockProductRepository)
	svc := inventory.NewService(mockRepo)

	t.Run("Short Greeting Does Not Hit Database", func(t *testing.T) {
		products, err := svc.SearchProductsForAssistant(context.Background(), 1, "hola!")
		assert.NoError(t, err)
		assert.Empty(t, products)
		mockRepo.AssertNotCalled(t, "SearchCatalogForAssistant", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("Broad Intent Queries Top 10 Active Products", func(t *testing.T) {
		expected := []domain.Product{{ID: 1, Name: "Jean Clásico"}}
		mockRepo.On("SearchCatalogForAssistant", mock.Anything, int64(1), ([]string)(nil), inventory.DefaultAssistantCatalogLimit).
			Return(expected, nil).Once()

		products, err := svc.SearchProductsForAssistant(context.Background(), 1, "¿Qué tienes?")
		assert.NoError(t, err)
		assert.Len(t, products, 1)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Specific Query Expands Synonyms", func(t *testing.T) {
		expected := []domain.Product{{ID: 2, Name: "Camiseta Oversize"}}
		mockRepo.On("SearchCatalogForAssistant", mock.Anything, int64(1), []string{"poleras", "polera", "camiseta"}, inventory.DefaultAssistantCatalogLimit).
			Return(expected, nil).Once()

		products, err := svc.SearchProductsForAssistant(context.Background(), 1, "busco poleras")
		assert.NoError(t, err)
		assert.Len(t, products, 1)
		mockRepo.AssertExpectations(t)
	})
}

func TestInventoryService_ResolveVariantForOrder(t *testing.T) {
	strPtr := func(s string) *string { return &s }

	t.Run("Valid Exact SKU Compatible With Attributes Returns Immediately", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		expected := &domain.ProductVariant{
			ID:    10,
			SKU:   strPtr("JEAN-AZ-38"),
			Size:  strPtr("38"),
			Color: strPtr("Azul Clásico"),
			Product: &domain.Product{
				ID:   1,
				Name: "Jean Clásico Stonewash",
			},
		}
		mockRepo.On("GetVariantBySKU", mock.Anything, int64(1), "JEAN-AZ-38").Return(expected, nil).Once()

		res, err := svc.ResolveVariantForOrder(context.Background(), 1, inventory.VariantMatchParams{
			SKU:         "JEAN-AZ-38",
			ProductName: "Jean Clásico Stonewash",
			Color:       "Azul",
			Size:        "38",
		})
		assert.NoError(t, err)
		assert.Equal(t, expected, res)
		mockRepo.AssertNotCalled(t, "FindBestMatchVariant", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("Hallucinated NonExistent SKU Falls Back To FindBestMatchVariant", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		params := inventory.VariantMatchParams{
			SKU:         "JEAN-FAKE-99",
			ProductName: "Jean Clásico Stonewash",
			Color:       "Azul Clásico",
			Size:        "38",
		}
		expected := &domain.ProductVariant{ID: 10, SKU: strPtr("JEAN-AZ-38")}

		mockRepo.On("GetVariantBySKU", mock.Anything, int64(1), "JEAN-FAKE-99").Return(nil, nil).Once()
		mockRepo.On("FindBestMatchVariant", mock.Anything, int64(1), params).Return(expected, nil).Once()

		res, err := svc.ResolveVariantForOrder(context.Background(), 1, params)
		assert.NoError(t, err)
		assert.Equal(t, expected, res)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Mismatched Existing SKU Is Overridden By Requested Attributes", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		wrongSizeVariant := &domain.ProductVariant{
			ID:    9,
			SKU:   strPtr("JEAN-AZ-36"),
			Size:  strPtr("36"),
			Color: strPtr("Azul Clásico"),
		}
		correctVariant := &domain.ProductVariant{
			ID:    10,
			SKU:   strPtr("JEAN-AZ-38"),
			Size:  strPtr("38"),
			Color: strPtr("Azul Clásico"),
		}
		params := inventory.VariantMatchParams{
			SKU:         "JEAN-AZ-36",
			ProductName: "Jean Clásico Stonewash",
			Color:       "Azul",
			Size:        "38",
		}

		mockRepo.On("GetVariantBySKU", mock.Anything, int64(1), "JEAN-AZ-36").Return(wrongSizeVariant, nil).Once()
		mockRepo.On("FindBestMatchVariant", mock.Anything, int64(1), params).Return(correctVariant, nil).Once()

		res, err := svc.ResolveVariantForOrder(context.Background(), 1, params)
		assert.NoError(t, err)
		assert.Equal(t, correctVariant, res)
		mockRepo.AssertExpectations(t)
	})
}

func TestInventoryService_CreateProduct(t *testing.T) {
	t.Run("Defaults Status To Active And Scopes StoreID", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		prod := &domain.Product{
			Name: "  Chaqueta Andina  ",
			Variants: []domain.ProductVariant{
				{StockQuantity: 5},
			},
		}
		mockRepo.On("CreateProduct", mock.Anything, mock.MatchedBy(func(p *domain.Product) bool {
			return p.StoreID == 1 && p.Name == "Chaqueta Andina" && p.Status == inventory.ProductStatusActive
		})).Return(nil).Once()

		created, err := svc.CreateProduct(context.Background(), 1, prod)
		assert.NoError(t, err)
		assert.NotNil(t, created)
		assert.Equal(t, inventory.ProductStatusActive, created.Status)
		mockRepo.AssertExpectations(t)
	})

	t.Run("Rejects Invalid Status", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		created, err := svc.CreateProduct(context.Background(), 1, &domain.Product{
			Name:   "Test",
			Status: "archived",
		})
		assert.ErrorIs(t, err, inventory.ErrInvalidProductStatus)
		assert.Nil(t, created)
	})

	t.Run("Rejects Negative Variant Stock", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		created, err := svc.CreateProduct(context.Background(), 1, &domain.Product{
			Name:     "Test",
			Variants: []domain.ProductVariant{{StockQuantity: -2}},
		})
		assert.ErrorIs(t, err, inventory.ErrInsufficientStock)
		assert.Nil(t, created)
	})
}

func TestInventoryService_SetVariantStock(t *testing.T) {
	t.Run("Success Including Zero Stock", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		variant := &domain.ProductVariant{ID: 10, ProductID: 2, StockQuantity: 7}
		product := &domain.Product{ID: 2, StoreID: 1}

		mockRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(variant, nil).Once()
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(2)).Return(product, nil).Once()
		mockRepo.On("SetStock", mock.Anything, int64(10), 0).Return(nil).Once()

		updated, err := svc.SetVariantStock(context.Background(), 1, 10, 0)
		assert.NoError(t, err)
		if assert.NotNil(t, updated) {
			assert.Equal(t, 0, updated.StockQuantity)
		}
		mockRepo.AssertExpectations(t)
	})

	t.Run("Rejects Cross-Store Variant With ErrVariantNotFound", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		variant := &domain.ProductVariant{ID: 10, ProductID: 2}
		mockRepo.On("GetVariantByID", mock.Anything, int64(10)).Return(variant, nil).Once()
		mockRepo.On("GetProductByID", mock.Anything, int64(1), int64(2)).Return(nil, nil).Once()

		updated, err := svc.SetVariantStock(context.Background(), 1, 10, 5)
		assert.ErrorIs(t, err, inventory.ErrVariantNotFound)
		assert.Nil(t, updated)
	})

	t.Run("Rejects Negative Stock", func(t *testing.T) {
		mockRepo := new(MockProductRepository)
		svc := inventory.NewService(mockRepo)

		updated, err := svc.SetVariantStock(context.Background(), 1, 10, -1)
		assert.ErrorIs(t, err, inventory.ErrInsufficientStock)
		assert.Nil(t, updated)
	})
}
