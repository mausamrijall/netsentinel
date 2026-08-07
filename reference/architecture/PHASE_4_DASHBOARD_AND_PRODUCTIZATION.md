# Phase 4: Dashboard, Productization & Delivery

## Overview

Phase 4 transforms NetSentinel from a technical platform into a market-ready security product. This phase includes the interactive web dashboard for real-time monitoring, automated installation scripts for zero-friction agent deployment, and commercial delivery mechanisms (SaaS, audit reports).

**Key Responsibilities:**
- Build interactive web dashboard (Next.js/React) for process/port topology visualization
- Implement real-time alert notifications and remediation workflows
- Create single-line shell installer for one-click agent deployment
- Systemd service file generation and lifecycle management
- PDF/JSON audit report generation for B2B clients
- Packaging (static binary compilation, Docker images)
- Deployment automation (Terraform, Helm, Docker Compose)

---

## Architecture

### Module Structure

```
dashboard/                         # Next.js/React frontend
├── src/
│   ├── app/
│   │   ├── layout.tsx            # Root layout
│   │   ├── page.tsx              # Dashboard home
│   │   └── ...
│   ├── components/
│   │   ├── TopologyMap.tsx       # Interactive process/port graph
│   │   ├── AnomalyTimeline.tsx   # Time-series anomaly chart
│   │   ├── HostGrid.tsx          # Host inventory grid
│   │   └── AlertCenter.tsx       # Real-time alert feed
│   ├── hooks/
│   │   └── useAPI.ts             # REST API client wrapper
│   ├── types/
│   │   └── index.ts              # TypeScript interfaces
│   └── lib/
│       └── auth.ts               # Authentication helpers
├── Dockerfile                    # Docker image
├── next.config.js
└── package.json

install/                          # Agent installation & packaging
├── netsentinel-agent             # Shell installer script
├── templates/
│   ├── systemd.service.tmpl      # systemd unit file template
│   ├── nginx.conf.tmpl           # Example Nginx config
│   └── allowlist.json.tmpl       # Default allowlist
├── packages/
│   ├── Makefile                  # Build static binaries
│   ├── docker/
│   │   └── Dockerfile            # Agent docker image
│   └── scripts/
│       ├── build-release.sh      # Cross-platform binary builds
│       └── sign-binary.sh        # GPG signing
└── README.md                     # Installation guide

reports/                          # Audit report generation
├── templates/
│   ├── pdf.tmpl                  # PDF template (Go)
│   └── json_schema.json          # JSON audit schema
├── generator.go                  # Report builder
└── cmd/
    └── audit-report/
        └── main.go               # CLI tool to generate reports

deploy/                           # Infrastructure as Code
├── docker-compose.yml            # Local dev deployment
├── terraform/
│   ├── main.tf
│   ├── variables.tf
│   └── outputs.tf
├── helm/
│   ├── values.yaml
│   └── templates/
│       ├── server-deployment.yaml
│       ├── postgres-statefulset.yaml
│       └── ingress.yaml
└── kubernetes/
    └── netsentinel-namespace.yaml
```

---

## Implementation Details

### 1. Dashboard Frontend (`dashboard/src/components/TopologyMap.tsx`)

Interactive process/port visualization with D3.js or Cytoscape:

```typescript
import React, { useEffect, useRef, useState } from 'react'
import Cytoscape from 'cytoscape'
import { SocketSnapshot, Anomaly } from '../types'

interface TopologyMapProps {
  snapshot: SocketSnapshot
  anomalies: Anomaly[]
  onSocketClick?: (socket: SocketBinding) => void
}

export const TopologyMap: React.FC<TopologyMapProps> = ({
  snapshot,
  anomalies,
  onSocketClick,
}) => {
  const containerRef = useRef<HTMLDivElement>(null)
  const cyRef = useRef<Cytoscape.Core | null>(null)

  useEffect(() => {
    if (!containerRef.current || !snapshot) return

    // Build Cytoscape graph data from snapshot
    const elements: Cytoscape.ElementDefinition[] = []
    const anomalyMap = new Map(anomalies.map(a => [`${a.port}`, a]))

    // Add host node
    elements.push({
      data: { id: `host-${snapshot.host_id}`, label: snapshot.host_id },
      classes: ['host'],
    })

    // Add process nodes and socket edges
    const processIds = new Set<string>()
    snapshot.sockets.forEach(socket => {
      const procInfo = snapshot.processes[socket.uid]
      if (procInfo && !processIds.has(`proc-${procInfo.pid}`)) {
        elements.push({
          data: {
            id: `proc-${procInfo.pid}`,
            label: procInfo.comm,
            pid: procInfo.pid,
            user: procInfo.user,
            binary: procInfo.binary_path,
          },
          classes: ['process'],
        })
        processIds.add(`proc-${procInfo.pid}`)

        // Edge from host to process
        elements.push({
          data: {
            id: `host-proc-${procInfo.pid}`,
            source: `host-${snapshot.host_id}`,
            target: `proc-${procInfo.pid}`,
          },
          classes: ['belongs-to'],
        })
      }

      // Add socket node
      const anomaly = anomalyMap.get(`${socket.local_port}`)
      const socketId = `socket-${socket.protocol}-${socket.local_addr}-${socket.local_port}`

      elements.push({
        data: {
          id: socketId,
          label: `${socket.local_addr}:${socket.local_port}`,
          port: socket.local_port,
          protocol: socket.protocol,
          address: socket.local_addr,
          anomaly: anomaly?.id,
        },
        classes: [
          'socket',
          anomaly ? `severity-${anomaly.severity}` : 'severity-none',
        ],
      })

      // Edge from process to socket
      if (procInfo) {
        elements.push({
          data: {
            id: `proc-socket-${procInfo.pid}-${socket.local_port}`,
            source: `proc-${procInfo.pid}`,
            target: socketId,
          },
          classes: ['listens-on'],
        })
      }
    })

    // Initialize Cytoscape
    if (cyRef.current) {
      cyRef.current.destroy()
    }

    cyRef.current = Cytoscape({
      container: containerRef.current,
      elements,
      style: topologyStyles,
      layout: {
        name: 'cose-bilkent',
        directed: true,
        animate: true,
        animationDuration: 500,
        randomize: false,
        fit: true,
        padding: 50,
      },
    })

    // Event handlers
    cyRef.current.on('tap', 'node', (evt: any) => {
      const node = evt.target
      if (node.data('protocol')) {
        onSocketClick?.(node.data())
      }
    })

    // Hover effects
    cyRef.current.on('mouseover', 'socket', (evt: any) => {
      evt.target.addClass('hover')
    })
    cyRef.current.on('mouseout', 'socket', (evt: any) => {
      evt.target.removeClass('hover')
    })
  }, [snapshot, anomalies, onSocketClick])

  return <div ref={containerRef} style={{ width: '100%', height: '600px' }} />
}

const topologyStyles: Cytoscape.Stylesheet[] = [
  {
    selector: 'node',
    style: {
      'background-color': '#555',
      'label': 'data(label)',
      'text-valign': 'center',
      'text-halign': 'center',
      'font-size': 10,
    },
  },
  {
    selector: 'node.host',
    style: {
      'background-color': '#2196F3',
      'width': 40,
      'height': 40,
      'font-weight': 'bold',
    },
  },
  {
    selector: 'node.process',
    style: {
      'background-color': '#4CAF50',
      'width': 30,
      'height': 30,
    },
  },
  {
    selector: 'node.socket',
    style: {
      'background-color': '#FFC107',
      'shape': 'rectangle',
      'width': 25,
      'height': 25,
      'font-size': 8,
    },
  },
  {
    selector: 'node.socket.severity-critical',
    style: {
      'background-color': '#F44336',
      'border-width': 3,
      'border-color': '#D32F2F',
    },
  },
  {
    selector: 'node.socket.severity-high',
    style: {
      'background-color': '#FF9800',
      'border-width': 2,
      'border-color': '#F57C00',
    },
  },
  {
    selector: 'node.socket:hover.hover',
    style: {
      'background-color': '#FFEB3B',
      'text-opacity': 1,
    },
  },
  {
    selector: 'edge',
    style: {
      'width': 2,
      'line-color': '#ccc',
      'target-arrow-color': '#ccc',
      'target-arrow-shape': 'triangle',
      'curve-style': 'bezier',
    },
  },
  {
    selector: 'edge.listens-on',
    style: {
      'line-color': '#4CAF50',
      'target-arrow-color': '#4CAF50',
      'opacity': 0.8,
    },
  },
]
```

### 2. Anomaly Timeline Chart (`dashboard/src/components/AnomalyTimeline.tsx`)

Time-series visualization using Recharts:

```typescript
import React, { useMemo } from 'react'
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  Legend,
  ResponsiveContainer,
} from 'recharts'
import { Anomaly } from '../types'

interface AnomalyTimelineProps {
  anomalies: Anomaly[]
  timeRange: { start: Date; end: Date }
}

export const AnomalyTimeline: React.FC<AnomalyTimelineProps> = ({
  anomalies,
  timeRange,
}) => {
  const data = useMemo(() => {
    // Aggregate anomalies by hour
    const buckets = new Map<string, Record<string, number>>()

    anomalies.forEach(a => {
      const hour = new Date(a.first_seen)
      hour.setMinutes(0, 0, 0)
      const key = hour.toISOString()

      if (!buckets.has(key)) {
        buckets.set(key, { timestamp: key })
      }

      const bucket = buckets.get(key)!
      bucket[a.type] = (bucket[a.type] || 0) + 1
    })

    return Array.from(buckets.values())
      .sort((a, b) => a.timestamp.localeCompare(b.timestamp))
      .slice(-24) // Last 24 hours
  }, [anomalies])

  return (
    <ResponsiveContainer width="100%" height={300}>
      <LineChart data={data}>
        <CartesianGrid strokeDasharray="3 3" />
        <XAxis dataKey="timestamp" />
        <YAxis />
        <Tooltip />
        <Legend />
        <Line type="monotone" dataKey="unmapped_port" stroke="#FF9800" />
        <Line type="monotone" dataKey="wildcard_binding" stroke="#F44336" />
        <Line type="monotone" dataKey="unknown_process" stroke="#2196F3" />
        <Line type="monotone" dataKey="shadow_endpoint" stroke="#9C27B0" />
      </LineChart>
    </ResponsiveContainer>
  )
}
```

### 3. Alert Center Component (`dashboard/src/components/AlertCenter.tsx`)

Real-time alert feed with WebSocket support:

```typescript
import React, { useEffect, useState } from 'react'
import { useAPI } from '../hooks/useAPI'
import { AnomalyAlert } from '../types'

interface AlertCenterProps {
  hostId?: string
}

export const AlertCenter: React.FC<AlertCenterProps> = ({ hostId }) => {
  const [alerts, setAlerts] = useState<AnomalyAlert[]>([])
  const [filter, setFilter] = useState<'all' | 'critical' | 'unresolved'>('unresolved')
  const { get } = useAPI()

  useEffect(() => {
    const ws = new WebSocket(`${process.env.REACT_APP_WS_URL}/alerts`)

    ws.onmessage = (event: MessageEvent) => {
      const alert = JSON.parse(event.data) as AnomalyAlert
      if (!hostId || alert.host_id === hostId) {
        setAlerts(prev => [alert, ...prev].slice(0, 100))
      }
    }

    return () => ws.close()
  }, [hostId])

  const filtered = alerts.filter(alert => {
    if (filter === 'critical') {
      return alert.anomalies.some(a => a.severity === 'critical')
    }
    if (filter === 'unresolved') {
      return alert.anomalies.some(a => !a.resolved)
    }
    return true
  })

  return (
    <div className="alert-center">
      <div className="filter-controls">
        <button
          className={filter === 'all' ? 'active' : ''}
          onClick={() => setFilter('all')}
        >
          All
        </button>
        <button
          className={filter === 'critical' ? 'active' : ''}
          onClick={() => setFilter('critical')}
        >
          Critical
        </button>
        <button
          className={filter === 'unresolved' ? 'active' : ''}
          onClick={() => setFilter('unresolved')}
        >
          Unresolved
        </button>
      </div>

      <div className="alert-list">
        {filtered.map(alert => (
          <AlertItem key={alert.id} alert={alert} />
        ))}
      </div>
    </div>
  )
}

const AlertItem: React.FC<{ alert: AnomalyAlert }> = ({ alert }) => {
  const handleResolve = async (anomalyId: string) => {
    // Call API to resolve anomaly
    console.log(`Resolving ${anomalyId}`)
  }

  return (
    <div className="alert-item">
      <div className="alert-header">
        <span className="host">{alert.host_id}</span>
        <span className="time">
          {new Date(alert.timestamp).toLocaleTimeString()}
        </span>
      </div>
      <div className="anomalies">
        {alert.anomalies.map(a => (
          <div key={a.id} className={`anomaly severity-${a.severity}`}>
            <span className="type">{a.type}</span>
            <span className="details">
              {a.port && `Port ${a.port} - ${a.process_name}`}
            </span>
            <button onClick={() => handleResolve(a.id)}>Resolve</button>
          </div>
        ))}
      </div>
    </div>
  )
}
```

### 4. Agent Installer Script (`install/netsentinel-agent`)

Automated single-line installation:

```bash
#!/bin/bash
# NetSentinel Agent Installer
# Usage: curl -sSL https://releases.netsentinel.io/install | sh

set -e

INSTALL_DIR="${INSTALL_DIR:-/opt/netsentinel}"
CONFIG_DIR="${CONFIG_DIR:-/etc/netsentinel}"
LOG_DIR="${LOG_DIR:-/var/log/netsentinel}"
SERVICE_NAME="netsentinel-agent"

COLOR_RED='\033[0;31m'
COLOR_GREEN='\033[0;32m'
COLOR_YELLOW='\033[1;33m'
COLOR_NC='\033[0m'

log_info() {
    echo -e "${COLOR_GREEN}[INFO]${COLOR_NC} $*"
}

log_warn() {
    echo -e "${COLOR_YELLOW}[WARN]${COLOR_NC} $*"
}

log_error() {
    echo -e "${COLOR_RED}[ERROR]${COLOR_NC} $*"
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This installer must be run as root"
        exit 1
    fi
}

detect_os() {
    if [[ "$OSTYPE" == "linux-gnu"* ]]; then
        if grep -q "^NAME=\"Ubuntu\"" /etc/os-release 2>/dev/null; then
            OS="ubuntu"
        elif grep -q "^ID=\"debian\"" /etc/os-release 2>/dev/null; then
            OS="debian"
        elif grep -q "^ID=\"centos\"" /etc/os-release 2>/dev/null; then
            OS="centos"
        else
            OS="linux"
        fi
    else
        log_error "Unsupported OS: $OSTYPE"
        exit 1
    fi
    log_info "Detected OS: $OS"
}

download_binary() {
    local VERSION="${VERSION:-latest}"
    local ARCH=$(uname -m)
    
    if [[ "$ARCH" == "x86_64" ]]; then
        ARCH="amd64"
    fi
    
    local URL="https://releases.netsentinel.io/netsentinel-agent-${VERSION}-linux-${ARCH}"
    
    log_info "Downloading NetSentinel Agent from $URL"
    if ! curl -sSL -o /tmp/netsentinel-agent "$URL"; then
        log_error "Failed to download agent"
        exit 1
    fi
    
    chmod +x /tmp/netsentinel-agent
    log_info "Download complete"
}

install_binary() {
    mkdir -p "$INSTALL_DIR"
    mv /tmp/netsentinel-agent "$INSTALL_DIR/agent"
    log_info "Installed to $INSTALL_DIR/agent"
}

create_config() {
    mkdir -p "$CONFIG_DIR"
    
    if [[ -f "$CONFIG_DIR/config.json" ]]; then
        log_warn "Config already exists at $CONFIG_DIR/config.json, skipping"
        return
    fi
    
    # Prompt for required settings
    read -p "Enter Ingestion Server URL (e.g., https://netsentinel.example.com): " SERVER_URL
    read -p "Enter API Token (or press Enter to generate): " API_TOKEN
    
    if [[ -z "$API_TOKEN" ]]; then
        API_TOKEN=$(openssl rand -hex 16)
        log_info "Generated API token: $API_TOKEN"
    fi
    
    cat > "$CONFIG_DIR/config.json" <<EOF
{
  "server_url": "$SERVER_URL",
  "api_token": "$API_TOKEN",
  "collection_interval": "30s",
  "collection_timeout": "10s",
  "nginx_config_dirs": ["/etc/nginx/sites-enabled", "/etc/nginx/conf.d"],
  "nginx_log_path": "/var/log/nginx/access.log",
  "log_level": "info",
  "log_path": "$LOG_DIR/agent.log"
}
EOF
    
    chmod 600 "$CONFIG_DIR/config.json"
    log_info "Created config at $CONFIG_DIR/config.json"
}

create_systemd_service() {
    cat > /etc/systemd/system/${SERVICE_NAME}.service <<'EOF'
[Unit]
Description=NetSentinel Security Agent
Documentation=https://docs.netsentinel.io
After=network.target

[Service]
Type=simple
ExecStart=/opt/netsentinel/agent -config /etc/netsentinel/config.json
Restart=on-failure
RestartSec=30s
StandardOutput=journal
StandardError=journal
SyslogIdentifier=netsentinel-agent

# Security hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectControlGroups=true
ProtectKernelModules=true
RestrictRealtime=true
RestrictNamespaces=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6

# Required for /proc access
CapabilityBoundingSet=CAP_SYS_ADMIN
AmbientCapabilities=CAP_SYS_ADMIN

[Install]
WantedBy=multi-user.target
EOF
    
    systemctl daemon-reload
    log_info "Created systemd service"
}

install_nginx_config() {
    if ! command -v nginx &> /dev/null; then
        log_warn "Nginx not found, skipping default Nginx setup"
        return
    fi
    
    # Create default allowlist for Nginx
    mkdir -p "$CONFIG_DIR/allowlists"
    cat > "$CONFIG_DIR/allowlists/default.json" <<'EOF'
[
  {
    "binary_path": "/usr/sbin/nginx",
    "user": "www-data",
    "ports": [80, 443],
    "notes": "Nginx reverse proxy"
  }
]
EOF
    
    log_info "Created default allowlist for Nginx"
}

enable_service() {
    systemctl enable "$SERVICE_NAME"
    log_info "Enabled $SERVICE_NAME on boot"
}

start_service() {
    if systemctl start "$SERVICE_NAME"; then
        log_info "Started $SERVICE_NAME"
    else
        log_error "Failed to start $SERVICE_NAME"
        systemctl status "$SERVICE_NAME" || true
    fi
}

verify_installation() {
    sleep 2
    
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_info "Agent is running successfully"
        
        # Display status
        echo ""
        echo "========================="
        echo "Installation Complete!"
        echo "========================="
        systemctl status "$SERVICE_NAME" --no-pager
    else
        log_error "Agent failed to start"
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager
        exit 1
    fi
}

main() {
    check_root
    detect_os
    download_binary
    install_binary
    create_config
    create_systemd_service
    install_nginx_config
    enable_service
    start_service
    verify_installation
    
    log_info "NetSentinel Agent installed successfully!"
    log_info "Server URL: $(jq -r '.server_url' $CONFIG_DIR/config.json)"
    log_info "API Token: $(jq -r '.api_token' $CONFIG_DIR/config.json)"
}

main "$@"
```

### 5. Binary Build Script (`install/packages/Makefile`)

Cross-platform static binary compilation:

```makefile
.PHONY: build build-agent build-server clean release sign-binary

BINARY_AGENT = netsentinel-agent
BINARY_SERVER = netsentinel-server
VERSION ?= $(shell git describe --tags --always --dirty)
BUILD_TIME = $(shell date -u '+%Y-%m-%d_%H:%M:%S')
LDFLAGS = -ldflags "-X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -s -w"

# Target platforms
PLATFORMS = linux/amd64 linux/arm64 linux/arm darwin/amd64 darwin/arm64

build: build-agent build-server

build-agent:
	@echo "Building NetSentinel Agent v$(VERSION)"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) \
		-o bin/$(BINARY_AGENT)-linux-amd64 ./cmd/agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) \
		-o bin/$(BINARY_AGENT)-linux-arm64 ./cmd/agent
	CGO_ENABLED=0 GOOS=linux GOARCH=arm go build $(LDFLAGS) \
		-o bin/$(BINARY_AGENT)-linux-arm ./cmd/agent

build-server:
	@echo "Building NetSentinel Server v$(VERSION)"
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) \
		-o bin/$(BINARY_SERVER)-linux-amd64 ./cmd/server
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) \
		-o bin/$(BINARY_SERVER)-linux-arm64 ./cmd/server

# Build and sign binaries for release
release: build
	@echo "Preparing release v$(VERSION)"
	mkdir -p release
	cp bin/$(BINARY_AGENT)-* release/
	cp bin/$(BINARY_SERVER)-* release/
	# Generate checksums
	cd release && sha256sum * > SHA256SUMS
	# Sign checksums
	gpg --detach-sign --armor SHA256SUMS

# Docker images
docker-build:
	@echo "Building Docker images"
	docker build -f docker/Dockerfile.agent -t netsentinel/agent:$(VERSION) .
	docker build -f docker/Dockerfile.server -t netsentinel/server:$(VERSION) .

docker-push: docker-build
	docker push netsentinel/agent:$(VERSION)
	docker push netsentinel/server:$(VERSION)

clean:
	rm -rf bin release

benchmark:
	go test -bench=. -benchmem ./...

test:
	go test -v -race -coverprofile=coverage.out ./...

lint:
	golangci-lint run ./...
```

### 6. Audit Report Generator (`reports/generator.go`)

Generate PDF/JSON audit reports:

```go
package reports

import (
	"bytes"
	"fmt"
	"time"

	"github.com/go-pdf/fpdf"
	"netsentinel/internal/storage"
)

// AuditReport represents a security audit report
type AuditReport struct {
	HostID           string
	ReportDate       time.Time
	ExecSummary      string
	Findings         []Finding
	Recommendations  []string
	ComplianceStatus map[string]bool // e.g., {"CIS": true, "NIST": false}
	RiskScore        float64         // 0.0 - 10.0
}

// Finding represents a single audit finding
type Finding struct {
	ID           string
	Title        string
	Severity     string // critical, high, medium, low
	Description  string
	Remediation  string
	AffectedPorts []uint16
	Evidence     string
}

// GeneratePDF creates a formatted PDF audit report
func (r *AuditReport) GeneratePDF(filename string) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	// Header
	pdf.SetFont("Helvetica", "B", 20)
	pdf.Cell(0, 10, "NetSentinel Security Audit Report", 0, 1, "C")

	pdf.SetFont("Helvetica", "", 10)
	pdf.Cell(0, 5, fmt.Sprintf("Host: %s", r.HostID), 0, 1, "")
	pdf.Cell(0, 5, fmt.Sprintf("Date: %s", r.ReportDate.Format("2006-01-02")), 0, 1, "")
	pdf.Cell(0, 5, fmt.Sprintf("Risk Score: %.1f/10.0", r.RiskScore), 0, 1, "")

	// Executive Summary
	pdf.SetFont("Helvetica", "B", 14)
	pdf.Cell(0, 10, "Executive Summary", 0, 1, "")

	pdf.SetFont("Helvetica", "", 10)
	pdf.MultiCell(0, 5, r.ExecSummary, 0, "")

	// Findings
	pdf.SetFont("Helvetica", "B", 14)
	pdf.Cell(0, 10, fmt.Sprintf("Findings (%d)", len(r.Findings)), 0, 1, "")

	for _, finding := range r.Findings {
		pdf.SetFont("Helvetica", "B", 11)
		pdf.Cell(0, 7, fmt.Sprintf("%s [%s]", finding.Title, finding.Severity), 0, 1, "")

		pdf.SetFont("Helvetica", "", 9)
		pdf.MultiCell(0, 4, fmt.Sprintf("Description: %s", finding.Description), 0, "")
		pdf.MultiCell(0, 4, fmt.Sprintf("Remediation: %s", finding.Remediation), 0, "")
		pdf.Cell(0, 3, "", 0, 1, "")
	}

	// Recommendations
	pdf.SetFont("Helvetica", "B", 14)
	pdf.Cell(0, 10, "Recommendations", 0, 1, "")

	pdf.SetFont("Helvetica", "", 10)
	for i, rec := range r.Recommendations {
		pdf.Cell(0, 5, fmt.Sprintf("%d. %s", i+1, rec), 0, 1, "")
	}

	// Footer
	pdf.SetY(-15)
	pdf.SetFont("Helvetica", "I", 8)
	pdf.Cell(0, 10, fmt.Sprintf("Page %d", pdf.PageNo()), 0, 0, "C")

	return pdf.OutputFileAndClose(filename)
}

// GenerateJSON creates a machine-readable JSON report
func (r *AuditReport) GenerateJSON() ([]byte, error) {
	data := map[string]interface{}{
		"host_id":          r.HostID,
		"report_date":      r.ReportDate.ISO8601(),
		"risk_score":       r.RiskScore,
		"findings_count":   len(r.Findings),
		"findings":         r.Findings,
		"recommendations":  r.Recommendations,
		"compliance":       r.ComplianceStatus,
	}

	return json.MarshalIndent(data, "", "  ")
}
```

---

## Deployment Configurations

### Docker Compose (`deploy/docker-compose.yml`)

Local development environment:

```yaml
version: '3.8'

services:
  postgres:
    image: timescaledb/timescaledb:latest-pg15
    environment:
      POSTGRES_DB: netsentinel
      POSTGRES_PASSWORD: dev_password
    ports:
      - "5432:5432"
    volumes:
      - postgres_data:/var/lib/postgresql/data

  server:
    build:
      context: ..
      dockerfile: Dockerfile.server
    environment:
      DB_HOST: postgres
      DB_USER: postgres
      DB_PASSWORD: dev_password
      PORT: 8080
      GRPC_PORT: 9090
    ports:
      - "8080:8080"
      - "9090:9090"
    depends_on:
      - postgres

  dashboard:
    build:
      context: ../dashboard
    environment:
      REACT_APP_API_URL: http://localhost:8080/api/v1
    ports:
      - "3000:3000"

volumes:
  postgres_data:
```

### Terraform Configuration (`deploy/terraform/main.tf`)

AWS deployment:

```hcl
provider "aws" {
  region = var.aws_region
}

resource "aws_security_group" "netsentinel" {
  name = "netsentinel-sg"

  ingress {
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = ["0.0.0.0/0"]
  }

  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_rds_cluster" "netsentinel" {
  cluster_identifier      = "netsentinel"
  engine                  = "aurora-postgresql"
  database_name           = "netsentinel"
  master_username         = "postgres"
  master_password         = var.db_password
  skip_final_snapshot     = true
  enabled_cloudwatch_logs_exports = ["postgresql"]
}

resource "aws_ecs_cluster" "netsentinel" {
  name = "netsentinel"
}

resource "aws_ecs_task_definition" "server" {
  family                   = "netsentinel-server"
  network_mode             = "awsvpc"
  requires_compatibilities = ["FARGATE"]
  cpu                      = "256"
  memory                   = "512"

  container_definitions = jsonencode([
    {
      name      = "server"
      image     = "netsentinel/server:latest"
      essential = true
      portMappings = [
        {
          containerPort = 8080
          hostPort      = 8080
        }
      ]
    }
  ])
}
```

---

## Testing & Quality Assurance

### Dashboard Testing

- E2E tests (Cypress/Playwright) for critical flows
- Visual regression testing
- Performance testing (Lighthouse)
- Accessibility testing (axe-core)

### Agent Testing

- Field testing on various Linux distributions
- Upgrade path testing
- High-load scenarios (1000+ processes)
- Network failure resilience

### Integration Testing

- End-to-end flow: agent → server → dashboard
- Multi-host dashboard views
- Real-time alert delivery

---

## Commercial Delivery Model

### Pricing Tiers

1. **Free Tier**: Single host, 30-day data retention, community support
2. **Professional**: $199/month, unlimited hosts, 1-year retention, email support
3. **Enterprise**: Custom pricing, SLA, dedicated support, audit reports

### Audit Reports

- PDF audit report generation: $199 per report
- Custom compliance reports (CIS, NIST, SOC2): $499 per report
- Annual audit service: $2,999/year

### SaaS Deployment

- Fully managed cloud service (AWS, GCP)
- Multi-tenant infrastructure
- Automated backups and disaster recovery
- 99.9% uptime SLA

---

## Post-Launch Operations

### Monitoring & Observability

- Prometheus metrics from agent and server
- Grafana dashboards for infrastructure health
- Alert routing to PagerDuty/Slack
- Cloud Trace for request tracing

### Versioning & Updates

- Semantic versioning (v1.2.3)
- Automatic agent updates via server push
- Zero-downtime rolling deployments
- Rollback capability

### Support & Documentation

- Self-service knowledge base
- Video tutorials for common tasks
- API documentation (OpenAPI/Swagger)
- Example configurations for common stacks

---

## Summary

Phase 4 transforms NetSentinel from a technical platform into a complete, market-ready security product with:
- **Beautiful UI** for real-time monitoring and investigation
- **Friction-free installation** via single-line script
- **Enterprise-ready deployment** (Terraform, Helm, Docker)
- **Commercial packaging** (audit reports, SaaS subscription)
- **Professional support** and operations

The combination of Phases 1-4 delivers a complete, end-to-end security monitoring solution.
