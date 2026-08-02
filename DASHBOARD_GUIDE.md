# NetSentinel Dashboard Guide

**Complete Guide to Web Dashboard Setup, Usage, and Features**

---

## 📊 Overview

The NetSentinel Dashboard is a real-time web interface for monitoring, analyzing, and managing your security infrastructure.

**URL:** `http://localhost:3000`  
**Technology:** Next.js + React + WebSocket  
**Requirements:** Node.js 16+, npm 8+  
**Port:** 3000 (configurable)

---

## 🚀 Getting Started

### Step 1: Start the Dashboard Service

#### Option A: Standalone (Development)

```bash
cd ~/AI/netsentinel/dashboard

# Install dependencies
npm install

# Start development server
npm run dev

# Output:
# > Ready on http://localhost:3000
```

#### Option B: Production Build

```bash
cd ~/AI/netsentinel/dashboard

# Install dependencies
npm install

# Build optimized bundle
npm run build

# Start production server
npm start

# Output:
# > Ready on http://localhost:3000
```

#### Option C: Docker

```bash
# Build Docker image
docker build -t netsentinel-dashboard:latest -f Dockerfile.dashboard .

# Run container
docker run -d \
  --name netsentinel-dashboard \
  -p 3000:3000 \
  -e API_URL=http://localhost:8080 \
  netsentinel-dashboard:latest

# Verify
docker logs netsentinel-dashboard
```

#### Option D: Systemd Service

```bash
# Create service file
sudo tee /etc/systemd/system/netsentinel-dashboard.service << 'EOF'
[Unit]
Description=NetSentinel Dashboard
After=network.target netsentinel-server.service

[Service]
Type=simple
User=www-data
WorkingDirectory=/opt/netsentinel/dashboard
ExecStart=/usr/bin/npm start
Restart=always
RestartSec=10
Environment="NODE_ENV=production"
Environment="API_URL=http://localhost:8080"
Environment="PORT=3000"

[Install]
WantedBy=multi-user.target
EOF

# Enable and start
sudo systemctl daemon-reload
sudo systemctl enable netsentinel-dashboard
sudo systemctl start netsentinel-dashboard

# Check status
sudo systemctl status netsentinel-dashboard
```

### Step 2: Configure Dashboard

Create `.env.local`:

```bash
cd ~/AI/netsentinel/dashboard

cat > .env.local << 'EOF'
# API Configuration
NEXT_PUBLIC_API_URL=http://localhost:8080
NEXT_PUBLIC_API_KEY=your-api-key-here

# Dashboard Settings
NEXT_PUBLIC_DASHBOARD_PORT=3000
NEXT_PUBLIC_REFRESH_INTERVAL=5000

# WebSocket
NEXT_PUBLIC_WS_URL=ws://localhost:8080

# Features
NEXT_PUBLIC_ENABLE_PDF_EXPORT=true
NEXT_PUBLIC_ENABLE_CSV_EXPORT=true
NEXT_PUBLIC_ENABLE_SIEM_INTEGRATION=true

# Theme (light|dark|auto)
NEXT_PUBLIC_THEME=auto

# Debug
DEBUG=netsentinel:*
EOF
```

### Step 3: Verify Connection

```bash
# Test API connection
curl -X GET http://localhost:8080/health

# Expected response:
# {"status":"healthy",...}

# Test Dashboard
curl -X GET http://localhost:3000

# Should return HTML page
```

---

## 🎨 Dashboard Features

### 1. Real-Time Topology View

**Location:** Dashboard Home / Topology Tab

Shows network topology in real-time:
- **Nodes:** Each server/agent running NetSentinel
- **Connections:** TCP/UDP connections between nodes
- **Services:** Active services on each port
- **Color coding:** Green (healthy), Yellow (warning), Red (critical)

**Features:**
- Zoom in/out
- Pan across topology
- Click node to see details
- Highlight anomalies
- Export as image

**Navigation:**
```
Home → Topology → Interact with nodes
```

### 2. Alert Center

**Location:** Dashboard → Alerts

Real-time alerts with severity filtering:

**Severity Levels:**
```
🔴 CRITICAL  → Immediate action needed
🟠 HIGH      → Investigate within hours
🟡 MEDIUM    → Monitor situation
🔵 LOW       → Informational
```

**Features:**
- Real-time streaming (WebSocket)
- Filter by severity
- Search by anomaly type
- Sort by timestamp
- Mark as resolved
- Add notes/comments

**Common Alerts:**
```
Shadow API Detection      → CRITICAL
Privilege Escalation      → CRITICAL
Docker Socket Access      → HIGH
Unusual Port Binding      → HIGH
Configuration Change      → MEDIUM
New Process               → LOW
```

**Usage:**
```
Alerts → Filter HIGH/CRITICAL → Click alert → Investigate
```

### 3. Metrics & Analytics

**Location:** Dashboard → Metrics

Time-series graphs showing:
- Socket count over time
- Process creation rate
- Anomaly frequency
- Network activity trends
- CPU/Memory usage
- Connection state distribution

**Customization:**
- Select time range (1h, 24h, 7d, 30d)
- Choose metrics to display
- Compare multiple agents
- Export data as CSV

**Usage:**
```
Metrics → Select date range → View trends → Export if needed
```

### 4. Live Thread Monitoring

**Location:** Process Details → Live Threads

Monitor specific process threads:

**Shows:**
- Thread ID
- Thread state (running, sleeping, stopped)
- CPU time
- Memory usage
- System calls
- Stack traces (if available)

**Features:**
- Real-time updates
- Filter by state
- Sort by CPU/memory
- Kill thread (if permitted)
- Export thread dump

**Usage:**
```
Anomalies → Click process → Live Threads → Monitor
```

### 5. Search & Filter

**Location:** Top of dashboard

Advanced search capabilities:

**Filters:**
```bash
# Search by process name
process:sshd

# Search by port
port:22,8080,3000

# Search by user
user:root

# Search by state
state:LISTEN

# Combine filters
process:sshd AND state:LISTEN AND port:22
```

**Saved Searches:**
- Save custom filters
- Reuse frequently
- Share with team
- Schedule reports

**Usage:**
```
Search box → Enter criteria → View results → Save if useful
```

### 6. Report Generation

**Location:** Reports → Generate

Create executive-ready PDF reports:

**Report Types:**
- Audit Report
- Incident Report
- Compliance Report
- Summary Report

**Customization:**
- Date range selection
- Select agents to include
- Choose metrics
- Add custom header/footer
- Watermark option

**Example:**
```
Reports → Generate → 
  Type: Audit
  Period: Last 30 days
  Agents: All
  Format: PDF
  → Download
```

### 7. Export Functionality

**Formats Supported:**
- JSON (raw data)
- CSV (spreadsheet)
- PDF (formatted report)
- SIEM (webhook integration)

**Features:**
- Schedule exports
- Automatic email delivery
- Compression (zip, tar.gz)
- Encrypted transfers
- Retention policies

**Usage:**
```
Dashboard → Export → Choose format → Select options → Download
```

### 8. User Management

**Location:** Settings → Users (Admin only)

**Roles:**
```
Admin         → Full access, manage users
Analyst       → View all, create reports, no delete
Viewer        → Read-only access
```

**Features:**
- Create users
- Manage permissions
- Audit login activity
- Session management
- API key generation

**Usage:**
```
Settings → Users → Add → Assign role → Send invite
```

### 9. Configuration Panel

**Location:** Settings → Configuration

**Settings:**
```yaml
Dashboard:
  port: 3000
  ssl_enabled: false
  session_timeout: 30m
  
Alerts:
  enabled: true
  severity_threshold: LOW
  auto_dismiss: 1h
  
Export:
  pdf_enabled: true
  csv_enabled: true
  auto_compress: true
  
SIEM:
  webhook_enabled: true
  webhook_url: https://...
  
Features:
  live_threads: enabled
  pdf_export: enabled
  csv_export: enabled
```

---

## 🔧 Administration

### Enable/Disable Features

```bash
# Edit configuration
nano /etc/netsentinel/dashboard.yaml

# Toggle features
features:
  live_monitor: true
  pdf_export: true
  csv_export: true
  siem_integration: true

# Restart to apply
sudo systemctl restart netsentinel-dashboard
```

### SSL/TLS Configuration

```bash
# Generate certificates
openssl req -x509 -newkey rsa:2048 -keyout dashboard-key.pem \
  -out dashboard-cert.pem -days 365 -nodes

# Add to configuration
dashboard:
  ssl:
    enabled: true
    cert_path: /etc/netsentinel/dashboard-cert.pem
    key_path: /etc/netsentinel/dashboard-key.pem

# Access via HTTPS
https://localhost:3000
```

### Authentication

```bash
# Configure OAuth2 (optional)
auth:
  provider: oauth2
  client_id: your-client-id
  client_secret: your-secret
  redirect_uri: http://localhost:3000/auth/callback

# Or use API key
auth:
  type: api_key
  require_api_key: true
```

### Performance Tuning

```bash
# Increase Node.js memory
export NODE_OPTIONS="--max-old-space-size=2048"

# Connection pooling
NEXT_PUBLIC_API_POOL_SIZE=10

# Cache settings
NEXT_PUBLIC_CACHE_TTL=300000  # 5 minutes
```

---

## 📊 Using the Dashboard

### Daily Workflow

#### Morning Standup

```
1. Open Dashboard
2. Check Topology view for any RED nodes
3. Review Alerts from last 24 hours
4. Look for CRITICAL/HIGH severity items
5. Assign investigations to team
```

#### During Day

```
1. Monitor Alerts in real-time
2. Investigate anomalies as they appear
3. Update status in dashboard
4. Document findings
```

#### End of Day

```
1. Review summary of incidents
2. Generate daily report
3. Schedule any follow-up work
4. Archive findings
```

### Weekly Reporting

```
1. Dashboard → Reports → Generate
2. Type: Weekly Audit
3. Date: Last 7 days
4. Agents: All
5. Download PDF
6. Email to stakeholders
```

### Investigation Workflow

```
Example: Investigating HIGH severity alert

1. Alerts → Click on alert
2. View anomaly details
3. Check topology node
4. Review Live Threads
5. Examine metrics during incident
6. Export relevant data
7. Mark as resolved
8. Add notes for future reference
```

---

## 🔌 Integrations

### SIEM Integration

#### Splunk

```
Settings → SIEM → Add Integration
Provider: Splunk
Webhook URL: https://splunk.company.com/receiver
Token: <your-splunk-token>
```

#### ELK Stack

```
Settings → SIEM → Add Integration
Provider: Elasticsearch
Endpoint: https://elk.company.com:9200
Index: netsentinel-*
```

#### Datadog

```
Settings → SIEM → Add Integration
Provider: Datadog
API Key: <your-datadog-api-key>
Site: datadoghq.com
```

### Slack Notifications

```
Settings → Notifications → Add Channel
Type: Slack
Webhook: https://hooks.slack.com/services/...
Alert Severity: CRITICAL, HIGH
```

### Email Alerts

```
Settings → Notifications → Add Channel
Type: Email
Recipients: security-team@company.com
Frequency: Immediately (CRITICAL), Daily (HIGH)
```

---

## 🆘 Troubleshooting

### Dashboard Won't Start

```bash
# Check Node.js version
node --version
# Should be 16 or higher

# Check port is available
sudo netstat -tuln | grep 3000

# Check logs
npm start
# Look for error messages

# Clear cache
rm -rf .next/
npm run build
npm start
```

### Can't Connect to API

```bash
# Verify API is running
curl http://localhost:8080/health

# Check API URL in .env
cat .env.local | grep API_URL

# Verify firewall allows connections
sudo ufw allow 8080/tcp

# Check API logs
sudo journalctl -u netsentinel-server -n 20
```

### Slow Performance

```bash
# Check memory usage
free -h

# Check CPU usage
top

# Increase Node memory
export NODE_OPTIONS="--max-old-space-size=4096"

# Disable unused features
NEXT_PUBLIC_ENABLE_LIVE_THREADS=false

# Clear browser cache
Ctrl+Shift+Delete (Chrome)
```

### WebSocket Issues

```bash
# Check WebSocket connection
# Open browser console (F12)
# Look for WebSocket messages

# Verify WS URL
cat .env.local | grep WS_URL

# Check firewall
sudo ufw allow 8080/tcp
sudo ufw allow 3000/tcp
```

---

## 📈 Best Practices

✅ **DO:**
- Review alerts daily
- Export weekly reports
- Enable SIEM integration
- Use role-based access
- Rotate API keys
- Monitor dashboard performance
- Keep logs for audit trail

❌ **DON'T:**
- Leave default credentials
- Expose dashboard to internet without auth
- Ignore CRITICAL alerts
- Disable security features
- Keep old exports
- Run unsupported versions
- Modify dashboard code without testing

---

## 🔐 Security

### Enable HTTPS

```bash
# Redirect HTTP to HTTPS
# In nginx:
server {
  listen 80;
  server_name localhost;
  return 301 https://$server_name$request_uri;
}

server {
  listen 443 ssl;
  ssl_certificate /path/to/cert.pem;
  ssl_certificate_key /path/to/key.pem;
  
  location / {
    proxy_pass http://localhost:3000;
  }
}
```

### API Key Management

```bash
# Generate new API key
curl -X POST http://localhost:8080/api/v1/auth/keys \
  -H "Authorization: Bearer $ADMIN_TOKEN"

# Rotate keys monthly
# Revoke unused keys
# Use different key per integration
```

### Access Control

```bash
# Restrict dashboard IP
# In nginx:
location / {
  allow 192.168.1.0/24;
  deny all;
  proxy_pass http://localhost:3000;
}
```

---

## 📚 Related Resources

- **API_GUIDE.md** - Complete API reference
- **ADMIN_GUIDE.md** - Admin operations
- **START_GUIDE.md** - General guide
- **INSTALL.md** - Features documentation

---

## 📞 Support

- **Dashboard URL:** http://localhost:3000
- **API Status:** http://localhost:8080/health
- **Logs:** `journalctl -u netsentinel-dashboard -f`
- **Email:** dashboard-support@netsentinel.io

---

**Version:** 1.0.0  
**Last Updated:** August 2, 2026
