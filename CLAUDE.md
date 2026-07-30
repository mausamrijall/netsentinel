# NetSentinel Development Guide

This file contains project-specific instructions for Claude Code when working on NetSentinel.

## Project Context

**NetSentinel** is an enterprise-grade Linux Security Agent and Control Plane written in Go. It monitors socket bindings and process execution to detect shadow API endpoints, unmapped ports, and unauthorized socket access bypassing reverse proxies.

- **Technology Stack**: Go 1.26.5, mgo framework, TimescaleDB, Next.js/React
- **Phases**: 4 implementation phases (reference documentation in `reference/`)
- **Current Status**: Phase documentation complete; Phase 1 implementation in progress

## Working with Reference Documentation

The `reference/` directory contains 4 comprehensive markdown files that serve as implementation roadmaps:

1. **PHASE_1_CORE_AGENT.md** — Socket & process collection daemon
2. **PHASE_2_CORRELATION_ENGINE.md** — Nginx inspection & anomaly detection
3. **PHASE_3_INGESTION_SERVER.md** — Backend API & storage layer
4. **PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md** — Frontend, installer, reports

When implementing a phase:
1. Read the reference doc thoroughly for architecture and requirements
2. Follow the module structure and file organization
3. Implement Go code following the patterns shown in the docs
4. Write unit tests for critical paths
5. Add integration tests for multi-component flows

## Code Style & Patterns

### Go Patterns

- **Minimal allocations**: Benchmark critical paths, aim for <100 allocs per operation
- **No wrappers**: Use native Go APIs (chi routes are chi, GORM queries are GORM)
- **Dependency Injection**: Use mgo's DI container for all services
- **Error handling**: Return errors from functions, don't panic
- **Concurrency**: Use goroutines and channels, respect context cancellation

### Project-Specific Conventions

- **Package layout**: Each module (collector, inspector, etc.) is a separate `internal/` package
- **Types**: Shared types go in `types.go` files within each package
- **Interfaces**: Define contracts in `internal/telemetry/` (no circular deps)
- **Testing**: Tests live alongside code (`collector_test.go` next to `collector.go`)
- **Comments**: Only comment the WHY, not the WHAT; avoid docstrings for obvious functions

### mgo Integration

NetSentinel uses the mgo framework for:
- Application lifecycle management (providers, runners, shutdown)
- Dependency injection (compiled plans, zero-alloc lookups)
- Configuration management (`app.Config().Bind()`)
- HTTP routing (chi adapter)
- Database access (GORM adapter)

Providers are registered in `cmd/server/providers.go`:

```go
type databaseProvider struct{}

func (databaseProvider) Register(app appc.App) error {
	return nil
}

func (databaseProvider) Boot(ctx context.Context, app appc.App) error {
	// Initialize database, run migrations, bind to DI container
	app.Bind("db", db)
	return nil
}
```

## Phase Implementation Checklist

When working on a phase, follow this checklist:

### Planning Phase
- [ ] Read the reference documentation thoroughly
- [ ] Identify all modules and their responsibilities
- [ ] List required data types and interfaces
- [ ] Plan test strategy (unit, integration, benchmarks)

### Implementation Phase
- [ ] Create module directories and type definitions (`types.go`)
- [ ] Implement core logic following reference code examples
- [ ] Add comprehensive unit tests (aim for >80% coverage)
- [ ] Run benchmarks and optimize allocations
- [ ] Add integration tests for multi-module flows
- [ ] Update README with implementation status

### Review & Refinement
- [ ] Code review: Check for Go idioms, error handling, concurrency safety
- [ ] Performance review: Profile hot paths, verify allocation targets
- [ ] Documentation review: Ensure comments are helpful, not obvious
- [ ] Test review: Verify edge cases are covered

## Building & Testing

### Commands

```bash
# Download dependencies
go mod download

# Build the agent
cd cmd/agent && go build -o ../../bin/netsentinel-agent .

# Build the server
cd cmd/server && go build -o ../../bin/netsentinel-server .

# Run tests with coverage
go test -v -race -coverprofile=coverage.out ./...

# View coverage report
go tool cover -html=coverage.out

# Run benchmarks
go test -bench=. -benchmem ./...

# Build static binaries (no cgo)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/netsentinel-agent ./cmd/agent

# Lint (requires golangci-lint)
golangci-lint run ./...

# Format
go fmt ./...
goimports -w .
```

### Testing Principles

- **Unit tests**: Test functions in isolation, use mock data
- **Integration tests**: Test multiple modules together (e.g., collector → snapshot → evaluation)
- **Concurrency tests**: Use `-race` flag to detect data races
- **Benchmarks**: Profile allocations and latency on realistic data sizes
- **Table-driven tests**: Use subtests for multiple scenarios

Example structure:

```go
func TestCollectorIntegration(t *testing.T) {
	tests := []struct {
		name    string
		setup   func(*testing.T)
		assert  func(*testing.T, *SocketSnapshot)
	}{
		{
			name: "single_tcp_socket",
			setup: func(t *testing.T) {
				// Setup test environment
			},
			assert: func(t *testing.T, snap *SocketSnapshot) {
				require.Len(t, snap.Sockets, 1)
				require.Equal(t, "tcp", snap.Sockets[0].Protocol)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(t)
			// Run test
			tt.assert(t, snapshot)
		})
	}
}
```

## Database (Phase 3)

### TimescaleDB Setup

For local development:

```bash
# Run PostgreSQL with TimescaleDB via Docker
docker run -d \
  --name tsdb \
  -e POSTGRES_DB=netsentinel \
  -e POSTGRES_PASSWORD=dev \
  -p 5432:5432 \
  timescaledb/timescaledb:latest-pg15

# Connect
psql -h localhost -U postgres -d netsentinel
```

### Migration Files

Place SQL migration files in `internal/storage/migrations/`:
- `001_create_agents.sql`
- `002_create_snapshots.sql`
- `003_create_anomalies.sql`
- `004_create_alert_queue.sql`

Run migrations via goose or execute in `Boot()` via `AutoMigrate()`.

## API Development (Phase 3)

### REST Endpoints

All REST endpoints are in `internal/api/rest/`:
- `handlers.go` — HTTP handlers
- `routes.go` — Route registration
- `middleware.go` — Auth, CORS, logging middleware

Example handler:

```go
func handleIngestSnapshot(w http.ResponseWriter, r *http.Request) {
	var req SnapshotRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}

	// Validate, store, dispatch alerts
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(Response{Success: true})
}
```

### gRPC Services

Protocol Buffer definitions in `internal/api/grpc/pb/*.proto`:
- Define message types and services
- Generate Go code: `protoc --go_out=. *.proto`
- Implement services in `*_service.go` files

## Frontend Development (Phase 4)

The dashboard is a Next.js application in `dashboard/`:

```bash
# Install dependencies
cd dashboard
npm install

# Development server
npm run dev

# Build for production
npm run build
npm start

# Tests
npm test
```

### Component Structure

- `components/` — Reusable React components (TopologyMap, AnomalyTimeline, AlertCenter)
- `hooks/` — Custom React hooks (useAPI for REST calls)
- `types/` — TypeScript interfaces
- `lib/` — Utility functions (auth, parsing, formatting)
- `app/` — Next.js app router pages

### Real-Time Updates

Use WebSocket for real-time alerts:

```typescript
useEffect(() => {
	const ws = new WebSocket(WS_URL)
	ws.onmessage = (event) => {
		const alert = JSON.parse(event.data)
		setAlerts(prev => [alert, ...prev])
	}
	return () => ws.close()
}, [])
```

## Deployment (Phase 4)

### Local Development

```bash
# Start all services
cd deploy
docker-compose up -d

# View logs
docker-compose logs -f server
docker-compose logs -f postgres
docker-compose logs -f dashboard

# Shut down
docker-compose down -v
```

### Production Deployment

- **Docker**: Build images with `docker build -f Dockerfile.agent/server -t netsentinel/...`
- **Kubernetes**: Deploy with Helm: `helm install netsentinel ./deploy/helm/`
- **AWS/GCP**: Use Terraform: `terraform apply`
- **Binary**: Single static binary via `CGO_ENABLED=0 go build`

## Performance Targets

- **Agent collection**: <1 second for 1000+ processes
- **Snapshot ingestion**: <100ms per snapshot (P95)
- **Query latency**: <500ms for top-1000 anomalies (P95)
- **Memory usage**: <50MB agent, <200MB server
- **Allocations**: <100 allocs/cycle for collector, <10 allocs/query for API

## Common Workflows

### Adding a New Anomaly Type

1. Add type constant in `internal/inspector/types.go`:
   ```go
   const (
       AnomalyNewType AnomalyType = "new_type"
   )
   ```

2. Add detection logic in `internal/inspector/evaluator.go`:
   ```go
   if shouldDetect(socket, proc) {
       return &Anomaly{
           Type: AnomalyNewType,
           // ...
       }
   }
   ```

3. Add tests in `internal/inspector/evaluator_test.go`

4. Update dashboard component in `dashboard/src/components/AnomalyTimeline.tsx`

### Adding a New API Endpoint

1. Add handler in `internal/api/rest/handlers.go`
2. Register route in `internal/api/rest/routes.go`:
   ```go
   r.Get("/api/v1/new-endpoint", handleNewEndpoint)
   ```
3. Add middleware requirements (auth, validation)
4. Write integration tests
5. Document in OpenAPI spec

### Optimizing Performance

1. **Profile**: `go test -bench=. -benchmem -cpuprofile=cpu.prof ./...`
2. **Analyze**: `go tool pprof cpu.prof`
3. **Target**: Reduce allocations or latency
4. **Verify**: Re-run benchmark, confirm improvement

## Troubleshooting

### Agent won't start
- Check systemd logs: `journalctl -u netsentinel-agent -n 20`
- Verify `/proc` is readable: `ls -la /proc/net/tcp`
- Check config: `cat /etc/netsentinel/config.json`

### Snapshots not ingesting
- Verify server is running: `curl http://localhost:8080/health`
- Check agent logs: `tail -f /var/log/netsentinel/agent.log`
- Verify network connectivity: `curl -v https://server.com/api/v1/health`

### Dashboard shows no data
- Check database connection: `psql -h localhost -U postgres -d netsentinel`
- Verify snapshots in DB: `SELECT COUNT(*) FROM snapshots;`
- Check browser console for API errors (F12)

## CI/CD Integration

When setting up GitHub Actions / GitLab CI:

```yaml
# .github/workflows/test.yml
name: Test
on: [push, pull_request]
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v3
      - uses: actions/setup-go@v4
        with:
          go-version: '1.26.5'
      - run: go test -v -race -coverprofile=coverage.out ./...
      - run: go tool cover -func=coverage.out
```

## Resources

- **Go**: https://golang.org/doc/effective_go
- **mgo Framework**: https://github.com/mgo-framework/mgo
- **PostgreSQL**: https://www.postgresql.org/docs/
- **TimescaleDB**: https://docs.timescale.com/
- **GORM**: https://gorm.io/docs/
- **Protobuf**: https://developers.google.com/protocol-buffers

## Questions & Support

For questions about this project or development guidance:
1. Check the reference documentation first
2. Review existing code patterns in the same module
3. Open a GitHub issue with detailed context
4. Ask in project discussions

---

**Last Updated**: July 2026
**Current Phase**: Phase 1-2 Architecture (Reference Complete)
