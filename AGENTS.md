# kallpa-api

## Testing

All tests MUST live under the `tests/` directory, organized by the component they exercise:

- `tests/handlers/` — HTTP handler tests (package `handlers_test`).
- `tests/services/` — service-layer tests (package `services_test`).
- `tests/integration/` — end-to-end / cross-module flow tests (package `integration`).
- `tests/platform/...` — platform/infrastructure tests (e.g. router), mirroring `internal/`.

Do NOT add `*_test.go` files inside `internal/`, `cmd/`, or any other source package. Co-located tests are not used in this project; keep tests in `tests/` so they stay organized in one place.

When adding a new test, place it in the matching subfolder of `tests/` and reuse the existing mock helpers (`Mock*Repository`, etc.) defined in `tests/.../mock_*_test.go`.

Run the full suite with:

```bash
go test ./...
go vet ./...
```