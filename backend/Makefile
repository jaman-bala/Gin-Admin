.PHONY: build run test test-race lint migrate-up migrate-down migrate-status migrate-create swag gen

# Build the application
build:
	go build -o bin/api ./cmd/api
	go build -o bin/migrate ./cmd/migrate

# Generate swagger docs. Runs the swag version pinned in go.mod, so nothing
# has to be installed and everyone generates identical output.
SWAG_VERSION := $(shell go list -m -f '{{.Version}}' github.com/swaggo/swag)
swag:
	go run github.com/swaggo/swag/cmd/swag@$(SWAG_VERSION) init -g cmd/api/main.go

# Full codegen: swagger → TypeScript types (run after adding/editing Go handlers)
gen: swag
	cd ../frontend && pnpm --filter @workspace/api-spec run codegen

# Run the application
run:
	go run cmd/api/main.go

# Run tests
test:
	go test -v ./...

# Run tests exactly as CI does (race detector, no test cache)
test-race:
	go test -race -count=1 ./...

# Lint (golangci-lint v2, see .golangci.yml)
lint:
	golangci-lint run ./...

# Database migrations
migrate-up:
	go run cmd/migrate/main.go up

migrate-down:
	go run cmd/migrate/main.go down

migrate-status:
	go run cmd/migrate/main.go status

# Create a new migration: make migrate-create name=create_users_table
migrate-create:
	go run cmd/migrate/main.go create $(name) sql
