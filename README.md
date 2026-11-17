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
- (Opcional) Swagger/OpenAPI no está incluido en esta versión.