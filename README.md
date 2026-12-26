# Kallpa API

API en Go (Echo) para gestión de tiendas, clientes, inventario, ventas, envíos, chat y notificaciones.

## Requisitos

- Go 1.27+
- SQLite (incluido via driver)

## Inicio rápido (desde cero)

1. Clona el repositorio y entra al directorio:

```bash
git clone https://github.com/AlfonsoFichas-bit/kallpa-api.git
cd kallpa-api
```

> Si usas SSH: `git clone git@github.com:AlfonsoFichas-bit/kallpa-api.git`.

2. Descarga las dependencias:

```bash
go mod download
```

3. Configura las variables de entorno (opcional en desarrollo). Si no creas `.env`, la API arranca con valores por defecto (`PORT=8080`, SQLite `kallpa.db`, proveedor de IA `dummy`):

```bash
cat > .env <<'EOF'
APP_ENV=development
PORT=8080
DB_NAME=kallpa.db
LOG_LEVEL=info
JWT_SECRET=cambia-este-secreto-por-uno-largo-y-seguro
# AI_PROVIDER=deepseek
# AI_API_KEY=tu_api_key_deepseek
EOF
```

4. Inicia la API (las tablas SQLite se crean automáticamente con `AutoMigrate`):

```bash
go run ./cmd/api
```

También puedes usar el Makefile:

```bash
make run     # go run ./cmd/api
make build   # compila el binario en ./bin/api
```

O ejecutar con Docker:

```bash
docker build -t kallpa-api .
docker run --rm -p 8080:8080 -v kallpa-data:/data kallpa-api
```

5. Verifica que esté levantada:

```bash
curl http://localhost:8080/health
curl http://localhost:8080/ready
```

Respuesta esperada: `{"status":"ok"}` en `/health` y `{"status":"ready"}` en `/ready`.

## Cuenta de prueba (seeder)

Para crear una tienda demo y una cuenta con la que probar el login, ejecuta el seeder idempotente:

```bash
make seed
# o: go run ./cmd/seed
```

Variables por defecto:

| Cuenta / tienda | Valor por defecto |
|---|---|
| Tienda | `Tienda Demo` (slug `demo`) |
| Nombre | `Administrador Demo` |
| Email / contraseña | `admin@kallpa.local` / `admin1234` |
| Rol | `store_owner` asociado a la tienda demo |

El seeder aplica las migraciones automáticamente, no duplica registros si ya existen y se puede configurar con `SEED_STORE_NAME`, `SEED_STORE_SLUG`, `SEED_ADMIN_NAME`, `SEED_ADMIN_EMAIL`, `SEED_ADMIN_PASSWORD` y `SEED_ADMIN_PHONE`.

## Configuración

Variables de entorno (o `.env`):

| Variable | Default | Descripción |
|---|---|---|
| `DB_NAME` | `kallpa.db` | Nombre/archivo de base de datos SQLite |
| `APP_ENV` | `development` | Entorno de ejecución (`development` / `production`) |
| `PORT` | `8080` | Puerto del servidor |
| `LOG_LEVEL` | `info` | Nivel de log (debug/info/warn/error) |
| `JWT_SECRET` | `secret` (solo dev) | Secreto HS256 para firmar JWT (obligatorio >= 32 caracteres en `production`) |
| `SERVICE_TOKEN` | `` | Token de servicio para bot interno (soporta header `X-Store-ID`) |
| `READ_TIMEOUT` | `15s` | Timeout de lectura del servidor |
| `WRITE_TIMEOUT` | `45s` | Timeout de escritura del servidor (auto-ajustado a `AI_TIMEOUT + 10s` si es menor o igual) |
| `IDLE_TIMEOUT` | `60s` | Timeout de conexión inactiva |
| `RATE_LIMIT_REQUESTS` | `100` | Máximo de requests por ventana |
| `RATE_LIMIT_WINDOW` | `1m` | Ventana de rate limiting |
| `CORS_ALLOWED_ORIGINS` | `*` (solo dev) | Lista CSV de orígenes CORS permitidos (no admite `*` en `production`) |
| `TRUSTED_PROXIES` | `` | Lista CSV de IPs/CIDRs de proxies confiables para `X-Forwarded-For` / `X-Real-IP` |
| `AI_PROVIDER` | `dummy` (o `deepseek` si hay key) | Proveedor LLM (`deepseek` o `dummy`) |
| `AI_API_KEY` | `` | API Key del LLM (también acepta `DEEPSEEK_API_KEY`) |
| `AI_BASE_URL` | `https://api.deepseek.com/v1` | Base URL compatible con OpenAI/DeepSeek (`DEEPSEEK_BASE_URL`) |
| `AI_MODEL` | `deepseek-chat` | Modelo de chat (`DEEPSEEK_MODEL`) |
| `AI_TIMEOUT` | `25s` | Timeout HTTP hacia el proveedor LLM |
| `TELEGRAM_BASE_URL` | `https://api.telegram.org` | Base URL del servidor de Telegram Bot API |
| `TELEGRAM_WEBHOOK_SECRET` | `` | Secreto opcional para validar `X-Telegram-Bot-Api-Secret-Token` en el webhook |

## Ejecución

```bash
go run ./cmd/api
```

## Migraciones

Las migraciones se aplican automáticamente al iniciar (AutoMigrate). La base de datos se crea si no existe.

## Tests

```bash
go test ./...
go vet ./...
```

## Documentación

- Endpoints y contratos: `docs/API.md`
- Plan y matriz de paridad 1:1 con Python: `docs/PARITY_PLAN.md`
- Auditoría técnica, bugs y plan de refactorización: `docs/AUDIT_AND_REFACTOR_PLAN.md`
- Roadmap de pruebas de estrés y escalabilidad: `docs/ROADMAP.md`
- (Opcional) Swagger/OpenAPI no está incluido en esta versión.