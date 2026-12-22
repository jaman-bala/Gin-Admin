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
| `ADMIN_DEFAULT_EMAIL` | Email of the seeded superuser (no built-in default) |
| `ADMIN_DEFAULT_PHONE` | Phone of the seeded superuser (no built-in default) |
| `ADMIN_DEFAULT_PASSWORD` | Password of the seeded superuser. Seeding needs it plus at least one of email/phone; otherwise it is skipped |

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

Feature modules on top of a shared platform. Each module owns its whole
vertical slice (domain, use cases, persistence, HTTP); `internal/app` is the
only place that knows about all of them.

```
cmd/
  api/main.go          entrypoint: config, DB, optional migrate + seed, HTTP server
  migrate/main.go      goose runner (`up` also seeds the superuser)
internal/
  app/                 composition root: Gin engine, global middleware, builds
                       modules in dependency order, mounts their routes; /health
  platform/            shared technical code, knows nothing about modules
    config/            env-based config (reads Docker secrets first)
    postgres/          connection, migrations, TxManager, Base repo helpers
    redis/             cache client (Lua counters for rate limits)
    seaweedfs/         object storage (S3 API)
    apperr/            error model: Kind, code, message, field details (stdlib only)
    paging/            list query (page, limit, sort) shared by handlers and repos
    httpx/             error envelope (RespondError), BindJSON, ParseListQuery,
                       QueryBool/QueryUUID, context keys, Guards
      middleware/      request id, metrics, metrics auth, body limit
    tx/ jwt/ hash/ phone/ validator/ logger/
  modules/
    user/              users: profiles, admin CRUD, role-hierarchy policy
    auth/              login/logout/refresh, JWT (token/), auth + role guards,
                       login rate limits
    audit/             audit middleware, async recorder, audit log API
    analytics/         dashboard statistics
    file/              uploads and presigned URLs (no routes)
  archtest/            test that enforces the dependency rules below
migrations/            goose SQL files
docs/                  generated Swagger/OpenAPI spec
```

### Module anatomy

```
modules/<name>/
  domain/       entities + repository interfaces; no gin, sqlx, redis, S3
  usecase/      business logic; depends on domain and on small consumer-side
                interfaces it declares itself (Cache, FileService, ...)
  repository/   sqlx implementations of the domain interfaces (embed postgres.Base)
  handler/      thin Gin handlers and the module's middleware
  module.go     New(deps...) builds the module; RegisterRoutes(api, httpx.Guards)
                mounts its routes; small getters expose what other modules need
```

A module that needs nothing from a layer simply leaves it out (file has no
handler, auth has no repository).

### Dependency rules

Enforced by `internal/archtest` (plain `go test`, runs in CI):

1. `platform/**` never imports `modules/**` or `app`.
2. `domain` imports no HTTP/storage library and no other layer.
3. `usecase` imports no HTTP/storage library, no repository/handler and no
   `platform/{postgres,redis,seaweedfs,httpx}`.
4. `repository` imports no gin, usecase or handler.
5. `handler` imports no repository and no storage library.
6. Module A may import module B only as `modules/B/domain`.
7. A module's root package is imported only by `internal/app` (and `cmd/`).

Wiring happens only in module `New` functions and in `internal/app`. Handlers
never call infrastructure directly.

## API overview

Errors, validation, list parameters and status codes follow
[API conventions](../docs/guidelines/api.md): every error is
`{"error": {"code", "message", "details", "request_id"}}`.

| Method | Path | Auth | Success | Description |
|---|---|---|---|---|
| POST | `/api/v1/auth/login` | — | 200 | Login by email or phone (`login` + `password`), returns token pair |
| POST | `/api/v1/auth/logout` | Bearer | 204 | Blacklist tokens |
| POST | `/api/v1/auth/refresh` | — | 200 | Rotate the token pair |
| GET | `/api/v1/users/me` | Bearer | 200 | Own profile |
| PATCH | `/api/v1/users/me` | Bearer | 200 | Partial update of own profile |
| GET | `/api/v1/users` | Admin | 200 | List users: `page`, `limit`, `sort`, `search`, `is_active` |
| POST | `/api/v1/users` | Admin | 201 | Create user |
| GET | `/api/v1/users/:id` | Admin | 200 | Get user |
| PATCH | `/api/v1/users/:id` | Admin | 200 | Update user |
| DELETE | `/api/v1/users/:id` | Admin | 204 | Soft-delete user |
| GET | `/api/v1/users/stats` | Admin | 200 | Analytics (total, active, inactive, admins, new_this_month) |
| GET | `/api/v1/audit` | Admin | 200 | Audit log: `page`, `limit`, `sort`, `entity_id` |
| GET | `/health` | — | 200 | Health check (db, redis, storage); 503 when degraded |

Full interactive docs: `http://localhost:<SERVER_PORT>/docs`

## Middleware chain

All requests: `RequestID → Logger → Recovery → Metrics → CORS → BodySizeLimit`.
Unknown routes answer `404 ROUTE_NOT_FOUND`, a wrong method on a known route
`405 METHOD_NOT_ALLOWED`, a panic `500 INTERNAL_ERROR` (all in the envelope).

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

Migrations live in `migrations/` (`00001_init.sql`, `00002_users_email.sql`); add new ones
with `make migrate-create`.

- `users` — UUIDv7 PK, email and phone (login identifiers: `''` = not set, at least one
  required by `ck_users_contact_present`, each unique among live rows that have it, email
  stored lower-cased), bcrypt password, role, photo URL, soft-delete via `deleted_at`,
  `version` for optimistic locking
- `audit_logs` — serial PK, nullable `user_id` FK (NULL = anonymous request, `ON DELETE SET NULL`),
  action/entity/entity_id, client_ip, user_agent, status