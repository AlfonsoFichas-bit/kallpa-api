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
  "reply": "Hi there!",
  "intent": "greeting",
  "requires_confirmation": false
}
```
**Errores:** 401 (sin store context), 400 (payload/validación), 500.

---

## Customers (`/v1` protegido)

### `GET /v1/customers?status=lead`
**Response 200:** `[]Customer`

### `GET /v1/customers/:id`
**Response 200:** `Customer`  
**Errores:** 400 (id inválido), 404 (not found), 500.

### `POST /v1/customers`
**Body:**
```json
{ "telegram_id": 12345, "name": "John Doe" }
```
**Response 200:** `Customer`  
**Errores:** 400 (payload/validación), 500.

---

## Dashboard (`/v1` protegido)

### `GET /v1/dashboard/metrics`
**Response 200:**
```json
{ "total_income": "300.00", "pending_orders": 3 }
```
**Errores:** 401, 500.

---

## Inventory (`/v1` protegido)

### `GET /v1/products?search=shoe`
**Response 200:** `[]Product`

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
**Errores:** 400 (id inválido / transición inválida), 500.

---

## Shipping (`/v1` protegido)

### `GET /v1/delivery-zones`
**Response 200:** `[]DeliveryZone`

### `POST /v1/orders/:id/shipping`
**Body:**
```json
{ "zone_id": 1 }
```
**Response 200:**
```json
{ "message": "shipping assigned successfully" }
```
**Errores:** 400 (order id / payload / validación / zona no encontrada), 500.

### `POST /v1/delivery-zones`
**Body:**
```json
{ "name": "Zona Centro", "price": 15.0 }
```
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

---

## Telegram Webhook (público)

### `POST /v1/webhook/telegram/:token`
**Body:** Telegram Update (JSON)  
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
- `draft` → `pending_payment`, `cancelled`
- `pending_payment` → `paid`, `cancelled`
- `paid` → `processing`, `cancelled`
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
- `order_failed`

---

## CORS

Configuración actual del servidor:
- `AllowOrigins`: `*`
- `AllowMethods`: `GET`, `PUT`, `POST`, `DELETE`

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
```<|end|><|start|>write to=assistant<|channel|>analysis<|message|>Wrote file successfully: C:\Users\alfon\TGZ\kallpa-api\docs\API.md