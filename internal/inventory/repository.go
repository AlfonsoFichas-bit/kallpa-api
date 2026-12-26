package inventory

import (
	"context"

	"kallpa-api/internal/domain"
)

const (
	// ProductStatusActive filters only active products.
	ProductStatusActive = "active"
	// ProductStatusInactive filters only inactive products.
	ProductStatusInactive = "inactive"
	// ProductStatusAll disables status filtering to return both active and inactive products.
	ProductStatusAll = "all"
	// DefaultLowStockThreshold is the exclusive upper bound (< 5) used for low-stock alerts across inventory and dashboard.
	DefaultLowStockThreshold = 5
)

// ErrInvalidProductStatus indicates an unsupported product status filter value.
var ErrInvalidProductStatus = domain.NewValidation("invalid product status filter")

// ErrProductNotFound indicates a product was not found or does not belong to the store.
var ErrProductNotFound = domain.NewNotFound("product not found")

// ErrVariantNotFound indicates a product variant was not found or does not belong to the store.
var ErrVariantNotFound = domain.NewNotFound("variant not found")

// ProductSearchQuery encapsulates parameters for listing and searching products.
type ProductSearchQuery struct {
	Query  string
	Status string
}

// VariantMatchParams holds attributes used to resolve a product variant reliably when an LLM omits or hallucinates a SKU.
type VariantMatchParams struct {
	SKU         string
	ProductName string
	Color       string
	Size        string
}

// ProductRepository defines data access operations for the inventory module.
type ProductRepository interface {
	ListProducts(ctx context.Context, storeID int64, query ProductSearchQuery) ([]domain.Product, error)
	SearchCatalogForAssistant(ctx context.Context, storeID int64, terms []string, limit int) ([]domain.Product, error)
	CreateProduct(ctx context.Context, product *domain.Product) error
	GetProductByID(ctx context.Context, storeID, productID int64) (*domain.Product, error)
	GetVariantByID(ctx context.Context, variantID int64) (*domain.ProductVariant, error)
	GetVariantBySKU(ctx context.Context, storeID int64, sku string) (*domain.ProductVariant, error)
	FindBestMatchVariant(ctx context.Context, storeID int64, params VariantMatchParams) (*domain.ProductVariant, error)
	UpdateStock(ctx context.Context, variantID int64, delta int) error
	SetStock(ctx context.Context, variantID int64, stockQuantity int) error
	LowStockQuery(ctx context.Context, storeID int64, threshold int) ([]domain.ProductVariant, error)
	ToggleProductStatus(ctx context.Context, storeID, productID int64) error
}
