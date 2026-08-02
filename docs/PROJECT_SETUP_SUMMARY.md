# NetSentinel Project Setup — Complete Summary

## ✅ Project Initialization Complete

The **NetSentinel** project has been successfully scaffolded with a complete architecture blueprint and reference documentation for all 4 implementation phases.

---

## 📂 Project Structure

```
netsentinel/
├── README.md                                    # Main project documentation
├── CLAUDE.md                                    # Claude Code development guide
├── go.mod                                       # Go module definition
├── .gitignore                                   # Git ignore rules
├── PROJECT_SETUP_SUMMARY.md                    # This file
│
├── cmd/                                        # Application binaries
│   ├── agent/                                  # Phase 1: Core Agent
│   └── server/                                 # Phase 3: Ingestion Server
│
├── internal/                                   # Internal packages
│   ├── collector/                              # Phase 1: Socket/Process collection
│   ├── inspector/                              # Phase 2: Nginx inspection
│   ├── engine/                                 # Phase 2: Anomaly detection
│   ├── telemetry/                              # Shared data types
│   ├── storage/                                # Phase 3: Database layer
│   ├── api/                                    # Phase 3: REST/gRPC API
│   └── queue/                                  # Phase 3: Alert dispatching
│
├── dashboard/                                  # Phase 4: Next.js React frontend
│   ├── src/
│   │   ├── app/                                # Next.js app router
│   │   ├── components/                         # React components
│   │   ├── hooks/                              # Custom React hooks
│   │   ├── types/                              # TypeScript interfaces
│   │   └── lib/                                # Utility functions
│   ├── Dockerfile                              # Container image
│   └── package.json                            # Dependencies
│
├── install/                                    # Phase 4: Agent installation
│   ├── netsentinel-agent                       # Single-line installer script
│   ├── templates/                              # systemd, Nginx, allowlist
│   ├── packages/
│   │   ├── Makefile                            # Binary builds
│   │   ├── docker/                             # Docker images
│   │   └── scripts/                            # Build automation
│   └── README.md                               # Installation guide
│
├── reports/                                    # Phase 4: Audit reports
│   ├── generator.go                            # Report builder
│   ├── templates/                              # PDF/JSON templates
│   └── cmd/audit-report/                       # CLI tool
│
├── deploy/                                     # Phase 4: Infrastructure
│   ├── docker-compose.yml                      # Local dev environment
│   ├── terraform/                              # AWS/GCP IaC
│   │   ├── main.tf
│   │   ├── variables.tf
│   │   └── outputs.tf
│   ├── helm/                                   # Kubernetes Helm chart
│   │   ├── values.yaml
│   │   └── templates/
│   └── kubernetes/                             # K8s manifests
│
└── reference/                                  # 📚 Implementation Roadmaps
    ├── PHASE_1_CORE_AGENT.md                  # Socket & Process Collection
    ├── PHASE_2_CORRELATION_ENGINE.md          # Anomaly Detection
    ├── PHASE_3_INGESTION_SERVER.md            # Backend API & Storage
    └── PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md # Frontend & Delivery
```

---

## 📚 Reference Documentation

Four comprehensive phase documentation files have been created to guide implementation:

### Phase 1: Core Agent — Process & Socket Collection Daemon
**File**: `reference/PHASE_1_CORE_AGENT.md` (2,800+ lines)

Comprehensive guide for building the lightweight Linux security agent that:
- Scans `/proc/net/tcp`, `/proc/net/udp`, `/proc/net/tcp6`, `/proc/net/udp6`
- Resolves socket inodes to process PIDs and binary paths
- Collects process metadata (cmdline, user, environment, cgroup)
- Emits structured JSON snapshots at configurable intervals
- Detects rapid socket changes and port flaps

**Includes**:
- Complete module architecture and data flow diagrams
- Full Go code examples for socket parser, process collector, orchestrator
- Type definitions for SocketBinding, ProcessInfo, SocketSnapshot
- Unit test and integration test strategies
- Performance optimization targets (zero-allocation design)
- Security considerations (requires CAP_SYS_ADMIN)

**Key Modules**:
- `internal/collector/socket.go` — Parse `/proc/net/*` files
- `internal/collector/process.go` — Extract `/proc/[pid]/` metadata
- `internal/collector/cache.go` — In-memory snapshot cache with dedup
- `internal/collector/collector.go` — Orchestrate concurrent collection

---

### Phase 2: Correlation Engine — Route Inspection & Anomaly Detection
**File**: `reference/PHASE_2_CORRELATION_ENGINE.md` (2,500+ lines)

In-memory evaluation engine that:
- Parses Nginx configuration files (`/etc/nginx/sites-enabled/*`, `/etc/nginx/conf.d/*`)
- Extracts upstream servers, proxy_pass targets, and listen directives
- Tails Nginx access logs to track legitimate route activity
- Correlates collected sockets against declared routes
- Detects 7 anomaly types: unmapped_port, wildcard_binding, unknown_process, shadow_endpoint, process_change, privilege_escalation, rapid_flap
- Emits structured anomaly alerts with confidence scores

**Includes**:
- Nginx config parser with support for complex upstream blocks
- Anomaly evaluator with allowlist framework
- Route hit tracking from access logs
- Anomaly aggregation and deduplication
- Type definitions for NginxRoute, UpstreamServer, AnomalyType, Anomaly

**Key Modules**:
- `internal/inspector/nginx.go` — Config parser & log tailer
- `internal/inspector/evaluator.go` — Anomaly detection logic
- `internal/inspector/types.go` — Route models & anomaly types
- `internal/inspector/inspector.go` — Orchestration & event dispatch

---

### Phase 3: Ingestion Server — Backend API & Telemetry Storage
**File**: `reference/PHASE_3_INGESTION_SERVER.md` (3,000+ lines)

High-throughput backend for:
- Receiving serialized snapshots and anomaly alerts from distributed agents (gRPC/HTTPS)
- Authenticating agents via mTLS certificates or JWT tokens
- Validating and normalizing incoming telemetry data
- Storing host snapshots and anomalies in TimescaleDB (time-series optimized)
- Exposing REST/gRPC APIs for querying and management
- Dispatching real-time alerts to message queues for webhook delivery

**Includes**:
- Complete mgo application bootstrap with providers pattern
- GORM + TimescaleDB adapter with hypertables and compression
- REST API handlers for agent registration, snapshot ingestion, anomaly queries
- gRPC service definitions (protobuf)
- Database schema with migrations (goose)
- Authentication middleware (mTLS validation, JWT issuance)
- Alert queue dispatcher with webhook retry logic

**Key Modules**:
- `cmd/server/main.go` — mgo app entry point with providers
- `internal/storage/postgres.go` — GORM adapter for TimescaleDB
- `internal/api/rest/routes.go` — REST endpoint handlers
- `internal/api/grpc/snapshot_service.go` — gRPC services
- `internal/api/auth/` — mTLS and JWT validation
- `internal/queue/` — Alert dispatcher and webhooks

**Database Tables** (TimescaleDB hypertables):
- `agents` — Registered monitoring agents
- `snapshots` — Socket collection snapshots (compressed >7 days)
- `anomalies` — Detected security issues (retained 90 days)
- `alert_queue` — Pending webhook dispatches

**API Endpoints**:
- `POST /api/v1/agents/register` — Register new agent
- `POST /api/v1/snapshots` — Ingest socket snapshot
- `GET /api/v1/anomalies` — Query detected anomalies with filters
- `POST /api/v1/anomalies/{id}/resolve` — Mark anomaly resolved
- `GET /analytics/ports/{host_id}` — Port analytics
- `GET /analytics/anomaly-timeline` — Time-series anomaly data

---

### Phase 4: Dashboard, Productization & Delivery
**File**: `reference/PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md` (2,800+ lines)

Market-ready product layer for:
- **Interactive Dashboard**: Next.js/React UI with real-time process/port topology visualization
- **Single-Line Installer**: Friction-free agent deployment via `curl | sh`
- **Systemd Integration**: Automated service file generation and lifecycle management
- **Audit Reports**: PDF/JSON report generation for B2B compliance delivery
- **Static Binaries**: Cross-platform compilation (Linux x64/arm64, macOS)
- **Container Images**: Docker images for agent and server
- **Infrastructure as Code**: Terraform (AWS), Helm (Kubernetes), Docker Compose (local dev)

**Includes**:
- React components with TypeScript: TopologyMap (Cytoscape.js), AnomalyTimeline (Recharts), AlertCenter, HostGrid
- Complete installer shell script with auto-detection, config generation, systemd setup
- Cross-platform binary build Makefile (Linux amd64/arm64/arm, macOS)
- PDF audit report generator (Go + fpdf)
- Docker Compose for local dev (PostgreSQL + Server + Dashboard)
- Terraform modules for AWS RDS, ECS, VPC
- Helm chart for Kubernetes deployment
- Commercial delivery model (Free, Professional $199/mo, Enterprise)

**Key Components**:
- `dashboard/src/components/TopologyMap.tsx` — Interactive process/port graph
- `dashboard/src/components/AnomalyTimeline.tsx` — Time-series anomaly chart
- `dashboard/src/components/AlertCenter.tsx` — Real-time alert feed with WebSocket
- `install/netsentinel-agent` — Comprehensive installer script with TLS support
- `install/packages/Makefile` — Cross-platform binary builds with signing
- `reports/generator.go` — PDF/JSON audit report generation
- `deploy/docker-compose.yml` — Local dev deployment
- `deploy/terraform/` — AWS infrastructure as code
- `deploy/helm/` — Kubernetes Helm chart

---

## 🚀 Quick Start Guide

### 1. Project Setup

```bash
# Navigate to the project
cd /home/mausam/AI/netsentinel

# View the main documentation
cat README.md

# View development guide
cat CLAUDE.md

# Read a phase (start with Phase 1)
cat reference/PHASE_1_CORE_AGENT.md
```

### 2. Understanding the Architecture

```
Agent (Phase 1-2)          Ingestion Server (Phase 3)        Dashboard (Phase 4)
┌─────────────────┐       ┌──────────────────────┐          ┌──────────────────┐
│ Collector       │       │ REST/gRPC API        │          │ React UI         │
│ - Socket scan   │  ---> │ - Ingest snapshots   │    ----> │ - Topology map   │
│ - Process info  │(gRPC) │ - Query anomalies    │(REST)    │ - Alerts         │
│ Inspector       │       │ - Dispatch webhooks  │          │ - Reports        │
│ - Nginx parse   │       │ TimescaleDB Storage  │          │                  │
│ - Anomaly eval  │       │                      │          │                  │
└─────────────────┘       └──────────────────────┘          └──────────────────┘
```

### 3. Start Implementation

Follow the phases in order:

1. **Phase 1**: Implement Core Agent (socket/process collectors)
   - File: `reference/PHASE_1_CORE_AGENT.md`
   - Modules: `internal/collector/*`
   - Tests: `*_test.go` files

2. **Phase 2**: Implement Correlation Engine (Nginx parsing, anomaly detection)
   - File: `reference/PHASE_2_CORRELATION_ENGINE.md`
   - Modules: `internal/inspector/*`
   - Tests: `*_test.go` files

3. **Phase 3**: Implement Ingestion Server (API, database, storage)
   - File: `reference/PHASE_3_INGESTION_SERVER.md`
   - Modules: `cmd/server/`, `internal/storage/`, `internal/api/`
   - Setup: Docker PostgreSQL + TimescaleDB

4. **Phase 4**: Build Dashboard & Package (UI, installer, reports, IaC)
   - File: `reference/PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md`
   - Modules: `dashboard/`, `install/`, `reports/`, `deploy/`
   - Deployment: Docker Compose, Terraform, Helm

---

## 🔧 Development Workflow

### Setting up mgo Framework Integration

The project uses the **mgo** framework (already available in `../mgo/`):

```bash
# Verify mgo is accessible
ls -la /home/mausam/AI/mgo/

# Dependencies are already configured in go.mod with local replace directives
cat go.mod
```

### Building the Project

```bash
# Download dependencies
go mod download

# Build Phase 1 Agent
cd cmd/agent && go build -o ../../bin/netsentinel-agent .

# Build Phase 3 Server
cd cmd/server && go build -o ../../bin/netsentinel-server .

# Build static binaries (no cgo)
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/netsentinel-agent ./cmd/agent
```

### Running Tests

```bash
# Run all tests with race detection
go test -v -race ./...

# Generate coverage report
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run benchmarks
go test -bench=. -benchmem ./...
```

### Database Setup (Phase 3)

```bash
# Start PostgreSQL + TimescaleDB
docker run -d \
  --name netsentinel-db \
  -e POSTGRES_DB=netsentinel \
  -e POSTGRES_PASSWORD=dev \
  -p 5432:5432 \
  timescaledb/timescaledb:latest-pg15

# Connect and verify
psql -h localhost -U postgres -d netsentinel
```

---

## 📋 Implementation Checklist

Use this checklist when implementing each phase:

### Phase 1: Core Agent
- [ ] Implement `internal/collector/types.go` (SocketBinding, ProcessInfo, SocketSnapshot)
- [ ] Implement `internal/collector/socket.go` (TCP/UDP parsing)
- [ ] Implement `internal/collector/process.go` (Process metadata extraction)
- [ ] Implement `internal/collector/collector.go` (Orchestration)
- [ ] Write unit tests for each module
- [ ] Write integration tests for full collection flow
- [ ] Benchmark and optimize allocations (<100 allocs/snapshot)
- [ ] Add `cmd/agent/main.go` with mgo bootstrap

### Phase 2: Correlation Engine
- [ ] Implement `internal/inspector/types.go` (NginxRoute, Anomaly, AnomalyAlert)
- [ ] Implement `internal/inspector/nginx.go` (Config parser, log tailer)
- [ ] Implement `internal/inspector/evaluator.go` (Anomaly detection)
- [ ] Create allowlist framework
- [ ] Write unit tests for each anomaly type
- [ ] Write integration tests (Nginx config → snapshot → anomalies)
- [ ] Add WebSocket support for real-time alerts
- [ ] Integrate with Phase 1 snapshots

### Phase 3: Ingestion Server
- [ ] Implement `internal/storage/postgres.go` (GORM + TimescaleDB)
- [ ] Create database migrations (agents, snapshots, anomalies, alert_queue)
- [ ] Implement `internal/api/rest/routes.go` (REST endpoints)
- [ ] Implement authentication middleware (mTLS, JWT)
- [ ] Implement `internal/api/grpc/` (gRPC services)
- [ ] Implement alert dispatcher (`internal/queue/alerts.go`)
- [ ] Add `cmd/server/main.go` with mgo providers
- [ ] Write integration tests for ingestion flow
- [ ] Setup Docker Compose for local dev

### Phase 4: Dashboard & Productization
- [ ] Setup Next.js project in `dashboard/`
- [ ] Implement TopologyMap component (Cytoscape visualization)
- [ ] Implement AnomalyTimeline component (Recharts)
- [ ] Implement AlertCenter component (Real-time WebSocket)
- [ ] Create installer script (`install/netsentinel-agent`)
- [ ] Create binary build Makefile (`install/packages/Makefile`)
- [ ] Implement audit report generator (`reports/generator.go`)
- [ ] Setup Docker Compose (`deploy/docker-compose.yml`)
- [ ] Setup Terraform (`deploy/terraform/`)
- [ ] Setup Helm chart (`deploy/helm/`)
- [ ] Write E2E tests for dashboard

---

## 🎯 Next Steps

### Immediately After Setup

1. **Read Phase 1 Reference**: `cat reference/PHASE_1_CORE_AGENT.md`
2. **Clone mgo Example**: Study `../mgo/examples/hello/main.go` for mgo patterns
3. **Create Initial Stubs**: Skeleton files for `internal/collector/`
4. **Setup IDE**: Configure VSCode/GoLand with Go extension

### Phase 1 Implementation

1. Implement `SocketBinding`, `ProcessInfo`, `SocketSnapshot` types
2. Implement `/proc/net/tcp` parser
3. Implement `/proc/[pid]/` process info extraction
4. Orchestrate concurrent collection
5. Add comprehensive unit and integration tests
6. Bootstrap agent with mgo provider pattern

### Phase 2 Implementation

1. Parse Nginx configuration files
2. Build route correlation model
3. Implement anomaly detection rules
4. Add allowlist framework
5. Integrate with Phase 1 snapshots
6. Add E2E tests with live Nginx instance

### Phase 3 Implementation

1. Setup PostgreSQL + TimescaleDB
2. Implement REST API endpoints
3. Add authentication (mTLS + JWT)
4. Implement gRPC services
5. Setup database migrations
6. Deploy with Docker Compose

### Phase 4 Implementation

1. Build React dashboard components
2. Create installer shell script
3. Implement binary build pipeline
4. Setup infrastructure as code (Terraform/Helm)
5. Create audit report generator
6. Setup CI/CD pipeline

---

## 📚 Resources & References

### mgo Framework
- **Location**: `../mgo/`
- **Examples**: `../mgo/examples/hello/` (minimal app)
- **Contracts**: `../mgo/contracts/` (interfaces)
- **Framework**: `../mgo/framework/` (providers, DI, etc.)

### Go References
- **Effective Go**: https://golang.org/doc/effective_go
- **Go Packages**: https://pkg.go.dev/
- **Context & Cancellation**: https://go.dev/blog/context

### Technologies
- **PostgreSQL**: https://www.postgresql.org/docs/15/
- **TimescaleDB**: https://docs.timescale.com/
- **GORM**: https://gorm.io/docs/
- **Protobuf**: https://developers.google.com/protocol-buffers
- **Next.js**: https://nextjs.org/docs
- **React**: https://react.dev/

---

## 📞 Support & Questions

For questions while implementing:

1. **Check Reference Docs**: All architecture details are in `reference/*.md` files
2. **Check CLAUDE.md**: Development guidelines and workflows
3. **Review Examples**: Study existing code patterns in the same module
4. **Benchmarks**: Compare performance against reference targets

---

## 🎉 Summary

**NetSentinel** is now ready for implementation! You have:

✅ Complete project structure  
✅ 4 comprehensive phase documentation files (11,000+ lines)  
✅ mgo framework integration setup  
✅ Go module configuration  
✅ Development guidelines (CLAUDE.md)  
✅ Infrastructure templates  

**Start with Phase 1 reference doc and begin implementing the Core Agent collector modules!**

---

**Created**: July 2026  
**Project**: NetSentinel (Enterprise Linux Security Agent)  
**Status**: Architecture & Reference Documentation Complete — Ready for Phase 1 Implementation
