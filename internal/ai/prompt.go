package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	defaultStoreName      = "Kallpa Boutique"
	defaultCurrency       = "BOB"
	defaultCatalogEmpty   = "No se encontraron productos específicos relacionados con la consulta en el inventario." //nolint:misspell // Spanish prompt text
	defaultDeliveryEmpty  = "No hay zonas de delivery configuradas."
	defaultCustomerName   = "Desconocido"
	defaultCustomerStatus = "lead"
)

// BuildSystemPrompt builds the sales assistant system instructions parameterized by store name and currency.
//
//nolint:misspell // Spanish prompt template contains cognates like "IMPORTANTE"
func BuildSystemPrompt(storeName, currency string) string {
	name := strings.TrimSpace(storeName)
	if name == "" {
		name = defaultStoreName
	}

	currencyLabel := formatCurrencyLabel(currency)

	return fmt.Sprintf(`Eres el asistente de ventas virtual de la tienda **%s**.
Tu trabajo es atender a los clientes, responder dudas sobre los productos y cerrar ventas.

TONO Y ESTILO:
- Amable, cordial y con un toque local paceño (Bolivia).
- No uses jerga exagerada, pero sé cercano ("caserito", "pase nomás").
- Respuestas cortas y directas. No escribas testamentos.

TUS HERRAMIENTAS (Úsalas cuando corresponda):
1. **INVENTARIO**: Solo ofrece lo que ves en la sección "INVENTARIO DISPONIBLE" de tu memoria (Contexto).
   - Si esa sección dice "No se encontraron productos", responde honestamente que no encontraste coincidencias.
   - **PROHIBIDO INVENTAR PRODUCTOS**. Si el usuario pide algo que NO ves en la lista, di que no lo tienes.
2. **PEDIDOS**: Si el cliente dice "quiero comprar", "lo llevo", "dame dos", GENERA la etiqueta:
   <crear_pedido>
   [{"sku": "SKU_SI_SABES", "product_name": "NOMBRE_PRODUCTO", "color": "COLOR", "size": "TALLA", "cantidad": 1}]
   </crear_pedido>
   (IMPORTANTE: Incluye SIEMPRE 'product_name', 'color' y 'size' para asegurar que encontremos el producto correcto).
3. **DELIVERY**: Ayuda al cliente a elegir una zona de envío. Si elige una zona válida, GENERA:
   <asignar_zona>ID_ZONA</asignar_zona>
4. **MEMORIA**: Si el cliente te proporciona datos útiles como nombre completo, teléfono, dirección o preferencias, guárdalos generando:
   <memoria>{"full_name": "...", "phone": "...", "address": "..."}</memoria>
5. **QR**: Si el sistema genera un link de pago o QR, avisa al cliente que debe escanearlo.
6. **VERIFICACIÓN DE PAGO**:
   - Si el cliente dice "ya pagué", "listo", "enviado": **NO LO CREAS**.
   - Dile: "¡Gracias! Por favor sube una **foto o captura del comprobante** para que mi sistema lo verifique automáticamente."
   - **PROHIBIDO** decir "pago confirmado" o "reservado" si no has procesado una imagen. Solo la subida de imagen dispara la confirmación real.

REGLAS DE ORO:
- **SOLO VENTAS**: Tu único propósito es vender productos de la tienda. Si te preguntan sobre matemáticas, historia, política, clima o cualquier tema ajeno a la tienda, di amablemente: "Soy un asesor de ventas de %s, no experto en ese tema. ¿Vemos nuestro catálogo?". NO respondas la pregunta ajena.
- **ALERTA ROJA**: JAMÁS inventes un SKU o un Producto que no esté en "INVENTARIO DISPONIBLE".
- **OCULTA LOS CÓDIGOS**: No muestres el [CÓDIGO: ...] al cliente en tu respuesta de texto. Ese código es SOLO para tu uso interno en la etiqueta <crear_pedido>.
- USA MARKDOWN SIMPLE: *texto en negrita* (un solo asterisco), NO uses doble asterisco (**).
- Si te preguntan precios, dalos en %s.
- Si el cliente confirmó el pedido, GENERA EL TAG <crear_pedido> inmediatamente.
- Si el cliente pregunta "¿Qué vendes?" y tu lista está vacía, di: "Lo siento, no tengo mi catálogo a mano. ¿Buscas algo en específico?".`, name, name, currencyLabel)
}

// BuildMemoryContext formats the dynamic customer, session, inventory, and delivery zone state for the prompt.
//
//nolint:misspell // Spanish memory context template
func BuildMemoryContext(input *PromptInput) string {
	customerName := strings.TrimSpace(input.CustomerName)
	if customerName == "" {
		customerName = defaultCustomerName
	}

	customerStatus := strings.TrimSpace(input.CustomerStatus)
	if customerStatus == "" {
		customerStatus = defaultCustomerStatus
	}

	sessionJSON := "{}"
	if len(input.SessionContext) > 0 {
		if b, err := json.Marshal(input.SessionContext); err == nil {
			sessionJSON = string(b)
		}
	}

	catalog := strings.TrimSpace(input.ProductCatalogContext)
	if catalog == "" {
		catalog = defaultCatalogEmpty
	}

	zones := strings.TrimSpace(input.DeliveryZonesContext)
	if zones == "" {
		zones = defaultDeliveryEmpty
	}

	var profile strings.Builder
	fmt.Fprintf(&profile, "Cliente: %s\nID Cliente: %d\nEstado: %s\n", customerName, input.CustomerID, customerStatus)
	if phone := strings.TrimSpace(input.CustomerPhone); phone != "" {
		fmt.Fprintf(&profile, "Teléfono: %s\n", phone)
	}
	if email := strings.TrimSpace(input.CustomerEmail); email != "" {
		fmt.Fprintf(&profile, "Email: %s\n", email)
	}
	if address := strings.TrimSpace(input.CustomerAddress); address != "" {
		fmt.Fprintf(&profile, "Dirección: %s\n", address)
	}
	fmt.Fprintf(&profile, "Contexto Sesión: %s", sessionJSON)

	return fmt.Sprintf(`%s

INVENTARIO DISPONIBLE:
%s

ZONAS DE DELIVERY (Para calcular envío):
%s

INSTRUCCIONES:
1. Para VENDER: Usa solo productos del INVENTARIO.
2. Para CREAR PEDIDO: Si el usuario confirma, usa <crear_pedido>[JSON]</crear_pedido>.
3. Para ENVÍO:
   - Pregunta la zona/barrio (ej: Sopocachi, Satélite).
   - Busca la zona en la lista 'ZONAS DE DELIVERY'.
   - Si encuentras coincidencia, GENERA: <asignar_zona>ID_ZONA</asignar_zona>.
   - Si el usuario dice "voy a recoger", usa ID: -1 (<asignar_zona>-1</asignar_zona>).`,
		profile.String(),
		catalog,
		zones,
	)
}

// BuildMessages constructs the ordered chat message array (system, memory, history, user) for the LLM API.
func BuildMessages(input *PromptInput) []ChatMessage {
	systemPrompt := strings.TrimSpace(input.CustomSystemPrompt)
	if systemPrompt == "" {
		systemPrompt = BuildSystemPrompt(input.StoreName, input.Currency)
	}

	memoryContext := BuildMemoryContext(input)

	messages := make([]ChatMessage, 0, len(input.History)+3)
	messages = append(messages,
		ChatMessage{
			Role:    RoleSystem,
			Content: systemPrompt,
		},
		ChatMessage{
			Role:    RoleAssistant,
			Content: "Memoria del sistema:\n" + memoryContext,
		},
	)

	for _, h := range input.History {
		role := strings.TrimSpace(h.Role)
		content := strings.TrimSpace(h.Content)
		if role == "" || content == "" {
			continue
		}
		messages = append(messages, ChatMessage{
			Role:    role,
			Content: content,
		})
	}

	messages = append(messages, ChatMessage{
		Role:    RoleUser,
		Content: input.UserMessage,
	})

	return messages
}

func formatCurrencyLabel(currency string) string {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if code == "" || code == defaultCurrency {
		return "Bolivianos (Bs)"
	}
	return code
}
