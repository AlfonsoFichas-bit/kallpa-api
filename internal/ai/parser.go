package ai

import (
	"encoding/json"
	"strconv"
	"strings"
)

const (
	tagMemoriaOpen      = "<memoria>"
	tagMemoriaClose     = "</memoria>"
	tagCrearPedidoOpen  = "<crear_pedido>"
	tagCrearPedidoClose = "</crear_pedido>"
	tagAsignarZonaOpen  = "<asignar_zona>"
	tagAsignarZonaClose = "</asignar_zona>"
	tagQROpen           = "<qr>"
	tagQRClose          = "</qr>"
	tagQRSelfClosing    = "<qr/>"
)

// ParsedResponse contains all structured actions extracted from an LLM raw completion alongside the clean user text.
type ParsedResponse struct {
	CleanText       string
	Intent          string
	MemoryUpdates   map[string]any
	OrderItems      []RequestedOrderItem
	AssignZoneID    *int64
	RequestStaticQR bool
}

type rawOrderItem struct {
	SKU         string `json:"sku"`
	ProductName string `json:"product_name"`
	Color       string `json:"color"`
	Size        string `json:"size"`
	Cantidad    *int   `json:"cantidad"`
	Quantity    *int   `json:"quantity"`
}

func (r *rawOrderItem) toRequestedOrderItem() RequestedOrderItem {
	qty := 1
	if r.Cantidad != nil && *r.Cantidad > 0 {
		qty = *r.Cantidad
	} else if r.Quantity != nil && *r.Quantity > 0 {
		qty = *r.Quantity
	}

	return RequestedOrderItem{
		SKU:         strings.TrimSpace(r.SKU),
		ProductName: strings.TrimSpace(r.ProductName),
		Color:       strings.TrimSpace(r.Color),
		Size:        strings.TrimSpace(r.Size),
		Quantity:    qty,
	}
}

// ParseResponse extracts all action tags (<memoria>, <crear_pedido>, <asignar_zona>, <qr>) and cleans the user-visible reply.
func ParseResponse(raw string) ParsedResponse {
	memory := ParseMemoryTags(raw)
	orders := ParseOrderTags(raw)
	zoneID := ParseZoneTag(raw)
	hasQR := HasQRTag(raw)
	clean := CleanResponse(raw)

	intent := "chat"
	switch {
	case len(orders) > 0:
		intent = "confirm_order"
	case zoneID != nil:
		intent = "assign_zone"
	case hasQR:
		intent = "request_qr"
	case len(memory) > 0:
		intent = "update_memory"
	}

	return ParsedResponse{
		CleanText:       clean,
		Intent:          intent,
		MemoryUpdates:   memory,
		OrderItems:      orders,
		AssignZoneID:    zoneID,
		RequestStaticQR: hasQR,
	}
}

// ParseMemoryTags extracts and merges JSON key-value updates inside <memoria>...</memoria> blocks.
func ParseMemoryTags(raw string) map[string]any {
	blocks := extractTagBlocks(raw, tagMemoriaOpen, tagMemoriaClose)
	if len(blocks) == 0 {
		return nil
	}

	var merged map[string]any
	for _, block := range blocks {
		var data map[string]any
		if err := json.Unmarshal([]byte(strings.TrimSpace(block)), &data); err != nil {
			continue
		}
		if len(data) == 0 {
			continue
		}
		if merged == nil {
			merged = make(map[string]any, len(data))
		}
		for k, v := range data {
			merged[k] = v
		}
	}

	return merged
}

// ParseOrderTags extracts requested order items inside <crear_pedido>...</crear_pedido> blocks.
func ParseOrderTags(raw string) []RequestedOrderItem {
	blocks := extractTagBlocks(raw, tagCrearPedidoOpen, tagCrearPedidoClose)
	if len(blocks) == 0 {
		return nil
	}

	var items []RequestedOrderItem
	for _, block := range blocks {
		trimmed := strings.TrimSpace(block)
		if trimmed == "" {
			continue
		}

		var rawSlice []rawOrderItem
		if err := json.Unmarshal([]byte(trimmed), &rawSlice); err == nil {
			for i := range rawSlice {
				converted := rawSlice[i].toRequestedOrderItem()
				if converted.SKU != "" || converted.ProductName != "" {
					items = append(items, converted)
				}
			}
			continue
		}

		// Defensive fallback if the LLM emitted a single JSON object instead of an array.
		var single rawOrderItem
		if err := json.Unmarshal([]byte(trimmed), &single); err == nil {
			converted := single.toRequestedOrderItem()
			if converted.SKU != "" || converted.ProductName != "" {
				items = append(items, converted)
			}
		}
	}

	return items
}

// ParseZoneTag extracts the integer zone ID (including -1 for store pickup) from <asignar_zona>...</asignar_zona>.
func ParseZoneTag(raw string) *int64 {
	blocks := extractTagBlocks(raw, tagAsignarZonaOpen, tagAsignarZonaClose)
	for i := len(blocks) - 1; i >= 0; i-- {
		trimmed := strings.TrimSpace(blocks[i])
		if trimmed == "" {
			continue
		}
		if id, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
			return &id
		}
	}
	return nil
}

// HasQRTag checks whether the raw completion contains a <qr> or <qr/> marker.
func HasQRTag(raw string) bool {
	return strings.Contains(raw, tagQROpen) || strings.Contains(raw, tagQRSelfClosing)
}

// CleanResponse strips all internal control tags (<memoria>, <crear_pedido>, <asignar_zona>, <qr>) from the text shown to customers.
func CleanResponse(raw string) string {
	output := raw
	output = stripTagBlocks(output, tagMemoriaOpen, tagMemoriaClose)
	output = stripTagBlocks(output, tagCrearPedidoOpen, tagCrearPedidoClose)
	output = stripTagBlocks(output, tagAsignarZonaOpen, tagAsignarZonaClose)
	output = strings.ReplaceAll(output, tagQRSelfClosing, "")
	output = strings.ReplaceAll(output, tagQROpen, "")
	output = strings.ReplaceAll(output, tagQRClose, "")

	// Normalize excessive consecutive blank lines left behind by removed multi-line tags.
	for strings.Contains(output, "\n\n\n") {
		output = strings.ReplaceAll(output, "\n\n\n", "\n\n")
	}

	return strings.TrimSpace(output)
}

func extractTagBlocks(text, openTag, closeTag string) []string {
	var results []string
	remaining := text

	for {
		start := strings.Index(remaining, openTag)
		if start == -1 {
			break
		}
		afterOpen := remaining[start+len(openTag):]
		end := strings.Index(afterOpen, closeTag)
		if end == -1 {
			break
		}
		results = append(results, afterOpen[:end])
		remaining = afterOpen[end+len(closeTag):]
	}

	return results
}

func stripTagBlocks(text, openTag, closeTag string) string {
	output := text

	for {
		start := strings.Index(output, openTag)
		if start == -1 {
			break
		}
		afterOpen := output[start+len(openTag):]
		end := strings.Index(afterOpen, closeTag)
		if end == -1 {
			// Strip unclosed trailing tag block so internal JSON/tags never leak to the customer.
			output = output[:start]
			break
		}
		output = output[:start] + afterOpen[end+len(closeTag):]
	}

	return output
}
