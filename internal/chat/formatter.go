package chat

import (
	"fmt"
	"strings"

	"kallpa-api/internal/ai"
	"kallpa-api/internal/domain"
	"kallpa-api/internal/inventory"
)

const (
	// DefaultHistoryLimit is the maximum number of past interaction turns injected into the LLM prompt.
	DefaultHistoryLimit = 6
	// DefaultChatFlow is the initial conversational flow assigned to newly created chat sessions.
	DefaultChatFlow = "GENERAL"

	emptyDeliveryZonesMessage = "No hay zonas de delivery configuradas."
)

// FormatCatalogForLLM formats active store products and variants into the structured text block expected by the sales LLM.
func FormatCatalogForLLM(products []domain.Product) string {
	return inventory.FormatProductsForLLM(products)
}

// FormatDeliveryZonesForLLM formats available delivery zones (including virtual pickup ID -1) for LLM zone selection.
func FormatDeliveryZonesForLLM(zones []domain.DeliveryZone) string {
	if len(zones) == 0 {
		return emptyDeliveryZonesMessage
	}

	lines := make([]string, 0, len(zones))
	for _, z := range zones {
		estTime := "N/A"
		if z.EstimatedTime != nil && strings.TrimSpace(*z.EstimatedTime) != "" {
			estTime = strings.TrimSpace(*z.EstimatedTime)
		} else if z.ID == -1 {
			estTime = "Inmediato"
		}

		lines = append(lines, fmt.Sprintf(
			"ID: %d | Zona: %s | Costo: %s Bs. | Tiempo: %s",
			z.ID,
			z.Name,
			z.Price.String(),
			estTime,
		))
	}

	return strings.Join(lines, "\n")
}

// BuildChatHistoryFromLogs converts chronological AI logs into user/assistant messages with internal tags stripped.
func BuildChatHistoryFromLogs(logs []domain.AiLog) []ai.ChatMessage {
	if len(logs) == 0 {
		return nil
	}

	history := make([]ai.ChatMessage, 0, len(logs)*2)
	for _, entry := range logs {
		if entry.UserMessage != nil {
			if userMsg := strings.TrimSpace(*entry.UserMessage); userMsg != "" {
				history = append(history, ai.ChatMessage{
					Role:    ai.RoleUser,
					Content: userMsg,
				})
			}
		}

		if entry.AiResponse != nil {
			if rawAI := strings.TrimSpace(*entry.AiResponse); rawAI != "" {
				cleanAI := ai.CleanResponse(rawAI)
				if cleanAI == "" {
					cleanAI = rawAI
				}
				history = append(history, ai.ChatMessage{
					Role:    ai.RoleAssistant,
					Content: cleanAI,
				})
			}
		}
	}

	return history
}
