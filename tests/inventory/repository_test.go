package inventory_test

import (
	"context"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"

	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
	"kallpa-api/tests/repositories"
)

func TestProductRepository_LowStockQuery(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	// Active product in store 1
	product := &domain.Product{Name: "Low Stock Product", BasePrice: decimal.NewFromInt(50), Status: "active", StoreID: 1}
	assert.NoError(t, db.Create(product).Error)

	//Inactive product in store 1 (must be excluded so low-stock matches dashboard KPI)
	inactiveProduct := &domain.Product{Name: "Inactive Product", BasePrice: decimal.NewFromInt(50), Status: "inactive", StoreID: 1}
	assert.NoError(t, db.Create(inactiveProduct).Error)

	variantLow := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU001"),
		StockQuantity: 2, // strictly below threshold
	}
	assert.NoError(t, db.Create(variantLow).Error)

	variantAtBoundary := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU-BOUNDARY"),
		StockQuantity: 10, // equal to threshold 10 -> healthy (>= threshold)
	}
	assert.NoError(t, db.Create(variantAtBoundary).Error)

	variantHigh := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU002"),
		StockQuantity: 15, // above threshold
	}
	assert.NoError(t, db.Create(variantHigh).Error)

	variantInactive := &domain.ProductVariant{
		ProductID:     inactiveProduct.ID,
		SKU:           ptr("SKU-INACTIVE"),
		StockQuantity: 1, // low stock, but inactive product
	}
	assert.NoError(t, db.Create(variantInactive).Error)

	lowStock, err := repo.LowStockQuery(context.Background(), 1, 10)
	assert.NoError(t, err)
	if assert.Len(t, lowStock, 1) {
		assert.Equal(t, variantLow.ID, lowStock[0].ID)
		if assert.NotNil(t, lowStock[0].Product) {
			assert.Equal(t, "Low Stock Product", lowStock[0].Product.Name)
		}
	}
}

func TestProductRepository_ToggleProductStatus(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	// Create a product with store ID 1
	product := &domain.Product{Name: "Toggle Product", Status: "active", StoreID: 1}
	err := db.Create(product).Error
	assert.NoError(t, err)

	// Create variant
	variant := &domain.ProductVariant{
		ProductID:     product.ID,
		SKU:           ptr("SKU001"),
		StockQuantity: 10,
	}
	err = db.Create(variant).Error
	assert.NoError(t, err)

	// Toggle to inactive
	err = repo.ToggleProductStatus(context.Background(), 1, product.ID)
	assert.NoError(t, err)

	// Verify toggled - check product status
	var updatedProduct domain.Product
	db.First(&updatedProduct, product.ID)
	// The ToggleProductStatus flips the product status
	assert.Equal(t, "inactive", updatedProduct.Status)

	// Toggle back to active
	err = repo.ToggleProductStatus(context.Background(), 1, product.ID)
	assert.NoError(t, err)

	// Verify toggled back to active
	db.First(&updatedProduct, product.ID)
	assert.Equal(t, "active", updatedProduct.Status)
}

func TestProductRepository_ListProductsStatusAndAccentSearch(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	activeJean := &domain.Product{
		StoreID:     1,
		Name:        "Jean Clásico Stonewash",
		Description: ptr("Pantalón rígido con DISEÑO paceño"),
		Category:    ptr("Pantalones"),
		BasePrice:   decimal.NewFromInt(150),
		Status:      inventory.ProductStatusActive,
	}
	inactiveShirt := &domain.Product{
		StoreID:   1,
		Name:      "Camiseta Invierno",
		BasePrice: decimal.NewFromInt(80),
		Status:    inventory.ProductStatusInactive,
	}
	otherStoreProd := &domain.Product{
		StoreID:   2,
		Name:      "Jean Otra Tienda",
		BasePrice: decimal.NewFromInt(120),
		Status:    inventory.ProductStatusActive,
	}
	for _, p := range []*domain.Product{activeJean, inactiveShirt, otherStoreProd} {
		assert.NoError(t, db.Create(p).Error)
	}

	ctx := context.Background()

	// Default (empty status) -> only active for store 1
	activeList, err := repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{})
	assert.NoError(t, err)
	assert.Len(t, activeList, 1)
	assert.Equal(t, activeJean.ID, activeList[0].ID)

	// status=inactive -> only inactive for store 1
	inactiveList, err := repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{Status: inventory.ProductStatusInactive})
	assert.NoError(t, err)
	assert.Len(t, inactiveList, 1)
	assert.Equal(t, inactiveShirt.ID, inactiveList[0].ID)

	// status=all -> both active and inactive for store 1
	allList, err := repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{Status: inventory.ProductStatusAll})
	assert.NoError(t, err)
	assert.Len(t, allList, 2)

	// Invalid status -> ErrInvalidProductStatus
	_, err = repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{Status: "archived"})
	assert.ErrorIs(t, err, inventory.ErrInvalidProductStatus)

	// Accent-insensitive search ("clasico" matches "Clásico")
	accentList, err := repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{Query: "clasico"})
	assert.NoError(t, err)
	assert.Len(t, accentList, 1)
	assert.Equal(t, activeJean.ID, accentList[0].ID)

	// Uppercase Ñ normalization in SQLite ("diseño" matches "DISEÑO")
	enieList, err := repo.ListProducts(ctx, 1, inventory.ProductSearchQuery{Query: "diseño"})
	assert.NoError(t, err)
	assert.Len(t, enieList, 1)
	assert.Equal(t, activeJean.ID, enieList[0].ID)
}

func TestProductRepository_SearchCatalogForAssistant(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	p1 := &domain.Product{
		StoreID:     1,
		Name:        "Jean Clásico Stonewash",
		Description: ptr("Pantalón jean corte recto"),
		BasePrice:   decimal.NewFromInt(150),
		Status:      inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{SKU: ptr("JEAN-AZ-38"), Size: ptr("38"), Color: ptr("Azul Clásico"), StockQuantity: 5},
			{SKU: ptr("JEAN-AZ-40"), Size: ptr("40"), Color: ptr("Azul Clásico"), StockQuantity: 3},
		},
	}
	p2 := &domain.Product{
		StoreID:     1,
		Name:        "Camiseta Oversize Kallpa",
		Description: ptr("Camiseta 100% algodón pima"),
		BasePrice:   decimal.NewFromInt(80),
		Status:      inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{SKU: ptr("TSHIRT-BL-M"), Size: ptr("M"), Color: ptr("Blanco"), StockQuantity: 10},
		},
	}
	pInactive := &domain.Product{
		StoreID:   1,
		Name:      "Jean Descontinuado",
		BasePrice: decimal.NewFromInt(100),
		Status:    inventory.ProductStatusInactive,
	}
	for _, p := range []*domain.Product{p1, p2, pInactive} {
		assert.NoError(t, db.Create(p).Error)
	}

	ctx := context.Background()

	// Broad intent (empty terms) -> returns active products with variants preloaded
	broadRes, err := repo.SearchCatalogForAssistant(ctx, 1, nil, 10)
	assert.NoError(t, err)
	assert.Len(t, broadRes, 2)
	assert.Len(t, broadRes[0].Variants, 2)

	// Search by variant color ("azul") deduplicates p1 even though two variants match
	colorRes, err := repo.SearchCatalogForAssistant(ctx, 1, []string{"azul"}, 10)
	assert.NoError(t, err)
	assert.Len(t, colorRes, 1)
	assert.Equal(t, p1.ID, colorRes[0].ID)

	// Search by variant SKU ("tshirt-bl-m")
	skuRes, err := repo.SearchCatalogForAssistant(ctx, 1, []string{"tshirt-bl-m"}, 10)
	assert.NoError(t, err)
	assert.Len(t, skuRes, 1)
	assert.Equal(t, p2.ID, skuRes[0].ID)
}

func TestProductRepository_GetVariantBySKUAndFindBestMatchVariant(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)

	jean := &domain.Product{
		StoreID:     1,
		Name:        "Jean Clásico Stonewash",
		Description: ptr("Pantalón jean corte recto, tela rígida premium."),
		BasePrice:   decimal.NewFromInt(150),
		Status:      inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{SKU: ptr("JEAN-AZ-38"), Size: ptr("38"), Color: ptr("Azul Clásico"), StockQuantity: 5},
			{SKU: ptr("JEAN-AZ-40"), Size: ptr("40"), Color: ptr("Azul Clásico"), StockQuantity: 3},
			{SKU: ptr("JEAN-NE-38"), Size: ptr("38"), Color: ptr("Negro"), StockQuantity: 2},
		},
	}
	tshirt := &domain.Product{
		StoreID:     1,
		Name:        "Camiseta Oversize Kallpa",
		Description: ptr("Camiseta 100% algodón pima con diseño andino minimalista."),
		BasePrice:   decimal.NewFromInt(80),
		Status:      inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{SKU: ptr("TSHIRT-BL-M"), Size: ptr("M"), Color: ptr("Blanco"), StockQuantity: 10},
			{SKU: ptr("TSHIRT-BL-L"), Size: ptr("L"), Color: ptr("Blanco"), StockQuantity: 2},
			{SKU: ptr("TSHIRT-BL-XL"), Size: ptr("XL"), Color: ptr("Blanco"), StockQuantity: 25},
		},
	}
	otherStore := &domain.Product{
		StoreID:   2,
		Name:      "Producto Tienda 2",
		BasePrice: decimal.NewFromInt(50),
		Status:    inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{SKU: ptr("STORE2-SKU"), Size: ptr("M"), Color: ptr("Rojo"), StockQuantity: 5},
		},
	}
	for _, p := range []*domain.Product{jean, tshirt, otherStore} {
		assert.NoError(t, db.Create(p).Error)
	}

	ctx := context.Background()

	// GetVariantBySKU is case-insensitive and scoped to storeID
	foundSKU, err := repo.GetVariantBySKU(ctx, 1, "  jean-az-38 ")
	assert.NoError(t, err)
	if assert.NotNil(t, foundSKU) && assert.NotNil(t, foundSKU.SKU) {
		assert.Equal(t, "JEAN-AZ-38", *foundSKU.SKU)
	}

	crossStoreSKU, err := repo.GetVariantBySKU(ctx, 1, "STORE2-SKU")
	assert.NoError(t, err)
	assert.Nil(t, crossStoreSKU)

	// Reference cases from verify_hallucination_fix.py
	testCases := []struct {
		name        string
		params      inventory.VariantMatchParams
		expectedSKU string
	}{
		{
			name: "Exact Match: Jean Azul 38",
			params: inventory.VariantMatchParams{
				ProductName: "Jean Clásico Stonewash",
				Color:       "Azul Clásico",
				Size:        "38",
			},
			expectedSKU: "JEAN-AZ-38",
		},
		{
			name: "Case and Accent Insensitive: jean clasico stonewash",
			params: inventory.VariantMatchParams{
				ProductName: "jean clasico stonewash",
				Color:       "azul clasico",
				Size:        "38",
			},
			expectedSKU: "JEAN-AZ-38",
		},
		{
			name: "Partial/Fuzzy Color: Azul instead of Azul Clásico",
			params: inventory.VariantMatchParams{
				ProductName: "Jean Clásico Stonewash",
				Color:       "Azul",
				Size:        "38",
			},
			expectedSKU: "JEAN-AZ-38",
		},
		{
			name: "Non-contiguous Tokenized Product Name: Jean Stonewash",
			params: inventory.VariantMatchParams{
				ProductName: "Jean Stonewash",
				Color:       "Negro",
				Size:        "38",
			},
			expectedSKU: "JEAN-NE-38",
		},
		{
			name: "Bolivian Synonym Product Name: Polera Oversize",
			params: inventory.VariantMatchParams{
				ProductName: "Polera Oversize",
				Color:       "Blanco",
				Size:        "M",
			},
			expectedSKU: "TSHIRT-BL-M",
		},
		{
			name: "Exact Size L beats Substring XL even when XL has higher stock",
			params: inventory.VariantMatchParams{
				ProductName: "Camiseta Oversize Kallpa",
				Color:       "Blanco",
				Size:        "L",
			},
			expectedSKU: "TSHIRT-BL-L",
		},
		{
			name: "Wildcard Única/Único picks highest stock variant",
			params: inventory.VariantMatchParams{
				ProductName: "Jean Clásico Stonewash",
				Color:       "Único",
				Size:        "Única",
			},
			expectedSKU: "JEAN-AZ-38",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			variant, err := repo.FindBestMatchVariant(ctx, 1, tc.params)
			assert.NoError(t, err)
			if assert.NotNil(t, variant) && assert.NotNil(t, variant.SKU) {
				assert.Equal(t, tc.expectedSKU, *variant.SKU)
			}
		})
	}
}

func TestProductRepository_CreateProductAndSetStock(t *testing.T) {
	db := repositories.SetupRepoDB(t,
		&domain.Product{},
		&domain.ProductVariant{},
	)
	repo := inventory.NewProductRepository(db)
	ctx := context.Background()

	product := &domain.Product{
		StoreID:     1,
		Name:        "Chompa Alpaca Premium",
		Description: ptr("Tejido artesanal boliviano"),
		Category:    ptr("Abrigos"),
		BasePrice:   decimal.NewFromInt(220),
		Status:      inventory.ProductStatusActive,
		Variants: []domain.ProductVariant{
			{
				SKU:             ptr("CHOM-ALP-M"),
				Size:            ptr("M"),
				Color:           ptr("Gris"),
				AdditionalPrice: decimal.NewFromInt(10),
				StockQuantity:   8,
			},
		},
	}

	err := repo.CreateProduct(ctx, product)
	assert.NoError(t, err)
	assert.NotZero(t, product.ID)
	if assert.Len(t, product.Variants, 1) {
		variantID := product.Variants[0].ID
		assert.NotZero(t, variantID)

		// SetStock updates stock to an exact non-negative value, including 0 (sold out)
		assert.NoError(t, repo.SetStock(ctx, variantID, 0))
		reloaded, getErr := repo.GetVariantByID(ctx, variantID)
		assert.NoError(t, getErr)
		if assert.NotNil(t, reloaded) {
			assert.Equal(t, 0, reloaded.StockQuantity)
		}

		// Negative stock is rejected
		assert.ErrorIs(t, repo.SetStock(ctx, variantID, -1), inventory.ErrInsufficientStock)
	}

	// Non-existent variant returns ErrVariantNotFound
	assert.ErrorIs(t, repo.SetStock(ctx, 99999, 5), inventory.ErrVariantNotFound)
}

func ptr(v string) *string {
	p := v
	return &p
}
