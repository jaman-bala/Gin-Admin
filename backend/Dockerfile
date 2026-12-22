# ── Build ─────────────────────────────────────────────────────────────────────
FROM golang:1.27-alpine AS builder

WORKDIR /src

# Dependencies first so this layer is cached until go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# docs/ (Swagger) is committed, so no swag step here. Static binaries:
# CGO is not needed and the runtime image has no libc toolchain.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# ── Runtime ───────────────────────────────────────────────────────────────────
FROM alpine:3.22

RUN addgroup -S -g 10001 app && adduser -S -D -H -u 10001 -G app app

WORKDIR /app

# Migrations run in-process when RUN_MIGRATIONS=true (guarded by a Postgres
# advisory lock, so several replicas can start together), or as a separate
# step with `/app/migrate up`. Both read SQL files from ./migrations.
COPY --from=builder /out/api /out/migrate /app/
COPY migrations/ /app/migrations/

USER app:app

EXPOSE 8080

# Shell form so ${SERVER_PORT} expands at check time; busybox wget is built in.
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 \
    CMD wget -qO- http://127.0.0.1:${SERVER_PORT:-8080}/health > /dev/null || exit 1

ENTRYPOINT ["/app/api"]
