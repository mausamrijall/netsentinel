# Phase 3: Ingestion Server — Backend API & Telemetry Storage

## Overview

The Ingestion Server is a high-throughput, horizontally-scalable backend that receives telemetry snapshots and anomaly alerts from distributed agents. It validates, enriches, and stores data in a time-series database (TimescaleDB), provides REST/gRPC endpoints for agent registration, and exposes analytics queries for the dashboard.

**Key Responsibilities:**
- Receive serialized socket snapshots and anomaly alerts from agents (via gRPC/HTTPS)
- Authenticate agents using mTLS certificates or JWT tokens per host
- Validate and normalize incoming telemetry
- Store host snapshots, historical port activity, and anomaly records in TimescaleDB
- Provide REST/gRPC APIs for agent management and query
- Emit real-time alerts to a message queue (for downstream webhook dispatch)
- Support multi-tenant isolation (optional)

---

## Architecture

### Module Structure

```
cmd/server/
├── main.go                 # Application entry point (mgo Bootstrap)
├── config.go               # Server configuration
└── providers.go            # mgo DI providers (DB, Auth, API routes)

internal/telemetry/
├── client.go               # Agent telemetry client (used by Phase 1)
├── models.go               # Go structs mirroring DB schema
└── protobuf/               # Proto definitions for gRPC
    ├── snapshot.proto
    ├── anomaly.proto
    └── Makefile            # Generate Go code from protos

internal/storage/
├── postgres.go             # TimescaleDB adapter + queries
├── migrations.go           # Database schema migrations (goose)
├── snapshot_repo.go        # Repository for snapshots
└── anomaly_repo.go         # Repository for anomalies

internal/api/
├── rest/
│   ├── routes.go           # REST route handlers
│   ├── agent_handler.go    # POST /api/agents/register, GET /agents/{id}
│   ├── snapshot_handler.go # POST /api/snapshots, GET /snapshots/{host_id}
│   └── anomaly_handler.go  # GET /anomalies, POST /anomalies/{id}/resolve
├── grpc/
│   ├── snapshot_service.go # gRPC SnapshotService
│   ├── anomaly_service.go  # gRPC AnomalyService
│   └── server.go           # gRPC server setup
└── auth/
    ├── mtls.go             # mTLS certificate validation
    └── jwt.go              # JWT token validation & issuance

internal/queue/
├── alerts.go               # Alert dispatcher (async job queue)
└── webhooks.go             # Webhook dispatch (for downstream integrations)
```

### Data Flow

```
Agent                          Ingestion Server                   Storage
┌─────────┐                    ┌──────────────┐                  ┌──────────┐
│ Snapshot│ --gRPC/HTTPS-----> │  API Server  │ ───────────────> │ TimescaleDB
│ Alert   │ (mTLS + JWT)       │              │                  │ (snapshots,
└─────────┘                    │ ┌──────────┐ │                  │  anomalies,
                               │ │Validate  │ │                  │  events)
                               │ │Normalize │ │                  └──────────┘
                               │ └──────────┘ │
                               │ ┌──────────┐ │
                               │ │Enrich    │ │
                               │ └──────────┘ │
                               │ ┌──────────┐ │
                               │ │Store     │ │                  ┌──────────┐
                               │ └──────────┘ │ ───────────────> │ Message  │
                               │ ┌──────────┐ │                  │ Queue    │
                               │ │Alert     │ │                  │ (alerts, │
                               │ │Dispatch  │ │                  │ webhooks)
                               │ └──────────┘ │                  └──────────┘
                               │              │
                               │ ┌──────────┐ │                  Dashboard
                               │ │Query API │ │ <───────────────
                               │ │(REST)    │ │
                               │ └──────────┘ │
                               └──────────────┘
```

---

## Implementation Details

### 1. Server Entry Point (`cmd/server/main.go`)

Bootstrap the mgo application with providers:

```go
package main

import (
	"context"
	"log/slog"
	"os"

	appc "github.com/mgo-framework/mgo/contracts/app"
	"github.com/mgo-framework/mgo/framework/httpserver"
	"github.com/mgo-framework/mgo/framework/mgo"
	"netsentinel/internal/api/grpc"
	"netsentinel/internal/api/rest"
	"netsentinel/internal/storage"
)

func main() {
	// Initialize mgo app with custom providers
	app := mgo.New(
		mgo.WithProviders(
			configProvider{},
			databaseProvider{},
			authProvider{},
			restApiProvider{},
			grpcProvider{},
		),
	)

	if err := app.Run(context.Background()); err != nil {
		slog.Error("app failed", "error", err)
		os.Exit(1)
	}
}

// configProvider loads configuration from environment and config files
type configProvider struct{}

func (configProvider) Register(app appc.App) error {
	return nil
}

func (configProvider) Boot(ctx context.Context, app appc.App) error {
	cfg := &ServerConfig{
		Port:        getEnv("PORT", "8080"),
		GRPCPort:    getEnv("GRPC_PORT", "9090"),
		DBHost:      getEnv("DB_HOST", "localhost"),
		DBPort:      getEnv("DB_PORT", "5432"),
		DBName:      getEnv("DB_NAME", "netsentinel"),
		DBUser:      getEnv("DB_USER", "postgres"),
		DBPassword:  getEnv("DB_PASSWORD", ""),
		TLSCertPath: getEnv("TLS_CERT", ""),
		TLSKeyPath:  getEnv("TLS_KEY", ""),
	}

	app.Bind("server", cfg)
	return nil
}

// databaseProvider sets up TimescaleDB connection and runs migrations
type databaseProvider struct{}

func (databaseProvider) Register(app appc.App) error {
	return nil
}

func (databaseProvider) Boot(ctx context.Context, app appc.App) error {
	var cfg ServerConfig
	if err := app.Config().Bind("server", &cfg); err != nil {
		return err
	}

	db, err := storage.NewPostgresDB(cfg.DBHost, cfg.DBPort, cfg.DBName, cfg.DBUser, cfg.DBPassword)
	if err != nil {
		return err
	}

	// Run migrations
	if err := storage.Migrate(ctx, db); err != nil {
		return err
	}

	app.Bind("db", db)
	slog.Info("database initialized", "host", cfg.DBHost)
	return nil
}

// authProvider sets up authentication (mTLS, JWT)
type authProvider struct{}

func (authProvider) Register(app appc.App) error {
	return nil
}

func (authProvider) Boot(ctx context.Context, app appc.App) error {
	// Load CA cert for mTLS validation
	// Load JWT signing key
	// Bind to DI container
	return nil
}

// restApiProvider sets up HTTP API routes
type restApiProvider struct{}

func (restApiProvider) Register(app appc.App) error {
	return nil
}

func (restApiProvider) Boot(ctx context.Context, app appc.App) error {
	var cfg ServerConfig
	if err := app.Config().Bind("server", &cfg); err != nil {
		return err
	}

	mux := rest.NewRouter()
	httpCfg := httpserver.Config{
		Addr: ":" + cfg.Port,
		// TLS configuration if needed
	}

	app.AddRunner(httpserver.New("http", mux, httpCfg))
	slog.Info("http server registered", "port", cfg.Port)
	return nil
}

// grpcProvider sets up gRPC server
type grpcProvider struct{}

func (grpcProvider) Register(app appc.App) error {
	return nil
}

func (grpcProvider) Boot(ctx context.Context, app appc.App) error {
	var cfg ServerConfig
	if err := app.Config().Bind("server", &cfg); err != nil {
		return err
	}

	grpcSrv := grpc.NewServer(cfg.GRPCPort)
	app.AddRunner(grpcSrv)
	slog.Info("grpc server registered", "port", cfg.GRPCPort)
	return nil
}

type ServerConfig struct {
	Port        string
	GRPCPort    string
	DBHost      string
	DBPort      string
	DBName      string
	DBUser      string
	DBPassword  string
	TLSCertPath string
	TLSKeyPath  string
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
```

### 2. REST API Routes (`internal/api/rest/routes.go`)

Define REST endpoints:

```go
package rest

import (
	"net/http"
	"github.com/go-chi/chi/v5"
	"netsentinel/internal/api/auth"
)

// NewRouter creates the HTTP router with all API routes
func NewRouter() *chi.Mux {
	r := chi.NewRouter()

	// Apply global middleware
	r.Use(loggingMiddleware)
	r.Use(corsMiddleware)

	// Health check
	r.Get("/health", handleHealth)

	// API v1 routes (all require auth)
	r.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.RequireAuth)

		// Agent management
		r.Post("/agents/register", handleAgentRegister)
		r.Get("/agents/{agent_id}", handleGetAgent)
		r.Put("/agents/{agent_id}", handleUpdateAgent)
		r.Delete("/agents/{agent_id}", handleDeleteAgent)

		// Snapshot ingestion
		r.Post("/snapshots", handleIngestSnapshot)
		r.Get("/snapshots/{host_id}", handleGetSnapshots)
		r.Get("/snapshots/{host_id}/{seq_no}", handleGetSnapshot)

		// Anomaly ingestion and management
		r.Post("/anomalies", handleIngestAnomalies)
		r.Get("/anomalies", handleListAnomalies)
		r.Get("/anomalies/{anomaly_id}", handleGetAnomaly)
		r.Post("/anomalies/{anomaly_id}/resolve", handleResolveAnomaly)

		// Analytics
		r.Get("/analytics/ports/{host_id}", handlePortAnalytics)
		r.Get("/analytics/processes/{host_id}", handleProcessAnalytics)
		r.Get("/analytics/anomaly-timeline", handleAnomalyTimeline)
	})

	return r
}

// Handler functions (simplified)

func handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"status":"ok"}`))
}

func handleAgentRegister(w http.ResponseWriter, r *http.Request) {
	// Parse request body
	// Validate agent credentials
	// Store agent in database
	// Return agent ID and auth token
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
}

func handleIngestSnapshot(w http.ResponseWriter, r *http.Request) {
	// Parse multipart snapshot data
	// Validate schema
	// Store in TimescaleDB
	// Enrich with geolocation, tags
	// Dispatch alert if anomalies detected
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
}

func handleListAnomalies(w http.ResponseWriter, r *http.Request) {
	// Query anomalies with filters: host_id, type, severity, resolved
	// Return paginated results with aggregations
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Log request/response with timing
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		next.ServeHTTP(w, r)
	})
}

// Stub handlers for brevity
func handleGetAgent(w http.ResponseWriter, r *http.Request)                  {}
func handleUpdateAgent(w http.ResponseWriter, r *http.Request)              {}
func handleDeleteAgent(w http.ResponseWriter, r *http.Request)              {}
func handleGetSnapshots(w http.ResponseWriter, r *http.Request)             {}
func handleGetSnapshot(w http.ResponseWriter, r *http.Request)              {}
func handleIngestAnomalies(w http.ResponseWriter, r *http.Request)          {}
func handleGetAnomaly(w http.ResponseWriter, r *http.Request)               {}
func handleResolveAnomaly(w http.ResponseWriter, r *http.Request)           {}
func handlePortAnalytics(w http.ResponseWriter, r *http.Request)            {}
func handleProcessAnalytics(w http.ResponseWriter, r *http.Request)         {}
func handleAnomalyTimeline(w http.ResponseWriter, r *http.Request)          {}
```

### 3. Database Schema (`internal/storage/migrations.go`)

Define TimescaleDB schema:

```go
package storage

// Migration files in SQL format
// Run via goose: goose up

// 001_create_agents.sql
const migrationCreateAgents = `
CREATE TABLE IF NOT EXISTS agents (
	id SERIAL PRIMARY KEY,
	agent_uuid UUID UNIQUE NOT NULL,
	hostname TEXT NOT NULL,
	api_key TEXT UNIQUE NOT NULL,
	status TEXT DEFAULT 'active',
	first_seen TIMESTAMPTZ DEFAULT NOW(),
	last_seen TIMESTAMPTZ DEFAULT NOW(),
	metadata JSONB,
	created_at TIMESTAMPTZ DEFAULT NOW(),
	updated_at TIMESTAMPTZ DEFAULT NOW()
);
CREATE INDEX idx_agents_hostname ON agents(hostname);
CREATE INDEX idx_agents_status ON agents(status);
`

// 002_create_snapshots.sql (TimescaleDB hypertable)
const migrationCreateSnapshots = `
CREATE TABLE IF NOT EXISTS snapshots (
	id SERIAL PRIMARY KEY,
	agent_id INTEGER NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
	host_id TEXT NOT NULL,
	sequence_no BIGINT NOT NULL,
	timestamp TIMESTAMPTZ NOT NULL,
	snapshot_hash TEXT UNIQUE,
	sockets_count INT,
	processes_count INT,
	data JSONB NOT NULL,
	created_at TIMESTAMPTZ DEFAULT NOW()
);

-- Convert to hypertable for efficient time-series compression
SELECT create_hypertable('snapshots', 'timestamp', if_not_exists => TRUE);

-- Indexes for common queries
CREATE INDEX IF NOT EXISTS idx_snapshots_agent_time ON snapshots (agent_id, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_snapshots_host_time ON snapshots (host_id, timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_snapshots_hash ON snapshots (snapshot_hash);

-- Enable compression for older data (>7 days)
ALTER TABLE snapshots SET (
	timescaledb.compress,
	timescaledb.compress_orderby = 'timestamp DESC'
);
SELECT add_compression_policy('snapshots', INTERVAL '7 days', if_not_exists => true);
`

// 003_create_anomalies.sql
const migrationCreateAnomalies = `
CREATE TABLE IF NOT EXISTS anomalies (
	id SERIAL PRIMARY KEY,
	anomaly_uuid UUID UNIQUE NOT NULL,
	agent_id INTEGER NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
	host_id TEXT NOT NULL,
	type TEXT NOT NULL,
	severity TEXT NOT NULL,
	confidence FLOAT8,
	port INT,
	process_name TEXT,
	process_pid INT,
	process_user TEXT,
	first_seen TIMESTAMPTZ NOT NULL,
	last_seen TIMESTAMPTZ NOT NULL,
	occurrence_count INT DEFAULT 1,
	resolved BOOLEAN DEFAULT FALSE,
	resolved_at TIMESTAMPTZ,
	details JSONB,
	created_at TIMESTAMPTZ DEFAULT NOW(),
	updated_at TIMESTAMPTZ DEFAULT NOW()
);

-- Convert to hypertable
SELECT create_hypertable('anomalies', 'first_seen', if_not_exists => TRUE);

-- Indexes
CREATE INDEX IF NOT EXISTS idx_anomalies_host_time ON anomalies (host_id, first_seen DESC);
CREATE INDEX IF NOT EXISTS idx_anomalies_type_severity ON anomalies (type, severity);
CREATE INDEX IF NOT EXISTS idx_anomalies_resolved ON anomalies (resolved, first_seen DESC);
CREATE INDEX IF NOT EXISTS idx_anomalies_uuid ON anomalies (anomaly_uuid);

-- Retention policy (keep for 90 days, archive older)
SELECT add_retention_policy('anomalies', INTERVAL '90 days', if_not_exists => true);
`

// 004_create_alert_queue.sql
const migrationCreateAlertQueue = `
CREATE TABLE IF NOT EXISTS alert_queue (
	id SERIAL PRIMARY KEY,
	anomaly_id INTEGER NOT NULL REFERENCES anomalies(id) ON DELETE CASCADE,
	webhook_url TEXT,
	dispatch_status TEXT DEFAULT 'pending',
	retries INT DEFAULT 0,
	last_error TEXT,
	dispatched_at TIMESTAMPTZ,
	created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_alert_queue_status ON alert_queue(dispatch_status);
`
```

### 4. Database Adapter (`internal/storage/postgres.go`)

Implement GORM/sqlc queries:

```go
package storage

import (
	"context"
	"fmt"
	"github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"time"
)

// DB wraps the GORM connection
type DB struct {
	*gorm.DB
}

// NewPostgresDB establishes a connection to TimescaleDB
func NewPostgresDB(host, port, dbname, user, password string) (*DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		host, port, user, password, dbname,
	)

	sqlDB, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		return nil, err
	}

	return &DB{sqlDB}, nil
}

// Migrate runs all database migrations
func Migrate(ctx context.Context, db *DB) error {
	// Run goose migrations from SQL files
	// or execute migration strings above
	return db.WithContext(ctx).AutoMigrate(
		&Agent{},
		&Snapshot{},
		&Anomaly{},
		&AlertQueueItem{},
	)
}

// Agent represents a registered monitoring agent
type Agent struct {
	ID        uint
	UUID      string `gorm:"uniqueIndex"`
	Hostname  string
	APIKey    string `gorm:"uniqueIndex"`
	Status    string
	FirstSeen time.Time
	LastSeen  time.Time
	Metadata  map[string]interface{} `gorm:"type:jsonb"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Snapshot represents a socket collection snapshot
type Snapshot struct {
	ID             uint
	AgentID        uint
	HostID         string
	SequenceNo     int64
	Timestamp      time.Time
	SnapshotHash   string `gorm:"uniqueIndex"`
	SocketsCount   int
	ProcessesCount int
	Data           map[string]interface{} `gorm:"type:jsonb"`
	CreatedAt      time.Time
}

// Anomaly represents a detected security issue
type Anomaly struct {
	ID              uint
	UUID            string `gorm:"uniqueIndex"`
	AgentID         uint
	HostID          string
	Type            string
	Severity        string
	Confidence      float64
	Port            int
	ProcessName     string
	ProcessPID      int
	ProcessUser     string
	FirstSeen       time.Time
	LastSeen        time.Time
	OccurrenceCount int
	Resolved        bool
	ResolvedAt      *time.Time
	Details         map[string]interface{} `gorm:"type:jsonb"`
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// AlertQueueItem represents a pending alert dispatch
type AlertQueueItem struct {
	ID             uint
	AnomalyID      uint
	WebhookURL     string
	DispatchStatus string
	Retries        int
	LastError      string
	DispatchedAt   *time.Time
	CreatedAt      time.Time
}

// Repository methods for data access

// StoreSnapshot saves a snapshot
func (db *DB) StoreSnapshot(ctx context.Context, snap *Snapshot) error {
	return db.WithContext(ctx).Create(snap).Error
}

// GetSnapshots retrieves snapshots for a host
func (db *DB) GetSnapshots(ctx context.Context, hostID string, limit int) ([]Snapshot, error) {
	var snaps []Snapshot
	err := db.WithContext(ctx).
		Where("host_id = ?", hostID).
		Order("timestamp DESC").
		Limit(limit).
		Find(&snaps).Error
	return snaps, err
}

// StoreAnomalies saves detected anomalies
func (db *DB) StoreAnomalies(ctx context.Context, anomalies []Anomaly) error {
	return db.WithContext(ctx).CreateInBatches(anomalies, 100).Error
}

// GetAnomalies retrieves anomalies with filters
func (db *DB) GetAnomalies(ctx context.Context, filters map[string]interface{}, limit int) ([]Anomaly, error) {
	var anomalies []Anomaly
	query := db.WithContext(ctx)

	if hostID, ok := filters["host_id"]; ok {
		query = query.Where("host_id = ?", hostID)
	}
	if aType, ok := filters["type"]; ok {
		query = query.Where("type = ?", aType)
	}
	if severity, ok := filters["severity"]; ok {
		query = query.Where("severity = ?", severity)
	}
	if resolved, ok := filters["resolved"]; ok {
		query = query.Where("resolved = ?", resolved)
	}

	err := query.Order("first_seen DESC").Limit(limit).Find(&anomalies).Error
	return anomalies, err
}

// AggregateAnomaliesByType returns anomaly counts grouped by type
func (db *DB) AggregateAnomaliesByType(ctx context.Context, hostID string) (map[string]int, error) {
	type Result struct {
		Type  string
		Count int
	}

	var results []Result
	err := db.WithContext(ctx).
		Table("anomalies").
		Where("host_id = ? AND resolved = FALSE", hostID).
		Group("type").
		Select("type, COUNT(*) as count").
		Scan(&results).Error

	if err != nil {
		return nil, err
	}

	counts := make(map[string]int)
	for _, r := range results {
		counts[r.Type] = r.Count
	}
	return counts, nil
}
```

### 5. gRPC Service Definitions (`internal/api/grpc/snapshot_service.go`)

Define protocol buffers for efficient serialization:

```proto
// snapshot.proto
syntax = "proto3";
package netsentinel.grpc;

option go_package = "netsentinel/internal/api/grpc/pb";

message SocketBinding {
    string protocol = 1;      // "tcp", "udp"
    string local_addr = 2;    // "127.0.0.1"
    uint32 local_port = 3;    // 8080
    uint32 uid = 4;           // Effective UID
    uint64 inode = 5;         // Socket inode
}

message ProcessInfo {
    uint32 pid = 1;
    string comm = 2;
    string cmdline = 3;
    string binary_path = 4;
    uint32 uid = 5;
    string user = 6;
    string cgroup = 7;
}

message SocketSnapshot {
    string host_id = 1;
    uint64 sequence_no = 2;
    int64 timestamp = 3;
    repeated SocketBinding sockets = 4;
    map<uint32, ProcessInfo> processes = 5;
    string hash = 6;
}

message IngestSnapshotRequest {
    SocketSnapshot snapshot = 1;
    string agent_token = 2;  // JWT or API key
}

message IngestSnapshotResponse {
    bool success = 1;
    string message = 2;
    int64 snapshot_id = 3;
}

service SnapshotService {
    rpc IngestSnapshot(IngestSnapshotRequest) returns (IngestSnapshotResponse);
}
```

---

## Testing Strategy

### Unit Tests

- Database adapter queries (CRUD operations)
- Request validation and normalization
- Authentication (mTLS, JWT)
- API error handling

### Integration Tests

- Full snapshot ingestion flow
- Query API with various filters
- Anomaly storage and retrieval
- Alert queue dispatch

### Load Tests

- Ingest 1000s of snapshots/sec from multiple agents
- Query performance on large datasets (>1M anomalies)
- Concurrent connections handling

---

## Security Considerations

1. **mTLS**: All agent-to-server communication is encrypted with client certificates
2. **API Key rotation**: Support periodic API key rotation without downtime
3. **Database**: Connect with SSL; use connection pooling with reasonable timeouts
4. **Input validation**: Validate snapshot schema before storage
5. **Audit logging**: Log all authentication attempts, data access, and configuration changes
6. **Rate limiting**: Enforce per-agent ingestion rate limits (configurable)

---

## Performance Optimization

1. **Batch inserts**: Store snapshots in batches (100-500 records per transaction)
2. **Compression**: Enable TimescaleDB compression for snapshots >7 days old
3. **Indexing**: Strategic indexes on commonly queried fields
4. **Connection pooling**: GORM connection pool with reasonable settings
5. **Async dispatch**: Alert dispatch via background jobs, not blocking ingestion

---

## Configuration

### Server Environment Variables

```bash
PORT=8080                          # HTTP API port
GRPC_PORT=9090                     # gRPC port
DB_HOST=localhost
DB_PORT=5432
DB_NAME=netsentinel
DB_USER=postgres
DB_PASSWORD=secure_password
TLS_CERT=/etc/ssl/certs/server.crt
TLS_KEY=/etc/ssl/private/server.key
CA_CERT=/etc/ssl/certs/ca.crt    # For mTLS client validation
JWT_SECRET=secret_jwt_signing_key
LOG_LEVEL=info
```

---

## Next Steps (Phase 4)

- Build web dashboard for visualization
- Implement webhook dispatcher for alerts
- Create single-line installer for agent
- Build PDF audit report generator
