# API Conventions

Every endpoint under `/api/v1` follows the rules below. They are enforced by
shared helpers in `backend/internal/platform` (`apperr`, `httpx`, `paging`),
so a new module gets them by using those helpers, not by re-implementing them.

## Error envelope

Every error response of the API, whatever produced it (handler, middleware,
unknown route, panic), has the same shape:

```json
{
  "error": {
    "code": "VALIDATION_FAILED",
    "message": "request validation failed",
    "details": [
      { "field": "password", "code": "strong_password", "message": "at least 8 characters with upper-case, lower-case and a digit" },
      { "field": "role", "code": "oneof", "message": "must be one of: user, admin, superuser" }
    ],
    "request_id": "0198f6c2-7b1e-7a2b-8c3d-1234567890ab"
  }
}
```

- `code` is stable and machine-readable: clients branch on it. It never changes
  for an existing error.
- `message` is for humans and may change; do not parse it.
- `details` is present only for input errors (one entry per rejected field or
  query parameter).
- `request_id` equals the `X-Request-ID` response header. **Quote it in bug
  reports**: the server log line for that request carries the same id.

Unexpected failures (a database error, a panic) are logged server-side with
the request id and answered with `500 INTERNAL_ERROR`; the original error text
never reaches the client.

## Kind -> HTTP status

An error's *kind* (`apperr.Kind`) is transport-agnostic; `httpx.StatusOf` maps it:

| Kind | Status |
|---|---|
| `KindInvalid` | 400 Bad Request |
| `KindUnauthorized` | 401 Unauthorized |
| `KindForbidden` | 403 Forbidden |
| `KindNotFound` | 404 Not Found |
| `KindMethodNotAllowed` | 405 Method Not Allowed |
| `KindConflict` | 409 Conflict |
| `KindTooLarge` | 413 Payload Too Large |
| `KindTooManyRequests` | 429 Too Many Requests |
| `KindInternal` (zero value) | 500 Internal Server Error |

401 means "your credentials/session are not valid" and clients react by
refreshing the token or logging out. Do not use it for anything else (a wrong
`current_password` on a profile update is a 400 on that field).

## Declaring and returning errors in a module

Each module declares its errors as sentinels in `modules/<name>/domain/errors.go`
(domain and use cases may import `platform/apperr`, it is stdlib-only):

```go
package domain

import "github.com/jaman-bala/Gin-Admin/backend/internal/platform/apperr"

var ErrInvoiceNotFound = apperr.New(apperr.KindNotFound, "INVOICE_NOT_FOUND", "invoice not found")
```

Repositories and use cases return them, wrapped or not
(`fmt.Errorf("load invoice: %w", domain.ErrInvoiceNotFound)` keeps working:
`errors.Is` compares by pointer identity, `errors.As` extracts the code).
Field-level input problems found by business logic use a fresh value:

```go
return apperr.Validation(apperr.FieldError{Field: "due_date", Code: "invalid", Message: "must be in the future"})
```

The handler only forwards:

```go
inv, err := h.usecase.Get(ctx, id)
if err != nil {
    httpx.RespondError(c, err) // status, code, message, details, request_id
    return
}
```

`httpx` knows nothing about modules; never add a module-specific `switch` there.

## Current error codes

| Code | Status | Declared in |
|---|---|---|
| `VALIDATION_FAILED` | 400 | `platform/apperr` (`Validation`, `CodeValidationFailed`) |
| `INVALID_JSON` | 400 | `platform/apperr` |
| `INVALID_ID` | 400 | `platform/apperr` |
| `INVALID_PATCH_FIELD` | 400 | `modules/user/domain` |
| `UNAUTHENTICATED` | 401 | `platform/apperr` (handler found no caller: route mis-wired) |
| `INVALID_CREDENTIALS` | 401 | `modules/auth/domain` |
| `INVALID_TOKEN` | 401 | `modules/auth/domain` (refresh/logout with a bad token) |
| `AUTH_TOKEN_MISSING` | 401 | `modules/auth/domain` (no `Authorization: Bearer`) |
| `AUTH_TOKEN_INVALID` | 401 | `modules/auth/domain` (bad, expired or revoked access token) |
| `AUTH_ROLE_MISSING` | 401 | `modules/auth/domain` |
| `METRICS_TOKEN_INVALID` | 401 | `platform/httpx/middleware` (`/metrics` only) |
| `AUTH_INSUFFICIENT_PRIVILEGES` | 403 | `modules/auth/domain` (role guard on admin routes) |
| `INSUFFICIENT_ROLE` | 403 | `modules/user/domain` (acting on / assigning a higher role) |
| `ACCOUNT_BLOCKED` | 403 | `modules/user/domain` |
| `USER_NOT_FOUND` | 404 | `modules/user/domain` |
| `ROUTE_NOT_FOUND` | 404 | `platform/apperr` (also `/metrics` when disabled) |
| `METHOD_NOT_ALLOWED` | 405 | `platform/apperr` |
| `USER_PHONE_TAKEN` | 409 | `modules/user/domain` |
| `USER_EMAIL_TAKEN` | 409 | `modules/user/domain` |
| `LAST_SUPERUSER` | 409 | `modules/user/domain` |
| `STALE_WRITE` | 409 | `platform/apperr` (optimistic lock lost) |
| `REQUEST_TOO_LARGE` | 413 | `platform/apperr` |
| `TOO_MANY_ATTEMPTS` | 429 | `modules/auth/domain` (per-account login budget) |
| `RATE_LIMIT_EXCEEDED` | 429 | `modules/auth/domain` (per-IP login limit, sends `Retry-After`) |
| `INTERNAL_ERROR` | 500 | `platform/apperr` |

## Request bodies: `httpx.BindJSON`

```go
var req usecase.InvoiceCreateDTO
if !httpx.BindJSON(c, &req) {
    return // the envelope is already written
}
```

- Validation rules live in `validate:"..."` struct tags (go-playground
  validator, plus the custom `strong_password`).
- A failed rule -> `400 VALIDATION_FAILED`, one detail per field. `field` is the
  JSON name (`first_name`, not `FirstName`), `code` is the validator tag
  (`required`, `required_without`, `e164`, `oneof`, `strong_password`, `min`, `max`, `email`, `uuid`;
  anything else gets the message `failed validation: <tag>`).
- Wrong JSON type (`"age": "old"`) -> `400 VALIDATION_FAILED`, detail code `type`,
  message `wrong type, expected number`.
- Malformed JSON, empty or truncated body -> `400 INVALID_JSON`.
- Body over `SERVER_MAX_BODY_MB` -> `413 REQUEST_TOO_LARGE` (refused up front when
  `Content-Length` says so, otherwise when the read hits the cap).
- Unknown fields are accepted and ignored (forward compatibility).
- Raw library error texts are never echoed.

## Login identifiers: email and phone

A user has an email, a phone, or both; never neither.

- `POST /api/v1/auth/login` takes `{"login": "...", "password": "..."}`. `login`
  containing `@` is an email (case-insensitive, surrounding spaces ignored; a
  bare address only, `Bob <b@x.y>` is rejected), anything else a phone (spaces,
  dashes and a missing `+` are tolerated, the result must be E.164). Anything
  else is `400 VALIDATION_FAILED` with field `login`, code `invalid`. The old
  `phone` field is gone: a body with only `phone` is a `400` (`login` required).
- Emails are stored lower-cased, phones in E.164 with `+`; both are unique among
  live (not deleted) users: `409 USER_EMAIL_TAKEN` / `409 USER_PHONE_TAKEN`.
- Create (`POST /users`): at least one of `email` and `phone`. With neither,
  both fields get a detail (code `required_without`).
- Update (`PATCH /users/:id`, `PATCH /users/me`): an omitted or `null` field
  keeps its value, `""` **clears** it, any other value must be valid (detail
  code `email` or `e164`). Clearing the last one left is a `400` with a
  `required` detail for both `email` and `phone`.

## Lists

Every list endpoint takes the same query parameters, parsed by
`httpx.ParseListQuery(c, allowedSort...)`:

| Parameter | Default | Rule |
|---|---|---|
| `page` | 1 | integer >= 1 |
| `limit` | 10 | integer 1..100 |
| `sort` | endpoint default | comma-separated fields, `-` prefix = descending, at most 3, each from the endpoint's whitelist |

Parsing is **strict**: a bad value is a `400 VALIDATION_FAILED` with a detail
for that parameter (`page`, `limit` or `sort`), never silently replaced by a
default. An empty parameter (`?page=`) counts as absent. Typed filters use the
strict helpers `httpx.QueryBool` (only `true`/`false`) and `httpx.QueryUUID`.

Repositories build `ORDER BY` with `postgres.OrderBy(sort, columns, fallback, tieBreaker)`:
only columns from the whitelist map reach the SQL text, and a unique tie-breaker
(`id DESC`) is always appended so pages never repeat or skip rows.

Response shape, for every list:

```json
{ "items": [ ... ], "total": 42, "page": 1, "limit": 10 }
```

Current lists:

| Endpoint | Sort fields (default) | Filters |
|---|---|---|
| `GET /api/v1/users` | `created_at`, `last_name`, `first_name`, `phone`, `email` (`-created_at`) | `search` (name, phone, email), `is_active` |
| `GET /api/v1/audit` | `created_at` (`-created_at`) | `entity_id` |

In audit entries `user_id` and `entity_id` are `null` when there is none
(anonymous login/refresh/logout requests, collection routes).

## Status codes

- `200` with the resource for reads and updates (`PATCH`).
- `201` with the created resource on create.
- `204 No Content`, empty body, on delete and on logout.
- `409` for duplicates (`USER_EMAIL_TAKEN`, `USER_PHONE_TAKEN`), business-rule conflicts
  (`LAST_SUPERUSER`) and lost optimistic-lock races (`STALE_WRITE`: reload and retry).
- Deleting something that does not exist (or is already deleted) is `404`, not `204`.

## Swagger

DTOs used in annotations carry a clean schema name (`} // @name UserResponse`)
and every handler documents its error responses with `httpx.ErrorResponse`.
Regenerate with `make swag` (from `backend/`).
