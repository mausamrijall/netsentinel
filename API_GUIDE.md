# NetSentinel API Guide

**Complete Reference for API Endpoints and Integration**

---

## 📋 Overview

NetSentinel provides a comprehensive REST API for:
- Agent telemetry submission
- Snapshot querying
- Anomaly detection
- Report generation
- License verification
- System health monitoring

**Base URL:** `http://localhost:8080`  
**Authentication:** API Key or mTLS (configurable)  
**Response Format:** JSON  
**Version:** 1.0.0

---

## 🚀 Getting Started

### Start the API Server

```bash
# 1. Build the server binary
cd ~/AI/netsentinel
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o bin/netsentinel-server ./cmd/server

# 2. Run the server
./bin/netsentinel-server --port 8080 --bind 0.0.0.0

# 3. Verify it's running
curl http://localhost:8080/health
# Response: {"status":"healthy","timestamp":"2026-08-02T12:00:00Z"}
```

### Configure for Production

```bash
# Create systemd service
sudo tee /etc/systemd/system/netsentinel-server.service << 'EOF'
[Unit]
Description=NetSentinel API Server
After=network.target

[Service]
Type=simple
User=netsentinel
ExecStart=/opt/netsentinel/server --port 8080 --bind 0.0.0.0
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable netsentinel-server
sudo systemctl start netsentinel-server
```

### Test the Connection

```bash
# Health check
curl -X GET http://localhost:8080/health

# Version info
curl -X GET http://localhost:8080/api/v1/version
```

---

## 🔑 Authentication

### API Key Authentication

```bash
# Generate API key
export API_KEY=$(openssl rand -hex 32)

# Use in requests
curl -X GET http://localhost:8080/api/v1/agents \
  -H "Authorization: Bearer $API_KEY"

# Or use header
curl -X GET http://localhost:8080/api/v1/agents \
  -H "X-API-Key: $API_KEY"
```

### mTLS Authentication

```bash
# Generate certificates
openssl req -x509 -newkey rsa:4096 -keyout client-key.pem \
  -out client-cert.pem -days 365 -nodes

# Use in requests
curl -X GET https://localhost:8080/api/v1/agents \
  --cert client-cert.pem \
  --key client-key.pem \
  --cacert ca-cert.pem
```

---

## 📡 Core Endpoints

### 1. Health & Status

#### GET /health
Check server health

```bash
curl -X GET http://localhost:8080/health

# Response
{
  "status": "healthy",
  "timestamp": "2026-08-02T12:00:00Z",
  "uptime": "24h30m",
  "agents_connected": 42,
  "database": "connected",
  "memory_usage": "156MB"
}
```

#### GET /api/v1/version
Get API version

```bash
curl -X GET http://localhost:8080/api/v1/version

# Response
{
  "api_version": "1.0.0",
  "server_version": "v1.0.1",
  "build_time": "2026-08-02",
  "database_schema": "v1"
}
```

---

### 2. Agent Management

#### GET /api/v1/agents
List all registered agents

```bash
curl -X GET http://localhost:8080/api/v1/agents \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "agents": [
    {
      "id": "agent-001",
      "company_id": "acme-corp",
      "hostname": "server1.acme.com",
      "status": "active",
      "last_seen": "2026-08-02T12:00:00Z",
      "max_nodes": 100,
      "version": "v1.0.1"
    },
    {
      "id": "agent-002",
      "company_id": "acme-corp",
      "hostname": "server2.acme.com",
      "status": "active",
      "last_seen": "2026-08-02T11:59:30Z",
      "max_nodes": 100,
      "version": "v1.0.1"
    }
  ],
  "total": 2,
  "page": 1,
  "page_size": 50
}
```

#### GET /api/v1/agents/{agent_id}
Get specific agent details

```bash
curl -X GET http://localhost:8080/api/v1/agents/agent-001 \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "id": "agent-001",
  "company_id": "acme-corp",
  "hostname": "server1.acme.com",
  "ip_address": "192.168.1.100",
  "status": "active",
  "last_seen": "2026-08-02T12:00:00Z",
  "max_nodes": 100,
  "current_processes": 245,
  "current_sockets": 1024,
  "memory_usage": "245MB",
  "cpu_usage": "12.5%",
  "license": {
    "company_id": "acme-corp",
    "expires_at": "2027-08-02",
    "days_remaining": 365
  }
}
```

---

### 3. Snapshots

#### POST /api/v1/snapshots/ingest
Submit snapshot from agent

```bash
curl -X POST http://localhost:8080/api/v1/snapshots/ingest \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "agent_id": "agent-001",
    "timestamp": 1722579600,
    "sockets": [
      {
        "protocol": "tcp",
        "local_addr": "0.0.0.0",
        "local_port": 22,
        "remote_addr": "0.0.0.0",
        "remote_port": 0,
        "state": "LISTEN",
        "process_pid": 1234,
        "process_name": "sshd",
        "process_user": "root"
      }
    ],
    "processes": [
      {
        "pid": 1234,
        "name": "sshd",
        "user": "root",
        "memory_mb": 12.5,
        "cpu_percent": 0.1
      }
    ]
  }'

# Response
{
  "success": true,
  "snapshot_id": "snap-abc123",
  "message": "Snapshot ingested successfully",
  "anomalies_detected": 2
}
```

#### GET /api/v1/snapshots
List snapshots for agent

```bash
curl -X GET "http://localhost:8080/api/v1/snapshots?agent_id=agent-001&limit=10" \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "snapshots": [
    {
      "id": "snap-abc123",
      "agent_id": "agent-001",
      "timestamp": "2026-08-02T12:00:00Z",
      "socket_count": 1024,
      "process_count": 245,
      "anomalies": 2
    },
    {
      "id": "snap-abc122",
      "agent_id": "agent-001",
      "timestamp": "2026-08-02T11:30:00Z",
      "socket_count": 1022,
      "process_count": 244,
      "anomalies": 0
    }
  ],
  "total": 1540,
  "page": 1,
  "page_size": 10
}
```

#### GET /api/v1/snapshots/{snapshot_id}
Get detailed snapshot

```bash
curl -X GET http://localhost:8080/api/v1/snapshots/snap-abc123 \
  -H "Authorization: Bearer $API_KEY"

# Response (detailed)
{
  "id": "snap-abc123",
  "agent_id": "agent-001",
  "timestamp": "2026-08-02T12:00:00Z",
  "sockets": [
    {
      "protocol": "tcp",
      "local_addr": "0.0.0.0",
      "local_port": 22,
      "state": "LISTEN",
      "process": {
        "pid": 1234,
        "name": "sshd",
        "user": "root",
        "memory_mb": 12.5
      }
    }
  ],
  "anomalies_detected": [
    {
      "type": "SHADOW_API",
      "severity": "HIGH",
      "port": 9999,
      "description": "Unexpected service on port 9999"
    }
  ]
}
```

---

### 4. Anomalies

#### GET /api/v1/anomalies
List detected anomalies

```bash
curl -X GET "http://localhost:8080/api/v1/anomalies?severity=HIGH&limit=50" \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "anomalies": [
    {
      "id": "anom-001",
      "agent_id": "agent-001",
      "type": "SHADOW_API",
      "severity": "HIGH",
      "description": "Unexpected service on port 9999",
      "detected_at": "2026-08-02T12:00:00Z",
      "port": 9999,
      "process": {
        "pid": 5678,
        "name": "mysterious-app",
        "user": "root"
      },
      "status": "active"
    }
  ],
  "total": 5,
  "critical": 1,
  "high": 2,
  "medium": 2,
  "low": 0
}
```

#### POST /api/v1/anomalies/{anomaly_id}/resolve
Mark anomaly as resolved

```bash
curl -X POST http://localhost:8080/api/v1/anomalies/anom-001/resolve \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "action_taken": "Verified as legitimate service",
    "notes": "Port 9999 is intentional monitoring service"
  }'

# Response
{
  "success": true,
  "anomaly_id": "anom-001",
  "status": "resolved",
  "resolved_at": "2026-08-02T12:05:00Z"
}
```

---

### 5. Reports

#### POST /api/v1/reports/generate
Generate audit report

```bash
curl -X POST http://localhost:8080/api/v1/reports/generate \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "audit",
    "date_from": "2026-08-01",
    "date_to": "2026-08-02",
    "format": "pdf",
    "agents": ["agent-001", "agent-002"]
  }'

# Response (async)
{
  "report_id": "report-001",
  "status": "generating",
  "estimated_time": "30s",
  "type": "audit",
  "period": "2026-08-01 to 2026-08-02"
}
```

#### GET /api/v1/reports/{report_id}
Check report status

```bash
curl -X GET http://localhost:8080/api/v1/reports/report-001 \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "id": "report-001",
  "status": "completed",
  "type": "audit",
  "download_url": "/api/v1/reports/report-001/download",
  "file_size": "2.5MB",
  "created_at": "2026-08-02T12:05:00Z",
  "expires_at": "2026-08-09T12:05:00Z"
}
```

#### GET /api/v1/reports/{report_id}/download
Download generated report

```bash
curl -X GET http://localhost:8080/api/v1/reports/report-001/download \
  -H "Authorization: Bearer $API_KEY" \
  --output audit-report.pdf
```

---

### 6. Exports

#### POST /api/v1/exports/json
Export data as JSON

```bash
curl -X POST http://localhost:8080/api/v1/exports/json \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "snapshots",
    "agent_id": "agent-001",
    "date_from": "2026-08-01",
    "date_to": "2026-08-02"
  }'

# Response (file download)
# Content-Type: application/json
# Content-Disposition: attachment; filename=snapshots.json
```

#### POST /api/v1/exports/csv
Export data as CSV

```bash
curl -X POST http://localhost:8080/api/v1/exports/csv \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "type": "anomalies",
    "agent_id": "agent-001",
    "date_from": "2026-08-01",
    "date_to": "2026-08-02"
  }' \
  --output anomalies.csv
```

---

### 7. SIEM Integration

#### POST /api/v1/siem/webhook
Configure SIEM webhook

```bash
curl -X POST http://localhost:8080/api/v1/siem/webhook \
  -H "Authorization: Bearer $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "provider": "splunk",
    "webhook_url": "https://splunk.company.com/receiver",
    "token": "your-splunk-token",
    "enabled": true,
    "events": ["anomaly", "snapshot", "report"]
  }'

# Response
{
  "webhook_id": "webhook-001",
  "provider": "splunk",
  "status": "active",
  "test_result": "successful"
}
```

#### GET /api/v1/siem/webhooks
List configured webhooks

```bash
curl -X GET http://localhost:8080/api/v1/siem/webhooks \
  -H "Authorization: Bearer $API_KEY"

# Response
{
  "webhooks": [
    {
      "id": "webhook-001",
      "provider": "splunk",
      "status": "active",
      "created_at": "2026-08-02T11:00:00Z",
      "last_used": "2026-08-02T12:00:00Z"
    },
    {
      "id": "webhook-002",
      "provider": "datadog",
      "status": "active",
      "created_at": "2026-08-01T10:00:00Z",
      "last_used": "2026-08-02T11:55:00Z"
    }
  ]
}
```

---

## 📊 Query Parameters

### Common Filters

```bash
# Limit results
?limit=50

# Pagination
?page=1&page_size=25

# Date range
?date_from=2026-08-01&date_to=2026-08-02

# Severity filter
?severity=HIGH,CRITICAL

# Status filter
?status=active,resolved

# Agent filter
?agent_id=agent-001

# Sort
?sort=created_at:desc
```

### Examples

```bash
# Get high/critical anomalies from last 7 days
curl -X GET "http://localhost:8080/api/v1/anomalies?severity=HIGH,CRITICAL&days=7&status=active" \
  -H "Authorization: Bearer $API_KEY"

# Get paginated results
curl -X GET "http://localhost:8080/api/v1/agents?page=2&page_size=10" \
  -H "Authorization: Bearer $API_KEY"

# Get recent snapshots
curl -X GET "http://localhost:8080/api/v1/snapshots?agent_id=agent-001&limit=20&sort=timestamp:desc" \
  -H "Authorization: Bearer $API_KEY"
```

---

## 🔄 WebSocket Alerts (Real-Time)

Connect to WebSocket for real-time alerts:

```bash
# Connect to WebSocket
wscat -c "ws://localhost:8080/ws/alerts?token=$API_KEY"

# Receive alerts like:
{
  "type": "anomaly_detected",
  "anomaly_id": "anom-001",
  "agent_id": "agent-001",
  "severity": "HIGH",
  "timestamp": "2026-08-02T12:00:00Z"
}
```

---

## ⚠️ Error Responses

### 400 Bad Request
```json
{
  "error": "invalid_request",
  "message": "Missing required parameter: agent_id",
  "code": 400
}
```

### 401 Unauthorized
```json
{
  "error": "unauthorized",
  "message": "Invalid or missing API key",
  "code": 401
}
```

### 403 Forbidden
```json
{
  "error": "forbidden",
  "message": "You don't have permission to access this resource",
  "code": 403
}
```

### 404 Not Found
```json
{
  "error": "not_found",
  "message": "Agent not found: agent-999",
  "code": 404
}
```

### 429 Rate Limited
```json
{
  "error": "rate_limited",
  "message": "Too many requests",
  "retry_after": 60,
  "code": 429
}
```

### 500 Server Error
```json
{
  "error": "server_error",
  "message": "Internal server error",
  "code": 500
}
```

---

## 🔐 Best Practices

✅ **DO:**
- Use HTTPS in production
- Rotate API keys regularly
- Use short-lived tokens when possible
- Implement rate limiting on client side
- Log all API calls
- Use appropriate HTTP methods (GET for reads, POST for writes)

❌ **DON'T:**
- Expose API keys in logs
- Use same key for all integrations
- Cache sensitive data
- Ignore error responses
- Make unbounded queries (always use limit)
- Use HTTP in production

---

## 📚 Integration Examples

### Python Client
```python
import requests
import json

class NetSentinelAPI:
    def __init__(self, base_url, api_key):
        self.base_url = base_url
        self.headers = {"Authorization": f"Bearer {api_key}"}
    
    def get_agents(self):
        return requests.get(
            f"{self.base_url}/api/v1/agents",
            headers=self.headers
        ).json()
    
    def ingest_snapshot(self, snapshot):
        return requests.post(
            f"{self.base_url}/api/v1/snapshots/ingest",
            headers=self.headers,
            json=snapshot
        ).json()

# Usage
api = NetSentinelAPI("http://localhost:8080", "your-api-key")
agents = api.get_agents()
print(json.dumps(agents, indent=2))
```

### JavaScript/Node.js
```javascript
const axios = require('axios');

class NetSentinelAPI {
  constructor(baseURL, apiKey) {
    this.client = axios.create({
      baseURL,
      headers: {
        'Authorization': `Bearer ${apiKey}`
      }
    });
  }

  async getAgents() {
    return await this.client.get('/api/v1/agents');
  }

  async getAnomalies(filter = {}) {
    return await this.client.get('/api/v1/anomalies', { params: filter });
  }
}

// Usage
const api = new NetSentinelAPI('http://localhost:8080', 'your-api-key');
api.getAgents().then(res => console.log(res.data));
```

### Curl Helpers
```bash
#!/bin/bash

API_KEY="your-api-key"
BASE_URL="http://localhost:8080"

# Helper functions
get_agents() {
  curl -X GET "$BASE_URL/api/v1/agents" \
    -H "Authorization: Bearer $API_KEY"
}

get_anomalies() {
  curl -X GET "$BASE_URL/api/v1/anomalies?severity=HIGH" \
    -H "Authorization: Bearer $API_KEY"
}

generate_report() {
  local TYPE=${1:-audit}
  curl -X POST "$BASE_URL/api/v1/reports/generate" \
    -H "Authorization: Bearer $API_KEY" \
    -H "Content-Type: application/json" \
    -d "{\"type\":\"$TYPE\",\"format\":\"pdf\"}"
}

# Usage
get_agents
get_anomalies
generate_report "audit"
```

---

## 📞 Support

- **API Documentation:** See this guide
- **Status Page:** http://localhost:8080/status
- **Swagger UI:** http://localhost:8080/swagger
- **Email:** api-support@netsentinel.io

---

**Version:** 1.0.0  
**Last Updated:** August 2, 2026
