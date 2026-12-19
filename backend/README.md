# CineRec backend

A small movie catalog API built with Go's standard `net/http` package. The backend has no frontend build step. It uses Chi middleware and httplog with the standard HTTP router.

## Run

```sh
go run ./cmd/api
```

The server listens on `:8080` by default. Set `HTTP_ADDR` to use another address.
Set `REFRESH_TOKEN_TTL` to configure the refresh-token lifetime using Go duration syntax (for example, `720h`); it defaults to 30 days.

## Architecture

The application uses a layer-based layout under `internal/`:

- `models`: domain types, filters, and shared domain errors.
- `services`: business logic and repository contracts.
- `repositories`: concrete storage implementations.
- `handlers`: shared `Server` and service contracts in `server.go`; HTTP methods, request/response DTOs, and private helpers grouped in one file per domain, e.g. `movie_handler.go`.
- `routes`: HTTP routing and middleware composition.
- `httpx`: JSON and query helpers.

`cmd/api` is the composition root and owns the HTTP server lifecycle.

## API

The OpenAPI contract for the currently registered HTTP endpoints is in [`openapi/openapi.yaml`](openapi/openapi.yaml).

- `GET /api/movies` lists movies. Optional filters: `year`, `min_year`, `max_year`, `q`, `limit`, `page`, `sort`, and `order`.
- `GET /api/movies/{id}` returns one movie.
- `POST /api/movies` creates a movie from `{"title":"...","year":2024}` and requires `Authorization: Bearer <access-token>`.
- `GET /api/about` and `GET /api/about_native` return CineRec application information.
- `GET /api/version` returns the application version.
- `POST /api/auth/register` creates an account from `{"email":"...","password":"..."}`.
- `POST /api/auth/login` verifies credentials and returns an HS256 access token (15 minutes), a refresh token, `token_type`, `expires_in` in seconds and public user data. The refresh token is stored as a SHA-256 hash with the configured session lifetime. Set `JWT_SECRET` to the Base64 encoding of at least 32 cryptographically random bytes in the local `.env` (for example, generate with `openssl rand -base64 32`).
- `POST /api/auth/refresh` accepts `{"refresh_token":"..."}` and rotates the refresh token, returning new access and refresh tokens. Invalid, expired, revoked, or reused refresh tokens return `401`.
- `POST /api/auth/logout` accepts `{"refresh_token":"..."}` and revokes that session. It does not require an access token and returns `204` even if the session was already revoked or is unknown.
- `POST /api/auth/logout-all` requires `Authorization: Bearer <access-token>`, revokes all sessions for that user and returns `204`.
- `GET /api/users/me` requires `Authorization: Bearer <access-token>` and returns the authenticated user's `id` and `email`.
The catalog and users are stored in PostgreSQL.

## Verify

```sh
go build ./...
go vet ./...
go test ./...
go test -race ./...
```

Unit tests live alongside the code they cover. PostgreSQL integration tests live in
`tests/integration/`; future end-to-end tests belong in `tests/e2e/`.

Integration tests are skipped unless `TEST_DATABASE_URL` is set to a dedicated test database.
With that environment variable configured, run:

```sh
go test -count=1 -v ./tests/integration/...
```

The database tests create and clean up their own schemas.
