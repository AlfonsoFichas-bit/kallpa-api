# Kallpa API — Documentación de Endpoints y Contratos para Frontend

## Base URL
```
http://localhost:8080
```

---

## Convenciones Críticas para Integración Frontend (TypeScript / JS)

Antes de implementar clientes HTTP o interfaces TypeScript, ten en cuenta estas reglas verificadas en el código fuente:

1. **Decimales (`shopspring/decimal`)**:
   - **En Responses (JSON saliente)**: Todos los campos monetarios (`ltv`, `base_price`, `additional_price`, `subtotal`, `delivery_cost`, `total`, `unit_price`, `total_line`, `price`, `total_income`, `sales_today`) se serializan **siempre como `string`** (ej. `"220"`, `"180.5"`, `"1250.00"`, `"0"`). En TypeScript tipifícalos como `string` y conviértelos con `Number(valor)` o `Decimal.js` antes de operar o llamar `.toFixed()`.
   - **En Requests (JSON entrante)**: Los campos decimales (`base_price`, `additional_price`, `price`) aceptan **tanto `number` (`220.5`) como `string` numérico (`"220.50"`)**.
2. **Campos `omitempty` (`undefined`) vs Campos Anulables (`null`)**:
   - **Arrays de listado**: Todos los endpoints que devuelven colecciones (`[]Customer`, `[]Product`, `[]ProductVariant`, `[]Order`, `[]DeliveryZone`, `[]Notification`) retornan **siempre `[]`** cuando no hay resultados (nunca `null`).
   - **Campos anulables (`T | null`)**: Los punteros sin `omitempty` (ej. `phone`, `email`, `description`, `category`, `image_url`, `delivery_zone_id`, `qr_image_url`, etc.) siempre están presentes en el JSON con su valor o `null`.
   - **Campos omitibles (`T | undefined`)**: Los campos marcados con `omitempty` **no aparecen en el JSON** cuando están vacíos o no aplican:
     - `Customer.telegram_identity` (omitido si el cliente no tiene identidad de Telegram vinculada)
     - `Product.variants` (precargado en `GET /v1/products`, `POST /v1/products`, `GET /v1/products/:id`; omitido si la lista está vacía)
     - `ProductVariant.product` (precargado en `GET /v1/variants/low-stock`; omitido en otros endpoints)
     - `Order.items` y `Order.customer` (precargados en `GET /v1/orders` y `GET /v1/orders/:id`; en `POST /v1/orders` viene `items`, pero `customer` se omite)
     - `StoreResponse.bot_token_preview` (omitido si `!has_bot_token` o si el usuario tiene rol `sales_agent`)
     - `MessageResponse.order_id` y `MessageResponse.qr_url` (omitidos cuando el turno de chat no involucra pedido o QR)
3. **Identidad del Usuario Autenticado (Sin endpoint `/v1/auth/me`)**:
   - No existe un endpoint `GET /v1/auth/me`. El frontend obtiene `user_id`, `store_id` y `role` decodificando en cliente (base64url) el payload del `access_token` JWT (ver estructura exacta abajo).
4. **Fechas y Horas**:
   - Todos los campos `created_at` y `updated_at` se serializan en **RFC 3339 / ISO 8601 UTC** (ej. `"2026-05-10T14:32:05Z"`).

---

## Autenticación, JWT y Contexto Multi-Tenant

### 1. Métodos de Autenticación
- **JWT Bearer (`HS256`)**: `Authorization: Bearer <access_token>`
  - **`access_token`**: vigencia de **15 minutos** (`type: "access"`). Es el único token aceptado en el header `Authorization` (enviar un `refresh_token` produce `401 {"message": "invalid or expired token"}`).
  - **`refresh_token`**: vigencia de **7 días** (`type: "refresh"`). Se canjea en `POST /v1/auth/refresh`, el cual **rota ambos tokens** devolviendo un nuevo `access_token` y un nuevo `refresh_token`.
- **Service Token (uso interno bot/servicios)**: `Authorization: Bearer <SERVICE_TOKEN>` (comparación en tiempo constante; resuelve tienda vía `X-Store-ID` o `?store_id=`, con fallback a `store_id = 1` y rol efectivo `store_owner` si se omite).

### 2. Payload del JWT (`CustomClaims`)
Al decodificar la segunda parte (`header.payload.signature`) del `access_token`, el frontend recibe:

```json
{
  "user_id": 1,
  "store_id": 1,
  "role": "store_owner",
  "type": "access",
  "sub": "1",
  "iat": 1760000000,
  "nbf": 1760000000,
  "exp": 1760000900
}
```
- Para usuarios `store_owner` y `sales_agent`: `store_id` es un `number` entero positivo (`int64`).
- Para usuarios `superadmin`: `store_id` es `null`.

### 3. Resolución Multi-Tenant (`ResolveStoreID`)
Todos los endpoints protegidos bajo `/v1/*` (**excepto** `GET /v1/stores/:id` y `PATCH /v1/stores/:id`, que usan directamente el `:id` de la URL) resuelven la tienda activa siguiendo estas reglas:
- **Precedencia de selector explícito**: El header `X-Store-ID: <id>` tiene prioridad sobre el query param `?store_id=<id>`. Si se envía cualquiera de los dos, debe ser un entero positivo (`> 0`), de lo contrario responde `400 {"message": "invalid store id"}`.
- **Usuarios de tienda (`store_owner`, `sales_agent`)**:
  - No necesitan enviar `X-Store-ID` ni `?store_id=`; la API usa automáticamente el `store_id` de su JWT.
  - Si envían `X-Store-ID` o `?store_id=` con el ID de **otra** tienda distinta a la suya, la API rechaza la petición con `403 {"message": "forbidden to access another store"}`.
- **Usuarios globales (`superadmin`, `store_id: null`)**:
  - **Deben enviar obligatoriamente** `X-Store-ID: <id>` (recomendado en el interceptor HTTP del frontend) o `?store_id=<id>` en cada petición a endpoints de tienda. Si falta, la API responde `400 {"message": "store context required: provide X-Store-ID header or store_id query parameter"}`.
  - *Excepción*: `GET /v1/stores/:id` y `PATCH /v1/stores/:id` toman el ID de tienda desde `:id` en la ruta, por lo que no requieren `X-Store-ID`.

---

## Formato Estándar de Errores

Todas las respuestas de error HTTP (`4xx` y `5xx`) devuelven JSON con la estructura:

```json
{ "message": "descripción del error" }
```
- *Única excepción*: `GET /ready` cuando falla la base de datos responde `503` con `{ "status": "error", "message": "database not responding" }`.
- En errores `500 Internal Server Error`, el servidor registra el detalle internamente y nunca expone trazas ni errores SQL al cliente.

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
Verifica conectividad real contra la base de datos (`PingContext`).  
**Response 200:**
```json
{ "status": "ready" }
```
**Response 503:**
```json
{
  "status": "error",
  "message": "database not responding"
}
```

---

## Auth (`/v1/auth`)

### `POST /v1/auth/login`
**Auth:** No  
**Body:**
```json
{
  "email": "user@example.com",
  "password": "secret"
}
```
- Validaciones: `email` requerido con formato de correo válido; `password` requerido no vacío.

**Response 200:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
}
```
**Errores:**
- `400`: `{"message": "invalid request payload"}` (JSON malformado) o `{"message": "validation failed"}` (email inválido o campos vacíos).
- `401`: `{"message": "invalid credentials"}`.
- `500`: `{"message": "internal server error"}`.

### `POST /v1/auth/refresh`
**Auth:** No  
Valida un `refresh_token` (`type: "refresh"`) vigente, verifica que el usuario siga existiendo en base de datos y emite un nuevo par de tokens con sus claims actualizados.  
**Body:**
```json
{
  "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
}
```
**Response 200:**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "refresh_token": "eyJhbGciOiJIUzI1NiIs..."
}
```
**Errores:**
- `400`: `{"message": "invalid request payload"}` o `{"message": "validation failed"}`.
- `401`: `{"message": "invalid or expired refresh token"}`.

---

## Chat (`/v1` protegido)

### `POST /v1/conversations/message`
**Auth:** Bearer JWT (`superadmin`, `store_owner`, `sales_agent`) o `SERVICE_TOKEN`  
**Headers:** `Authorization: Bearer <access_token>` (y `X-Store-ID: <id>` si es `superadmin`)  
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
> **Nota importante sobre `store_id` en el body:** El validador del struct exige que `store_id` esté presente y sea distinto de `0` (`validate:"required"`), además de `chat_id`, `telegram_user_id`, `user_name` y `message` requeridos. Sin embargo, por seguridad multi-tenant, el handler **sobrescribe** `store_id` con la tienda resuelta por `ResolveStoreID` (por lo que un `superadmin` debe igualmente enviar `X-Store-ID`).

**Response 200 (`MessageResponse`):**
```json
{
  "reply": "¡Claro! Aquí está tu pedido.\n\n✅ ¡Pedido #15 creado con éxito!\nTotal a Pagar: 150 Bs.",
  "intent": "confirm_order",
  "order_id": 15,
  "requires_confirmation": false,
  "qr_url": "https://api.qrserver.com/v1/create-qr-code/?size=300x300&data=Kallpa"
}
```
- `order_id` (`int64`, `omitempty`) y `qr_url` (`string`, `omitempty`) solo aparecen en el JSON cuando el turno creó/actualizó un pedido o solicitó mostrar el QR de la tienda (si la tienda tiene `qr_image_url` configurado).
- Si el LLM intenta crear un pedido pero falla por stock insuficiente o variante inexistente, el endpoint **responde `200 OK`** con `"intent": "order_failed"` e incluye la advertencia dentro de `reply`.

**Errores:** `400` (payload/validación o falta de `X-Store-ID` en `superadmin`), `401`, `403` (acceso a otra tienda), `500`.

---

## Customers (`/v1` protegido)

### `GET /v1/customers`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Query params opcionales:**
- `status` (también acepta el alias `filter_status`):
  - `lead`: prospectos sin compras pagadas.
  - `active` (o su alias `customer`): clientes con al menos una compra pagada.
  - `all` o vacío (default): retorna todos los clientes de la tienda.

**Ordenamiento y relaciones:** Ordenados por `ltv DESC, created_at DESC, id DESC` (mejores compradores primero) con `telegram_identity` precargado cuando el cliente tiene `telegram_id`.  
**Response 200:** `[]Customer` (retorna `[]` si no hay clientes)  
**Errores:** `400`, `401`, `403`, `500`.

### `GET /v1/customers/:id`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Response 200:** `Customer` (con `telegram_identity` precargado si aplica)  
**Errores:** `400` (`"invalid customer id"`), `401`, `403`, `404` (`"customer not found"`), `500`.

### `POST /v1/customers`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Crea o sincroniza de forma idempotente un cliente por `(store_id, telegram_id)` junto con su `TelegramIdentity`. Si el cliente ya existía con un `full_name` personalizado distinto, lo preserva.  
**Body:**
```json
{
  "telegram_id": 12345,
  "name": "John Doe"
}
```
- Validaciones: `telegram_id` (`int64`, requerido `!= 0`) y `name` (`string`, requerido no vacío).

**Response 200:** `Customer` (con `telegram_identity` precargado)  
**Errores:** `400` (`"invalid request"` / `"validation failed"`), `401`, `403`, `500`.

### `PATCH /v1/customers/:id`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Actualización parcial de datos de contacto del cliente. Aplica `trim` de espacios a los campos enviados.  
**Body (todos los campos son opcionales):**
```json
{
  "full_name": "Juan Pérez",
  "phone": "77712345",
  "email": "juan@example.com",
  "address": "Av. Arce #2140, Sopocachi"
}
```
> **Detalle para formularios frontend:** Omitir un campo o enviarlo como `null` conserva su valor actual en base de datos. Enviar `""` en `full_name`, `phone` o `address` sobrescribe la columna con cadena vacía `""`. Para `email` (`validate:"omitempty,email"`), evita enviar formatos inválidos o cadenas con espacios y omite la propiedad (o envía `null`) cuando no se edite.

**Response 200:** `Customer` (con `telegram_identity` precargado)  
**Errores:** `400` (`"invalid customer id"` / `"invalid request"` / `"validation failed"`), `401`, `403`, `404` (`"customer not found"`), `500`.

---

## Dashboard (`/v1` protegido)

### `GET /v1/dashboard/metrics`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Response 200 (`MetricsResponse`):**
```json
{
  "total_income": "1250.00",
  "sales_today": "300.00",
  "pending_orders": 3,
  "low_stock_count": 2
}
```
- `total_income` (`string` decimal): suma histórica de `total` en pedidos con estado `paid`, `processing`, `shipped` o `delivered`.
- `sales_today` (`string` decimal): suma de `total` en pedidos con esos mismos estados creados desde las `00:00:00 UTC` del día actual.
- `pending_orders` (`number` entero): cantidad de pedidos en estado `paid` o `processing` pendientes de despacho.
- `low_stock_count` (`number` entero): cantidad de variantes de productos `active` de la tienda con `stock_quantity < 5`.

**Errores:** `400`, `401`, `403`, `500`.

---

## Inventory (`/v1` protegido)

### `GET /v1/products`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Query params opcionales:**
- `search`: texto de búsqueda parcial (insensible a mayúsculas y tildes/diacríticos) sobre `name`, `description` y `category`.
- `status`: `active` (default si se omite) | `inactive` | `all` (usar `status=all` en el catálogo administrativo del frontend para listar activos e inactivos).

**Ordenamiento y relaciones:** Ordenados por `created_at DESC, id DESC` con `variants` precargadas.  
**Response 200:** `[]Product`  
**Errores:** `400` (`status` distinto de `active`, `inactive`, `all`), `401`, `403`, `500`.

### `POST /v1/products`
**Roles permitidos:** `superadmin`, `store_owner`  
**Body:**
```json
{
  "name": "Chompa Alpaca Premium",
  "description": "Tejido artesanal boliviano",
  "base_price": "220.00",
  "category": "Abrigos",
  "status": "active",
  "image_url": "https://cdn.kallpa.bo/products/chompa.jpg",
  "variants": [
    {
      "sku": "CHOM-ALP-M",
      "size": "M",
      "color": "Gris",
      "additional_price": "10.00",
      "stock_quantity": 8
    }
  ]
}
```
- Validaciones y normalización:
  - `name`: requerido (no vacío tras `trim`).
  - `base_price`: número o string decimal `>= 0` (si se omite es `"0"`).
  - `status`: opcional, `active` (default) o `inactive`.
  - `description`, `category`, `image_url`: opcionales (cadenas vacías se normalizan a `null`).
  - `variants`: opcional; en cada variante `additional_price >= 0`, `stock_quantity >= 0`, y `sku`, `size`, `color` opcionales (cadenas vacías se normalizan a `null`).

**Response 201:** `Product` (con `variants` creadas y precargadas)  
**Errores:** `400` (validación / precio o stock negativo / `status` inválido), `401`, `403` (`"insufficient role"`), `500`.

### `GET /v1/products/:id`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Response 200:** `Product` (con `variants` precargadas)  
**Errores:** `400` (`"invalid product id"`), `401`, `403`, `404` (`"product not found"`), `500`.

### `POST /v1/stock-movements`
**Roles permitidos:** `superadmin`, `store_owner`  
Aplica un ajuste relativo (`+delta` o `-delta`) de inventario sobre una variante de la tienda.  
**Body:**
```json
{
  "variant_id": 1,
  "delta": -5
}
```
- Validaciones: `variant_id` requerido (`!= 0`), `delta` entero requerido **distinto de `0`** (positivo para ingreso, negativo para merma/salida).

**Response 200:**
```json
{ "message": "stock updated successfully" }
```
**Errores:**
- `400`: `"invalid request"` o `"validation failed"` (ej. `delta: 0`).
- `401`, `403`: `"insufficient role"` o tienda ajena.
- `404`: `"variant not found"` o `"variant does not belong to this store"`.
- `409`: `"insufficient stock"` (cuando el delta negativo dejaría el stock `< 0`).
- `500`.

### `PATCH /v1/variants/:id/stock`
**Roles permitidos:** `superadmin`, `store_owner`  
Fija el conteo absoluto exacto de inventario de una variante perteneciente a la tienda (`>= 0`, incluyendo `0` para marcar agotado).  
**Body:**
```json
{ "stock_quantity": 0 }
```
**Response 200:** `ProductVariant`  
**Errores:** `400` (`"invalid variant id"` / `stock_quantity` ausente o `< 0`), `401`, `403`, `404` (`"variant not found"`), `500`.

### `GET /v1/variants/low-stock`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Query params opcionales:**
- `threshold`: entero `>= 0` (default `5`; valores negativos o no numéricos hacen fallback a `5`).

Retorna variantes de productos `active` con `stock_quantity < threshold`, ordenadas por `stock_quantity ASC, id ASC` y con el objeto `product` precargado en cada variante.  
**Response 200:** `[]ProductVariant`  
**Errores:** `400`, `401`, `403`, `500`.

### `PATCH /v1/products/:id/toggle`
**Roles permitidos:** `superadmin`, `store_owner`  
Alterna el estado del producto entre `active` e `inactive`.  
**Response 200:**
```json
{ "message": "product status toggled successfully" }
```
**Errores:** `400` (`"invalid product id"`), `401`, `403`, `404` (`"product not found"`), `500`.

---

## Notifications (`/v1` protegido)

### `GET /v1/notifications`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Query params opcionales:**
- `unread`: si es `"true"`, filtra únicamente notificaciones no leídas (`is_read: false`); cualquier otro valor u omisión devuelve todas las notificaciones de la tienda.

**Ordenamiento:** `created_at DESC`.  
**Response 200:** `[]Notification`  
**Errores:** `400`, `401`, `403`, `500`.

### `PATCH /v1/notifications/:id/read`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Marca una notificación de la tienda como leída (`is_read = true`).  
**Response 200:**
```json
{ "message": "notification marked as read" }
```
**Errores:** `400` (`"invalid notification id"`), `401`, `403`, `404` (`"notification not found"`), `500`.

---

## Sales (`/v1` protegido)

### `GET /v1/orders`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Query params opcionales:**
- `status`: cualquier valor de `OrderStatus` (`draft`, `pending_payment`, `paid`, `processing`, `shipped`, `delivered`, `cancelled`, `returned`) o `all`. Si se omite o es `all`, retorna todos los pedidos de la tienda.

**Ordenamiento y relaciones:** Ordenados por `created_at DESC`. Incluye `items` y `customer` (con `customer.telegram_identity`) precargados.  
**Response 200:** `[]Order`  
**Errores:** `400`, `401`, `403`, `500`.

### `POST /v1/orders`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Headers opcionales:** `Idempotency-Key: <string>` (ámbito por `(store_id, idempotency_key)`; repetir una clave existente no vuelve a descontar stock y devuelve la orden original con `201 Created`).  
**Body:**
```json
{
  "customer_id": 20,
  "items": [
    {
      "product_variant_id": 10,
      "quantity": 2
    }
  ]
}
```
- Validaciones y efectos transaccionales:
  - `customer_id`: requerido, debe pertenecer a la tienda activa.
  - `items`: requerido, al menos 1 ítem (`min=1`), con `product_variant_id` requerido y `quantity >= 1`.
  - Calcula automáticamente `unit_price = product.base_price + variant.additional_price`, `total_line`, `subtotal` y `total` (`delivery_cost` inicia en `"0"`), **descuenta `stock_quantity` inmediatamente** dentro de la transacción y crea el pedido en estado inicial **`"draft"`** (a diferencia de los pedidos creados por el bot de IA, que nacen en `"pending_payment"`).

**Response 201:** `Order` (con `items` incluidos; `customer` no viene precargado en esta respuesta)  
**Errores:**
- `400`: `"invalid request"` o `"validation failed"`.
- `401`, `403`.
- `404`: `"customer <id> not found for this store"`, `"variant <id> not found"` o `"variant <id> does not belong to this store"`.
- `409`: `"insufficient stock"` (ej. `"insufficient stock for variant <id>: requested X, available Y"`).
- `500`.

### `GET /v1/orders/:id`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
**Response 200:** `Order` (con `items` y `customer.telegram_identity` precargados)  
**Errores:** `400` (`"invalid order id"`), `401`, `403`, `404` (`"order not found"`), `500`.

### `PATCH /v1/orders/:id/status`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Avanza o revierte el estado de un pedido según la máquina de estados de `OrderStatus`. Si el `status` enviado coincide exactamente con el estado actual del pedido, la operación es **idempotente** y responde `200 OK` sin duplicar efectos secundarios.  
**Body:**
```json
{ "status": "paid" }
```
**Response 200:**
```json
{ "message": "status updated successfully" }
```
**Efectos secundarios automáticos:**
- **Al pasar a `paid`**:
  1. Incrementa atómicamente `Customer.ltv` en `order.total`.
  2. Promueve `Customer.status` a `"active"`.
  3. Registra una `Notification` de tipo `"sale"` en la base de datos.
  4. Envía una alerta de venta por Telegram a `Store.owner_telegram_id` (si la tienda tiene `bot_token` y `owner_telegram_id` configurados).
- **Al pasar a `cancelled` o `returned`**:
  1. **Restaura atómicamente `stock_quantity`** en todas las variantes asociadas a los `OrderItem` del pedido.
  2. Si el pedido ya había pasado por cobro (`paid`, `processing` o `shipped`), **revierte `order.total` de `Customer.ltv`** (con piso en `0`, nunca negativo).

**Errores:**
- `400`: `"invalid order id"`, `"invalid request"`, `"validation failed"` o `"invalid status transition"`.
- `401`, `403`.
- `404`: `"order not found"`.
- `500`.

---

## Shipping (`/v1` protegido)

### `GET /v1/delivery-zones`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Devuelve siempre en primera posición la zona virtual de retiro en local (`id: -1`, `store_id: <tienda>`, `name: "Recojo en tienda"`, `price: "0"`, `estimated_time: "Inmediato"`, `is_active: true`), seguida de todas las zonas activas registradas en base de datos para la tienda.  
**Response 200:** `[]DeliveryZone`  
**Errores:** `400`, `401`, `403`, `500`.

### `POST /v1/orders/:id/shipping`
**Roles permitidos:** `superadmin`, `store_owner`, `sales_agent`  
Asigna modalidad/zona de entrega a un pedido existente y recalcula `delivery_cost` y `total = subtotal + delivery_cost`.  
**Body:**
```json
{
  "zone_id": 1,
  "shipping_address": "Av. Arce #2140, Sopocachi"
}
```
- `zone_id` (`int64`, requerido `!= 0`):
  - Si `zone_id == -1` (Recojo en tienda): persiste `delivery_zone_id: null`, `delivery_cost: "0"`, `total = subtotal` y `shipping_address: "Recojo en Tienda"` (salvo que se envíe un `shipping_address` explícito no vacío).
  - Si `zone_id > 0`: valida que la zona exista, esté activa y pertenezca a la tienda; persiste `delivery_zone_id`, actualiza `delivery_cost = zone.price` y `total = subtotal + zone.price`. Si `shipping_address` se omite o viene vacío y el pedido aún no tenía dirección, utiliza `customer.address` como fallback.
- `shipping_address` (`string`, opcional).

**Response 200:**
```json
{ "message": "shipping assigned successfully" }
```
**Errores:**
- `400`: `"invalid order id"`, `"invalid request"`, `"validation failed"` o `"delivery zone not found or inactive"`.
- `401`, `403`.
- `404`: `"order not found"`.
- `500`.

### `POST /v1/delivery-zones`
**Roles permitidos:** `superadmin`, `store_owner`  
**Body:**
```json
{
  "name": "Zona Centro",
  "price": "15.00",
  "estimated_time": "30-45 min"
}
```
- Validaciones: `name` requerido no vacío; `price >= 0` (número o string decimal; si es `0`, enviar `0` o `"0"`); `estimated_time` opcional.

**Response 201:** `DeliveryZone`  
**Errores:** `400` (`"invalid request"` / `"validation failed"`), `401`, `403` (`"insufficient role"`), `500`.

### `DELETE /v1/delivery-zones/:id`
**Roles permitidos:** `superadmin`, `store_owner`  
Elimina una zona de envío perteneciente a la tienda.  
**Response 200:**
```json
{ "message": "delivery zone deleted successfully" }
```
**Errores:** `400` (`"invalid zone id"`), `401`, `403` (`"insufficient role"`), `404` (`"delivery zone not found or inactive"`), `500`.

---

## Stores (`/v1` protegido)

> **Nota de enrutamiento multi-tenant:** `/v1/stores/:id` toma el ID de tienda directamente desde `:id` en la URL (no requiere header `X-Store-ID`, incluso para `superadmin`). Los usuarios `store_owner` y `sales_agent` solo pueden consultar `:id == claims.store_id` (`403` en caso contrario).

### `GET /v1/stores/:id`
**Roles permitidos:** `superadmin` (cualquier tienda), `store_owner` y `sales_agent` (solo su propia tienda)  
Retorna el DTO seguro `StoreResponse`:
- Nunca expone `bot_token` en texto plano.
- Incluye `has_bot_token: boolean`.
- `bot_token_preview` (`"***...XXXX"`, o `"***"` si el token tiene `<= 6` caracteres) solo se incluye cuando `has_bot_token == true` **y** el rol del usuario es `superadmin` o `store_owner` (se omite para `sales_agent`).

**Response 200:** `StoreResponse`  
**Errores:** `400` (`"invalid store id"`), `401`, `403` (`"forbidden to access this store"`), `404` (`"store not found"`), `500`.

### `PATCH /v1/stores/:id`
**Roles permitidos:** `superadmin` (cualquier tienda), `store_owner` (solo su propia tienda; `sales_agent` recibe `403`)  
Actualización parcial de configuración de tienda.  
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
- **Reglas de limpieza y validación al actualizar:**
  - `name`: si se envía con texto no vacío tras `trim`, actualiza el nombre; si viene vacío o solo con espacios (`""`), se ignora y conserva el nombre actual.
  - `currency`: debe tener **exactamente 3 caracteres** (`len=3`, ej. `"BOB"`, `"USD"`); se normaliza automáticamente a mayúsculas.
  - `bot_token`: enviar `""` (string vacío) **elimina** el token configurado (`has_bot_token` pasa a `false`). Omitir el campo conserva el token actual.
  - `qr_image_url`: enviar `""` limpia el valor a `null`. Omitir el campo conserva el actual.
  - `owner_telegram_id`: enviar `0` limpia el valor a `null`. Omitir el campo conserva el actual.
  - `settings`: objeto JSON arbitrario que reemplaza el mapa `settings` de la tienda.
  - `is_active`: booleano para activar/desactivar la tienda.

**Response 200:** `StoreResponse`  
**Errores:** `400` (`"invalid store id"` / `"invalid request"` / `"validation failed"`), `401`, `403` (`"insufficient role"` o `"forbidden to modify this store"`), `404` (`"store not found"`), `500`.

---

## Telegram Webhook (público)

### `POST /v1/webhook/telegram/:token`
**Auth:** Público, protegido por token de bot en ruta y validación opcional de firma `X-Telegram-Bot-Api-Secret-Token: <TELEGRAM_WEBHOOK_SECRET>` (obligatorio cuando `TELEGRAM_WEBHOOK_SECRET` está definido en el servidor).  
**Body:** Telegram `Update` (JSON estándar de Bot API).  
**Comportamiento soportado:**
- Deduplicación en memoria por `(botToken, update_id)` (TTL 10 min) para ignorar reintentos duplicados de Telegram.
- `/start`: envía saludo inicial del asistente.
- `/reset`: desactiva todas las sesiones activas del cliente (`DeactivateActiveSessions`) e informa al usuario.
- Mensajes de texto: sincroniza `TelegramIdentity` (`username`, `language_code`, `first_name`), ejecuta `chat.Service.ProcessMessage`, envía respuesta con `parse_mode: "Markdown"` (con fallback automático a texto plano si Telegram devuelve `400`) y, si existe `qr_url`, envía imagen vía `sendPhoto` (con fallback a enlace en texto).
- Fotos (comprobantes de pago): resuelve `getFile`, confirma atómicamente el pedido abierto más reciente del cliente (`pending_payment` o `draft` → `paid`), guarda `payment_proof_url` (`telegram_file:<file_id>`), incrementa `Customer.ltv`, promueve `Customer.status = "active"`, crea notificación `"sale"` y envía alerta por Telegram a `owner_telegram_id`.

**Responses:**
- `200 {"message": "ok"}`: actualización procesada (o ignorada silenciosamente si `:token` no pertenece a una tienda activa o si `update_id` ya fue procesado).
- `200 {"message": "ignored"}`: el cuerpo recibido no es un JSON válido de Telegram Update.
- `400 {"message": "bot token required"}`: parámetro `:token` vacío.
- `401 {"message": "invalid webhook secret token"}`: `TELEGRAM_WEBHOOK_SECRET` está activo y el header `X-Telegram-Bot-Api-Secret-Token` falta o no coincide.

---

## Referencia Exacta de Errores de Middleware

### `AuthMiddleware`
| Condición | HTTP | `message` exacto |
|---|---|---|
| Header `Authorization` ausente | `401` | `"missing authorization header"` |
| Formato distinto de `Bearer <token>` | `401` | `"invalid authorization header format"` |
| `SERVICE_TOKEN` válido pero `X-Store-ID` / `store_id` no es entero `> 0` | `400` | `"invalid X-Store-ID"` |
| JWT expirado, firma inválida, algoritmo `!= HS256` o `type != "access"` | `401` | `"invalid or expired token"` |

### `ResolveStoreID`
| Condición | HTTP | `message` exacto |
|---|---|---|
| Contexto sin claims de usuario | `401` | `"store context required"` |
| `X-Store-ID` o `?store_id=` no numérico o `<= 0` | `400` | `"invalid store id"` |
| `superadmin` (`store_id: null`) sin `X-Store-ID` ni `?store_id=` | `400` | `"store context required: provide X-Store-ID header or store_id query parameter"` |
| `store_owner` / `sales_agent` enviando `X-Store-ID` o `?store_id=` de otra tienda | `403` | `"forbidden to access another store"` |

### `RequireRole`
| Condición | HTTP | `message` exacto |
|---|---|---|
| Contexto sin claims de usuario | `401` | `"user context not found"` |
| Rol del usuario no incluido en los roles permitidos del endpoint | `403` | `"insufficient role"` |

---

## Modelos y Esquemas JSON (Responses)

### `Customer`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único (`int64`) |
| `store_id` | `number` | sí | Tienda asociada (`int64`) |
| `telegram_id` | `number \| null` | sí | ID de usuario en Telegram |
| `phone` | `string \| null` | sí | Teléfono |
| `email` | `string \| null` | sí | Correo electrónico |
| `full_name` | `string \| null` | sí | Nombre completo |
| `address` | `string \| null` | sí | Dirección habitual |
| `ltv` | `string` (decimal) | sí | Lifetime Value acumulado (ej. `"450.00"`) |
| `status` | `"lead" \| "active"` | sí | Estado comercial del cliente |
| `created_at` | `string` (ISO 8601) | sí | Fecha de registro en UTC |
| `telegram_identity` | `TelegramIdentity` | no (`omitempty`) | Perfil sincronizado de Telegram (si `telegram_id != null`) |

### `TelegramIdentity`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `telegram_id` | `number` | sí | ID único en Telegram (`int64`) |
| `first_name` | `string \| null` | sí | Nombre visible en Telegram |
| `username` | `string \| null` | sí | `@username` sin arroba |
| `language_code` | `string \| null` | sí | Código IETF de idioma (ej. `"es"`) |
| `created_at` | `string` (ISO 8601) | sí | Fecha de primera sincronización |

### `Product`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `store_id` | `number` | sí | Tienda asociada |
| `name` | `string` | sí | Nombre del producto |
| `description` | `string \| null` | sí | Descripción |
| `base_price` | `string` (decimal) | sí | Precio base (ej. `"220"` o `"220.50"`) |
| `category` | `string \| null` | sí | Categoría |
| `status` | `"active" \| "inactive"` | sí | Estado de visibilidad |
| `image_url` | `string \| null` | sí | URL de imagen |
| `created_at` | `string` (ISO 8601) | sí | Fecha de creación |
| `updated_at` | `string` (ISO 8601) | sí | Fecha de última actualización |
| `variants` | `ProductVariant[]` | no (`omitempty`) | Variantes del producto (omitido si no tiene variantes) |

### `ProductVariant`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `product_id` | `number` | sí | ID del producto padre |
| `sku` | `string \| null` | sí | Código SKU |
| `size` | `string \| null` | sí | Talla / presentación |
| `color` | `string \| null` | sí | Color / sabor / variante |
| `additional_price` | `string` (decimal) | sí | Sobreprecio sobre `base_price` (ej. `"10"`) |
| `stock_quantity` | `number` | sí | Unidades disponibles (`int`) |
| `created_at` | `string` (ISO 8601) | sí | Fecha de creación |
| `product` | `Product` | no (`omitempty`) | Producto padre (precargado en `GET /v1/variants/low-stock`) |

### `Order`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `store_id` | `number` | sí | Tienda asociada |
| `customer_id` | `number` | sí | ID del cliente |
| `status` | `OrderStatus` | sí | Estado actual del pedido |
| `payment_method` | `PaymentMethod \| null` | sí | Método de pago |
| `subtotal` | `string` (decimal) | sí | Suma de `total_line` de los ítems |
| `delivery_cost` | `string` (decimal) | sí | Costo de envío asignado |
| `total` | `string` (decimal) | sí | `subtotal + delivery_cost` |
| `delivery_zone_id` | `number \| null` | sí | ID de zona de envío (`null` si no asignada o recojo en tienda) |
| `shipping_address` | `string \| null` | sí | Dirección de entrega o `"Recojo en Tienda"` |
| `payment_proof_url` | `string \| null` | sí | Referencia/URL de comprobante |
| `notes` | `string \| null` | sí | Notas adicionales |
| `idempotency_key` | `string \| null` | sí | Clave de idempotencia usada al crear |
| `created_at` | `string` (ISO 8601) | sí | Fecha de creación |
| `updated_at` | `string` (ISO 8601) | sí | Fecha de última actualización |
| `items` | `OrderItem[]` | no (`omitempty`) | Líneas del pedido |
| `customer` | `Customer` | no (`omitempty`) | Cliente precargado (en `GET /v1/orders` y `GET /v1/orders/:id`) |

### `OrderItem`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `order_id` | `number` | sí | ID del pedido |
| `product_variant_id` | `number \| null` | sí | ID de variante vendida |
| `product_name` | `string \| null` | sí | Snapshot del nombre del producto |
| `variant_name` | `string \| null` | sí | Snapshot de talla/color/SKU |
| `quantity` | `number` | sí | Cantidad comprada |
| `unit_price` | `string` (decimal) | sí | Precio unitario aplicado (`base_price + additional_price`) |
| `total_line` | `string` (decimal) | sí | `unit_price * quantity` |

### `DeliveryZone`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | ID de zona (`-1` para zona virtual `"Recojo en tienda"`) |
| `store_id` | `number` | sí | Tienda asociada |
| `name` | `string` | sí | Nombre de la zona |
| `price` | `string` (decimal) | sí | Tarifa de envío |
| `estimated_time` | `string \| null` | sí | Tiempo estimado de entrega |
| `is_active` | `boolean` | sí | Si la zona está habilitada |

### `StoreResponse`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `name` | `string` | sí | Nombre comercial de la tienda |
| `slug` | `string` | sí | Slug único |
| `has_bot_token` | `boolean` | sí | `true` si la tienda tiene un bot de Telegram configurado |
| `bot_token_preview` | `string` | no (`omitempty`) | Vista enmascarada (`"***...XXXX"`), solo para `superadmin`/`store_owner` cuando `has_bot_token` es `true` |
| `currency` | `string` | sí | Código ISO de 3 letras (ej. `"BOB"`) |
| `qr_image_url` | `string \| null` | sí | URL de imagen QR de cobro |
| `owner_telegram_id` | `number \| null` | sí | ID de Telegram del propietario para alertas de venta |
| `settings` | `Record<string, unknown> \| null` | sí | Mapa JSON de configuración (`null` si está vacío; soporta `system_prompt`) |
| `is_active` | `boolean` | sí | Si la tienda está activa |
| `created_at` | `string` (ISO 8601) | sí | Fecha de creación |
| `updated_at` | `string` (ISO 8601) | sí | Fecha de actualización |

### `Notification`
| Campo | Tipo JSON / TS | Siempre presente | Descripción |
|---|---|---|---|
| `id` | `number` | sí | Identificador único |
| `store_id` | `number` | sí | Tienda asociada |
| `order_id` | `number \| null` | sí | Pedido relacionado (si aplica) |
| `type` | `NotificationType` | sí | `"sale"`, `"alert"` o `"stock_low"` |
| `message` | `string` | sí | Texto descriptivo de la notificación |
| `is_read` | `boolean` | sí | Estado de lectura |
| `created_at` | `string` (ISO 8601) | sí | Fecha de creación |

> **Nota sobre `User`:** La entidad `domain.User` es interna de persistencia y autenticación; ningún endpoint REST la serializa directamente. Los datos de sesión del operador para la UI provienen de `CustomClaims` en el `access_token`.

---

## Enums y Máquina de Estados

### `OrderStatus`
- `draft` (estado inicial en `POST /v1/orders`)
- `pending_payment` (estado inicial en pedidos creados por el asistente conversacional IA)
- `paid`
- `processing`
- `shipped`
- `delivered`
- `cancelled`
- `returned`

### Transiciones válidas en `PATCH /v1/orders/:id/status`
- `draft` → `pending_payment`, `paid`, `cancelled`
- `pending_payment` → `paid`, `cancelled`
- `paid` → `processing`, `shipped`, `cancelled`
- `processing` → `shipped`, `cancelled`
- `shipped` → `delivered`, `returned`
- Estados terminales: `delivered`, `cancelled`, `returned` (no admiten transición hacia otros estados; enviar el mismo estado actual es un no-op idempotente `200 OK`).

### `UserRole`
- `superadmin` (`store_id: null` en JWT; acceso global seleccionando tienda con `X-Store-ID` o `?store_id=`)
- `store_owner` (acceso total de lectura y escritura dentro de su `store_id`)
- `sales_agent` (operación comercial y atención de pedidos/clientes/chat en su `store_id`; sin permisos de mutación en catálogo/stock, zonas de envío ni configuración de tienda, y sin acceso a `bot_token_preview`)

### `NotificationType`
- `sale`
- `alert`
- `stock_low`

### `CustomerStatus`
- `lead`
- `active` *(en `GET /v1/customers?status=...` también se acepta `customer` como alias de filtro equivalente)*

### `ProductStatus`
- `active`
- `inactive`

### `PaymentMethod`
- `qr_transfer`
- `cash_on_delivery`
- `card_link`

### `Chat Intent` (`MessageResponse.intent` en `POST /v1/conversations/message`)
| Valor `intent` | Cuándo se devuelve |
|---|---|
| `"chat"` | Respuesta conversacional normal de DeepSeek sin etiquetas de acción (`<crear_pedido>`, `<asignar_zona>`, `<qr/>`, `<memoria>`). |
| `"confirm_order"` | El asistente ejecutó `<crear_pedido>` exitosamente (crea orden en `pending_payment`, incluye `order_id` y `qr_url` si la tienda tiene QR). |
| `"order_failed"` | El asistente emitió `<crear_pedido>`, pero falló la creación (ej. stock insuficiente o variante inválida); `reply` contiene el aviso de error. |
| `"assign_zone"` | El asistente ejecutó `<asignar_zona>` sobre el pedido abierto del cliente sin crear uno nuevo en el mismo turno. |
| `"assign_shipping"` | Fallback cuando un proveedor sin etiquetas XML asigna `AssignZoneID` sobre un pedido abierto. |
| `"request_qr"` | El asistente emitió `<qr/>` para mostrar el código QR de pago de la tienda (incluye `qr_url` si está configurado). |
| `"update_memory"` | El asistente únicamente actualizó `<memoria>{...}</memoria>` de la sesión en ese turno. |
| `"add_to_cart"` | Emitido solo por `DummyProvider` en desarrollo local sin `AI_API_KEY` (`requires_confirmation: true`). |
| `"unknown"` | Emitido por `DummyProvider` ante mensajes genéricos sin `AI_API_KEY`. |

---

## CORS, Headers HTTP, Timeouts y Rate Limiting

### CORS
- `AllowOrigins`: configurable vía `CORS_ALLOWED_ORIGINS` (lista separada por comas). En entornos no productivos hace fallback a `*` únicamente si `CORS_ALLOWED_ORIGINS` está vacío; en producción (`APP_ENV=production`) exige orígenes explícitos y nunca habilita `*`.
- `AllowMethods`: `GET`, `PUT`, `POST`, `PATCH`, `DELETE`, `OPTIONS`
- `AllowHeaders`: `Origin`, `Content-Type`, `Accept`, `Authorization`, `Idempotency-Key`, `X-Store-ID`

### Headers de Respuesta y Seguridad
| Header | Valor | Descripción |
|---|---|---|
| `X-Request-Id` | UUID / ID único | Identificador de trazabilidad por petición (`middleware.RequestID()`) |
| `X-Frame-Options` | `DENY` | Previene clickjacking en iframes |
| `X-Content-Type-Options` | `nosniff` | Previene MIME-sniffing |
| `Strict-Transport-Security` | `max-age=31536000; includeSubDomains` | HSTS por 1 año (se envía cuando la conexión es TLS directa, `X-Forwarded-Proto: https` o URL `https://`) |

### Rate Limiting
Todas las respuestas incluyen headers de cuota por IP (ventana deslizante):

| Header | Descripción |
|---|---|
| `X-RateLimit-Limit` | Máximo de requests permitidos por ventana (default `100`) |
| `X-RateLimit-Remaining` | Requests restantes en la ventana actual |
| `X-RateLimit-Reset` | Timestamp Unix (segundos) de reinicio de ventana |
| `Retry-After` | Segundos a esperar antes de reintentar (presente solo en respuestas `429`) |

- **Límite por defecto:** 100 requests / `1m` por IP (configurable vía `RATE_LIMIT_REQUESTS` y `RATE_LIMIT_WINDOW`).
- **Proxies confiables (`TRUSTED_PROXIES`):** Solo lee `X-Forwarded-For` (de derecha a izquierda) o `X-Real-IP` si la conexión proviene de una IP/CIDR listada en `TRUSTED_PROXIES`.
- **Response 429:**
  ```json
  { "message": "rate limit exceeded" }
  ```

### Timeouts del Servidor HTTP
- **ReadHeaderTimeout**: `10s` (fijo)
- **ReadTimeout**: `15s` (`READ_TIMEOUT`)
- **WriteTimeout**: `45s` (`WRITE_TIMEOUT`; se auto-ajusta a `AI_TIMEOUT + 10s` si es `<= AI_TIMEOUT`)
- **IdleTimeout**: `60s` (`IDLE_TIMEOUT`)