# Backend — Go/Gin REST API

Clean-architecture REST API for the Gin Admin panel. Handles authentication, user management, RBAC, audit logging, file storage, and analytics.

## Tech stack

- **Go 1.27** + **Gin** — HTTP framework
- **PostgreSQL 17** — primary database (sqlx)
- **Redis** — token blacklist + rate limiting
- **SeaweedFS** — object storage for avatars (via its S3-compatible API)
- **Goose** — SQL migrations
- **Swaggo** — OpenAPI spec generation (served via Scalar UI)

## Configuration

A single `.env` lives in the repo root and serves both `make run` (the backend
looks in `./.env` and `../.env`) and docker compose. Real environment variables
always win over the file. From the repo root:

```bash
cp .env.example .env
```

`change-me-*` values work for local development; with `GIN_MODE=release` the
backend refuses to start while any secret still has one.

Key variables:

| Variable | Purpose |
|---|---|
| `GIN_MODE` | `release` = production: JSON logs, placeholder secrets rejected |
| `SERVER_PORT` | HTTP listen port (8080 inside the container) |
| `TRUSTED_PROXIES` | Proxy IPs/CIDRs allowed to set `X-Forwarded-For`; empty = trust nobody. Never a broad range |
| `RUN_MIGRATIONS` | `true` = apply migrations (advisory-locked) and seed the superuser at startup |
| `DB_*` | PostgreSQL connection |
| `REDIS_HOST`, `REDIS_PORT` | Redis connection |
| `SEAWEEDFS_HOST`, `SEAWEEDFS_PORT` | SeaweedFS S3 gateway **inside Docker network** |
| `SEAWEEDFS_PUBLIC_HOST` | SeaweedFS S3 host **visible to the browser** (for presigned URLs) |
| `SEAWEEDFS_ACCESS_KEY`, `SEAWEEDFS_SECRET_KEY` | S3 credentials (also used by the SeaweedFS container) |
| `SECRET_KEY` | JWT signing secret (min 32 chars) |
| `JWT_EXPIRY_MINUTES` | Access token lifetime (default 15) |
| `ADMIN_DEFAULT_PHONE` | Phone of the seeded superuser (no built-in default; empty = no seeding) |
| `ADMIN_DEFAULT_PASSWORD` | Password of the seeded superuser (empty = no seeding) |

> `SEAWEEDFS_HOST` and `SEAWEEDFS_PUBLIC_HOST` serve different purposes: the backend uses `SEAWEEDFS_HOST` to connect to SeaweedFS internally (e.g., `seaweedfs` in Docker), while presigned URLs returned to clients use `SEAWEEDFS_PUBLIC_HOST` (e.g., `localhost:8333`).

## Running locally

```bash
# Start dependencies (postgres, redis, seaweedfs) via docker compose or locally
# then:
make run
```

API will be available at `http://localhost:<SERVER_PORT>`.
API docs (Scalar): `http://localhost:<SERVER_PORT>/docs`

## Commands

```bash
make build           # compile bin/api and bin/migrate
make run             # go run cmd/api/main.go
make test            # go test -v ./...
make test-race       # go test -race -count=1 ./... (what CI runs)
make lint            # golangci-lint run ./...
make swag            # regenerate docs/ from source annotations

make migrate-up      # apply pending migrations (advisory-locked) + seed superuser
make migrate-down    # rollback last migration
make migrate-status  # show migration state
make migrate-create name=create_something_table
```

## Architecture

```
cmd/
  api/main.go        entrypoint — loads config, wires deps, starts HTTP
  migrate/main.go    goose migration runner
config/config.go     env-based config (reads Docker secrets first)
internal/
  domain/            entities + repository interfaces (no external deps)
  application/       business logic use-cases (depend only on domain)
  infrastructure/
    postgres/        sqlx repository implementations
    redis/           token blacklist + rate limit
    seaweedfs/       object storage (S3 API)
    http/
      router.go      Gin setup, middleware wiring, route registration
      handler/       thin HTTP handlers
      middleware/    auth, audit, roles, rate-limit, body limit, metrics, request id
pkg/errors/          sentinel error values
migrations/          goose SQL files
docs/                generated Swagger/OpenAPI spec
```

All dependency wiring happens in `router.go:buildDeps()`. Handlers never call infrastructure directly.

## API overview

| Method | Path | Auth | Description |
|---|---|---|---|
| POST | `/api/v1/auth/login` | — | Login, returns token pair |
| POST | `/api/v1/auth/logout` | Bearer | Blacklist tokens |
| POST | `/api/v1/auth/refresh` | — | Refresh access token |
| GET | `/api/v1/users/me` | Bearer | Own profile |
| PATCH | `/api/v1/users/me` | Bearer | Partial update of own profile |
| GET | `/api/v1/users` | Admin | List users (paginated, search) |
| POST | `/api/v1/users` | Admin | Create user |
| PATCH | `/api/v1/users/:id` | Admin | Update user |
| DELETE | `/api/v1/users/:id` | Admin | Soft-delete user |
| GET | `/api/v1/users/stats` | Admin | Analytics (total, active, admins, new) |
| GET | `/api/v1/audit` | Admin | Audit log (paginated) |
| GET | `/health` | — | Health check (db, redis, storage); 503 when degraded |

Full interactive docs: `http://localhost:<SERVER_PORT>/docs`

## Middleware chain

All requests: `RequestID → Metrics → CORS → BodySizeLimit`

- `/api/v1/auth/*`: `AuditMid` (`/login` adds `LoginRateLimit`, `/me` adds `AuthMid`)
- `/api/v1/users/*`: `AuthMid → AuditMid`; admin routes add `RequireRoleLevel(admin)`
- `/api/v1/audit`: `AuthMid → RequireRoleLevel(admin) → AuditMid`
- `/debug/pprof/*`: `AuthMid → RequireRoleLevel(admin)`
- `/metrics`: static bearer token (`METRICS_TOKEN`), disabled when unset

`AuthMid` also rejects blacklisted (logged-out) tokens.

## Role levels

`user (1) < admin (2) < superuser (3)` — enforced by `RequireRoleLevelMiddleware`.

Token auth accepts `Authorization: Bearer <token>` only (no cookies, so no CSRF surface).

## Database schema

One init migration (`migrations/00001_init.sql`); add new ones with `make migrate-create`.

- `users` — UUIDv7 PK, phone (unique among live rows), bcrypt password, role, photo URL,
  soft-delete via `deleted_at`, `version` for optimistic locking
- `audit_logs` — serial PK, nullable `user_id` FK (NULL = anonymous request, `ON DELETE SET NULL`),
  action/entity/entity_id, client_ip, user_agent, status