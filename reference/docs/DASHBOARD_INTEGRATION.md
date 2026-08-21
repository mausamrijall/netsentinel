# NetSentinel Dashboard Integration Guide

**Complete guide to connecting the Dashboard with Agent and API Server**

---

## 📋 Overview

```
Agent (Linux)          →  API Server (Go)          →  Dashboard (Next.js)
├─ Collects processes      ├─ Stores snapshots        ├─ Fetches data (30s)
├─ Detects anomalies       ├─ Exposes REST API        ├─ Real-time WebSocket
└─ Sends data              └─ Manages agents          └─ Shows visualization
```

---

## 🚀 Quick Start

### 1. Start the API Server
```bash
cd ~/AI/netsentinel
./bin/netsentinel-server
```

### 2. Start the Dashboard
```bash
cd ~/AI/netsentinel/dashboard
npm install
npm run dev
# Open http://localhost:3000
```

### 3. Start the Agent
```bash
cd ~/AI/netsentinel
sudo ./bin/netsentinel-agent-linux-amd64
```

---

## 🔧 Dashboard Configuration

The dashboard reads from `.env.local` for all settings:

```bash
# Copy from example
cp .env.example .env.local

# Edit configuration
nano .env.local
```

### Key Environment Variables

| Variable | Default | Purpose |
|----------|---------|---------|
| `NEXT_PUBLIC_API_URL` | `http://localhost:8080` | API Server endpoint |
| `NEXT_PUBLIC_API_KEY` | - | Authentication token |
| `NEXT_PUBLIC_WS_URL` | `ws://localhost:8080/ws/alerts` | WebSocket for real-time updates |
| `NEXT_PUBLIC_AGENT_REFRESH_INTERVAL` | `30000` | Fetch agents every 30 seconds |
| `NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL` | `10000` | Fetch processes every 10 seconds |
| `NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL` | `5000` | Fetch anomalies every 5 seconds |
| `NEXT_PUBLIC_METRICS_REFRESH_INTERVAL` | `15000` | Fetch metrics every 15 seconds |

### Changing Data Fetch Intervals

All intervals are in milliseconds (1000 = 1 second):

```bash
# Fast monitoring: Every 5 seconds
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=5000

# Slow monitoring: Every 60 seconds
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=60000

# Very fast anomaly detection: Every 2 seconds
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=2000
```

---

## 📊 What the Dashboard Shows

### 1. Agent Overview
- Total agents connected
- Online/Offline count
- Total processes being monitored
- Number of anomalies detected
- Last contact time per agent

**Updates**: Every 30 seconds (configurable)

### 2. Process Snapshot
- All running processes with PID
- Resource usage (CPU%, Memory)
- Process user and state
- Network sockets per process
- Anomaly flags (⚠️ if suspicious)

**Updates**: Every 10 seconds (configurable)

### 3. Anomalies Detected
- 🔴 CRITICAL alerts
- 🟠 HIGH severity issues
- 🟡 MEDIUM priority
- 🔵 LOW information

Shows process details, ports, and timestamps.

**Updates**: Every 5 seconds (configurable, real-time via WebSocket)

### 4. Real-Time Alerts
WebSocket connection for instant notifications of:
- New anomalies
- Agent status changes
- Network changes
- Policy violations

---

## 🔌 API Endpoints Used

The dashboard automatically calls these REST endpoints:

```
GET /api/v1/agents
  - List all connected agents
  
GET /api/v1/snapshots/current
  - Current process snapshot
  
GET /api/v1/anomalies
  - List detected anomalies
  
GET /api/v1/metrics
  - System metrics and graphs

WS /ws
  - WebSocket for real-time updates
```

---

## 📱 Using the Dashboard

### Morning Check

1. Open http://localhost:3000
2. Check "Agent Connectivity" - all green?
3. Review "Flagged Anomalies" section
4. Look at "Process Snapshot" for suspicious processes
5. Export report if needed

### Monitoring

- Anomalies update every 5 seconds
- Click any alert to see full details
- Filter anomalies by severity
- Mark resolved when handled

### Exporting Data

- **CSV Export**: Process snapshot as spreadsheet
- **PDF Report**: Formatted security report
- **SIEM Export**: Send to Slack, Email, Splunk, etc.

---

## 🎯 Configuration Examples

### Fast Monitoring (Every 5 seconds)
```bash
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=5000
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=5000
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=2000
```

### Remote API Server
```bash
NEXT_PUBLIC_API_URL=https://api.company.com
NEXT_PUBLIC_WS_URL=wss://api.company.com/ws/alerts
NEXT_PUBLIC_API_KEY=your-production-key
```

### Low Bandwidth Mode
```bash
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=60000
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=30000
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=30000
```

---

## 🔒 Security Configuration

### Enable HTTPS
```bash
NEXT_PUBLIC_API_URL=https://api.security.company.com
NEXT_PUBLIC_WS_URL=wss://api.security.company.com/ws/alerts
```

### Add API Authentication
```bash
NEXT_PUBLIC_API_KEY=your-generated-api-key
```

---

## 📈 Performance Tuning

### High Dashboard Load?
- Increase refresh intervals (slower = less load)
- Disable unused features
- Run on machine with more resources

### High API Load?
- Increase refresh intervals on dashboard
- Enable caching on API server
- Add rate limiting

---

## 🔧 Checking Agent Status

Use the included monitoring tool:

```bash
# Show current status
./start-agent-status.sh

# Continuous monitoring (updates every 10 seconds)
./start-agent-status.sh --watch --refresh 10

# With authentication
./start-agent-status.sh --api-key your-key

# Custom API endpoint
./start-agent-status.sh --api-url https://api.company.com
```

Output shows:
- Connected agents count
- Current processes
- Flagged anomalies
- Security alerts

---

## 🆘 Troubleshooting

### Dashboard shows "No agents connected"

**Check API is running:**
```bash
curl http://localhost:8080/health
```

**Check agent is running:**
```bash
./start-agent-status.sh
```

**Check .env.local has correct URL:**
```bash
grep NEXT_PUBLIC_API_URL .env.local
```

### Anomalies not updating

**Check WebSocket connection (Browser F12 → Network → WS)**
Should show: `ws://localhost:8080/ws/alerts` (Connected)

**Check interval setting:**
```bash
# Make sure anomaly interval is reasonable
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000
```

### Slow performance

```bash
# Increase intervals to reduce API calls
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=60000
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=15000
```

---

## 📚 File Locations

```
dashboard/
├── .env.local              ← Configuration (you create this)
├── .env.example            ← Template (copy from this)
├── src/
│   ├── components/         ← UI components
│   ├── hooks/
│   │   ├── useAPI.ts       ← Data fetching hook
│   │   └── useWebSocket.ts ← Real-time updates
│   └── lib/
│       ├── pdf-generator.ts ← PDF export
│       └── snapshot.ts      ← Process capture
```

---

## 🔗 Related Documentation

- `.env.example` - All configuration options
- `ADMIN_GUIDE.md` - Creating agent packages
- `API_GUIDE.md` - Complete API reference

---

**Version**: 1.0.1  
**Last Updated**: August 2, 2026
