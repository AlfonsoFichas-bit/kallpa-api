package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"gorm.io/gorm"

	"kallpa-api/internal/domain"
)

// ErrInsufficientStock is returned when a stock update would result in negative quantity.
var ErrInsufficientStock = domain.NewConflict("insufficient stock")

// ProductGormRepository handles database operations for inventory.
type ProductGormRepository struct {
	db *gorm.DB
}

// NewProductRepository creates a new instance of ProductGormRepository.
func NewProductRepository(db *gorm.DB) *ProductGormRepository {
	return &ProductGormRepository{db: db}
}

// ListProducts retrieves products for a store filtered by status (defaulting to active) and optional search query.
func (r *ProductGormRepository) ListProducts(ctx context.Context, storeID int64, search ProductSearchQuery) ([]domain.Product, error) {
	statusFilter := strings.ToLower(strings.TrimSpace(search.Status))
	q := r.db.WithContext(ctx).Preload("Variants").Where("store_id = ?", storeID)

	switch statusFilter {
	case "", ProductStatusActive:
		q = q.Where("status = ?", ProductStatusActive)
	case ProductStatusInactive:
		q = q.Where("status = ?", ProductStatusInactive)
	case ProductStatusAll:
		// No status filter; return both active and inactive products for admin views.
	default:
		return nil, ErrInvalidProductStatus
	}

	if trimmedQuery := strings.TrimSpace(search.Query); trimmedQuery != "" {
		foldedLike := "%" + FoldAccents(strings.ToLower(trimmedQuery)) + "%"
		nameCol := normalizedSQLColumn("name")
		descCol := normalizedSQLColumn("COALESCE(description, '')")
		catCol := normalizedSQLColumn("COALESCE(category, '')")
		q = q.Where(
			fmt.Sprintf("(%s LIKE ? OR %s LIKE ? OR %s LIKE ?)", nameCol, descCol, catCol),
			foldedLike, foldedLike, foldedLike,
		)
	}

	var products []domain.Product
	err := q.Order("id ASC").Find(&products).Error
	return products, err
}

// SearchCatalogForAssistant queries active store products across product and variant attributes for conversational AI context.
func (r *ProductGormRepository) SearchCatalogForAssistant(ctx context.Context, storeID int64, terms []string, limit int) ([]domain.Product, error) {
	if limit <= 0 {
		limit = DefaultAssistantCatalogLimit
	}

	q := r.db.WithContext(ctx).
		Model(&domain.Product{}).
		Preload("Variants").
		Where("products.store_id = ? AND products.status = ?", storeID, ProductStatusActive)

	if len(terms) == 0 {
		var products []domain.Product
		err := q.Order("products.id ASC").Limit(limit).Find(&products).Error
		return products, err
	}

	nameExpr := normalizedSQLColumn("products.name")
	descExpr := normalizedSQLColumn("COALESCE(products.description, '')")
	catExpr := normalizedSQLColumn("COALESCE(products.category, '')")
	colorExpr := normalizedSQLColumn("COALESCE(product_variants.color, '')")
	skuExpr := normalizedSQLColumn("COALESCE(product_variants.sku, '')")

	clauses := make([]string, 0, len(terms)*5)
	args := make([]any, 0, len(terms)*5)

	for _, rawTerm := range terms {
		folded := FoldAccents(strings.ToLower(strings.TrimSpace(rawTerm)))
		if folded == "" {
			continue
		}
		likePattern := "%" + folded + "%"
		clauses = append(clauses,
			nameExpr+" LIKE ?",
			descExpr+" LIKE ?",
			catExpr+" LIKE ?",
			colorExpr+" LIKE ?",
			skuExpr+" LIKE ?",
		)
		args = append(args, likePattern, likePattern, likePattern, likePattern, likePattern)
	}

	if len(clauses) == 0 {
		return []domain.Product{}, nil
	}

	var products []domain.Product
	err := q.
		Joins("LEFT JOIN product_variants ON product_variants.product_id = products.id").
		Where("("+strings.Join(clauses, " OR ")+")", args...).
		Group("products.id").
		Order("products.id ASC").
		Find(&products).Error
	if err != nil {
		return nil, err
	}

	return deduplicateProducts(products), nil
}

// CreateProduct inserts a new product and any nested variants transactionally.
func (r *ProductGormRepository) CreateProduct(ctx context.Context, product *domain.Product) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(product).Error; err != nil {
			return err
		}
		return tx.Preload("Variants").First(product, product.ID).Error
	})
}

// GetProductByID retrieves a single product with its variants for a given store.
func (r *ProductGormRepository) GetProductByID(ctx context.Context, storeID, productID int64) (*domain.Product, error) {
	var product domain.Product
	err := r.db.WithContext(ctx).Preload("Variants").Where("store_id = ? AND id = ?", storeID, productID).First(&product).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

// GetVariantByID retrieves a specific product variant.
func (r *ProductGormRepository) GetVariantByID(ctx context.Context, variantID int64) (*domain.ProductVariant, error) {
	var variant domain.ProductVariant
	err := r.db.WithContext(ctx).Preload("Product").First(&variant, variantID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &variant, nil
}

// GetVariantBySKU retrieves an active product variant by exact (case-insensitive) SKU scoped strictly to a store.
func (r *ProductGormRepository) GetVariantBySKU(ctx context.Context, storeID int64, sku string) (*domain.ProductVariant, error) {
	cleanSKU := strings.ToLower(strings.TrimSpace(sku))
	if cleanSKU == "" {
		return nil, nil
	}

	var variant domain.ProductVariant
	err := r.db.WithContext(ctx).
		Preload("Product").
		Joins("JOIN products ON products.id = product_variants.product_id").
		Where("products.store_id = ? AND products.status = ? AND LOWER(TRIM(product_variants.sku)) = ?", storeID, ProductStatusActive, cleanSKU).
		Order("product_variants.stock_quantity DESC, product_variants.id ASC").
		First(&variant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}

	return &variant, nil
}

// FindBestMatchVariant finds the best matching variant for a store given product name, color, and size attributes.
func (r *ProductGormRepository) FindBestMatchVariant(ctx context.Context, storeID int64, params VariantMatchParams) (*domain.ProductVariant, error) {
	cleanName := FoldAccents(strings.ToLower(strings.TrimSpace(params.ProductName)))
	if cleanName == "" {
		return nil, nil
	}

	product, err := r.findBestMatchingProduct(ctx, storeID, params.ProductName, cleanName)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, nil
	}

	var variants []domain.ProductVariant
	if err := r.db.WithContext(ctx).
		Where("product_id = ?", product.ID).
		Order("stock_quantity DESC, id ASC").
		Find(&variants).Error; err != nil {
		return nil, err
	}

	if len(variants) == 0 {
		return nil, nil
	}

	sizeQuery := normalizeVariantAttrQuery(params.Size)
	colorQuery := normalizeVariantAttrQuery(params.Color)

	var best *domain.ProductVariant
	bestSizeTier := -1
	bestColorTier := -1

	for i := range variants {
		candidate := &variants[i]

		sizeTier := matchAttributeTier(candidate.Size, sizeQuery)
		if sizeTier == 0 {
			continue
		}

		colorTier := matchAttributeTier(candidate.Color, colorQuery)
		if colorTier == 0 {
			continue
		}

		// Variants are already sorted by stock_quantity DESC, id ASC, so we only replace on strictly better attribute tier.
		if best == nil || sizeTier > bestSizeTier || (sizeTier == bestSizeTier && colorTier > bestColorTier) {
			best = candidate
			bestSizeTier = sizeTier
			bestColorTier = colorTier
		}
	}

	if best == nil {
		return nil, nil
	}

	bestCopy := *best
	bestCopy.Product = product
	return &bestCopy, nil
}

func (r *ProductGormRepository) findBestMatchingProduct(ctx context.Context, storeID int64, rawProductName, cleanName string) (*domain.Product, error) {
	nameExpr := normalizedSQLColumn("name")
	descExpr := normalizedSQLColumn("COALESCE(description, '')")
	likeName := "%" + cleanName + "%"

	var product domain.Product
	err := r.db.WithContext(ctx).
		Where("store_id = ? AND status = ?", storeID, ProductStatusActive).
		Where(fmt.Sprintf("(%s LIKE ? OR %s LIKE ?)", nameExpr, descExpr), likeName, likeName).
		Order(gorm.Expr(
			fmt.Sprintf("CASE WHEN %s = ? THEN 0 WHEN %s LIKE ? THEN 1 ELSE 2 END, id ASC", nameExpr, nameExpr),
			cleanName, likeName,
		)).
		First(&product).Error
	if err == nil {
		return &product, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// Fallback: tokenized & synonym-aware matching (e.g. "Jean Stonewash" -> "Jean Clásico Stonewash", "Polera Oversize" -> "Camiseta Oversize").
	plan := AnalyzeAssistantQuery(rawProductName)
	if len(plan.SearchTerms) == 0 {
		return nil, nil
	}

	clauses := make([]string, 0, len(plan.SearchTerms)*2)
	args := make([]any, 0, len(plan.SearchTerms)*2)
	for _, term := range plan.SearchTerms {
		likeTerm := "%" + term + "%"
		clauses = append(clauses, nameExpr+" LIKE ?", descExpr+" LIKE ?")
		args = append(args, likeTerm, likeTerm)
	}

	var candidates []domain.Product
	if err := r.db.WithContext(ctx).
		Where("store_id = ? AND status = ?", storeID, ProductStatusActive).
		Where("("+strings.Join(clauses, " OR ")+")", args...).
		Order("id ASC").
		Find(&candidates).Error; err != nil {
		return nil, err
	}

	var bestProduct *domain.Product
	bestScore := 0
	for i := range candidates {
		cand := &candidates[i]
		normName := FoldAccents(strings.ToLower(cand.Name))
		normDesc := FoldAccents(strings.ToLower(derefStringOr(cand.Description, "")))
		score := 0
		for _, term := range plan.SearchTerms {
			if strings.Contains(normName, term) {
				score += 2
			} else if strings.Contains(normDesc, term) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestProduct = cand
		}
	}

	return bestProduct, nil
}

// UpdateStock changes the stock of a variant safely, returning an error if it goes negative.
func (r *ProductGormRepository) UpdateStock(ctx context.Context, variantID int64, delta int) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var currentStock int

		// Lock the row (In SQLite, FOR UPDATE is generally unsupported or locks the whole DB,
		// but GORM abstract handles it where possible. For SQLite, transaction serialization protects this).
		err := tx.Model(&domain.ProductVariant{}).
			Select("stock_quantity").
			Where("id = ?", variantID).
			Scan(&currentStock).Error

		if err != nil {
			return err
		}

		if currentStock+delta < 0 {
			return ErrInsufficientStock
		}

		res := tx.Model(&domain.ProductVariant{}).
			Where("id = ? AND stock_quantity + ? >= 0", variantID, delta).
			Update("stock_quantity", gorm.Expr("stock_quantity + ?", delta))

		if res.Error != nil {
			return res.Error
		}

		if res.RowsAffected == 0 {
			// Check if the variant actually exists, if rows affected is 0 it could be a race condition.
			var count int64
			if countErr := tx.Model(&domain.ProductVariant{}).Where("id = ?", variantID).Count(&count).Error; countErr != nil {
				return countErr
			}
			if count == 0 {
				return ErrVariantNotFound
			}
			return ErrInsufficientStock
		}

		return nil
	})
}

// SetStock sets the exact non-negative stock quantity of a product variant.
func (r *ProductGormRepository) SetStock(ctx context.Context, variantID int64, stockQuantity int) error {
	if stockQuantity < 0 {
		return ErrInsufficientStock
	}
	res := r.db.WithContext(ctx).
		Model(&domain.ProductVariant{}).
		Where("id = ?", variantID).
		Update("stock_quantity", stockQuantity)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrVariantNotFound
	}
	return nil
}

// LowStockQuery returns variants of active products for a store with stock strictly below the given threshold.
func (r *ProductGormRepository) LowStockQuery(ctx context.Context, storeID int64, threshold int) ([]domain.ProductVariant, error) {
	var variants []domain.ProductVariant
	err := r.db.WithContext(ctx).
		Preload("Product").
		Joins("JOIN products ON products.id = product_variants.product_id").
		Where(
			"products.store_id = ? AND products.status = ? AND product_variants.stock_quantity < ?",
			storeID,
			ProductStatusActive,
			threshold,
		).
		Order("product_variants.stock_quantity ASC, product_variants.id ASC").
		Find(&variants).Error
	return variants, err
}

// ToggleProductStatus flips a product's active status.
func (r *ProductGormRepository) ToggleProductStatus(ctx context.Context, storeID, productID int64) error {
	var product domain.Product
	err := r.db.WithContext(ctx).Where("id = ? AND store_id = ?", productID, storeID).First(&product).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrProductNotFound
		}
		return err
	}

	newStatus := ProductStatusActive
	if product.Status == ProductStatusActive {
		newStatus = ProductStatusInactive
	}

	return r.db.WithContext(ctx).Model(&product).Update("status", newStatus).Error
}

func normalizedSQLColumn(col string) string {
	expr := "LOWER(" + col + ")"
	replacements := [][2]string{
		{"á", "a"}, {"Á", "a"},
		{"é", "e"}, {"É", "e"},
		{"í", "i"}, {"Í", "i"},
		{"ó", "o"}, {"Ó", "o"},
		{"ú", "u"}, {"Ú", "u"},
		{"ü", "u"}, {"Ü", "u"},
		{"Ñ", "ñ"},
	}
	for _, pair := range replacements {
		expr = fmt.Sprintf("REPLACE(%s, '%s', '%s')", expr, pair[0], pair[1])
	}
	return expr
}

func normalizeVariantAttrQuery(raw string) string {
	folded := FoldAccents(strings.ToLower(strings.TrimSpace(raw)))
	if folded == "" || folded == "unica" || folded == "unico" {
		return ""
	}
	return folded
}

// matchAttributeTier returns 2 for exact/unconstrained match, 1 for substring match, and 0 for mismatch.
func matchAttributeTier(candidateValue *string, normalizedQuery string) int {
	if normalizedQuery == "" {
		return 2
	}
	if candidateValue == nil {
		return 0
	}
	foldedCandidate := FoldAccents(strings.ToLower(strings.TrimSpace(*candidateValue)))
	if foldedCandidate == "" {
		return 0
	}
	if foldedCandidate == normalizedQuery {
		return 2
	}
	if strings.Contains(foldedCandidate, normalizedQuery) {
		return 1
	}
	return 0
}

func deduplicateProducts(products []domain.Product) []domain.Product {
	if len(products) <= 1 {
		return products
	}
	seen := make(map[int64]struct{}, len(products))
	unique := make([]domain.Product, 0, len(products))
	for i := range products {
		p := &products[i]
		if _, ok := seen[p.ID]; ok {
			continue
		}
		seen[p.ID] = struct{}{}
		unique = append(unique, *p)
	}
	return unique
}
