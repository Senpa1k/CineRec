# CineRec backend

A small movie catalog API built with Go's standard `net/http` package. The backend has no frontend build step. It uses Chi middleware and httplog with the standard HTTP router.

## Run

```sh
go run ./cmd/api
```

The server listens on `:8080` by default. Set `HTTP_ADDR` to use another address.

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

- `GET /api/movies` lists movies. Optional filters: `year`, `q`, and `limit`.
- `GET /api/movies/{id}` returns one movie.
- `POST /api/movies` creates a movie from `{"title":"...","year":2024}`.
- `GET /api/about` and `GET /api/about_native` return CineRec application information.
- `GET /api/version` returns the application version.
- `POST /api/auth/register` creates an account from `{"email":"...","password":"..."}`.
- `POST /api/auth/login` verifies credentials and returns an HS256 access token (15 minutes), `tokenType`, `expiresIn` in seconds and public user data. Set `JWT_SECRET` to the Base64 encoding of at least 32 cryptographically random bytes in the local `.env` (for example, generate with `openssl rand -base64 32`). Refresh tokens and protected routes are not implemented yet.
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
