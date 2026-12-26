# Kallpa API

API en Go (Echo) para gestión de tiendas, clientes, inventario, ventas, envíos, chat y notificaciones.

## Requisitos

- Go 1.27+
- SQLite (incluido via driver)

## Configuración

Variables de entorno (o `.env`):

| Variable | Default | Descripción |
|---|---|---|
| `DB_NAME` | `kallpa.db` | Nombre/archivo de base de datos SQLite |
| `PORT` | `8080` | Puerto del servidor |
| `LOG_LEVEL` | `info` | Nivel de log (debug/info/warn/error) |
| `JWT_SECRET` | `secret` (dev) | Secreto para firmar JWT |
| `SERVICE_TOKEN` | `` | Token de servicio para bot interno |
| `READ_TIMEOUT` | `15s` | Timeout de lectura del servidor |
| `WRITE_TIMEOUT` | `15s` | Timeout de escritura del servidor |
| `IDLE_TIMEOUT` | `60s` | Timeout de conexión inactiva |
| `RATE_LIMIT_REQUESTS` | `100` | Máximo de requests por ventana |
| `RATE_LIMIT_WINDOW` | `1m` | Ventana de rate limiting |
| `AI_PROVIDER` | `dummy` (o `deepseek` si hay key) | Proveedor LLM (`deepseek` o `dummy`) |
| `AI_API_KEY` | `` | API Key del LLM (también acepta `DEEPSEEK_API_KEY`) |
| `AI_BASE_URL` | `https://api.deepseek.com/v1` | Base URL compatible con OpenAI/DeepSeek (`DEEPSEEK_BASE_URL`) |
| `AI_MODEL` | `deepseek-chat` | Modelo de chat (`DEEPSEEK_MODEL`) |
| `AI_TIMEOUT` | `25s` | Timeout HTTP hacia el proveedor LLM |
| `TELEGRAM_BASE_URL` | `https://api.telegram.org` | Base URL del servidor de Telegram Bot API |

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
- (Opcional) Swagger/OpenAPI no está incluido en esta versión.