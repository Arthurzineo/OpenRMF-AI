.DEFAULT_GOAL := help

ROOT_DIR := $(patsubst %/,%,$(dir $(abspath $(lastword $(MAKEFILE_LIST)))))
BACKEND_DIR := $(ROOT_DIR)/backend

.PHONY: run build test lint migrate-up migrate-down migrate-version docker-up docker-down docker-up-postgres docker-logs seed seed-demo seed-demo-reset help

run:          ## Run backend locally (requires Postgres up via 'make docker-up postgres')
	cd "$(BACKEND_DIR)" && go run ./cmd/api

build:        ## Compile backend binaries to backend/bin/
	cd "$(BACKEND_DIR)" && mkdir -p bin && go build -o bin/api ./cmd/api && go build -o bin/migrate ./cmd/migrate

test:        ## Run go test ./... in backend/
	cd "$(BACKEND_DIR)" && go test ./...

lint:        ## Run golangci-lint (graceful message if not installed)
	command -v golangci-lint >/dev/null 2>&1 && (cd "$(BACKEND_DIR)" && golangci-lint run) || echo "golangci-lint not installed; install with: go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest"

migrate-up:   ## Apply pending migrations (uses backend/cmd/migrate)
	cd "$(BACKEND_DIR)" && go run ./cmd/migrate up

migrate-down: ## Roll back ONE migration step
	cd "$(BACKEND_DIR)" && go run ./cmd/migrate down

migrate-version: ## Show current migration version
	cd "$(BACKEND_DIR)" && go run ./cmd/migrate version

docker-up:    ## docker compose up -d (whole stack)
	cd "$(ROOT_DIR)" && docker compose up -d

docker-down:  ## docker compose down
	cd "$(ROOT_DIR)" && docker compose down

docker-up-postgres: ## docker compose up -d postgres (only DB; useful for 'go run')
	cd "$(ROOT_DIR)" && docker compose up -d postgres

docker-logs:  ## docker compose logs --tail=50 -f
	cd "$(ROOT_DIR)" && docker compose logs --tail=50 -f

seed:         ## Seed initial NIST AI RMF items (usage: make seed ORG=<uuid>)
	cd "$(BACKEND_DIR)" && go run ./cmd/seed --organization-id $(ORG)

seed-demo:    ## Seed the Acme AI demo dataset idempotently
	cd "$(BACKEND_DIR)" && go run ./cmd/seed_demo

seed-demo-reset: ## Delete and recreate the Acme AI demo dataset
	cd "$(BACKEND_DIR)" && go run ./cmd/seed_demo --reset

help:         ## Print this help
	awk -F ':.*## ' '/^[A-Za-z0-9_.-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' "$(lastword $(MAKEFILE_LIST))"
