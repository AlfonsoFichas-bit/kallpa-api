# Auditoría Técnica, Detección de Bugs y Plan de Refactorización — Kallpa API

## 1. Resumen Ejecutivo

Este documento recoge el análisis integral de código, seguridad, concurrencia, persistencia y arquitectura realizado sobre **`kallpa-api` (Go + Echo v5 + GORM/SQLite)** posterior a la migración de paridad funcional (`docs/PARITY_PLAN.md`).

El proyecto cuenta con una división modular clara por dominios de negocio y una suite amplia bajo `tests/`. Sin embargo, existen **bugs reales de ejecución y lógica transaccional, brechas de seguridad multi-tenant y acoplamientos entre capas** que deben corregirse antes de llevar el servicio a carga real o producción.

---

## 2. Bugs y Errores Reales (Runtime, Lógica de Negocio y Concurrencia)

### 2.1. Desajuste entre `WRITE_TIMEOUT` HTTP y `AI_TIMEOUT` + Falta de deduplicación en Telegram
- **Ubicación:** `internal/config/config.go:69,77`, `cmd/api/main.go:62`, `internal/telegram/handler.go:34`, `internal/telegram/service.go:58`.
- **Problema:**
  1. `WRITE_TIMEOUT` del servidor HTTP tiene por defecto **`15s`**, mientras que `AI_TIMEOUT` hacia DeepSeek es **`25s`**.
  2. Tanto `POST /v1/conversations/message` como `POST /v1/webhook/telegram/:token` ejecutan la llamada al LLM de forma **síncrona**.
  3. El webhook de Telegram no registra ni deduplica `update.UpdateID`.
- **Impacto:** Si el proveedor LLM tarda entre 16s y 24s, `http.Server` cierra abruptamente el socket antes de devolver respuesta. En Telegram esto provoca reintentos automáticos del mismo `update_id`, pudiendo duplicar mensajes, sesiones o pedidos.
- **Solución:** Garantizar `WriteTimeout > AITimeout + margen` (p. ej. `45s` o validación en `config.Load()`) e implementar deduplicación idempotente de `UpdateID` en el módulo `telegram`.

### 2.2. Pérdida permanente de stock (y desajuste de LTV) al cancelar o devolver pedidos
- **Ubicación:** `internal/sales/repository_sqlite.go:40-82, 103-115`, `internal/sales/service.go:267-290`.
- **Problema:** `CreateOrder` descuenta `stock_quantity` inmediatamente al crear la orden (incluso en estado `draft` o `pending_payment`). Sin embargo, `UpdateOrderStatus` al transicionar una orden a `cancelled` o `returned` únicamente ejecuta `UPDATE orders SET status = ?`, sin restaurar las unidades de `OrderItem` al inventario ni revertir `Customer.LTV` cuando una orden previamente `paid` pasa a `cancelled` o `returned`.
- **Impacto:** Agotamiento fantasma de inventario cada vez que un pedido en borrador o pendiente se cancela o se devuelve.
- **Solución:** Ejecutar las transiciones hacia `cancelled` y `returned` dentro de una transacción GORM que reintegre `stock_quantity` por cada `OrderItem` (y ajuste `Customer.LTV` si la orden ya había sido contabilizada como pagada).

### 2.3. Fuga de Goroutine (`Goroutine Leak`), doble respuesta HTTP 429 y fallo IPv6 en Rate Limiter
- **Ubicación:** `internal/platform/http/rate_limit.go:58-82, 124-130, 143-184`.
- **Problema:**
  1. **Goroutine Leak (líneas 58–82):** `RateLimiterMiddleware` inicia un `go func()` infinito con `time.NewTicker` sin `context.Context` ni método `Stop()`/`Close()`. Cada invocación a `NewRouter` (en ejecución o decenas de veces en `tests/`) deja una goroutine viva permanentemente.
  2. **Doble escritura HTTP (líneas 128–129):** Cuando se supera el límite, escribe la respuesta con `_ = c.JSON(http.StatusTooManyRequests, ...)` **y además** retorna `echo.NewHTTPError(http.StatusTooManyRequests, ...)`, causando que el `HTTPErrorHandler` de Echo intente escribir cabeceras por segunda vez (`http: superfluous response.WriteHeader call`).
  3. **Extracción de IP rota para IPv6 (líneas 145–164):** `findColon` trunca direcciones IPv6 sin puerto o conserva corchetes (`[::1]`), y `X-Forwarded-For` no aplica `strings.TrimSpace`.
- **Solución:** Encapsular el limitador en un tipo `RateLimiter` con ciclo de vida controlado (`Close()` / `context.Context`), retornar únicamente `c.JSON(http.StatusTooManyRequests, ...)` (sin `HTTPError` duplicado) y usar `net.SplitHostPort` + `strings.TrimSpace`.

### 2.4. Colisión Multi-Tenant y Condición de Carrera (TOCTOU) en `Idempotency-Key`
- **Ubicación:** `internal/domain/sales.go:61`, `internal/sales/service.go:98-106`, `internal/sales/repository_sqlite.go:216-231`.
- **Problema:**
  1. En `domain.Order`, `IdempotencyKey` define `gorm:"type:varchar(255);uniqueIndex"` **a nivel global** de toda la tabla `orders`, pero `FindByIdempotencyKey` filtra `WHERE store_id = ? AND idempotency_key = ?`. Si dos tiendas distintas envían la misma clave (ej. `"order-001"`), `FindByIdempotencyKey` devuelve `nil` y el `INSERT` falla con **HTTP 500** (`UNIQUE constraint failed`).
  2. La lectura `FindByIdempotencyKey` ocurre fuera de la transacción de `CreateOrder` (TOCTOU): dos peticiones simultáneas con la misma clave superan la lectura previa y la segunda explota al insertar.
- **Solución:** Cambiar a un índice único compuesto `(store_id, idempotency_key)` y manejar el conflicto de unicidad dentro/después de la transacción devolviendo la orden existente.

### 2.5. Inconsistencia en conteo de "Low Stock" entre Dashboard e Inventario
- **Ubicación:** `internal/dashboard/repository_sqlite.go:78-86` vs. `internal/inventory/repository_sqlite.go:371-378`.
- **Problema:**
  - `GET /v1/dashboard/metrics` cuenta variantes con `stock_quantity < 5` **filtrando solo productos activos** (`products.status = 'active'`).
  - `GET /v1/variants/low-stock` (default `threshold=5`) devuelve variantes con `stock_quantity <= 5` **incluyendo productos inactivos** y sin `Preload("Product")`.
- **Impacto:** El número de alertas de stock bajo mostrado en el KPI del dashboard no coincide con el listado de variantes de bajo stock.
- **Solución:** Unificar el criterio de umbral (`<=` o `<` documentado en una constante compartida), filtrar `products.status = 'active'` y precargar `Product` en `LowStockQuery`.

### 2.6. Lógica de pruebas (`DummyProvider`) infiltrada en `chat.Service` de producción
- **Ubicación:** `internal/chat/service.go:285-314`.
- **Problema:** Cuando `aiResult.Intent == "confirm_order"` sin ítems en `OrderItems`, el servicio de producción instancia una orden real apuntando en duro a `variantID := int64(1)` y, si la tienda no tiene QR configurado, devuelve `"https://example.com/qr"`.
- **Impacto:** En multi-tienda, la variante `1` pertenece a la tienda 1 (o no existe), y nunca debe venderse una variante arbitraria ni enviarse una URL ficticia `example.com` a un comprador real.
- **Solución:** Mover la emisión de `OrderItems` deterministas dentro de `ai.DummyProvider` (para que simule `<crear_pedido>` limpiamente en tests) y eliminar `variantID := int64(1)` y `https://example.com/qr` de `chat.Service`.

### 2.7. Pérdida de precisión decimal al usar `float64` para montos monetarios
- **Ubicación:** `internal/inventory/handler.go:32,40,114,122`, `internal/shipping/handler.go:23,102`, `internal/dashboard/repository_sqlite.go:21-22`, `internal/dashboard/service.go:39-40`.
- **Problema:** Aunque el dominio utiliza `shopspring/decimal`, los DTOs HTTP y `MetricsResult` reciben `float64` y convierten con `decimal.NewFromFloat(...)`, reintroduciendo imprecisiones binarias IEEE-754.
- **Solución:** Usar `decimal.Decimal` directamente en los DTOs JSON (soporta tanto números `19.99` como strings `"19.99"`) y escanear sumas SQL como `string`/`decimal.Decimal` en `dashboard`.

### 2.8. Errores de negocio (404 / 400) respondidos como `500 Internal Server Error` y validación inconsistente
- **Ubicación:**
  - `internal/sales/service.go:95,119,123,204,226,273` y `internal/sales/handler.go:108,163` (incluso reflejado en `tests/handlers/sales_test.go:236,268,569`).
  - `internal/inventory/service.go:167,176` y `internal/inventory/handler.go:183` (donde además se filtra `err.Error()` crudo al cliente en respuestas `500`).
  - `internal/shipping/handler.go:77` (cuando `orderID` no existe al asignar zona).
  - Llamadas directas a `c.Echo().Validator.Validate(&req)` sin verificar `nil` en `auth`, `sales`, `shipping`, `chat` e `inventory:174`, frente a `if c.Echo().Validator != nil` en otros métodos.
- **Solución:** Tipificar errores centinela de dominio (`ErrNotFound`, `ErrValidation`, `ErrConflict`, `ErrForbidden`), no exponer mensajes de error internos en respuestas `500`, usar un helper uniforme `BindAndValidate(c, &req)` apoyado en `c.Validate(&req)`, y actualizar los casos de `tests/handlers/sales_test.go` para validar `404`/`400` en lugar de `500`.

---

## 3. Seguridad y Control de Acceso

### 3.1. Hardening de JWT y validación de `JWT_SECRET`
- **Ubicación:** `internal/auth/service.go:98-101`, `internal/config/config.go:81-84`.
- **Hallazgos:**
  1. `jwt.ParseWithClaims` no restringe los algoritmos aceptados (`jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()})`).
  2. Si `JWT_SECRET` no está definido, `config.Load()` asigna `"secret"` con un simple warning incluso en producción.
- **Mejora:** Exigir `jwt.WithValidMethods([]string{"HS256"})`, incluir `Subject`/`IssuedAt`/`NotBefore` estándar, y hacer *fail-fast* al arrancar en `APP_ENV=production` si `JWT_SECRET` está vacío o tiene menos de 32 caracteres.

### 3.2. Exposición de `bot_token` en `GET /v1/stores/:id`
- **Ubicación:** `internal/domain/store.go:14`, `internal/stores/handler.go:36-63`.
- **Hallazgo:** `domain.Store` expone `BotToken *string` con `json:"bot_token"`. Cualquier usuario autenticado de la tienda (incluyendo rol `sales_agent`) obtiene el token secreto del bot de Telegram en texto plano al consultar `GET /v1/stores/:id`.
- **Mejora:** Responder mediante un `StoreResponse` DTO que omita el token en claro y exponga únicamente un booleano `has_bot_token: true` o versión enmascarada (`"***...XYZ"` solo para `store_owner`/`superadmin`).

### 3.3. Control de Acceso Basado en Roles (RBAC) sin aplicar y bloqueo a `superadmin`
- **Ubicación:** `internal/auth/middleware.go:57-80`, `internal/platform/http/router.go:104-187`, todos los `handler.go`.
- **Hallazgos:**
  1. `auth.RequireRole(...)` está implementado pero **no se utiliza en ninguna ruta**. Un `sales_agent` puede crear/desactivar productos, alterar stock absoluto y crear/eliminar zonas de envío.
  2. Todos los handlers (salvo `stores`) rechazan con `401 store context required` cuando `claims.StoreID == nil`, dejando inoperante al rol `superadmin` (cuyo `StoreID` es `nil`).
- **Mejora:**
  - Aplicar `RequireRole(domain.RoleSuperadmin, domain.RoleStoreOwner)` en mutaciones administrativas (catálogo, stock absoluto, zonas de delivery, configuración de tienda).
  - Centralizar `ResolveStoreID(c)` para permitir que `superadmin` especifique tienda mediante query/header `X-Store-ID` cuando `claims.StoreID == nil`, manteniendo el aislamiento estricto por JWT para `store_owner` y `sales_agent`.

### 3.4. `ServiceToken` sin comparación en tiempo constante y atado a `storeID = 1`
- **Ubicación:** `internal/auth/middleware.go:33-42`.
- **Hallazgo:** Compara `tokenStr == serviceToken` con `==` (vulnerable a ataques de tiempo) solo tras fallar el parseo JWT y fija `storeID := int64(1)`, impidiendo que un servicio interno opere en tiendas distintas a la `1`.
- **Mejora:** Comparar con `crypto/subtle.ConstantTimeCompare`, evaluar antes de parsear como JWT cuando coincida, y permitir resolver `X-Store-ID` de forma explícita y auditada (o deprecarlo en favor de tokens JWT de servicio por tienda).

### 3.5. Resolución de tienda en Webhook de Telegram y Secret Token
- **Ubicación:** `internal/telegram/service.go:167-178`, `internal/stores/repository_sqlite.go:36-40`.
- **Hallazgo:** En cada mensaje recibido por webhook, `getStoreByToken` ejecuta `SELECT * FROM stores WHERE is_active = 1` cargando **todas las tiendas activas** en memoria y comparando `*storesList[i].BotToken == token` en un bucle lineal.
- **Mejora:** Agregar índice en `stores.bot_token` + método `GetActiveByBotToken(ctx, token)` en `stores.Repository`, además de soporte opcional para validar la cabecera oficial de Telegram `X-Telegram-Bot-Api-Secret-Token`.

### 3.6. CORS y Cabeceras de Proxy (`X-Forwarded-For`)
- **Ubicación:** `internal/platform/http/router.go:48-66`, `internal/platform/http/rate_limit.go:143-157`.
- **Mejora:** Parametrizar `CORS_ALLOWED_ORIGINS` por configuración (evitando `*` fijo en despliegues de producción) y configurar `TrustedProxies` / `IPExtractor` de Echo para que un atacante externo no pueda falsificar `X-Forwarded-For` y evadir el rate limiting.

---

## 4. Arquitectura y Separación de Responsabilidades (SoC)

### 4.1. Extraer el Composition Root fuera de `platform/http/router.go`
- **Estado actual:** `NewRouter(db *gorm.DB, cfg *config.Config)` importa `*gorm.DB` e instancia directamente los 10 repositorios SQLite, servicios de negocio y clientes HTTP (`ai`, `telegram`).
- **Diseño objetivo:**
  ```
  cmd/api/main.go
     └── internal/app/container.go   (Construye DB, Repositorios, Clientes Externos, Servicios y Handlers)
            └── internal/platform/http/router.go   (Solo recibe Handlers, Middlewares y ReadinessChecker)
  ```
- **Beneficio:** `platform/http` deja de depender de GORM/SQLite y facilita testear el router completo inyectando servicios mockeados sin levantar base de datos.

### 4.2. Desacoplar Entidades de Dominio, Modelos de Persistencia y DTOs HTTP
- **Estado actual:** Las structs en `internal/domain/*.go` actúan simultáneamente como entidades de negocio, modelos GORM (importando `gorm.io/datatypes`) y payloads JSON de respuesta HTTP.
- **Mejora pragmática (sin sobre-ingeniería):**
  1. Definir DTOs de salida (`*Response`) en la capa HTTP de cada módulo (empezando por `stores`, `auth`, `sales`, `inventory`, `customers`) para blindar el contrato público REST y nunca exponer campos sensibles (`BotToken`).
  2. Reemplazar `datatypes.JSON` en `internal/domain` por tipos estándar de Go (`json.RawMessage` o `map[string]any`), manteniendo `internal/domain` 100% libre de dependencias de `gorm.io/*`.

### 4.3. Errores de Dominio Unificados y `HTTPErrorHandler` Centralizado en Echo
- **Estado actual:**
  - Algunos repositorios retornan `(nil, nil)` cuando no hay registro, otros `gorm.ErrRecordNotFound` y otros `errors.New("notification not found")`.
  - Servicios y handlers hacen comparaciones frágiles por string (`err.Error() == "record not found"` en `inventory/handler.go:264` y `shipping/service.go:118`, `err.Error() == "notification not found"` en `notifications/handler.go:52`).
  - Cada método de cada handler repite 15–25 líneas idénticas para leer `claims.StoreID`, parsear `:id`, hacer `Bind`, `Validate` y mapear errores.
- **Diseño objetivo:**
  1. Crear errores base en `internal/domain/errors.go` (`ErrNotFound`, `ErrConflict`, `ErrValidation`, `ErrUnauthorized`, `ErrForbidden`) que los errores específicos de cada módulo envuelvan (`fmt.Errorf("%w: variant not found", domain.ErrNotFound)`).
  2. Ningún repositorio debe filtrar `gorm.ErrRecordNotFound` fuera de `repository_sqlite.go`; debe traducirlo al error de dominio correspondiente.
  3. Registrar un `CustomHTTPErrorHandler` en Echo + helpers reutilizables en `internal/platform/http/httputil` (`RequireStoreID`, `ParseIDParam`, `BindAndValidate`), reduciendo drásticamente el boilerplate en todos los handlers.

### 4.4. Contratos explícitos entre módulos (eliminar *type assertions* ocultas y dependencias cruzadas de repositorios)
- **Estado actual:**
  - `sales.Service` recibe repositorios internos de otros dominios (`inventory.ProductRepository`, `customers.CustomerRepository`).
  - `telegram.Service` recibe tanto `chat.Service` como `chat.Repository` directamente para implementar `/reset`, y hace un *type assertion* oculto `s.customerSvc.(telegramIdentitySyncer)` (`telegram/service.go:82`, `customers/service.go:55-65`).
- **Mejora:**
  - Exponer `ResetSession(ctx, storeID, telegramUserID)` como caso de uso formal en `chat.Service` para que `telegram.Service` no toque `chat.Repository`.
  - Incorporar `SyncTelegramIdentity` formalmente en la interfaz `customers.CustomerService` (o en una interfaz consumidora explícita en `telegram`) eliminando *type assertions* dinámicas.
  - Definir interfaces orientadas al consumidor en `sales` (`VariantReader`, `CustomerValidator`) en lugar de acoplarse a los repositorios completos de otros paquetes.

### 4.5. Coherencia de Nombres y Portabilidad SQL en Repositorios
- **Estado actual:** Los archivos se llaman `repository_sqlite.go`, pero las implementaciones se llaman `UserPGRepository`, `OrderPGRepository`, `ProductPGRepository`, etc. Además, `internal/dashboard` no separa `repository.go` de `repository_sqlite.go` y emplea `julianday(...)` exclusivo de SQLite.
- **Mejora:** Renombrar las structs a `*GormRepository` (o `*SQLiteRepository`), extraer `internal/dashboard/repository.go` y reemplazar `julianday(created_at) >= julianday(?)` por comparación estándar de `time.Time` (`created_at >= ?`) compatible tanto con SQLite como con PostgreSQL.

---

## 5. Base de Datos (SQLite), Infraestructura y Operaciones

### 5.1. Pragmas críticos de SQLite en `internal/platform/db/db.go`
- **Problema:** `gorm.Open(sqlite.Open(dbName), &gorm.Config{})` abre SQLite con su configuración por defecto:
  - `foreign_keys = OFF` (no se aplica integridad referencial).
  - `journal_mode = DELETE` y `busy_timeout = 0` (escrituras concurrentes fallan inmediatamente con `SQLITE_BUSY: database is locked`).
- **Mejora:** Configurar DSN/pragmas al inicializar la conexión (`_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)` y `_pragma=synchronous(NORMAL)`), conservando compatibilidad con bases temporales y `:memory:` en tests.

### 5.2. Dependencia duplicada de SQLite en `go.mod`
- **Ubicación:** `go.mod:6,15`.
- **Problema:** Se declaran como dependencias directas tanto `github.com/glebarez/sqlite` (pure Go, usado en `db.go`) como `gorm.io/driver/sqlite` (`mattn/go-sqlite3`, CGO, no utilizado).
- **Mejora:** Eliminar `gorm.io/driver/sqlite` con `go mod tidy` para aligerar el árbol de dependencias y permitir compilaciones estáticas puras `CGO_ENABLED=0`.

### 5.3. Cierre limpio de recursos en `cmd/api/main.go` y `/ready` con contexto
- **Ubicación:** `cmd/api/main.go:73-88`, `internal/platform/http/router.go:84-93`.
- **Mejora:**
  - En `/ready`, usar `sqlDB.PingContext(c.Request().Context())` en lugar de `sqlDB.Ping()`.
  - En el apagado ordenado (`SIGTERM`/`SIGINT`), detener el `RateLimiter` y cerrar `sqlDB.Close()` después de `srv.Shutdown(ctx)`.

### 5.4. Hardening de `Dockerfile`
- **Ubicación:** `Dockerfile:1-23`.
- **Mejora:** Compilar con `CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w"`, instalar `ca-certificates` y `tzdata`, crear un usuario sin privilegios (`nonroot`/`appuser`), declarar volumen para el archivo SQLite y añadir `HEALTHCHECK` contra `/health`.

---

## 6. Plan de Refactorización Incremental (Fases Recomendadas)

Para ejecutar estos cambios sin romper la estabilidad del proyecto y respetando `AGENTS.md` (**todos los tests exclusivamente bajo `tests/`**), se recomienda aplicar la mejora en 3 bloques secuenciales:

### Bloque A — Corrección de Bugs Críticos, Concurrencia y SQLite
1. Activar pragmas SQLite (`WAL`, `busy_timeout`, `foreign_keys`) en `internal/platform/db/db.go` y limpiar `gorm.io/driver/sqlite` de `go.mod`.
2. Refactorizar `RateLimiter` con soporte de cierre limpio (`Close()`), corrección de doble escritura en `429` y soporte IPv6 con `net.SplitHostPort`.
3. Implementar reintegro transaccional de stock (y ajuste de `LTV` si corresponde) al pasar órdenes a `cancelled` o `returned`.
4. Cambiar `IdempotencyKey` a índice único compuesto `(store_id, idempotency_key)` y proteger `CreateOrder` frente a condiciones de carrera concurrentes.
5. Alinear el criterio de `low-stock` entre `dashboard` e `inventory` (filtrando productos `active` y precargando `Product`).
6. Migrar montos `float64` a `decimal.Decimal` en DTOs (`inventory`, `shipping`) y sumas de `dashboard`.
7. Ajustar `WRITE_TIMEOUT` vs. `AI_TIMEOUT`, añadir deduplicación de `UpdateID` en `telegram` y trasladar el fallback de prueba (`variantID=1`) fuera de `chat.Service` hacia `DummyProvider`.

### Bloque B — Seguridad, Autenticación y Control de Acceso (RBAC)
1. Validar algoritmo `HS256` en `jwt.ParseWithClaims` y exigir `JWT_SECRET` fuerte fuera de desarrollo/test.
2. Introducir `StoreResponse` DTO para ocultar/enmascarar `bot_token` en `GET` y `PATCH /v1/stores/:id`.
3. Aplicar `RequireRole` en rutas administrativas y habilitar resolución controlada de tienda para `superadmin`.
4. Usar `subtle.ConstantTimeCompare` en `ServiceToken`, añadir búsqueda indexada `GetActiveByBotToken` en `stores` y soporte opcional de `X-Telegram-Bot-Api-Secret-Token`.
5. Parametrizar `CORS_ALLOWED_ORIGINS` y proxies confiables en `config`.

### Bloque C — Arquitectura, Separación de Responsabilidades y Operaciones
1. Crear `internal/domain/errors.go`, eliminar comparaciones por `err.Error() == "..."` y fugas de `gorm.ErrRecordNotFound`.
2. Implementar `HTTPErrorHandler` centralizado y helpers `httputil` (`RequireStoreID`, `ParseIDParam`, `BindAndValidate`), corrigiendo las respuestas `500` → `404`/`400` y actualizando `tests/handlers/*_test.go`.
3. Extraer el ensamblaje de dependencias a `internal/app/container.go` dejando `platform/http/router.go` libre de `*gorm.DB`.
4. Limpiar dependencias cruzadas (`chat.Service.ResetSession`, `customers.CustomerService.SyncTelegramIdentity` sin *type assertions*, quitar `datatypes.JSON` de `internal/domain`) y renombrar `*PGRepository` → `*GormRepository`.
5. Añadir cierre de `sqlDB.Close()` en `cmd/api/main.go` y endurecer `Dockerfile`.

---

## 7. Matriz de Seguimiento (Checklist)

| ID | Categoría | Mejora / Fix | Archivos Principales | Estado |
|---|---|---|---|---|
| A1 | DB / Concurrencia | Pragmas SQLite (`WAL`, `busy_timeout`, `foreign_keys`) y limpieza de driver duplicado (`go mod tidy`) | `internal/platform/db/db.go`, `tests/platform/http/router_test.go` | ✅ Completado |
| A2 | HTTP / Runtime | Fix `Goroutine Leak`, doble escritura `429` y parseo IPv6 en Rate Limiter | `internal/platform/http/rate_limit.go`, `router.go`, `cmd/api/main.go` | ✅ Completado |
| A3 | Negocio / Stock | Reintegro transaccional de stock (y LTV) al cancelar/devolver órdenes | `internal/sales/repository_sqlite.go` | ✅ Completado |
| A4 | Multi-Tenancy | Índice compuesto `(store_id, idempotency_key)` y manejo atómico en `CreateOrder` | `internal/domain/sales.go`, `migrations/0001_init.sqlite.sql`, `internal/sales/*` | ✅ Completado |
| A5 | Dominio | Unificar criterio de `low-stock` entre Dashboard e Inventario (`< threshold`, solo `active` + `Preload("Product")`) | `internal/dashboard/*`, `internal/inventory/*` | ✅ Completado |
| A6 | Precisión | Reemplazar `float64` por `decimal.Decimal` en DTOs y métricas | `internal/inventory`, `shipping`, `dashboard` | ✅ Completado |
| A7 | Resiliencia | Alinear `WRITE_TIMEOUT` > `AI_TIMEOUT`, deduplicar `UpdateID` y limpiar `chat.Service` | `internal/config`, `telegram`, `chat`, `ai` | ✅ Completado |
| B1 | Seguridad JWT | `jwt.WithValidMethods(["HS256"])`, claims estándar y validación *fail-fast* de `JWT_SECRET` en producción | `internal/auth/service.go`, `internal/config/config.go`, `cmd/api/main.go` | ✅ Completado |
| B2 | Privacidad API | DTO `StoreResponse` sin exponer `bot_token` en claro (`json:"-"` en dominio + preview enmascarado por rol) | `internal/domain/store.go`, `internal/stores/handler.go` | ✅ Completado |
| B3 | Autorización | `RequireRole` en mutaciones administrativas y `ResolveStoreID` multi-tienda para `superadmin` | `internal/auth/middleware.go`, `inventory`, `shipping`, `stores`, `sales`, `customers`, `dashboard`, `notifications`, `chat` | ✅ Completado |
| B4 | Auth / Webhook | `ConstantTimeCompare` + `X-Store-ID` en `ServiceToken`, `GetActiveByBotToken` indexado, `X-Telegram-Bot-Api-Secret-Token`, `CORS_ALLOWED_ORIGINS` y `TRUSTED_PROXIES` | `internal/auth`, `stores`, `telegram`, `platform/http/router.go`, `rate_limit.go` | ✅ Completado |
| C1 | Manejo Errores | Errores de dominio tipados (`domain/errors.go`) + `HTTPErrorHandler` + helpers `httputil` (500 → 404/400) | `internal/domain/errors.go`, `internal/platform/http/*`, `tests/handlers/` | ✅ Completado |
| C2 | Arquitectura | Extraer Composition Root a `internal/app` y desacoplar `router.go` de `*gorm.DB` | `internal/app/container.go`, `internal/platform/http/router.go`, `cmd/api/main.go` | ✅ Completado |
| C3 | Desacoplamiento | Limpiar *type assertions*, dependencias cruzadas, `datatypes.JSON` (`domain.JSON`), interfaz `dashboard.Repository` y nombres `*GormRepository` | `internal/domain/json.go`, `telegram`, `chat`, `customers`, `sales`, `shipping`, `dashboard` | ✅ Completado |
| C4 | Operaciones | `PingContext`, `container.Close()` (`sqlDB.Close()`) en graceful shutdown y hardening multi-stage de `Dockerfile` | `cmd/api/main.go`, `internal/app/container.go`, `Dockerfile` | ✅ Completado |

