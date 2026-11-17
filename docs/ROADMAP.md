# Roadmap — Stress Tests y Redis

## Estado actual
La API ya cuenta con:
- Suite de tests completa (unit, servicio, repositorio, handler, integración).
- Documentación de endpoints en `docs/API.md`.
- Hardening básico pendiente (timeouts, security headers, rate limiting).

## Fase 1 — Stress Tests (próximo paso recomendado)

### Cuándo
Después de terminar documentación y hardening básico, antes de producción.

### Herramientas sugeridas
- `k6`, `vegeta` o `wrk` (sin cambios de código).

### Escenarios clave
1. `POST /v1/orders` con concurrencia (deducción de stock).
2. `GET /v1/products` (lectura).
3. `POST /v1/auth/login` (autenticación).

### Métricas a vigilar
- p95 latency
- Error rate
- Throughput (req/s)
- DB locks / deadlocks

### Integración con CI
- Ejecutar en un job separado (no en `go test`).

---

## Fase 2 — Redis (solo si hay evidencia de carga real)

### Cuándo
Solo cuando los stress tests muestren cuellos de botella reales o se necesite escalar a múltiples instancias.

### Usos posibles
1. **Rate limiting** (sliding window en Redis).
2. **Caché** (productos/tiendas con TTL corto).
3. **Sesiones/colas** (si hay múltiples instancias o jobs asíncronos).

### Riesgos de hacerlo antes
- Complejidad innecesaria.
- Sobre-optimización sin métricas.
- Tests más frágiles (dependencias externas).

---

## Secuencia recomendada

1. **Ahora**: documentación + hardening básico (timeouts, security headers, rate limiting).
2. **Siguiente**: stress tests con k6 en staging.
3. **Solo si hay cuellos de botella**: introducir Redis para rate limiting/caché.
4. **Último (si escala)**: Redis para sesiones/colas.

---

## Notas

- No agregar Redis hasta tener métricas reales de carga.
- Stress tests no deben modificar código de producción.
- Mantener la suite actual verde antes de agregar nuevas capas.