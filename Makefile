# Auric — Makefile.
#
# Requires Go 1.27 (see go.mod: go 1.26, toolchain go1.27.4). If Go is
# not on PATH, point GO at it, e.g. `make GO=$HOME/.local/go/bin/go build`.

GO ?= go
BIN_DIR := bin

.PHONY: setup build test test-race vet fmt run migrate docker-build clean

setup: ## Download module dependencies.
	$(GO) mod download
	$(GO) mod tidy

build: ## Build all packages and binaries into bin/.
	$(GO) build ./...
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/auric-server ./cmd/server
	$(GO) build -o $(BIN_DIR)/auric ./cmd/cli
	$(GO) build -o $(BIN_DIR)/auric-migrate ./cmd/migrate

test: ## Run the test suite.
	$(GO) test ./...

test-race: ## Run the test suite with the race detector.
	$(GO) test -race ./...

vet: ## Run go vet.
	$(GO) vet ./...

fmt: ## Format code and check formatting.
	gofmt -l -w .
	$(GO) vet ./...

run: ## Run the server locally (config from AURIC_* env / .env).
	$(GO) run ./cmd/server

migrate: ## Apply app database migrations.
	$(GO) run ./cmd/migrate

docker-build: ## Build the Docker image.
	docker build -t auric:latest .

clean: ## Remove build output and local data (does NOT touch git).
	rm -rf $(BIN_DIR)
