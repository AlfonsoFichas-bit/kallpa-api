package inventory

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"kallpa-api/internal/domain"
)

const (
	// DefaultAssistantCatalogLimit is the maximum number of active products returned for broad catalog queries.
	DefaultAssistantCatalogLimit = 10
	emptyCatalogLLMMessage       = "No se encontraron productos específicos relacionados con la consulta en el inventario." //nolint:misspell // Spanish catalog text
)

// broadMatchKeywords contains normalized (accent-folded) Spanish terms that express broad catalog browsing intent.
var broadMatchKeywords = map[string]struct{}{
	"catalogo":   {},
	"lista":      {},
	"productos":  {}, //nolint:misspell // Spanish catalog vocabulary
	"vendes":     {},
	"tienes":     {},
	"stock":      {},
	"precio":     {},
	"precios":    {},
	"comprar":    {},
	"disponible": {},
	"ver":        {},
	"mostrame":   {},
	"muestrame":  {},
	"quiero":     {},
	"busco":      {},
	"necesito":   {},
	"quisiera":   {},
}

// synonymExpansions maps local Bolivian/Spanish clothing terms and common typos to canonical catalog terms.
var synonymExpansions = map[string][]string{
	"camisas": {"camiseta"},
	"camisa":  {"camiseta"},
	"poleras": {"camiseta"},
	"polera":  {"camiseta"},
	"pols":    {"polo"},
}

// nonSearchStopwords contains common conversational tokens (normalized without accents)
// that should never trigger catalog queries on their own.
var nonSearchStopwords = map[string]struct{}{
	"hola":    {},
	"buenas":  {},
	"buenos":  {},
	"tardes":  {},
	"noches":  {},
	"gracias": {},
	"saludos": {},
	"adios":   {},
	"vale":    {},
}

// AssistantQueryPlan describes how an incoming natural-language customer message should query inventory.
type AssistantQueryPlan struct {
	IsBroadIntent bool
	SearchTerms   []string
}

// ShouldQuery reports whether the message warrants querying the product database.
func (p AssistantQueryPlan) ShouldQuery() bool {
	return p.IsBroadIntent || len(p.SearchTerms) > 0
}

// AnalyzeAssistantQuery tokenizes a customer message, detects broad catalog intent, and expands plurals/synonyms.
func AnalyzeAssistantQuery(queryText string) AssistantQueryPlan {
	rawLower := strings.ToLower(strings.TrimSpace(queryText))
	if rawLower == "" {
		return AssistantQueryPlan{}
	}

	words, hyphenTokens := tokenizeQuery(rawLower)

	isBroad := false
	var baseTerms []string

	for _, w := range words {
		folded := FoldAccents(w)
		if _, stop := nonSearchStopwords[folded]; stop {
			continue
		}
		if _, ok := broadMatchKeywords[folded]; ok {
			isBroad = true
			continue
		}
		if utf8.RuneCountInString(w) > 3 {
			baseTerms = append(baseTerms, folded)
		}
	}

	// Preserve hyphenated SKU-like tokens (e.g. "JEAN-AZ-38") so direct SKU inquiries match variants.
	for _, ht := range hyphenTokens {
		folded := FoldAccents(ht)
		if utf8.RuneCountInString(folded) > 3 {
			baseTerms = append(baseTerms, folded)
		}
	}

	if len(baseTerms) == 0 {
		return AssistantQueryPlan{
			IsBroadIntent: isBroad,
		}
	}

	seen := make(map[string]struct{}, len(baseTerms)*2)
	expanded := make([]string, 0, len(baseTerms)*2)
	addTerm := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" {
			return
		}
		if _, exists := seen[t]; !exists {
			seen[t] = struct{}{}
			expanded = append(expanded, t)
		}
	}

	for _, term := range baseTerms {
		for _, v := range expandTermVariations(term) {
			addTerm(v)
		}
	}

	return AssistantQueryPlan{
		IsBroadIntent: isBroad,
		SearchTerms:   expanded,
	}
}

func tokenizeQuery(lowerText string) (words, hyphenTokens []string) {
	// Capture hyphenated alphanumeric tokens (such as SKUs) before stripping punctuation.
	for _, rawField := range strings.Fields(lowerText) {
		trimmed := strings.TrimFunc(rawField, func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		})
		if strings.Contains(trimmed, "-") && isHyphenatedAlnum(trimmed) {
			hyphenTokens = append(hyphenTokens, trimmed)
		}
	}

	var b strings.Builder
	b.Grow(len(lowerText))
	for _, r := range lowerText {
		switch {
		case unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_':
			b.WriteRune(r)
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		default:
			// Strip punctuation characters cleanly (e.g. "¿qué tienes?" -> "qué tienes").
		}
	}

	return strings.Fields(b.String()), hyphenTokens
}

func isHyphenatedAlnum(s string) bool {
	hasAlnum := false
	for _, r := range s {
		if r == '-' {
			continue
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			hasAlnum = true
			continue
		}
		return false
	}
	return hasAlnum
}

func expandTermVariations(term string) []string {
	variations := []string{term}

	if strings.HasSuffix(term, "s") && utf8.RuneCountInString(term) > 2 {
		variations = append(variations, strings.TrimSuffix(term, "s"))
	}
	if strings.HasSuffix(term, "es") && utf8.RuneCountInString(term) > 3 {
		variations = append(variations, strings.TrimSuffix(term, "es"))
	}

	if syns, ok := synonymExpansions[term]; ok {
		variations = append(variations, syns...)
	}

	return variations
}

// FoldAccents replaces common Spanish accented vowels with their ASCII base equivalents while preserving ñ/Ñ.
func FoldAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'Á':
			b.WriteByte('a')
		case 'é', 'É':
			b.WriteByte('e')
		case 'í', 'Í':
			b.WriteByte('i')
		case 'ó', 'Ó':
			b.WriteByte('o')
		case 'ú', 'Ú', 'ü', 'Ü':
			b.WriteByte('u')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatProductsForLLM renders a list of products and their variants into the structured text block expected by the sales LLM.
//
//nolint:misspell // Spanish catalog vocabulary
func FormatProductsForLLM(products []domain.Product) string {
	if len(products) == 0 {
		return emptyCatalogLLMMessage
	}

	var lines []string
	separator := strings.Repeat("-", 20)

	for i := range products {
		p := &products[i]
		lines = append(lines,
			fmt.Sprintf("Producto: %s", p.Name),
			fmt.Sprintf("Descripción: %s", derefStringOr(p.Description, "")),
			fmt.Sprintf("Precio Base: %s Bs.", p.BasePrice.String()),
		)

		if len(p.Variants) > 0 {
			lines = append(lines, "Variantes Disponibles:")
			for _, v := range p.Variants {
				stockMsg := "AGOTADO"
				if v.StockQuantity > 0 {
					stockMsg = fmt.Sprintf("%d unidades", v.StockQuantity)
				}
				sku := derefStringOr(v.SKU, "N/A")
				size := derefStringOr(v.Size, "Única")
				color := derefStringOr(v.Color, "Único")
				price := p.BasePrice.Add(v.AdditionalPrice).String()

				lines = append(lines, fmt.Sprintf(
					"  - [CÓDIGO: %s] | Talla: %s | Color: %s | Precio: %s Bs. | Stock: %s",
					sku, size, color, price, stockMsg,
				))
			}
		} else {
			lines = append(lines, "Variantes: No especificadas (Consultar stock general)")
		}

		lines = append(lines, separator)
	}

	return strings.Join(lines, "\n")
}

func derefStringOr(ptr *string, fallback string) string {
	if ptr == nil {
		return fallback
	}
	trimmed := strings.TrimSpace(*ptr)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}
