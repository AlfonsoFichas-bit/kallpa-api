# Kallpa API — Documentación de Endpoints

## Base URL
```
http://localhost:8080
```

## Autenticación
- **JWT Bearer**: `Authorization: Bearer <access_token>`
- **Service Token**: para comunicación interna del bot (bypass de expiración)
- Los endpoints protegidos requieren store context (`store_id` en claims).

## Errores estándar
```json
{ "message": "descripción del error" }
```

---

## Health / Ready

### `GET /health`
**Auth:** No  
**Response 200:**
```json
{ "status": "ok" }
```

### `GET /ready`
**Auth:** No  
**Response 200:**
```json
{ "status": "ready" }
```
**Response 503:** DB no disponible.

---

## Auth (`/v1/auth`)

### `POST /v1/auth/login`
**Body:**
```json
{ "email": "user@example.com", "password": "secret" }
```
**Response 200:**
```json
{ "access_token": "...", "refresh_token": "..." }
```
**Errores:** 400 (payload/validación), 401 (credenciales inválidas).

### `POST /v1/auth/refresh`
**Body:**
```json
{ "refresh_token": "..." }
```
**Response 200:**
```json
{ "access_token": "...", "refresh_token": "..." }
```
**Errores:** 400, 401 (token inválido/expirado).

---

## Chat (`/v1` protegido)

### `POST /v1/conversations/message`
**Headers:** `Authorization: Bearer <token>`  
**Body:**
```json
{
  "store_id": 1,
  "chat_id": "12345",
  "telegram_user_id": 98765,
  "user_name": "TestUser",
  "message": "Hola"
}
```
**Response 200:**
```json
{
  "reply": "¡Claro! Aquí está tu pedido.\n\n✅ ¡Pedido #15 creado con éxito!\nTotal a Pagar: 150 Bs.",
  "intent": "confirm_order",
  "order_id": 15,
  "requires_confirmation": false,
  "qr_url": "https://api.qrserver.com/v1/create-qr-code/?size=300x300&data=Kallpa"
}
```
*(Nota: `order_id` y `qr_url` se incluyen dinámicamente cuando el asistente crea/actualiza un pedido o solicita mostrar el QR de pago de la tienda).*
**Errores:** 401 (sin store context), 400 (payload/validación), 500.

---

## Customers (`/v1` protegido)

### `GET /v1/customers?status=lead`
**Query params opcionales:**
- `status` (también acepta el alias `filter_status` por compatibilidad con el panel Python): `lead` | `active` | `customer` (`customer` actúa como alias de `active`) | `all` (si se omite o es `all`, retorna todos los clientes de la tienda).

**Ordenamiento y relaciones:** Ordenados por `ltv DESC, created_at DESC` (mejores compradores primero) e incluye `telegram_identity` precargado (con `username` y `language_code` sincronizados desde el webhook de Telegram).  
**Response 200:** `[]Customer`

### `GET /v1/customers/:id`
**Response 200:** `Customer` (con `telegram_identity` precargado)  
**Errores:** 400 (id inválido), 404 (not found), 500.

### `POST /v1/customers`
**Body:**
```json
{ "telegram_id": 12345, "name": "John Doe" }
```
**Response 200:** `Customer`  
**Errores:** 400 (payload/validación), 500.

### `PATCH /v1/customers/:id`
**Body (campos opcionales para actualización parcial):**
```json
{
  "full_name": "Juan Pérez",
  "phone": "77712345",
  "email": "juan@example.com",
  "address": "Av. Arce #2140, Sopocachi"
}
```
**Response 200:** `Customer`  
**Errores:** 400 (id inválido / JSON inválido / email inválido), 404 (not found), 500.

---

## Dashboard (`/v1` protegido)

### `GET /v1/dashboard/metrics`
**Response 200:**
```json
{
  "total_income": "1250.00",
  "sales_today": "300.00",
  "pending_orders": 3,
  "low_stock_count": 2
}
```
*(Donde `sales_today` suma órdenes confirmadas con `created_at >= inicio del día UTC` y `low_stock_count` cuenta variantes de productos activos de la tienda con `stock_quantity < 5`).*  
**Errores:** 401, 500.

---

## Inventory (`/v1` protegido)

### `GET /v1/products?search=shoe&status=active`
**Query params opcionales:**
- `search`: texto de búsqueda parcial (insensible a mayúsculas y tildes) sobre `name`, `description` y `category`.
- `status`: `active` (default) | `inactive` | `all` (para paneles de administración).

**Response 200:** `[]Product`  
**Errores:** 400 (`status` inválido), 401, 500.

### `POST /v1/products`
**Body:**
```json
{
  "name": "Chompa Alpaca Premium",
  "description": "Tejido artesanal boliviano",
  "base_price": 220.0,
  "category": "Abrigos",
  "status": "active",
  "image_url": "https://cdn.kallpa.bo/products/chompa.jpg",
  "variants": [
    {
      "sku": "CHOM-ALP-M",
      "size": "M",
      "color": "Gris",
      "additional_price": 10.0,
      "stock_quantity": 8
    }
  ]
}
```
**Response 201:** `Product` (con `variants` creadas y precargadas)  
**Errores:** 400 (validación / `status` inválido / stock negativo), 401, 500.

### `GET /v1/products/:id`
**Response 200:** `Product`  
**Errores:** 400, 404, 500.

### `POST /v1/stock-movements`
**Body:**
```json
{ "variant_id": 1, "delta": -5 }
```
**Response 200:**
```json
{ "message": "stock updated successfully" }
```
**Errores:** 400, 409 (stock insuficiente), 500.

### `PATCH /v1/variants/:id/stock`
Fija el conteo exacto de inventario de una variante perteneciente a la tienda (`>= 0`, incluyendo `0` para marcar agotado).  
**Body:**
```json
{ "stock_quantity": 0 }
```
**Response 200:** `ProductVariant`  
**Errores:** 400 (id inválido / cantidad negativa o ausente), 404 (variante no existe o pertenece a otra tienda), 500.

### `GET /v1/variants/low-stock?threshold=5`
**Response 200:** `[]ProductVariant`  
**Errores:** 401, 500.

### `PATCH /v1/products/:id/toggle`
**Response 200:**
```json
{ "message": "product status toggled successfully" }
```
**Errores:** 400, 404, 500.

---

## Notifications (`/v1` protegido)

### `GET /v1/notifications?unread=true`
**Response 200:** `[]Notification`

### `PATCH /v1/notifications/:id/read`
**Response 200:**
```json
{ "message": "notification marked as read" }
```
**Errores:** 400 (id inválido), 404 (not found), 500.

---

## Sales (`/v1` protegido)

### `GET /v1/orders?status=paid`
**Query params opcionales:**
- `status`: estado de `OrderStatus` o `all` (si se omite o es `all`, retorna todos los pedidos de la tienda).

**Relaciones:** Incluye `items` y `customer` (con `customer.telegram_identity`) precargados para evitar consultas $N+1$.  
**Response 200:** `[]Order`

### `POST /v1/orders`
**Headers:** `Idempotency-Key: <key>` (opcional)  
**Body:**
```json
{
  "customer_id": 20,
  "items": [
    { "product_variant_id": 10, "quantity": 2 }
  ]
}
```
**Response 201:** `Order`  
**Errores:** 400 (payload/validación), 409 (stock insuficiente), 500.

### `GET /v1/orders/:id`
**Response 200:** `Order`  
**Errores:** 400, 404, 500.

### `PATCH /v1/orders/:id/status`
**Body:**
```json
{ "status": "paid" }
```
**Response 200:**
```json
{ "message": "status updated successfully" }
```
**Efectos secundarios al pasar a `paid`:** Incrementa atómicamente `Customer.ltv`, promueve `Customer.status` a `active`, emite una notificación `sale` en base de datos y envía alerta por Telegram a `Store.owner_telegram_id` si está configurado.  
**Errores:** 400 (id inválido / transición inválida), 500.

---

## Shipping (`/v1` protegido)

### `GET /v1/delivery-zones`
Incluye siempre la zona virtual de recojo (`id: -1`, `name: "Recojo en tienda"`, `price: "0"`, `estimated_time: "Inmediato"`).  
**Response 200:** `[]DeliveryZone`

### `POST /v1/orders/:id/shipping`
**Body:**
```json
{
  "zone_id": 1,
  "shipping_address": "Av. Arce #2140, Sopocachi"
}
```
*(El campo `shipping_address` es opcional. Si `zone_id` es `-1`, persiste `delivery_zone_id: null` y `shipping_address: "Recojo en Tienda"` salvo que se envíe una dirección explícita; si es una zona activa, persiste `delivery_zone_id`, recalcula `delivery_cost` y `total`, y toma `customer.address` como fallback si el pedido no tenía dirección).*  
**Response 200:**
```json
{ "message": "shipping assigned successfully" }
```
**Errores:** 400 (order id / payload / validación / zona no encontrada), 500.

### `POST /v1/delivery-zones`
**Body:**
```json
{
  "name": "Zona Centro",
  "price": 15.0,
  "estimated_time": "30-45 min"
}
```
*(`price >= 0`; `estimated_time` es opcional).*  
**Response 201:** `DeliveryZone`  
**Errores:** 400, 500.

### `DELETE /v1/delivery-zones/:id`
**Response 200:**
```json
{ "message": "delivery zone deleted successfully" }
```
**Errores:** 400, 404, 500.

---

## Stores (`/v1` protegido)

### `GET /v1/stores/:id`
**Response 200:** `Store`  
**Errores:** 400 (id inválido), 403 (forbidden), 404, 500.

### `PATCH /v1/stores/:id`
Actualización parcial de configuración de tienda (permitido únicamente para `superadmin` o el `store_owner` de esa tienda).  
**Body (todos los campos son opcionales):**
```json
{
  "name": "Kallpa Boutique",
  "bot_token": "123456:ABC-DEF",
  "currency": "BOB",
  "qr_image_url": "https://cdn.kallpa.bo/qr/store-1.png",
  "owner_telegram_id": 999111,
  "settings": {
    "system_prompt": "Personalización opcional del asistente"
  },
  "is_active": true
}
```
**Response 200:** `Store`  
**Errores:** 400 (id inválido / `currency` distinto de 3 letras), 403 (rol insuficiente o tienda ajena), 404, 500.

---

## Telegram Webhook (público)

### `POST /v1/webhook/telegram/:token`
**Body:** Telegram Update (JSON)  
**Comportamiento soportado:**
- `/start`: Saludo inicial del asistente.
- `/reset`: Desactiva todas las sesiones activas del cliente (`DeactivateActiveSessions`) e informa si existía sesión activa.
- Mensajes de texto: Orquesta `chat.Service.ProcessMessage`, envía la respuesta con formato Markdown (con fallback automático a texto plano si Telegram responde `400`) y, si existe `qr_url`, envía la imagen mediante `sendPhoto` (con fallback a enlace de texto).
- Fotos (comprobantes de pago): Resuelve `getFile`, confirma atómicamente el pedido abierto más reciente del cliente (`pending_payment` o `draft` -> `paid`), persiste `payment_proof_url`, actualiza `Customer.ltv` y `Customer.status = "active"`, registra notificación `sale` y alerta por Telegram al dueño (`owner_telegram_id`).

**Response 200:**
```json
{ "message": "ok" }
```
(o `"ignored"` si no se puede parsear)  
**Errores:** 400 (token vacío).

---

## Middleware / Seguridad

### `AuthMiddleware`
- Sin header → 401 `missing authorization header`
- Formato inválido → 401 `invalid authorization header format`
- Token inválido/expirado → 401 `invalid or expired token`
- Service token válido → bypass (claims de store owner)

### `RequireRole`
- Sin claims → 401 `user context not found`
- Rol no permitido → 403 `insufficient role`

---

## Modelos y Esquemas

### Customer
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 | sí | Tienda asociada |
| telegram_id | int64 \| null | no | ID de Telegram |
| phone | string \| null | no | Teléfono |
| email | string \| null | no | Email |
| full_name | string \| null | no | Nombre completo |
| address | string \| null | no | Dirección |
| ltv | decimal | sí | Lifetime value |
| status | string | sí | `lead` o `active` |
| created_at | datetime | sí | Fecha de creación |
| telegram_identity | object \| null | no | Identidad de Telegram |

### Product
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 | sí | Tienda asociada |
| name | string | sí | Nombre |
| description | string \| null | no | Descripción |
| base_price | decimal | sí | Precio base |
| category | string \| null | no | Categoría |
| status | string | sí | `active` o `inactive` |
| image_url | string \| null | no | URL de imagen |
| created_at | datetime | sí | Fecha de creación |
| updated_at | datetime | sí | Fecha de actualización |
| variants | []ProductVariant | no | Variantes |

### ProductVariant
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| product_id | int64 | sí | Producto asociado |
| sku | string \| null | no | SKU |
| size | string \| null | no | Talla |
| color | string \| null | no | Color |
| additional_price | decimal | sí | Precio adicional |
| stock_quantity | int | sí | Stock disponible |
| created_at | datetime | sí | Fecha de creación |
| product | object \| null | no | Producto asociado |

### Order
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 | sí | Tienda asociada |
| customer_id | int64 | sí | Cliente asociado |
| status | string | sí | Estado del pedido (ver enums) |
| payment_method | string \| null | no | Método de pago |
| subtotal | decimal | sí | Subtotal |
| delivery_cost | decimal | sí | Costo de envío |
| total | decimal | sí | Total |
| delivery_zone_id | int64 \| null | no | Zona de envío |
| shipping_address | string \| null | no | Dirección de envío |
| payment_proof_url | string \| null | no | URL de comprobante |
| notes | string \| null | no | Notas |
| idempotency_key | string \| null | no | Clave de idempotencia |
| created_at | datetime | sí | Fecha de creación |
| updated_at | datetime | sí | Fecha de actualización |
| items | []OrderItem | no | Líneas del pedido |
| customer | object \| null | no | Cliente asociado |

### OrderItem
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| order_id | int64 | sí | Pedido asociado |
| product_variant_id | int64 \| null | no | Variante asociada |
| product_name | string \| null | no | Nombre del producto |
| variant_name | string \| null | no | Nombre de variante |
| quantity | int | sí | Cantidad |
| unit_price | decimal | sí | Precio unitario |
| total_line | decimal | sí | Total de línea |

### DeliveryZone
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 | sí | Tienda asociada |
| name | string | sí | Nombre |
| price | decimal | sí | Precio |
| estimated_time | string \| null | no | Tiempo estimado |
| is_active | bool | sí | Activa |

### Store
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| name | string | sí | Nombre |
| slug | string | sí | Slug único |
| bot_token | string \| null | no | Token del bot |
| currency | string | sí | Moneda (default BOB) |
| qr_image_url | string \| null | no | URL de QR |
| owner_telegram_id | int64 \| null | no | Telegram del dueño |
| settings | object | sí | Configuración JSON |
| is_active | bool | sí | Activa |
| created_at | datetime | sí | Fecha de creación |
| updated_at | datetime | sí | Fecha de actualización |

### Notification
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 | sí | Tienda asociada |
| order_id | int64 \| null | no | Pedido asociado |
| type | string | sí | `sale`, `alert`, `stock_low` |
| message | string | sí | Mensaje |
| is_read | bool | sí | Leída |
| created_at | datetime | sí | Fecha de creación |

### User
| Campo | Tipo | Requerido | Descripción |
|---|---|---|---|
| id | int64 | sí | Identificador único |
| store_id | int64 \| null | no | Tienda asociada |
| name | string | sí | Nombre |
| email | string | sí | Email |
| role | string | sí | `superadmin`, `store_owner`, `sales_agent` |
| phone | string \| null | no | Teléfono |
| created_at | datetime | sí | Fecha de creación |
| updated_at | datetime | sí | Fecha de actualización |

---

## Enums y valores válidos

### OrderStatus
- `draft`
- `pending_payment`
- `paid`
- `processing`
- `shipped`
- `delivered`
- `cancelled`
- `returned`

### Transiciones válidas
- `draft` → `pending_payment`, `paid`, `cancelled`
- `pending_payment` → `paid`, `cancelled`
- `paid` → `processing`, `shipped`, `cancelled`
- `processing` → `shipped`, `cancelled`
- `shipped` → `delivered`, `returned`
- Estados terminales: `delivered`, `cancelled`, `returned` (sin transiciones)

### UserRole
- `superadmin`
- `store_owner`
- `sales_agent`

### NotificationType
- `sale`
- `alert`
- `stock_low`

### CustomerStatus
- `lead`
- `active`

### ProductStatus
- `active`
- `inactive`

### PaymentMethod
- `qr_transfer`
- `cash_on_delivery`
- `card_link`

### Chat Intent (respuestas del AI)
- `unknown`
- `add_to_cart`
- `confirm_order`
- `assign_shipping`
- `order_failed`

---

## CORS

Configuración actual del servidor:
- `AllowOrigins`: `*`
- `AllowMethods`: `GET`, `PUT`, `POST`, `PATCH`, `DELETE`, `OPTIONS`
- `AllowHeaders`: `Origin`, `Content-Type`, `Accept`, `Authorization`, `Idempotency-Key`

## Timeouts del servidor

El servidor HTTP está configurado con los siguientes timeouts para proteger contra conexiones lentas y ataques de denegación de servicio:

- **ReadTimeout**: 15s (configurable via `READ_TIMEOUT`) - Tiempo máximo para leer la request completa (headers + body).
- **WriteTimeout**: 15s (configurable via `WRITE_TIMEOUT`) - Tiempo máximo para escribir la response.
- **IdleTimeout**: 60s (configurable via `IDLE_TIMEOUT`) - Tiempo máximo para conexiones keep-alive inactivas.
- **ReadHeaderTimeout**: 10s (fijo) - Tiempo máximo para leer solo los headers.

Estos valores pueden ajustarse mediante variables de entorno:
```
READ_TIMEOUT=15s
WRITE_TIMEOUT=15s
IDLE_TIMEOUT=60s
```

## Security Headers

Todas las respuestas HTTP incluyen los siguientes headers de seguridad para proteger contra ataques comunes:

| Header | Valor | Descripción |
|---|---|---|
| `X-Frame-Options` | `DENY` | Previene clickjacking - la página no puede ser embebida en iframes |
| `X-Content-Type-Options` | `nosniff` | Previene MIME-sniffing - el navegador respeta el Content-Type declarado |
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` | HSTS - fuerza HTTPS por 1 año (solo en conexiones HTTPS) |

El header `Strict-Transport-Security` solo se agrega cuando la request llega via HTTPS (verificado por `X-Forwarded-Proto: https` o esquema HTTPS en la URL).

## Rate Limiting

Todas las respuestas incluyen headers de rate limiting:

| Header | Descripción |
|---|---|
| `X-RateLimit-Limit` | Máximo de requests por ventana |
| `X-RateLimit-Remaining` | Requests restantes en la ventana actual |
| `X-RateLimit-Reset` | Timestamp Unix de fin de ventana |
| `Retry-After` | Segundos a esperar (solo en 429) |

**Límite por defecto:** 100 requests por minuto por IP (configurable via `RATE_LIMIT_REQUESTS` y `RATE_LIMIT_WINDOW`).

**Response 429:**
```json
{ "message": "rate limit exceeded" }
```

---

## Seguridad del webhook de Telegram

- Endpoint público: `POST /v1/webhook/telegram/:token`
- Validación: el `:token` en la URL debe coincidir con el `bot_token` de un store activo.
- No se requieren headers adicionales de Telegram.
- Si el token no coincide, se responde `200` con `{ "message": "ignored" }` para evitar reintentos.

---

## Formato de fechas y horas

- Todos los campos `created_at`, `updated_at` se devuelven en formato **ISO 8601** (`YYYY-MM-DDTHH:MM:SSZ`).
- Zona horaria: **UTC**.

---

## Notas
- Todos los endpoints protegidos requieren `Authorization: Bearer <access_token>` y store context.
- Errores estándar: `{ "message": "..." }`.
- `Idempotency-Key` header soportado en creación de órdenes.