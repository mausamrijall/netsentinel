.PHONY: help build build-agent build-server build-dashboard build-docker docker-up docker-down \
	clean lint test release install-tools

# Build variables
VERSION ?= $(shell git describe --tags --always --dirty)
BUILD_TIME = $(shell date -u '+%Y-%m-%d_%H:%M:%S')
LDFLAGS = -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -s -w"

# Directories
BIN_DIR = bin
DIST_DIR = dist

help:
	@echo "NetSentinel Build System"
	@echo "========================"
	@echo "Targets:"
	@echo "  make build              - Build all binaries"
	@echo "  make build-server       - Build server binary"
	@echo "  make build-dashboard    - Build dashboard"
	@echo "  make build-docker       - Build Docker images"
	@echo "  make docker-up          - Start Docker Compose stack"
	@echo "  make docker-down        - Stop Docker Compose stack"
	@echo "  make test               - Run tests"
	@echo "  make lint               - Run linter"
	@echo "  make clean              - Clean build artifacts"
	@echo "  make release            - Build release artifacts"
	@echo ""

# Build targets

build: build-server build-dashboard build-audit-report
	@echo "✓ All binaries built successfully"

build-server:
	@echo "Building NetSentinel Server..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) \
		-o $(BIN_DIR)/netsentinel-server-linux-amd64 ./cmd/server
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) \
		-o $(BIN_DIR)/netsentinel-server-linux-arm64 ./cmd/server
	@echo "✓ Server binaries built"

build-audit-report:
	@echo "Building Audit Report Generator..."
	@mkdir -p $(BIN_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) \
		-o $(BIN_DIR)/audit-report-linux-amd64 ./cmd/audit-report
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) \
		-o $(BIN_DIR)/audit-report-linux-arm64 ./cmd/audit-report
	@echo "✓ Audit report generator built"

build-dashboard:
	@echo "Building Next.js Dashboard..."
	cd dashboard && npm install && npm run build
	@echo "✓ Dashboard built"

build-docker:
	@echo "Building Docker images..."
	docker build -f deploy/Dockerfile.server -t netsentinel/server:$(VERSION) .
	docker build -f deploy/Dockerfile.dashboard -t netsentinel/dashboard:$(VERSION) .
	@echo "✓ Docker images built"

# Docker Compose targets

docker-up:
	@echo "Starting Docker Compose stack..."
	docker-compose -f deploy/docker-compose.yml up -d
	@echo "✓ Stack started"
	@echo "  Server: http://localhost:8080"
	@echo "  Dashboard: http://localhost:3000"
	@echo "  gRPC: localhost:50051"
	@echo "  Database: localhost:5432"

docker-down:
	@echo "Stopping Docker Compose stack..."
	docker-compose -f deploy/docker-compose.yml down
	@echo "✓ Stack stopped"

docker-logs:
	docker-compose -f deploy/docker-compose.yml logs -f

# Testing and quality targets

test:
	@echo "Running tests..."
	go test -v -race -coverprofile=coverage.out ./...
	@echo "✓ Tests passed"

test-coverage: test
	go tool cover -html=coverage.out -o coverage.html
	@echo "✓ Coverage report: coverage.html"

lint:
	@echo "Running linter..."
	golangci-lint run ./...
	@echo "✓ Lint passed"

# Cleanup

clean:
	@echo "Cleaning build artifacts..."
	rm -rf $(BIN_DIR) $(DIST_DIR) coverage.out coverage.html
	rm -rf dashboard/.next dashboard/node_modules
	@echo "✓ Clean complete"

# Release targets

release: clean build
	@echo "Preparing release v$(VERSION)..."
	@mkdir -p $(DIST_DIR)
	cp $(BIN_DIR)/* $(DIST_DIR)/
	cd $(DIST_DIR) && sha256sum * > SHA256SUMS
	@echo "✓ Release artifacts in $(DIST_DIR)/"
	@echo "  Version: $(VERSION)"
	@ls -lh $(DIST_DIR)/

# Utility targets

install-tools:
	@echo "Installing build tools..."
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@echo "✓ Tools installed"

fmt:
	@echo "Formatting code..."
	go fmt ./...
	cd dashboard && npm run lint --fix || true
	@echo "✓ Format complete"

deps:
	go mod download
	go mod verify
	cd dashboard && npm install

# Database targets

db-reset:
	@echo "Resetting database..."
	docker-compose -f deploy/docker-compose.yml exec postgres \
		psql -U postgres -c "DROP DATABASE IF EXISTS netsentinel;"
	docker-compose -f deploy/docker-compose.yml exec postgres \
		psql -U postgres -c "CREATE DATABASE netsentinel;"
	@echo "✓ Database reset"

db-migrate:
	@echo "Running database migrations..."
	go run ./cmd/server -migrate-only
	@echo "✓ Migrations complete"

# Development targets

dev:
	@echo "Starting development environment..."
	docker-compose -f deploy/docker-compose.yml up -d postgres
	@echo "Starting server in development mode..."
	go run ./cmd/server &
	@echo "Starting dashboard..."
	cd dashboard && npm run dev
	@echo "✓ Development environment ready"

dev-stop:
	docker-compose -f deploy/docker-compose.yml down

# Integration targets

version:
	@echo "Version: $(VERSION)"
	@echo "Build Time: $(BUILD_TIME)"

.DEFAULT_GOAL := help
