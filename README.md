# NetSentinel — Enterprise Linux Security Agent & Control Plane

**Zero-dependency, high-performance Linux security monitoring system that detects shadow API endpoints, unmapped internal ports, and unauthorized socket execution bypassing reverse proxies.**

## Project Vision

NetSentinel is a lightweight, open-source security agent that runs on Linux hosts to monitor process-level execution, active socket bindings, and network traffic directly from the host environment. It correlates socket activity against declared Nginx routes to identify:

- **Shadow API Endpoints**: Direct socket access bypassing front-facing reverse proxies
- **Unmapped Ports**: Listening sockets not declared in proxy configuration
- **Unauthorized Socket Execution**: Processes binding to unexpected interfaces or ports
- **Privilege Escalation**: Processes escalating to root unexpectedly

## Quick Start

### Prerequisites

- Go 1.26.5 or later
- Linux (Debian, Ubuntu, CentOS, or similar)
- Docker (optional, for containerized deployment)
- PostgreSQL 15+ with TimescaleDB extension (for backend storage)

### Development Setup

```bash
# Clone the repository
git clone https://github.com/netsentinel/netsentinel.git
cd netsentinel

# Install dependencies
go mod download

# Run Phase 1 (Core Agent) locally
cd cmd/agent
go run main.go

# Run Phase 3 (Ingestion Server) locally
cd ../server
go run main.go
```

### Single-Line Installation (Agent)

```bash
curl -sSL https://releases.netsentinel.io/install | sh
```

## Project Structure

The NetSentinel project is organized into **four implementation phases**, each with dedicated reference documentation:

```
netsentinel/
├── cmd/
│   ├── agent/              # Phase 1: Core Agent Binary
│   └── server/             # Phase 3: Ingestion Server Binary
├── internal/
│   ├── collector/          # Phase 1: Socket & Process Collection
│   ├── inspector/          # Phase 2: Nginx Inspection & Anomaly Detection
│   ├── engine/             # Phase 2: Correlation Engine
│   ├── storage/            # Phase 3: Database Layer (TimescaleDB)
│   ├── api/                # Phase 3: REST/gRPC API
│   ├── queue/              # Phase 3: Alert Dispatcher
│   └── telemetry/          # Data Models & Serialization
├── dashboard/              # Phase 4: Next.js React Frontend
├── install/                # Phase 4: Agent Installation & Packaging
├── reports/                # Phase 4: Audit Report Generation
├── deploy/                 # Phase 4: Infrastructure as Code
├── reference/              # Implementation Roadmaps
│   ├── PHASE_1_CORE_AGENT.md
│   ├── PHASE_2_CORRELATION_ENGINE.md
│   ├── PHASE_3_INGESTION_SERVER.md
│   └── PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md
├── go.mod
└── README.md (this file)
```

## Phase Overview

### Phase 1: Core Agent — Process & Socket Collection Daemon ✅

**Status**: Reference documentation complete

The lightweight Go daemon that scans `/proc` filesystem to:
- Extract active TCP/UDP socket bindings
- Resolve socket inodes to process PIDs and binary paths
- Collect process metadata (cmdline, ownership, cgroup)
- Emit structured JSON snapshots at configurable intervals

**Key Files**:
- `internal/collector/socket.go` — Parse `/proc/net/*`
- `internal/collector/process.go` — Extract process metadata
- `internal/collector/collector.go` — Orchestrate collection
- `cmd/agent/main.go` — Agent entry point

**Next**: Implement concurrent socket scanners, build with zero allocations, add comprehensive unit tests.

**Reference**: [`reference/PHASE_1_CORE_AGENT.md`](reference/PHASE_1_CORE_AGENT.md)

---

### Phase 2: Correlation Engine — Route Inspection & Anomaly Detection ✅

**Status**: Reference documentation complete

In-memory evaluation engine that:
- Parses Nginx configuration files (`/etc/nginx/sites-enabled/*`)
- Builds a model of declared public routes and upstream servers
- Tails Nginx access logs to track legitimate route activity
- Correlates collected sockets against declared routes
- Detects anomalies: unmapped ports, wildcard bindings, shadow endpoints
- Emits structured anomaly alerts

**Key Files**:
- `internal/inspector/nginx.go` — Nginx config parser & log tailer
- `internal/inspector/evaluator.go` — Anomaly detection logic
- `internal/inspector/types.go` — Route models & anomaly types
- `internal/inspector/inspector.go` — Orchestration

**Anomaly Types**:
- `unmapped_port` — Port not in declared routes
- `wildcard_binding` — Socket bound to `0.0.0.0` or `::`
- `unknown_process` — Process not on allowlist
- `shadow_endpoint` — Direct access bypassing proxy
- `process_change` — Binary or user changed unexpectedly
- `privilege_escalation` — UID escalation detected
- `rapid_flap` — Port opening/closing rapidly

**Next**: Parse complex Nginx configs, implement real-time log tailing with rotation detection, build allowlist framework.

**Reference**: [`reference/PHASE_2_CORRELATION_ENGINE.md`](reference/PHASE_2_CORRELATION_ENGINE.md)

---

### Phase 3: Ingestion Server — Backend API & Telemetry Storage ✅

**Status**: Reference documentation complete

High-throughput backend that:
- Receives serialized snapshots and anomaly alerts from distributed agents
- Authenticates agents via mTLS certificates or JWT tokens
- Validates and normalizes incoming telemetry
- Stores host snapshots, port activity, and anomalies in TimescaleDB
- Exposes REST/gRPC endpoints for querying and management
- Emits real-time alerts to message queue

**Key Files**:
- `cmd/server/main.go` — mgo Application entry point
- `internal/storage/postgres.go` — GORM adapter for TimescaleDB
- `internal/api/rest/routes.go` — REST API handlers
- `internal/api/grpc/snapshot_service.go` — gRPC services
- `internal/api/auth/` — mTLS and JWT validation

**Database Schema**:
- `agents` — Registered monitoring agents
- `snapshots` — TimescaleDB hypertable for socket snapshots
- `anomalies` — TimescaleDB hypertable for detected anomalies
- `alert_queue` — Pending alert dispatches

**API Endpoints**:
- `POST /api/v1/agents/register` — Register new agent
- `POST /api/v1/snapshots` — Ingest socket snapshot
- `GET /api/v1/anomalies` — Query detected anomalies
- `POST /api/v1/anomalies/{id}/resolve` — Mark anomaly as resolved

**Next**: Implement auth middleware, database migrations (goose), batch insert optimization, webhook dispatcher.

**Reference**: [`reference/PHASE_3_INGESTION_SERVER.md`](reference/PHASE_3_INGESTION_SERVER.md)

---

### Phase 4: Dashboard, Productization & Delivery ✅

**Status**: Reference documentation complete

Market-ready product layer:
- **Dashboard**: Interactive Next.js/React UI with real-time topology visualization
- **Installation**: Single-line shell script for zero-friction agent deployment
- **Packaging**: Static binary compilation, Docker images, system packages
- **Reports**: PDF/JSON audit report generation for B2B delivery
- **Infrastructure**: Terraform, Helm, Docker Compose configurations
- **Operations**: Monitoring, alerting, versioning, support framework

**Key Files**:
- `dashboard/src/components/TopologyMap.tsx` — Process/port graph visualization
- `dashboard/src/components/AnomalyTimeline.tsx` — Time-series anomaly chart
- `dashboard/src/components/AlertCenter.tsx` — Real-time alert feed
- `install/netsentinel-agent` — Single-line installer script
- `install/packages/Makefile` — Cross-platform binary builds
- `reports/generator.go` — Audit report generation
- `deploy/docker-compose.yml` — Local dev environment
- `deploy/terraform/` — AWS/GCP infrastructure as code

**Commercial Model**:
- Free tier: 1 host, 30-day retention
- Professional: $199/month, unlimited hosts, email support
- Enterprise: Custom SLA, audit reports, dedicated support

**Next**: Build dashboard frontend, create installer shell script, package binaries for release, set up CI/CD pipeline.

**Reference**: [`reference/PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md`](reference/PHASE_4_DASHBOARD_AND_PRODUCTIZATION.md)

---

## Architecture at a Glance

```
┌─────────────────────────────────────────────────────────────────────┐
│                     INCOMING NETWORK TRAFFIC                         │
│         (Reverse Proxy Routes + Shadow API Endpoints)                │
└──────────────────────────────┬──────────────────────────────────────┘
                               │
               ┌───────────────┴────────────────┐
               │                                │
      ┌────────▼────────┐           ┌──────────▼────────┐
      │  Nginx Routes   │           │ Shadow Routes     │
      │  (Port 80/443)  │           │ (Direct TCP)      │
      └────────┬────────┘           └──────────┬────────┘
               │                               │
               └───────────────┬───────────────┘
                               │
                 ┌─────────────▼──────────────┐
                 │   LINUX KERNEL & OS       │
                 │ /proc/net/tcp             │
                 │ /proc/[pid]/              │
                 │ Socket bindings + Process │
                 └─────────────┬──────────────┘
                               │
                ┌──────────────▼──────────────┐
                │  NetSentinel Agent (Go)    │
                │ Phase 1: Collector         │
                │ Phase 2: Inspector         │
                └─────────────┬──────────────┘
                              │ (gRPC/TLS)
                ┌─────────────▼──────────────┐
                │ Ingestion Server (Phase 3) │
                │ REST + gRPC API            │
                └─────────────┬──────────────┘
                              │
                ┌─────────────▼──────────────┐
                │ TimescaleDB Storage        │
                │ Snapshots + Anomalies      │
                └─────────────┬──────────────┘
                              │
                ┌─────────────▼──────────────┐
                │ Dashboard (Phase 4)        │
                │ Real-time Visualization    │
                └────────────────────────────┘
```

## Technology Stack

- **Language**: Go 1.26.5 (high performance, static binaries)
- **Framework**: mgo (Laravel-grade Go application platform)
- **Database**: PostgreSQL 15 + TimescaleDB (time-series optimization)
- **Frontend**: Next.js + React + TypeScript (modern web UI)
- **Deployment**: Docker, Kubernetes (Helm), Terraform
- **Protocols**: gRPC (efficient serialization), HTTPS/TLS (secure transport)

## Development Guidelines

### Code Style

- Follow Go idioms: no wrappers, native APIs, minimal allocations
- Use dependency injection (mgo DI container)
- One responsibility per package
- Zero third-party dependencies in `contracts/` layer
- Benchmark critical paths (aim for <100 allocs per operation)

### Testing

- Unit tests for collectors, parsers, evaluators
- Integration tests for full snapshot → anomaly → alert flow
- Load tests for concurrent collection and query performance
- E2E tests for dashboard and API flows

### Documentation

- Implementation reference docs in `reference/` (one per phase)
- Code comments only for non-obvious logic or workarounds
- API documentation via OpenAPI/Swagger
- Example configurations in `deploy/` and `install/`

## Getting Help

- **Reference Docs**: Start with the 4-phase roadmaps in `reference/`
- **Examples**: See `internal/collector/collector_test.go` for usage patterns
- **API Docs**: OpenAPI spec available at `/api/docs` on running server
- **Issues**: Report bugs on [GitHub Issues](https://github.com/netsentinel/netsentinel/issues)

## License

NetSentinel is released under the Apache 2.0 License. See LICENSE file for details.

## Roadmap

- **v0.1.0** (Current): Phase 1-2 implementation (Core Agent + Inspector)
- **v0.2.0**: Phase 3 (Ingestion Server + Storage)
- **v0.3.0**: Phase 4 (Dashboard + Productization)
- **v1.0.0**: Production-ready release with full test coverage and documentation

## Contributing

Contributions are welcome! Please see CONTRIBUTING.md for guidelines.

## Support & Sponsorship

NetSentinel is an open-source project. If you find it useful, consider:
- Starring the repository
- Opening issues for bugs and feature requests
- Contributing code improvements
- Sharing feedback and use cases

---

**Built with ❤️ by the NetSentinel Team**

For more information, visit [netsentinel.io](https://netsentinel.io)
