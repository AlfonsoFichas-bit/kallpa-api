package inventory

import (
	"context"
	"strings"

	"kallpa-api/internal/domain"
)

// InventoryService defines business operations for products and stock.
type InventoryService interface {
	ListProducts(ctx context.Context, storeID int64, filter ProductSearchQuery) ([]domain.Product, error)
	SearchProducts(ctx context.Context, storeID int64, query string) ([]domain.Product, error)
	SearchProductsForAssistant(ctx context.Context, storeID int64, message string) ([]domain.Product, error)
	ResolveVariantForOrder(ctx context.Context, storeID int64, params VariantMatchParams) (*domain.ProductVariant, error)
	CreateProduct(ctx context.Context, storeID int64, product *domain.Product) (*domain.Product, error)
	GetProduct(ctx context.Context, storeID, productID int64) (*domain.Product, error)
	AdjustStock(ctx context.Context, storeID, variantID int64, delta int) error
	SetVariantStock(ctx context.Context, storeID, variantID int64, stockQuantity int) (*domain.ProductVariant, error)
	GetLowStock(ctx context.Context, storeID int64, threshold int) ([]domain.ProductVariant, error)
	ToggleProductStatus(ctx context.Context, storeID, productID int64) error
}

type service struct {
	repo ProductRepository
}

// NewService creates a new InventoryService.
func NewService(repo ProductRepository) InventoryService {
	return &service{repo: repo}
}

// ListProducts returns products for a store applying status and search filters.
func (s *service) ListProducts(ctx context.Context, storeID int64, filter ProductSearchQuery) ([]domain.Product, error) {
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	switch status {
	case "", ProductStatusActive, ProductStatusInactive, ProductStatusAll:
		filter.Status = status
	default:
		return nil, ErrInvalidProductStatus
	}
	return s.repo.ListProducts(ctx, storeID, filter)
}

// SearchProducts returns a list of active products matching the query.
func (s *service) SearchProducts(ctx context.Context, storeID int64, query string) ([]domain.Product, error) {
	q := ProductSearchQuery{Query: query}
	return s.repo.ListProducts(ctx, storeID, q)
}

// SearchProductsForAssistant analyzes a customer chat message and retrieves matching active catalog items.
func (s *service) SearchProductsForAssistant(ctx context.Context, storeID int64, message string) ([]domain.Product, error) {
	plan := AnalyzeAssistantQuery(message)
	if !plan.ShouldQuery() {
		return []domain.Product{}, nil
	}

	return s.repo.SearchCatalogForAssistant(ctx, storeID, plan.SearchTerms, DefaultAssistantCatalogLimit)
}

// ResolveVariantForOrder resolves a requested order item to a real store variant.
// It checks an exact store-scoped SKU first, and falls back to (or overrides with) attribute matching
// when the LLM omits, hallucinates, or mismatches the SKU against explicit product/color/size attributes.
func (s *service) ResolveVariantForOrder(ctx context.Context, storeID int64, params VariantMatchParams) (*domain.ProductVariant, error) {
	cleanSKU := strings.TrimSpace(params.SKU)
	cleanName := strings.TrimSpace(params.ProductName)

	var skuVariant *domain.ProductVariant
	if cleanSKU != "" {
		var err error
		skuVariant, err = s.repo.GetVariantBySKU(ctx, storeID, cleanSKU)
		if err != nil {
			return nil, err
		}
		if skuVariant != nil && variantMatchesRequestedAttrs(skuVariant, params) {
			return skuVariant, nil
		}
	}

	if cleanName != "" {
		matched, err := s.repo.FindBestMatchVariant(ctx, storeID, params)
		if err != nil {
			return nil, err
		}
		if matched != nil {
			return matched, nil
		}
	}

	return skuVariant, nil
}

func variantMatchesRequestedAttrs(v *domain.ProductVariant, params VariantMatchParams) bool {
	if sizeQuery := normalizeVariantAttrQuery(params.Size); sizeQuery != "" {
		if matchAttributeTier(v.Size, sizeQuery) == 0 {
			return false
		}
	}
	if colorQuery := normalizeVariantAttrQuery(params.Color); colorQuery != "" {
		if matchAttributeTier(v.Color, colorQuery) == 0 {
			return false
		}
	}
	if cleanName := FoldAccents(strings.ToLower(strings.TrimSpace(params.ProductName))); cleanName != "" && v.Product != nil {
		prodText := FoldAccents(strings.ToLower(v.Product.Name + " " + derefStringOr(v.Product.Description, "")))
		if !strings.Contains(prodText, cleanName) {
			plan := AnalyzeAssistantQuery(params.ProductName)
			if len(plan.SearchTerms) > 0 {
				matchedAny := false
				for _, term := range plan.SearchTerms {
					if strings.Contains(prodText, term) {
						matchedAny = true
						break
					}
				}
				if !matchedAny {
					return false
				}
			}
		}
	}
	return true
}

// CreateProduct validates and persists a new product (along with any initial variants) scoped to the store.
func (s *service) CreateProduct(ctx context.Context, storeID int64, product *domain.Product) (*domain.Product, error) {
	if product == nil {
		return nil, domain.NewValidation("product is required")
	}
	product.StoreID = storeID
	product.Name = strings.TrimSpace(product.Name)
	status := strings.ToLower(strings.TrimSpace(product.Status))
	switch status {
	case "", ProductStatusActive:
		product.Status = ProductStatusActive
	case ProductStatusInactive:
		product.Status = ProductStatusInactive
	default:
		return nil, ErrInvalidProductStatus
	}

	for i := range product.Variants {
		if product.Variants[i].StockQuantity < 0 {
			return nil, ErrInsufficientStock
		}
	}

	if err := s.repo.CreateProduct(ctx, product); err != nil {
		return nil, err
	}
	return product, nil
}

// GetProduct returns a specific product.
func (s *service) GetProduct(ctx context.Context, storeID, productID int64) (*domain.Product, error) {
	return s.repo.GetProductByID(ctx, storeID, productID)
}

// AdjustStock updates the stock of a variant ensuring it belongs to the store.
func (s *service) AdjustStock(ctx context.Context, storeID, variantID int64, delta int) error {
	variant, err := s.repo.GetVariantByID(ctx, variantID)
	if err != nil {
		return err
	}
	if variant == nil {
		return ErrVariantNotFound
	}

	// We need to fetch product to verify store ID
	product, err := s.repo.GetProductByID(ctx, storeID, variant.ProductID)
	if err != nil {
		return err
	}
	if product == nil || product.StoreID != storeID {
		return domain.Wrap(ErrVariantNotFound, "variant does not belong to this store")
	}

	return s.repo.UpdateStock(ctx, variantID, delta)
}

// SetVariantStock sets an exact non-negative stock count on a variant belonging to the store.
func (s *service) SetVariantStock(ctx context.Context, storeID, variantID int64, stockQuantity int) (*domain.ProductVariant, error) {
	if stockQuantity < 0 {
		return nil, ErrInsufficientStock
	}

	variant, err := s.repo.GetVariantByID(ctx, variantID)
	if err != nil {
		return nil, err
	}
	if variant == nil {
		return nil, ErrVariantNotFound
	}

	product, err := s.repo.GetProductByID(ctx, storeID, variant.ProductID)
	if err != nil {
		return nil, err
	}
	if product == nil || product.StoreID != storeID {
		return nil, ErrVariantNotFound
	}

	if err := s.repo.SetStock(ctx, variantID, stockQuantity); err != nil {
		return nil, err
	}

	variant.StockQuantity = stockQuantity
	return variant, nil
}

// GetLowStock returns variants below the threshold.
func (s *service) GetLowStock(ctx context.Context, storeID int64, threshold int) ([]domain.ProductVariant, error) {
	return s.repo.LowStockQuery(ctx, storeID, threshold)
}

// ToggleProductStatus toggles a product between active and inactive.
func (s *service) ToggleProductStatus(ctx context.Context, storeID, productID int64) error {
	return s.repo.ToggleProductStatus(ctx, storeID, productID)
}
