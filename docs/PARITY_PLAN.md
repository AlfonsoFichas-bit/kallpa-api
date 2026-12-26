# Plan de Paridad Funcional 1:1 y Arquitectura API — Kallpa Go vs. Python (`KALLPA-MAIN`)

## 1. Objetivo y Filosofía de la Migración

El objetivo de este plan es llevar **`kallpa-api` (Go + Echo + GORM)** a una **paridad funcional 1:1** respecto a la versión de referencia en Python (`docs/KALLPA-MAIN`), **sin copiar las deudas técnicas del monolito original**.

Mientras que la versión en Python acoplaba vistas HTML (Jinja2), sesiones por cookie simuladas, `store_id = 1` fijo y llamadas directas a SQLAlchemy desde routers/handlers de Telegram, la versión en Go debe consolidarse como una **API RESTful multi-tenant, stateless y desacoplada**, donde tanto un futuro frontend (SPA/Mobile) como el adaptador de Telegram consuman exactamente los mismos servicios de dominio.

---

## 2. Principios de Arquitectura y Separación de Responsabilidades (SoC)

Para mantener el código limpio, testeable y alineado con Go idiomático y los linters activos en `.golangci.yml` (`noctx`, `bodyclose`, `errorlint`, `errcheck`, `gosec`, `revive`), cada capa tiene responsabilidades y prohibiciones explícitas:

```
┌───────────────────────────────────────────────────────────────────────────┐
│                        CAPA DE TRANSPORTE / ENTRADA                       │
│   REST Handlers (Echo v5: /v1/*)     │   Webhook Handler (/v1/webhook/*)  │
│   - Binding JSON + Validator v10     │   - Validación de token de ruta    │
│   - Extracción de JWT / StoreID      │   - Ack rápido HTTP 200 a Telegram │
│   - Mapeo Error Dominio -> HTTP Code │   - Delegación a telegram.Service  │
└───────────────────┬──────────────────┴──────────────────┬─────────────────┘
                    │                                     │
                    ▼                                     ▼
┌───────────────────────────────────────────────────────────────────────────┐
│                     CAPA DE APLICACIÓN (CASOS DE USO)                     │
│  auth │ inventory │ customers │ sales │ shipping │ chat │ notifications   │
│  - Orquesta reglas de negocio y flujos multi-paso                         │
│  - Define interfaces pequeñas orientadas al consumidor (Consumer-Driven)  │
│  - CERO conocimiento de Echo, códigos HTTP, SQL crudo o tags de GORM      │
└─────────┬───────────────────────────────────────────────┬─────────────────┘
          │                                               │
          ▼                                               ▼
┌─────────────────────────────────────┐ ┌───────────────────────────────────┐
│          CAPA DE DOMINIO            │ │    ADAPTADORES / INFRAESTRUCTURA  │
│  internal/domain/*                  │ │  - Repositorios GORM (*_sqlite.go)│
│  - Entidades, Value Objects y Enums │ │  - Cliente LLM (DeepSeek/OpenAI)  │
│  - Máquina de estados de Order      │ │  - Cliente HTTP Telegram Bot API  │
│  - Errores centinela de dominio     │ │  - Timeouts, Context y Tx DB      │
└─────────────────────────────────────┘ └───────────────────────────────────┘
```

### Reglas de Oro por Capa

1. **Handlers (`internal/<modulo>/handler.go`)**
   * **Qué hacen:** Deserializan DTOs de entrada (`*Request`), validan formato con `validator/v10`, extraen `claims.StoreID` del contexto JWT y serializan DTOs/respuestas JSON.
   * **Qué NO hacen:** Nunca contienen `if` de negocio, nunca construyen queries ni aceptan `store_id` del body/query para operaciones mutables (el `store_id` siempre proviene del token autenticado para evitar *Insecure Direct Object Reference / Cross-Tenant Impersonation*).
   * **Mapeo de errores centralizado:** Los servicios devuelven errores de dominio tipados (`ErrNotFound`, `ErrInsufficientStock`, `ErrInvalidStatusTransition`, `ErrValidation`) y el handler los traduce con `errors.Is(...)` a `404`, `409`, `422`/`400`.

2. **Servicios (`internal/<modulo>/service.go`)**
   * **Interfaces en el consumidor:** En Go, las interfaces pertenecen al paquete que las usa (o definen contratos mínimos entre módulos) para evitar ciclos de importación (p. ej. `chat` necesita un lector de catálogo/zonas y creador de órdenes; `sales` necesita emitir alertas a través de una interfaz `SaleNotifier` sin importar `telegram`).
   * **Propagación obligatoria de `context.Context`:** Todo método público recibe `ctx context.Context` como primer parámetro para respetar cancelaciones, timeouts del servidor HTTP y trazabilidad.

3. **Dominio (`internal/domain/*.go`)**
   * **Modelo rico en invariantes:** Las reglas puras como transiciones válidas de una orden (`Order.CanTransitionTo(next)`), cálculo de totales (`Subtotal + DeliveryCost`) o formateo de nombre de variante viven en métodos del dominio, fáciles de probar sin mocks ni base de datos.

4. **Repositorios y Clientes Externos (`repository_*.go`, `internal/ai`, `internal/telegram`)**
   * **Transaccionalidad atómica:** Operaciones que tocan múltiples tablas (ej. deducir stock + crear orden, o confirmar pago + actualizar `Customer.LTV` + cambiar estado del cliente a `active`) deben ejecutarse dentro de una única transacción.
   * **Resiliencia HTTP:** Todo cliente externo (`ai`, `telegram`) debe usar un `*http.Client` con `Timeout` explícito (ej. `10s–20s`), `http.NewRequestWithContext(ctx, ...)` y `defer resp.Body.Close()`.

---

## 3. Mejores Decisiones para el Diseño de la API

Al llevar las capacidades de Python a una API profesional en Go, se adoptan las siguientes decisiones de diseño:

### 3.1. Estructuración de Acciones del LLM: Tool Calling vs. Parser Aislado de Etiquetas
* **Problema en Python:** `chat_service.py` hace `split("<crear_pedido>")` directamente en medio del servicio de negocio, mezclando parsing de texto frágil con consultas SQL.
* **Decisión en Go:** Encapsular toda la interpretación de salida del LLM detrás de la interfaz `ai.Provider`.
  * El contrato `ai.ProcessResult` devolverá **datos estructurados tipados** en Go (`CleanReply string`, `MemoryUpdates map[string]any`, `OrderItems []OrderItemIntent`, `AssignZoneID *int64`, `RequestQR bool`, además de métricas de tokens y modelo).
  * Internamente, el adaptador `ai.DeepSeekProvider` puede utilizar **Function/Tool Calling nativo** (compatible con la API de OpenAI/DeepSeek) o el **parser determinista de etiquetas** (`<memoria>`, `<crear_pedido>`, `<asignar_zona>`, `<qr>`) en `internal/ai/parser.go` para mantener compatibilidad exacta con el `SYSTEM_PROMPT` probado en Bolivia.
  * **Beneficio:** `chat.Service` solo trabaja con structs limpios en Go, nunca con expresiones regulares ni XML incrustado.

### 3.2. Máquina de Estados de Pedidos y Confirmación de Pago
* **Problema actual:** En Python un pedido pasa de `draft` → `paid` sin validación. En Go existe una máquina de estados estricta (`draft` → `pending_payment` → `paid`), pero `CreateOrder` deja la orden en `draft` y `telegram.handlePhoto` busca órdenes en `pending_payment`, dejando el flujo roto.
* **Decisión en Go:**
  1. Mantener la máquina de estados estricta (protege contra cobros dobles o cancelaciones de pedidos ya entregados).
  2. Cuando un pedido es confirmado desde el chat conversacional (o cuando se emite el QR de pago al cliente), transicionarlo automáticamente a `pending_payment` (o crearlo directamente en `pending_payment` cuando nace de una confirmación de compra con QR).
  3. Crear un caso de uso explícito `sales.ConfirmPaymentProof(ctx, storeID, customerID, proofURL)` que:
     * Busque la orden más reciente del cliente en `pending_payment` (con fallback controlado a `draft` si aún no eligió envío).
     * Guarde `payment_proof_url` y transicione a `paid`.
     * Incremente `customer.LTV` con el total pagado y promueva `customer.Status` de `lead` a `active` (en Python `ltv` y `status` existían en BD pero nunca se actualizaban al pagar).
     * Dispare la notificación interna y la alerta al dueño.

### 3.3. Movimientos de Stock: Delta Transaccional vs. Sobrescritura Absoluta
* **Problema en Python:** `/inventory/update-stock` hacía `variant.stock_quantity = new_stock`, lo que provoca *lost updates* (condiciones de carrera) si un cliente compra por Telegram al mismo instante en que el administrador edita el inventario.
* **Decisión en Go:** Mantener `POST /v1/stock-movements` basado en **`delta`** atómico (`stock_quantity = stock_quantity + ?` con guarda `stock_quantity + ? >= 0`) como estándar de la API. Si un frontend administrativo requiere fijar un conteo físico absoluto, puede calcular el delta o enviarse mediante un endpoint explícito de conciliación `PUT /v1/variants/:id/stock` que internamente registre la diferencia de forma atómica.

### 3.4. Visibilidad de Productos Activos vs. Inactivos en REST
* **Problema actual:** `GET /v1/products` filtra fijo `status = 'active'`. Cuando el dueño desactiva un producto con `PATCH /v1/products/:id/toggle`, desaparece del listado y no puede volver a activarlo desde un panel consumidor de la API.
* **Decisión en Go:** Soportar el query param `?status=active|inactive|all` en `GET /v1/products` (manteniendo `active` por defecto para no romper clientes actuales ni exponer productos dados de baja al buscador del bot, y permitiendo `?status=all` para el panel de administración).

### 3.5. Consistencia HTTP, CORS y Contratos de Respuesta
* **CORS `PATCH`:** El router actual expone endpoints `PATCH` (`/v1/orders/:id/status`, `/v1/products/:id/toggle`, `/v1/notifications/:id/read`), pero `CORSConfig.AllowMethods` solo incluye `GET, PUT, POST, DELETE`. Debe agregarse `http.MethodPatch` y `AllowHeaders` (`Authorization`, `Content-Type`, `Idempotency-Key`).
* **Retrocompatibilidad en JSON:** Al enriquecer respuestas (como `GET /v1/dashboard/metrics`), agregar campos nuevos (`sales_today`, `low_stock_count`) sin eliminar los existentes (`total_income`, `pending_orders`) para no romper tests ni consumidores actuales.

---

## 4. Plan de Implementación Detallado por Fases

### Fase 1 — Proveedor LLM Real y Parser de Intenciones (`internal/config`, `internal/ai`)

**Objetivo:** Reemplazar `DummyProvider` en producción por un proveedor compatible con la API de OpenAI/DeepSeek, manteniendo `DummyProvider` para tests deterministas o entornos sin API Key.

1. **Configuración (`internal/config/config.go`):**
   * Añadir variables de entorno con defaults seguros:
     * `AI_PROVIDER` (`deepseek` | `dummy`, default `dummy` si `AI_API_KEY` está vacío).
     * `AI_API_KEY` (compatible con `DEEPSEEK_API_KEY`).
     * `AI_BASE_URL` (default `https://api.deepseek.com/v1`).
     * `AI_MODEL` (default `deepseek-chat`).
     * `AI_TIMEOUT` (default `25s`, asegurando que `WRITE_TIMEOUT` del servidor HTTP sea mayor si el webhook o `/v1/conversations/message` es síncrono).
2. **Contrato enriquecido en `internal/ai/provider.go`:**
   * Definir `ChatMessage { Role, Content string }` para pasar historial real.
   * Definir `PromptInput` con: datos del cliente (`ID`, `FullName`, `Status`), `SessionContext` JSON, `ProductCatalogContext string`, `DeliveryZonesContext string`, `History []ChatMessage`, `UserMessage string` y configuración opcional de tienda (`StoreName`, `Currency`, `CustomSystemPrompt` desde `Store.Settings`).
   * Ampliar `ProcessResult`:
     * `Reply string` (respuesta ya limpia de tags internos para mostrar al usuario).
     * `RawResponse string` (respuesta cruda para auditoría en `ai_logs`).
     * `MemoryUpdates map[string]any` (extraído de `<memoria>`).
     * `OrderItems []RequestedOrderItem` (`SKU`, `ProductName`, `Color`, `Size`, `Quantity`, extraído de `<crear_pedido>`).
     * `AssignZoneID *int64` (extraído de `<asignar_zona>`).
     * `RequestStaticQR bool` (extraído de `<qr>`).
     * `InputTokens`, `OutputTokens`, `ModelUsed`.
3. **Implementación HTTP y Parser (`internal/ai/deepseek.go`, `internal/ai/parser.go`, `internal/ai/prompt.go`):**
   * Portar el `SYSTEM_PROMPT` y la plantilla de memoria de `docs/KALLPA-MAIN/src/core/config.py` y `llm_service.py`, parametrizando el nombre de la tienda y moneda (`Store.Name`, `Store.Currency`) en lugar de dejar fijo `"Kallpa Boutique"` cuando la tienda sea otra.
   * Implementar `ParseTags` y `CleanResponse` de forma segura (soportando múltiples ocurrencias, JSON malformado sin `panic` y tags sin cerrar).
   * Usar `net/http` estándar con `http.NewRequestWithContext` contra `/chat/completions` (evita dependencias pesadas innecesarias y facilita testear con `httptest.NewServer`).

---

### Fase 2 — Búsqueda Inteligente de Catálogo y Anti-Alucinación (`internal/inventory`)

**Objetivo:** Igualar la inteligencia de `ProductService` en Python (`search_products_by_text`, `format_products_for_llm` y `find_best_match_variant`).

1. **Búsqueda NLP para Chat (`SearchProductsForAssistant`):**
   * Normalización de texto: minúsculas, eliminación de signos de puntuación conservando caracteres acentuados y `ñ`.
   * Detección de `broadMatchKeywords` (`catalogo`, `catálogo`, `lista`, `productos`, `vendes`, `tienes`, `stock`, `precio`, `precios`, `comprar`, `disponible`, `ver`, `mostrame`, `muéstrame`, `muestrame`, `quiero`, `busco`, `necesito`, `quisiera`).
   * Si solo hay intención amplia sin términos específicos (`len > 3`), devolver top 10 productos activos de la tienda con sus variantes precargadas.
   * Si hay términos específicos, expandir variaciones singulares (`-s`, `-es`) y sinónimos comunes configurables (`poleras`/`camisas` → `camiseta`, `pols` → `polo`) y ejecutar `LEFT JOIN product_variants` buscando en `products.name`, `products.description`, `products.category`, `product_variants.color` y `product_variants.sku`, deduplicando por `Product.ID`.
2. **Resolución Anti-Alucinación (`FindBestMatchVariant`):**
   * Agregar método en repositorio/servicio que reciba `(ctx, storeID, productName, color, size)` y:
     * Busque primero por SKU exacto perteneciente al `store_id`.
     * Si el LLM inventó el SKU o vino vacío pero envió `product_name`, busque el producto de esa tienda por `name`/`description` (`LIKE`), filtre variantes por `size` (ignorando `"única"`) y `color` (ignorando `"único"`), y priorice variantes con mayor `stock_quantity DESC`.
3. **Filtro de estado en API REST (`GET /v1/products`):**
   * Extender `ProductSearchQuery` con `Status string` (`active` por defecto; si `status=inactive` filtra inactivos; si `status=all` devuelve ambos).

---

### Fase 3 — Orquestación Completa de Conversaciones (`internal/chat`)

**Objetivo:** Portar toda la lógica conversacional de `chat_service.py` manteniendo responsabilidades separadas.

1. **Historial de Conversación (`internal/chat/repository.go`):**
   * Añadir `ListRecentLogs(ctx, sessionID int64, limit int) ([]domain.AiLog, error)` que recupere los últimos 6 registros de `ai_logs` de la sesión activa y los ordene cronológicamente (del más antiguo al más reciente).
   * Añadir `DeactivateActiveSessions(ctx, storeID, customerID int64) error` para soportar `/reset` limpiamente en una sola query.
2. **Formateadores de Contexto (`internal/chat/formatter.go`):**
   * Formatear productos y variantes con `[CÓDIGO: SKU] | Talla | Color | Precio Total (Base + Adicional) | Stock / AGOTADO`.
   * Formatear zonas activas de `shipping.ListStoreZones` (que ya incluye `ID: -1 | Recojo en tienda`).
3. **Flujo Completo en `chat.Service.ProcessMessage`:**
   * **Paso 1:** `UpsertCustomerFromTelegram`.
   * **Paso 2:** Obtener o crear `ChatSession` activa con `CurrentFlow = "GENERAL"`.
   * **Paso 3:** Cargar historial (últimos 6 turnos), productos relevantes (`inventorySvc`) y zonas disponibles (`shippingSvc`), además de datos de `Store` (`QRImageURL`, `Name`, `Currency`).
   * **Paso 4:** Invocar `aiProvider.ProcessMessage`.
   * **Paso 5 (`<memoria>`):** Si `MemoryUpdates` trae claves conocidas del cliente (`phone`, `email`, `full_name`, `address`), actualizar el `Customer` mediante `customerSvc.UpdateProfile`; el resto de claves se fusionan en `session.ContextData`.
   * **Paso 6 (`<crear_pedido>`):** Si `OrderItems` no está vacío:
     * Resolver cada ítem a su `ProductVariantID` real mediante SKU o `FindBestMatchVariant` (validando pertenencia al `storeID`).
     * Crear la orden real con `salesSvc.CreateOrder` y pasarla a `pending_payment`.
     * Adjuntar al `Reply` el resumen del pedido (`Pedido #<id>`, `Total a Pagar`) y poblar `res.OrderID` y `res.QRURL` con `store.QRImageURL` (si la tienda no tiene QR configurado, indicar solicitarlo al vendedor).
     * Si falla por `inventory.ErrInsufficientStock` o variante inexistente, informar al usuario en lenguaje natural sin abortar toda la respuesta HTTP con `500`.
   * **Paso 7 (`<asignar_zona>`):** Si `AssignZoneID != nil`:
     * Buscar la última orden abierta del cliente (`draft` o `pending_payment`) y llamar a `shippingSvc.AssignZoneToOrder`, anexando el nuevo total con envío al `Reply`.
   * **Paso 8:** Guardar `ChatSession` actualizada y registrar `AiLog` con `RawResponse`, tokens consumidos y modelo real.

---

### Fase 4 — Paridad en Telegram, Comprobantes de Pago y Alertas al Dueño (`internal/telegram`, `internal/sales`, `internal/notifications`)

**Objetivo:** Completar el ciclo de venta end-to-end por Telegram tal como funciona en Python, pero multi-tienda.

1. **Cliente Telegram con Envío de Imágenes y Formato (`internal/telegram/client.go`):**
   * Añadir `SendPhoto(ctx context.Context, botToken string, chatID int64, photoURL string, caption string) error` (`/bot<token>/sendPhoto`).
   * Soportar `parse_mode: "Markdown"` opcional en `SendMessage` con *fallback* automático a texto plano si Telegram devuelve error `400` por Markdown mal escapado del LLM (exactamente igual que el `try/except` de `bot.py`).
   * Configurar timeout explícito en `http.Client` (`15s`).
2. **Confirmación de Comprobante y Eventos de Venta (`internal/sales` + `internal/notifications`):**
   * Definir en `sales` la interfaz opcional `SaleAlertPublisher` (o coordinarlo en un caso de uso de confirmación de pago) para que al confirmar el pago de una orden:
     1. Se actualice `order.PaymentProofURL = &fileURL` y `order.Status = domain.OrderStatusPaid`.
     2. Se incremente `customer.LTV = customer.LTV.Add(order.Total)` y `customer.Status = "active"`.
     3. Se cree la notificación en BD (`notifications.EmitNotification` con `domain.NotificationTypeSale`: `"Nueva Venta #<id>: <cliente> pagó <total> <moneda>"`).
     4. Si `store.OwnerTelegramID != nil`, se envíe la alerta de venta confirmada al Telegram del dueño usando el `bot_token` de esa tienda.
3. **Ajustes en `telegram.Service`:**
   * En flujo de texto: si `res.QRURL != nil && *res.QRURL != ""`, enviar primero el texto limpio y luego la imagen del QR con `client.SendPhoto` (con fallback a mensaje de texto con el enlace si falla la carga de la imagen).
   * En `/reset`: usar `DeactivateActiveSessions` y responder con mensaje claro indicando si había sesión activa o no.
   * En `handlePhoto`: invocar el nuevo caso de uso `ConfirmPaymentProof` para que encuentre pedidos tanto en `pending_payment` como en `draft`, guarde la URL del comprobante y dispare las alertas.

---

### Fase 5 — Paridad en Endpoints REST (Shipping, Dashboard, Customers, Orders y Hardening)

**Objetivo:** Alinear los detalles restantes detectados en la auditoría entre `docs/KALLPA-MAIN` y los endpoints `/v1/*`.

1. **Envíos (`internal/shipping` y `internal/sales`):**
   * Actualizar `CreateZoneRequest` y `ShippingService.CreateZone` para aceptar `estimated_time *string` opcional (`"30-45 min"`, etc.), tal como lo permite Python.
   * Actualizar la asignación de zona a pedido para persistir también `order.DeliveryZoneID` (`nil` cuando `zoneID == -1`) y `order.ShippingAddress` (`"Recojo en Tienda"` cuando `zoneID == -1`, o dirección enviada opcionalmente en `AssignZoneRequest`).
   * En la zona virtual `ID: -1`, incluir `EstimatedTime: ptr("Inmediato")`.
2. **Dashboard (`internal/dashboard`):**
   * Ampliar `MetricsResponse` en `GET /v1/dashboard/metrics` manteniendo retrocompatibilidad:
     ```json
     {
       "total_income": "1250.00",
       "sales_today": "300.00",
       "pending_orders": 3,
       "low_stock_count": 2
     }
     ```
   * `sales_today`: suma de `total` de órdenes pagadas/procesadas/enviadas/entregadas con `created_at >= inicio del día UTC`.
   * `low_stock_count`: conteo de variantes de productos de la tienda con `stock_quantity < 5`.
3. **Clientes (`internal/customers`):**
   * En `ListByStore`, agregar `Preload("TelegramIdentity")` y `Order("ltv DESC, created_at DESC")` (paridad con `customers.py`: mejores compradores primero).
   * Añadir método `UpdateProfile` para persistir datos capturados por `<memoria>` o desde un endpoint `PATCH /v1/customers/:id`.
4. **Órdenes (`internal/sales`):**
   * En `ListOrders`, incluir `Preload("Items")` y `Preload("Customer.TelegramIdentity")` para que el listado de pedidos tenga toda la información necesaria sin requerir $N+1$ requests desde el cliente.
5. **Router y CORS (`internal/platform/http/router.go`):**
   * Añadir `http.MethodPatch` y `http.MethodOptions` a `CORSConfig.AllowMethods`.
   * Configurar `AllowHeaders` explícitos (`Origin`, `Content-Type`, `Accept`, `Authorization`, `Idempotency-Key`).
   * Actualizar `docs/API.md` reflejando los nuevos campos y parámetros.

---

### Fase 6 — Estrategia de Testing y Validación Continua

Respetando estrictamente la convención obligatoria del repositorio (`AGENTS.md`):

> **Regla de Oro de Testing:** Ningún archivo `*_test.go` debe ubicarse dentro de `internal/` o `cmd/`. Todos los tests viven exclusivamente bajo `tests/` replicando la jerarquía de componentes y reutilizando los `Mock*Repository` existentes.

1. **`tests/ai/`:**
   * Tests unitarios de `ParseTags` y `CleanResponse` (casos con `<memoria>`, `<crear_pedido>`, `<asignar_zona>`, `<qr>`, texto mixto y JSON inválido).
   * Tests del cliente `DeepSeekProvider` usando `httptest.NewServer` (respuesta exitosa, timeout de contexto, error `500`/`429` del proveedor).
2. **`tests/inventory/` y `tests/services/inventory_test.go`:**
   * Tests de `SearchProductsForAssistant` (intención amplia `"qué vendes"`, plurales `"poleras"` / `"jeans"`, búsqueda por color/SKU de variante) y `FindBestMatchVariant` (fallback cuando el SKU fue alucinado por el LLM).
   * Tests de listado filtrando por `status=active`, `status=inactive` y `status=all`.
3. **`tests/services/chat_test.go` y `tests/handlers/chat_test.go`:**
   * Flujo con historial de 6 mensajes, actualización de `<memoria>`, creación real de pedido resolviendo variante y retorno de `QRURL` de la tienda, y asignación de zona `<asignar_zona>`.
4. **`tests/telegram/` y `tests/services/telegram_test.go`:**
   * Tests de `SendPhoto` y fallback de Markdown en `telegram_client_test.go`.
   * Tests de recepción de comprobante fotográfico (`draft` / `pending_payment` → `paid`), guardado de `PaymentProofURL`, creación de notificación y envío de alerta al `OwnerTelegramID`.
5. **`tests/integration/`:**
   * Test end-to-end del viaje completo de un cliente: `/start` → consulta catálogo → pide producto (`<crear_pedido>`) → elige zona (`<asignar_zona>`) → envía foto de comprobante → pedido queda `paid`, `Customer.LTV` sube, se genera `Notification` y el dueño recibe alerta.
6. **Comandos de Verificación Obligatorios antes de cerrar cada fase:**
   ```bash
   go test -race ./...
   go vet ./...
   golangci-lint run
   ```

---

## 5. Matriz Resumen de Paridad (Checklist de Seguimiento)

| Módulo / Capacidad | Estado Inicial en Go | Meta 1:1 Implementada | Fase | Estado |
|---|---|---|---|---|
| Esquema BD (12 tablas) + Multi-tenancy JWT | Implementado | Mantenido + actualización atómica de `LTV` y `Customer.Status` | Base / F4 | ✅ Completado |
| Conexión real a DeepSeek / OpenAI | `DummyProvider` | `DeepSeekProvider` + fallback seguro a `DummyProvider` | Fase 1 | ✅ Completado |
| `SYSTEM_PROMPT` + Tags (`<memoria>`, `<crear_pedido>`, `<asignar_zona>`, `<qr>`) | No implementado | Prompt builder y parser aislado en `internal/ai` | Fase 1 | ✅ Completado |
| Búsqueda NLP de catálogo (intención amplia, plurales, sinónimos, SKU/color) | Solo `LIKE` simple | `SearchProductsForAssistant` en `internal/inventory` | Fase 2 | ✅ Completado |
| Resolución anti-alucinación de SKU por atributos | No implementado | `FindBestMatchVariant` con fallback determinístico | Fase 2 | ✅ Completado |
| Listado de productos inactivos para panel admin | Ocultos (`status='active'`) | `?status=active\|inactive\|all` en `GET /v1/products` | Fase 2 | ✅ Completado |
| Historial de últimos 6 mensajes (`AiLog`) en prompt | No implementado | `ListRecentLogs` en orden cronológico | Fase 3 | ✅ Completado |
| Creación real de orden desde chat + QR de la tienda | Hardcodeado (`variantID=1`) | Ítems dinámicos + `Store.QRImageURL` | Fase 3 | ✅ Completado |
| Envío de foto QR en Telegram (`sendPhoto`) + fallback Markdown | Solo `sendMessage` texto | `SendPhoto` + retry automático sin Markdown ante HTTP 400 | Fase 4 | ✅ Completado |
| Verificación de comprobante por foto (`PaymentProofURL` + paso a `paid`) | Desfasado (`draft` vs `pending_payment`) | `ConfirmPaymentProof` unificado y transaccional | Fase 4 | ✅ Completado |
| Notificación en BD + Alerta Telegram al dueño (`OwnerTelegramID`) | No se invocaba | `SaleAlertDispatcher` automático al confirmar pago | Fase 4 | ✅ Completado |
| Persistencia de `delivery_zone_id`, `shipping_address` y `estimated_time` | Parcial (solo recalculaba costo) | Persistencia completa en orden y zona (`ApplyOrderShipping`) | Fase 5 | ✅ Completado |
| Métricas `sales_today` y `low_stock_count` en Dashboard | Solo `total_income` histórico | Respuesta enriquecida retrocompatible | Fase 5 | ✅ Completado |
| Orden `ltv DESC` en clientes, `PATCH /v1/customers/:id`, `Preload("Items")` y CORS | Pendiente | Ajustado en repositorios, handlers y `router.go` | Fase 5 | ✅ Completado |
| Suite de tests unitarios e integración end-to-end bajo `tests/` | Solo alcance base | Cobertura completa Fases 1–6 (`customer_journey_test.go`) | Fase 6 | ✅ Completado |
| Auditoría exhaustiva `KALLPA-MAIN` (preservación de `FullName` de `<memoria>`, sync `@username`, `?filter_status=customer`, `paid -> shipped`, `POST /v1/products`, `PATCH /v1/variants/:id/stock`, `PATCH /v1/stores/:id`) | Gaps sutiles de UI/admin | Paridad 100% cubierta en dominio, REST y tests | Post-F6 | ✅ Completado |
