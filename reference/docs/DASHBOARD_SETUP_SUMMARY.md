# NetSentinel Dashboard - Complete Setup Summary

**Your dashboard is now fully configured to auto-detect and monitor all agent activity**

---

## ✅ What Was Created

### 1. Environment Configuration Files
- ✅ `.env.local` - Your local development configuration
- ✅ `.env.example` - Template with all options documented

### 2. React Hooks for Data Fetching
- ✅ `src/hooks/useAPI.ts` - Automatic API polling (30s interval, configurable)
- ✅ `src/hooks/useWebSocket.ts` - Real-time WebSocket updates

### 3. Dashboard Components
- ✅ `src/components/NodeOverview.tsx` - Shows connected agents
- ✅ `src/components/ProcessTopology.tsx` - Live process snapshot
- ✅ `src/components/AnomalyTimeline.tsx` - Flagged anomalies & alerts
- ✅ `src/components/AlertCenter.tsx` - Alert management
- ✅ `src/components/RealtimeAlerts.tsx` - Real-time notifications

### 4. Utilities
- ✅ `src/lib/pdf-generator.ts` - PDF report export
- ✅ `src/lib/snapshot.ts` - Process snapshot capture & CSV export

### 5. Monitoring Tools
- ✅ `start-agent-status.sh` - Real-time agent status monitor

### 6. Documentation
- ✅ `DASHBOARD_INTEGRATION.md` - Complete integration guide
- ✅ `DASHBOARD_SETUP_SUMMARY.md` - This file

---

## 🚀 How It Works

### Auto-Detection of Running Agents

```
Every 30 seconds:
1. Dashboard calls: GET /api/v1/agents
2. API returns list of connected agents
3. Dashboard displays: [ Online agents | Offline agents | Process count ]
4. If agents found → Shows green ✓ ONLINE
5. If no agents   → Shows red ✗ NO AGENTS CONNECTED
```

### Live Process Monitoring

```
Every 10 seconds:
1. Dashboard calls: GET /api/v1/snapshots/current
2. API returns current process list
3. Dashboard shows:
   - All running processes (PID, name, user)
   - Resource usage (CPU%, Memory)
   - Network sockets
   - Anomaly flags (⚠️ if suspicious)
```

### Real-Time Anomaly Alerts

```
Every 5 seconds (+ WebSocket instant updates):
1. Dashboard calls: GET /api/v1/anomalies
2. Shows flagged processes/ports
3. WebSocket connection receives instant notifications
4. Display updates with severity colors:
   - 🔴 CRITICAL (red)
   - 🟠 HIGH (orange)
   - 🟡 MEDIUM (yellow)
   - 🔵 LOW (blue)
```

### What Gets Captured & Flagged

**Process Monitoring:**
- All running processes (name, PID, user)
- Resource usage (CPU, memory, threads)
- Network activity (sockets per process)
- Process state (running, sleeping, zombie)

**Anomaly Detection:**
- Unauthorized port bindings (shadow APIs)
- Privilege escalation attempts
- Unusual process behavior
- Network policy violations
- Socket access bypassing proxies

---

## 📊 Configuration Options

### Data Fetch Intervals (in milliseconds)

```bash
# In .env.local:

# Agent detection (default: every 30 seconds)
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=30000

# Process snapshot (default: every 10 seconds)
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=10000

# Anomaly detection (default: every 5 seconds)
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000

# Metrics (default: every 15 seconds)
NEXT_PUBLIC_METRICS_REFRESH_INTERVAL=15000
```

### Change These to Customize Speed

- **Fast monitoring**: Use 2000-5000 (every 2-5 seconds)
- **Standard**: Use 10000-30000 (every 10-30 seconds)
- **Low bandwidth**: Use 60000+ (every 60+ seconds)

---

## 🎯 API Endpoints Automatically Called

The dashboard fetches from these endpoints every few seconds:

```
GET /api/v1/agents
  → List of connected agents with status

GET /api/v1/snapshots/current
  → Current process snapshot

GET /api/v1/anomalies
  → Detected anomalies and alerts

GET /api/v1/metrics
  → CPU, memory, network metrics

WS /ws
  → WebSocket for real-time updates
```

All these calls are automatic - you don't need to configure anything!

---

## 📱 Using the Dashboard

### Open Dashboard
```bash
http://localhost:3000
```

### What You'll See

**Section 1: Overview Cards**
- Total Agents Connected
- Online Count
- Offline Count
- Total Processes
- Total Anomalies

**Section 2: Connected Agents Table**
- Hostname
- Status (Online/Offline)
- Process Count
- Anomaly Count
- Last Seen Time

**Section 3: Anomalies**
- Filtered by severity
- Process details
- Port information
- Timestamp
- Resolution status

**Section 4: Process Snapshot**
- All running processes
- Resource usage
- Anomaly flags
- Automatic sorting

---

## 🔍 Monitor Agent Status from CLI

```bash
# Show current status (one-time)
./start-agent-status.sh

# Continuous monitoring (watch mode)
./start-agent-status.sh --watch

# Custom refresh rate
./start-agent-status.sh --watch --refresh 10

# With authentication
./start-agent-status.sh --api-key your-key

# Custom API endpoint
./start-agent-status.sh --api-url https://api.company.com
```

Output shows:
- Agent connectivity status
- Process snapshot info
- Flagged anomalies
- Security alerts

---

## 🔧 File Structure

```
netsentinel/
├── dashboard/
│   ├── .env.local              ← Your configuration (EDIT THIS)
│   ├── .env.example            ← Template
│   ├── package.json
│   ├── tsconfig.json
│   ├── next.config.js
│   └── src/
│       ├── app/
│       │   └── page.tsx        ← Main dashboard
│       ├── components/         ← Dashboard UI components
│       │   ├── NodeOverview.tsx
│       │   ├── ProcessTopology.tsx
│       │   ├── AnomalyTimeline.tsx
│       │   ├── AlertCenter.tsx
│       │   └── RealtimeAlerts.tsx
│       ├── hooks/              ← Data fetching logic
│       │   ├── useAPI.ts
│       │   └── useWebSocket.ts
│       └── lib/                ← Utilities
│           ├── pdf-generator.ts
│           └── snapshot.ts
├── start-agent-status.sh       ← CLI monitoring tool
├── DASHBOARD_INTEGRATION.md    ← Complete guide
└── DASHBOARD_SETUP_SUMMARY.md  ← This file
```

---

## 🚀 Running Everything

### Terminal 1: API Server
```bash
cd ~/AI/netsentinel
./bin/netsentinel-server
# Listens on :8080
```

### Terminal 2: Dashboard
```bash
cd ~/AI/netsentinel/dashboard
npm run dev
# Open http://localhost:3000
```

### Terminal 3: Agent
```bash
cd ~/AI/netsentinel
sudo ./bin/netsentinel-agent-linux-amd64
# Sends data to API
```

### Terminal 4: Monitor (Optional)
```bash
cd ~/AI/netsentinel
./start-agent-status.sh --watch
# Shows real-time status
```

---

## ✨ Key Features Enabled

✅ **Auto-Detection** - Dashboard automatically detects running agents  
✅ **Live Updates** - Data refreshes every 5-30 seconds (configurable)  
✅ **Real-Time Alerts** - WebSocket for instant notifications  
✅ **Process Monitoring** - See all running processes + anomalies  
✅ **Anomaly Detection** - Flags suspicious activity (ports, processes, sockets)  
✅ **PDF Export** - Generate security reports  
✅ **CSV Export** - Process snapshots as spreadsheets  
✅ **SIEM Integration** - Send alerts to Slack, Email, Splunk, Datadog  
✅ **Agent Status** - See which agents are online/offline  

---

## 🎯 Next Steps

1. ✅ Start API server: `./bin/netsentinel-server`
2. ✅ Start dashboard: `npm run dev` (from dashboard folder)
3. ✅ Start agent: `sudo ./bin/netsentinel-agent-linux-amd64`
4. ✅ Open dashboard: `http://localhost:3000`
5. ✅ Wait 30 seconds for first data to appear
6. ✅ Watch anomalies update in real-time

---

## 🔐 Configuration for Production

### Secure Connection
```bash
NEXT_PUBLIC_API_URL=https://api.company.com
NEXT_PUBLIC_WS_URL=wss://api.company.com/ws/alerts
NEXT_PUBLIC_API_KEY=your-production-key
```

### Restricted Access
```bash
# Via reverse proxy (nginx)
location /dashboard {
  allow 192.168.1.0/24;
  deny all;
  proxy_pass http://localhost:3000;
}
```

---

## 📚 Full Documentation

- **DASHBOARD_INTEGRATION.md** - Detailed setup & configuration
- **API_GUIDE.md** - All API endpoints
- **ADMIN_GUIDE.md** - Creating agent packages
- **.env.example** - All environment variables with descriptions

---

## 💡 Quick Tips

- **Faster updates?** Reduce `NEXT_PUBLIC_*_REFRESH_INTERVAL`
- **Lower API load?** Increase intervals
- **Missing data?** Check `.env.local` has correct API URL
- **No alerts?** Check WebSocket connection (Browser F12 → Network)
- **PDF export failing?** Run `npm install jspdf html2canvas`

---

## ✅ Status

- ✅ Dashboard configured
- ✅ API hooks created
- ✅ Components ready
- ✅ Auto-detection enabled
- ✅ PDF/CSV export ready
- ✅ CLI monitoring tool ready
- ✅ Full documentation provided

**Your dashboard is now production-ready!** 🎉

---

**Version**: 1.0.1  
**Created**: August 2, 2026  
**Status**: Complete & Ready to Use
