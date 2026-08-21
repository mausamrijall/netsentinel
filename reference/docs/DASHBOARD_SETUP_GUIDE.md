# 🌐 NetSentinel Dashboard Setup Guide

**Option 7: Dashboard Web UI - Fully Automated Setup**

---

## 📋 Overview

When you select **Option 7** from the start.sh menu, the system will:

1. ✅ Auto-detect existing dashboard or prompt for directory
2. ✅ Auto-generate `.env.local` with all configuration
3. ✅ Install Node.js dependencies (npm install)
4. ✅ Start the Next.js development server
5. ✅ Open dashboard in your default browser

**Time**: ~2-3 minutes first run, <10 seconds subsequent runs

---

## 🚀 Quick Start

```bash
cd ~/AI/netsentinel
./start.sh

# Select: 7. 🌐 Dashboard Web UI - Open web dashboard
# Follow prompts...
```

---

## 📝 What Gets Configured Automatically

### API Configuration

```env
# Auto-detected from your system
NEXT_PUBLIC_API_URL=http://192.168.1.100:8080  # Your actual IP
NEXT_PUBLIC_WS_URL=ws://192.168.1.100:8080/ws/alerts

# Default key (for development)
NEXT_PUBLIC_API_KEY=dev-key-local
```

### Data Fetching

```env
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=30000        # Fetch agents every 30s
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=10000      # Fetch processes every 10s
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000       # Fetch anomalies every 5s
NEXT_PUBLIC_METRICS_REFRESH_INTERVAL=15000      # Fetch metrics every 15s
```

### Features Enabled

```env
NEXT_PUBLIC_ENABLE_LIVE_THREADS=true            # Live process monitoring
NEXT_PUBLIC_ENABLE_PDF_EXPORT=true              # Export to PDF
NEXT_PUBLIC_ENABLE_CSV_EXPORT=true              # Export to CSV
NEXT_PUBLIC_ENABLE_SIEM_INTEGRATION=true        # Slack/Email/Splunk
NEXT_PUBLIC_ENABLE_PROCESS_SNAPSHOT=true        # Process capturing
```

### Dashboard Server

```env
NEXT_PUBLIC_DASHBOARD_PORT=3000                 # Default Next.js port
NEXT_PUBLIC_DASHBOARD_TITLE=NetSentinel Dashboard
```

### Performance & UI

```env
NEXT_PUBLIC_THEME=auto                          # Auto detect light/dark
NEXT_PUBLIC_DARK_MODE=false                     # Start in light mode
NEXT_PUBLIC_ALERT_SOUND_ENABLED=true            # Sound alerts for anomalies

# Cache & API Timeouts
NEXT_PUBLIC_CACHE_TTL=300000                    # 5 minute cache
NEXT_PUBLIC_API_TIMEOUT=10000                   # 10s request timeout
NEXT_PUBLIC_WS_RECONNECT_DELAY=5000             # 5s reconnect backoff
```

---

## 📊 Dashboard Features

Once started, the dashboard provides:

### 1. **Agent Overview** (Top-left)
```
Connected Agents:  5 online
Total Processes:   2,847
Anomalies:         3 HIGH, 12 MEDIUM
Last Updated:      30 seconds ago
```

### 2. **Process Snapshot** (Main area)
```
Real-time process list with:
- PID, Name, User, CPU%, Memory
- Network sockets per process
- Anomaly indicators (⚠️)
- Live update every 10 seconds
```

### 3. **Anomaly Timeline** (Right panel)
```
CRITICAL (0) - Red
HIGH (3) - Orange
  • Unauthorized port 8081 (nginx)
  • Privilege escalation (python)
  • Unknown process (mystery-app)
MEDIUM (12) - Yellow
```

### 4. **Real-Time Alerts** (WebSocket)
```
✓ New anomalies appear instantly
✓ Agent status changes immediately
✓ Process changes in real-time
✓ Sound alert on HIGH/CRITICAL
```

### 5. **Export Capabilities**
```
📊 CSV Export     - Process list spreadsheet
📄 PDF Report     - Security audit document
📧 JSON Archive   - Complete data export
🔌 SIEM Send      - Slack/Email/Splunk
```

---

## 📁 Directory Structure

After setup, you'll have:

```
./dashboard/
├── .env.local              ← Generated config
├── .next/                  ← Build cache
├── node_modules/           ← Dependencies
├── src/
│   ├── app/               ← Next.js pages
│   ├── components/        ← React components
│   │   ├── AlertCenter.tsx
│   │   ├── AnomalyTimeline.tsx
│   │   ├── NodeOverview.tsx
│   │   ├── ProcessTopology.tsx
│   │   └── RealtimeAlerts.tsx
│   ├── hooks/             ← Custom hooks
│   │   ├── useAPI.ts      ← REST API calls
│   │   └── useWebSocket.ts ← Real-time updates
│   ├── lib/               ← Utilities
│   │   ├── pdf-generator.ts
│   │   └── snapshot.ts
│   └── types/             ← TypeScript definitions
├── package.json
├── tsconfig.json
└── tailwind.config.js
```

---

## 🔧 Customizing Configuration

After initial setup, you can edit `.env.local` to customize:

### Change Refresh Intervals

```bash
# Edit dashboard/.env.local
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=60000        # Change to 60s
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=2000       # Change to 2s (faster)
```

Then restart dashboard:
```bash
# Kill current process
pkill -f "next dev"

# Start again
cd ./dashboard && npm run dev
```

### Change API Server

```bash
# If API moved to different host
NEXT_PUBLIC_API_URL=http://192.168.1.50:8080
NEXT_PUBLIC_WS_URL=ws://192.168.1.50:8080/ws/alerts
```

### Enable SIEM Integration

```bash
# For Slack notifications
NEXT_PUBLIC_SLACK_WEBHOOK_URL=https://hooks.slack.com/services/YOUR/WEBHOOK/URL

# For Email alerts
NEXT_PUBLIC_ALERT_EMAIL=security-team@company.com

# For Splunk forwarding
NEXT_PUBLIC_SPLUNK_HEC_URL=https://splunk.company.com:8088
NEXT_PUBLIC_SPLUNK_HEC_TOKEN=your-token
```

---

## 🧪 Testing the Dashboard

Once running:

### 1. Check API Connection
```bash
curl http://localhost:8080/health
# Should return: {"success":true,"message":"server healthy"}
```

### 2. List Connected Agents
```bash
curl http://localhost:8080/api/v1/nodes | jq '.data | length'
# Should show number of connected agents
```

### 3. Get Latest Snapshot
```bash
curl "http://localhost:8080/api/v1/snapshots/localhost" | jq '.data[0].sockets_count'
# Should show number of sockets detected
```

### 4. Check Anomalies
```bash
curl http://localhost:8080/api/v1/anomalies | jq '.data | length'
# Should show number of detected anomalies
```

---

## 📱 Browser Access

| URL | Purpose |
|-----|---------|
| `http://localhost:3000` | Local development |
| `http://192.168.1.100:3000` | Network access |
| `https://dashboard.company.com` | Production (with reverse proxy) |

---

## 🔍 Troubleshooting

### Dashboard won't start

**Check Node.js:**
```bash
node --version
npm --version
```

**If missing, install:**
```bash
# Ubuntu/Debian
sudo apt-get install nodejs npm

# Fedora/RHEL
sudo dnf install nodejs npm

# macOS
brew install node
```

### Dashboard shows "Cannot connect to API"

**Check API server:**
```bash
curl http://localhost:8080/health

# If fails:
systemctl status netsentinel
journalctl -u netsentinel -n 20
```

### WebSocket connection keeps dropping

**Increase reconnect delay in .env.local:**
```env
NEXT_PUBLIC_WS_RECONNECT_DELAY=10000  # Increase to 10s
```

### Dashboard is slow

**Increase refresh intervals:**
```env
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=60000        # 60s instead of 30s
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=30000      # 30s instead of 10s
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=10000      # 10s instead of 5s
```

### Check dashboard logs

```bash
# Real-time logs
tail -f /tmp/dashboard.log

# Or find process
ps aux | grep "next dev"

# Kill if hung
pkill -f "next dev"
```

---

## 📋 Configuration Template

Here's the complete `.env.local` that gets auto-generated:

```env
# ============================================================
# API Configuration (Auto-detected)
# ============================================================
NEXT_PUBLIC_API_URL=http://YOUR_IP:8080
NEXT_PUBLIC_WS_URL=ws://YOUR_IP:8080/ws/alerts
NEXT_PUBLIC_API_KEY=dev-key-local

# ============================================================
# Dashboard Server
# ============================================================
NEXT_PUBLIC_DASHBOARD_PORT=3000
NEXT_PUBLIC_DASHBOARD_TITLE=NetSentinel Dashboard

# ============================================================
# Data Refresh Intervals (milliseconds)
# ============================================================
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=30000        # Agents: 30s
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=10000      # Processes: 10s
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000       # Anomalies: 5s
NEXT_PUBLIC_METRICS_REFRESH_INTERVAL=15000      # Metrics: 15s

# ============================================================
# Feature Flags
# ============================================================
NEXT_PUBLIC_ENABLE_LIVE_THREADS=true
NEXT_PUBLIC_ENABLE_PDF_EXPORT=true
NEXT_PUBLIC_ENABLE_CSV_EXPORT=true
NEXT_PUBLIC_ENABLE_SIEM_INTEGRATION=true
NEXT_PUBLIC_ENABLE_PROCESS_SNAPSHOT=true

# ============================================================
# UI & Theme
# ============================================================
NEXT_PUBLIC_THEME=auto
NEXT_PUBLIC_DARK_MODE=false
NEXT_PUBLIC_ALERT_SOUND_ENABLED=true

# ============================================================
# Performance Tuning
# ============================================================
NEXT_PUBLIC_CACHE_TTL=300000
NEXT_PUBLIC_API_TIMEOUT=10000
NEXT_PUBLIC_WS_RECONNECT_DELAY=5000
NEXT_PUBLIC_MAX_CONCURRENT_REQUESTS=10

# ============================================================
# Agent Configuration
# ============================================================
NEXT_PUBLIC_AGENT_CONTROL_SOCKET=/tmp/netsentinel.sock
NEXT_PUBLIC_AGENT_LOG_PATH=/var/log/netsentinel/agent.log
```

---

## 🎯 Next Steps

1. **Start Agent**:
   ```bash
   ./start.sh
   Select option 3: Start Service
   ```

2. **Launch Dashboard**:
   ```bash
   ./start.sh
   Select option 7: Dashboard Web UI
   ```

3. **Monitor Agents**:
   - Open http://localhost:3000 in browser
   - Watch for connected agents
   - Monitor anomalies in real-time

4. **Export Data**:
   - Use CSV export for spreadsheet analysis
   - Use PDF export for reports
   - Use JSON export for automation

---

## 📞 Support

Having issues? Check:
1. API server is running: `curl http://localhost:8080/health`
2. Database has data: `curl http://localhost:8080/api/v1/nodes`
3. Node.js installed: `node --version`
4. Dashboard logs: `cat /tmp/dashboard.log`

---

**Version**: 1.0  
**Last Updated**: August 5, 2026  
**Status**: Production Ready ✅
