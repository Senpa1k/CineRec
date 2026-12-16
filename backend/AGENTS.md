# Backend guidance

- The backend uses Go's standard library. Keep HTTP behavior explicit in handlers and route with `http.ServeMux`.
- Organize private packages by layer under `internal/`: models, services, repositories, handlers, routes, and httpx.
- Group HTTP handlers, their request/response DTOs, and private HTTP helpers by domain in one file per domain (for example, `movie_handler.go` and `user_handler.go`). Keep the shared `Server`, composed service interface, and constructor in `handlers/server.go`. Avoid one file per endpoint.
- Keep business rules in services, storage and synchronization in repositories, and domain types/errors in models. Declare interfaces in consuming packages; wire dependencies explicitly in `cmd/api`.
- Prefer the standard library and avoid generic HTTP abstractions, custom routing, DI containers, or speculative infrastructure.
- Keep unit tests next to their Go packages. Place PostgreSQL integration tests under `tests/integration/` using public repository APIs; reserve `tests/e2e/` for future end-to-end tests. Use an explicitly configured `TEST_DATABASE_URL` and isolated schemas for database tests.
- Run formatting, build, vet, unit and race checks from this module after backend changes.
- Start the backend with `go run ./cmd/api`; no frontend toolchain or build step is required.
