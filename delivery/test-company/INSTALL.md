# NetSentinel - Client Deployment & Licensing Guide

**Version**: 1.0.0  
**Date**: August 1, 2026  
**Purpose**: Complete guide for deploying NetSentinel with cryptographic license verification

---

## 📦 What You Received

This deployment package contains everything needed to run NetSentinel on your infrastructure:

```
test-company-deployment.tar.gz
├── netsentinel-agent-linux-amd64  (15MB compiled binary, ready to run)
├── LICENSE.json                   (your unique digital license)
├── CHECKSUMS.txt                  (verify package integrity)
└── INSTALL.md                     (this guide)
```

---

## 🔐 Understanding Your License

### Your License File (LICENSE.json)

```json
{
  "company_id": "test-company",
  "license_key": "LICENSE-1785580266",
  "max_nodes": 100,
  "expires_at": 1817116266,
  "signature": "jqTTEaq/IuuF6J2VviFqGOr07T1qVp3GGdxyqKDDGNi..."
}
```

**What each field means:**
- **company_id**: Your organization (test-company)
- **license_key**: Unique identifier for this license
- **max_nodes**: Maximum servers you can monitor (100)
- **expires_at**: Unix timestamp when license expires (Aug 1, 2027)
- **signature**: Digital proof (only your vendor can create, your binary can verify)

### Key Facts

✅ **Offline Verification**: No internet required to verify your license  
✅ **Tamper-Proof**: Digital signature prevents any modifications  
✅ **Expiration Enforced**: Agent automatically stops when license expires  
✅ **Node Limited**: Can monitor maximum of 100 servers (as per your plan)  

---

## 💻 Installation Steps (5-10 minutes)

### Prerequisites

- ✅ Linux system (Ubuntu 18.04+, CentOS 8+, Debian 10+)
- ✅ Root or sudo access
- ✅ ~100MB disk space
- ✅ Basic knowledge of command line

### Step 1: Extract Package

```bash
# Navigate to downloads
cd ~/Downloads

# Extract the deployment package
tar -xzf test-company-deployment.tar.gz

# Verify contents
ls -la test-company/
```

**Expected output:**
```
drwxr-xr-x netsentinel-agent-linux-amd64
-rw-r--r-- LICENSE.json
-rw-r--r-- CHECKSUMS.txt
```

### Step 2: Verify Integrity

```bash
# Check files haven't been corrupted
cd test-company
sha256sum -c CHECKSUMS.txt
```

**Expected output:**
```
netsentinel-agent-linux-amd64: OK
LICENSE.json: OK
```

❌ If checksums don't match, download the package again from your vendor.

### Step 3: Create System Directories

```bash
# Create standard directories
sudo mkdir -p /opt/netsentinel /etc/netsentinel /var/log/netsentinel

# Verify
ls -la /opt/netsentinel /etc/netsentinel
```

### Step 4: Install Binary

```bash
# Copy compiled binary to system location
sudo cp test-company/netsentinel-agent-linux-amd64 /opt/netsentinel/agent

# Make executable
sudo chmod +x /opt/netsentinel/agent

# Verify
ls -la /opt/netsentinel/agent
file /opt/netsentinel/agent
```

**Expected output:**
```
-rwxr-xr-x /opt/netsentinel/agent
/opt/netsentinel/agent: ELF 64-bit LSB executable
```

### Step 5: Install License

```bash
# Copy your digital license to config directory
sudo cp test-company/LICENSE.json /etc/netsentinel/license.json

# Set permissions (readable by system, not world-readable)
sudo chmod 644 /etc/netsentinel/license.json

# Verify
ls -la /etc/netsentinel/license.json
```

### Step 6: Test Before Auto-Start

```bash
# Run manually to verify license and see detailed output
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v
```

**Expected output (should see all these):**

```
[netsentinel-agent] ... Starting NetSentinel Agent
[netsentinel-agent] ... PHASE 1: License Verification
[netsentinel-agent] ... Verifying license from: /etc/netsentinel/license.json
[netsentinel-agent] ... ✅ License Verification PASSED
[netsentinel-agent] ...    Company ID:  test-company
[netsentinel-agent] ...    License Key: LICENSE-1785580266
[netsentinel-agent] ...    Max Nodes:   100
[netsentinel-agent] ...    Expires:     2027-08-01 (365 days remaining)

[netsentinel-agent] ... PHASE 2: Configuration Loading
[netsentinel-agent] ... ✅ Configuration loaded

[netsentinel-agent] ... PHASE 3: Collector Initialization
[netsentinel-agent] ... ✅ TCP/UDP collector initialized
[netsentinel-agent] ... ✅ Unix socket collector initialized

[netsentinel-agent] ... PHASE 4: Anomaly Detection Engine
[netsentinel-agent] ... ✅ Socket anomaly detector ready
[netsentinel-agent] ... ✅ Process anomaly detector ready

[netsentinel-agent] ... PHASE 5: Agent Ready
[netsentinel-agent] ... ✅ NetSentinel Agent Ready (Licensed for 100 nodes)
[netsentinel-agent] ... Agent monitoring active. Press Ctrl+C to exit.
```

If you see `✅ License Verification PASSED`, **you're good!**

Press `Ctrl+C` to stop the test run.

---

## 🔄 Automatic Startup (Systemd)

### Set Up Auto-Start on Boot

```bash
# Create systemd service file
sudo tee /etc/systemd/system/netsentinel.service << 'EOF'
[Unit]
Description=NetSentinel Agent
After=network.target
Documentation=man:netsentinel-agent(1)

[Service]
Type=simple
User=root
ExecStart=/opt/netsentinel/agent -license /etc/netsentinel/license.json
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal
SyslogIdentifier=netsentinel

[Install]
WantedBy=multi-user.target
EOF
```

### Enable and Start Service

```bash
# Reload systemd
sudo systemctl daemon-reload

# Enable service (starts on boot)
sudo systemctl enable netsentinel

# Start service now
sudo systemctl start netsentinel

# Check status
sudo systemctl status netsentinel
```

**Expected status output:**
```
● netsentinel.service - NetSentinel Agent
     Loaded: loaded (/etc/systemd/system/netsentinel.service; enabled; vendor preset: enabled)
     Active: active (running) since Thu 2026-08-01 16:16:06 UTC; 10s ago
   Main PID: 12345 (netsentinel-agent)
```

---

## 📊 Verifying Everything Works

### Check Agent is Running

```bash
# Method 1: Check process
ps aux | grep netsentinel-agent | grep -v grep

# Method 2: Check systemd status
sudo systemctl status netsentinel

# Method 3: Check logs
sudo journalctl -u netsentinel -n 20 -f
```

### Check License is Valid

```bash
# View your license details
cat /etc/netsentinel/license.json | jq .

# Calculate days remaining
jq '.expires_at' /etc/netsentinel/license.json | \
  xargs -I {} bash -c 'echo "Expires in $((({} - $(date +%s)) / 86400)) days"'
```

### Monitor Agent Activity

```bash
# Real-time logs
sudo journalctl -u netsentinel -f

# Recent logs (last 50 lines)
sudo journalctl -u netsentinel -n 50

# Specific timeframe
sudo journalctl -u netsentinel --since "1 hour ago"
```

---

## 🔧 Common Operations

### Restart Agent

```bash
# Graceful restart
sudo systemctl restart netsentinel

# Verify it restarted
sudo systemctl status netsentinel
```

### View License Expiration

```bash
# Human-readable format
jq '.expires_at' /etc/netsentinel/license.json | \
  xargs -I {} date -d @{} --utc "+%Y-%m-%d %H:%M:%S UTC"

# Example output:
# 2027-08-01 15:51:06 UTC
```

### Stop Agent (if needed)

```bash
# Stop but don't disable
sudo systemctl stop netsentinel

# Verify stopped
sudo systemctl status netsentinel
```

### Disable Auto-Start

```bash
# Disable auto-start on boot
sudo systemctl disable netsentinel

# Note: Agent will stop on next reboot
```

---

## 📅 License Renewal Process

### When License is Expiring

Your vendor will send renewal notices:
- **30 days before**: "Your license expires in 30 days"
- **7 days before**: "Your license expires in 7 days - renew now!"
- **On expiration**: Agent automatically stops

### How to Renew

**When you receive new license from vendor:**

```bash
# 1. Stop current agent
sudo systemctl stop netsentinel

# 2. Backup old license (optional)
sudo cp /etc/netsentinel/license.json /etc/netsentinel/license.json.backup

# 3. Replace with new license
sudo cp /path/to/new-LICENSE.json /etc/netsentinel/license.json

# 4. Restart agent
sudo systemctl restart netsentinel

# 5. Verify new license
sudo journalctl -u netsentinel -n 10 | grep -E "License|Expires"
```

**Expected output after renewal:**
```
[netsentinel-agent] ✅ License Verification PASSED
[netsentinel-agent]    Company ID:  test-company
[netsentinel-agent]    Expires:     2028-08-01 (365 days remaining)
```

---

## ⚠️ Troubleshooting

### Problem: "License Verification Failed"

**Error message:**
```
[netsentinel-agent] FATAL: License verification failed: invalid signature
```

**Causes & Solutions:**

1. **License file corrupted:**
   ```bash
   # Verify file hasn't been modified
   sha256sum /etc/netsentinel/license.json
   # Compare with CHECKSUMS.txt from original package
   ```

2. **License file missing:**
   ```bash
   # Check file exists
   ls -la /etc/netsentinel/license.json
   
   # If missing, reinstall from original package
   sudo cp test-company/LICENSE.json /etc/netsentinel/license.json
   ```

3. **License expired:**
   ```bash
   # Check expiration
   jq '.expires_at' /etc/netsentinel/license.json | \
     xargs -I {} date -d @{} --utc
   
   # Contact vendor for license renewal
   ```

### Problem: "Permission Denied"

**Error:**
```
/opt/netsentinel/agent: Permission denied
```

**Solution:**
```bash
# Fix permissions
sudo chmod +x /opt/netsentinel/agent

# Verify
ls -la /opt/netsentinel/agent
# Should show: -rwxr-xr-x
```

### Problem: "License File Not Found"

**Error:**
```
[netsentinel-agent] FATAL: License verification failed: license file not found
```

**Solution:**
```bash
# Verify license is in correct location
ls -la /etc/netsentinel/license.json

# If missing, reinstall:
sudo cp test-company/LICENSE.json /etc/netsentinel/license.json
sudo chmod 644 /etc/netsentinel/license.json

# Restart agent
sudo systemctl restart netsentinel
```

### Problem: Agent won't start (status fails)

**Troubleshooting steps:**

```bash
# 1. Check for errors
sudo systemctl status netsentinel

# 2. View detailed logs
sudo journalctl -u netsentinel -n 50 --no-pager

# 3. Test manually
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v

# 4. Check file permissions
ls -la /opt/netsentinel/agent
ls -la /etc/netsentinel/license.json

# 5. Verify binary isn't corrupted
file /opt/netsentinel/agent
```

### Problem: "Can't find configuration file"

**Error:**
```
[netsentinel-agent] Error: Configuration file not found
```

**Solution:**
```bash
# Create default config directory
sudo mkdir -p /etc/netsentinel

# Check if agent is looking in right place
grep "config" /opt/netsentinel/agent -i || echo "Using default path"

# Create default config if needed
sudo tee /etc/netsentinel/agent.yaml << 'EOF'
# NetSentinel Agent Configuration
version: 1.0
agent:
  verbose: false
  hostname: $(hostname)
EOF
```

---

## 🛡️ Security Best Practices

✅ **Protect your license file:**
```bash
# Keep restricted permissions
sudo chmod 644 /etc/netsentinel/license.json

# Don't share LICENSE.json with others
# It contains your company's digital signature
```

✅ **Keep binary secured:**
```bash
# Read-only for system, executable for all
sudo chmod 755 /opt/netsentinel/agent
```

✅ **Audit access:**
```bash
# Who accessed the agent?
sudo journalctl -u netsentinel | grep -E "started|stopped|failed"

# When does it auto-restart?
sudo systemctl show netsentinel | grep Restart
```

✅ **Backup your license:**
```bash
# Keep a copy (not in production)
cp /etc/netsentinel/license.json ~/license-backup-$(date +%Y%m%d).json
```

---

## 📞 Support & Contact

### If You Have Issues

**Before contacting support, collect:**

```bash
# 1. System information
uname -a > debug-info.txt

# 2. Agent status
sudo systemctl status netsentinel >> debug-info.txt

# 3. Recent logs
sudo journalctl -u netsentinel -n 100 >> debug-info.txt

# 4. License information (no secrets)
echo "License expires:" >> debug-info.txt
jq '.expires_at' /etc/netsentinel/license.json | \
  xargs -I {} date -d @{} --utc >> debug-info.txt

# 5. Binary information
file /opt/netsentinel/agent >> debug-info.txt
```

**Then send debug-info.txt to your vendor**

### Contact Information

- **Email**: support@netsentinel.io
- **Response Time**: 24 business hours
- **Include**: Debug file + error message

---

## 📋 Quick Reference

### Essential Commands

| Task | Command |
|------|---------|
| **Start agent** | `sudo systemctl start netsentinel` |
| **Stop agent** | `sudo systemctl stop netsentinel` |
| **Check status** | `sudo systemctl status netsentinel` |
| **View logs** | `sudo journalctl -u netsentinel -f` |
| **Check license** | `jq . /etc/netsentinel/license.json` |
| **Check expiration** | `jq '.expires_at' /etc/netsentinel/license.json` |
| **Restart agent** | `sudo systemctl restart netsentinel` |
| **Enable on boot** | `sudo systemctl enable netsentinel` |

### Directory Structure

```
/opt/netsentinel/
└── agent                 (compiled binary)

/etc/netsentinel/
├── license.json         (your digital license)
└── agent.yaml          (optional config)

/var/log/netsentinel/
└── agent.log           (logs from agent)
```

---

## ✅ Installation Verification Checklist

After installation, verify:

- [ ] Binary extracted and copied to `/opt/netsentinel/agent`
- [ ] Binary has execute permission (`-rwxr-xr-x`)
- [ ] License file copied to `/etc/netsentinel/license.json`
- [ ] Manual test shows `✅ License Verification PASSED`
- [ ] Systemd service created and enabled
- [ ] `sudo systemctl status netsentinel` shows "active (running)"
- [ ] Logs show all 5 phases completed
- [ ] License shows correct expiration date

---

## 🎓 Understanding the Technology

### How License Verification Works

```
1. Agent starts
   ↓
2. Reads digital public key (compiled inside binary)
   ↓
3. Reads LICENSE.json from disk
   ↓
4. Verifies cryptographic signature matches
   ↓
5. Checks license hasn't expired
   ↓
6. Enforces node count limit
   ↓
7. If all valid → Monitoring starts ✅
   If any invalid → Agent stops ❌
```

### Why This is Secure

✅ **No network call needed** - License verified locally  
✅ **Can't be forged** - Only vendor has signing key  
✅ **Can't be modified** - Signature breaks if edited  
✅ **Expiration enforced** - Automatic on due date  
✅ **Works offline** - Perfect for air-gapped networks  

---

## 📝 License Terms & Conditions

**Your License includes:**

- ✅ Right to run on up to 100 nodes (as per your plan)
- ✅ Security monitoring and threat detection
- ✅ 24/7 monitoring (while license is valid)
- ✅ Automatic updates (if configured)

**Your License does NOT include:**

- ❌ Right to modify or reverse-engineer the binary
- ❌ Right to share with other organizations
- ❌ Right to use after expiration
- ❌ Commercial resale or redistribution

---

## 🌟 Available Features & Capabilities

### 1️⃣ Real-Time Agent Monitoring

**What it does:**
- Continuously monitors Linux processes and network sockets
- Detects unauthorized services and shadow APIs
- Identifies privilege escalation attempts
- Monitors Unix domain socket access (Docker, Kubernetes, etc.)
- 30-second collection cycles (configurable)
- Zero-allocation critical paths (<100µs per operation)

**Monitoring includes:**
```
✅ TCP connections (IPv4, IPv6)
✅ UDP listeners
✅ Unix domain sockets (IPC)
✅ Process execution chains
✅ Privilege changes (root escalation)
✅ Memory and resource usage
✅ Anomaly detection patterns
```

### 2️⃣ Real-Time Web Dashboard

**Access dashboard:**
```bash
# If running on same system
http://localhost:3000

# If running remotely
http://<server-ip>:3000
```

**Dashboard features:**

📊 **Live Topology View**
- Visual network topology of your infrastructure
- Real-time connection visualization
- Process relationship mapping
- Service dependency graph

🔔 **Alert Center**
- Real-time anomaly streaming
- Critical/High/Medium/Low severity filters
- Threat intelligence integration
- One-click investigation

📈 **Metrics & Analytics**
- Socket count over time
- Process creation rate
- Network activity trends
- Anomaly frequency graphs

🔍 **Search & Filter**
- Find services by name/port
- Filter by process ID or user
- Time-range selection
- Custom rule creation

### 3️⃣ Real-Time Alert Streaming (WebSocket)

**What it is:**
- Live alerts push from agent to dashboard
- Sub-second latency
- No polling required
- Automatic reconnect on network failure

**Alert types:**

```
🔴 CRITICAL (Immediate action needed)
   - Docker socket hijacking
   - Root privilege escalation
   - Shadow API detected
   
🟠 HIGH (Investigate within hours)
   - Unauthorized port binding
   - Unexpected service startup
   - Anomalous socket activity
   
🟡 MEDIUM (Log and monitor)
   - Configuration changes
   - Unusual connection patterns
   - Process environment changes
   
🔵 LOW (Informational)
   - Process creation
   - Standard operations
   - Expected patterns
```

**Viewing alerts:**

```bash
# In dashboard, go to: Alert Center
# Alerts appear automatically as they're detected
# Filter by severity or anomaly type
# Click to drill down into details
```

### 4️⃣ PDF Audit Reports

**Generate executive-ready reports:**

```bash
# Via dashboard
1. Click "Reports" → "Generate PDF"
2. Select date range
3. Choose report type
4. Download PDF

# Via command line (if API enabled)
curl http://localhost:8080/api/v1/reports/pdf \
  --date-from 2026-08-01 \
  --date-to 2026-08-02 \
  --output audit-report.pdf
```

**Report contents:**

📄 **Executive Summary**
- Security posture overview
- Critical findings count
- Compliance status
- Risk metrics

📋 **Detailed Findings**
- All anomalies detected
- Severity breakdown
- Timeline of events
- Investigation notes

📊 **Metrics & Trends**
- Socket count graphs
- Process activity trends
- Anomaly frequency
- System load patterns

🔐 **Compliance**
- GDPR/HIPAA/SOC2 mappings
- Control coverage
- Evidence collection
- Attestation ready

### 5️⃣ Export Capabilities

**Export collected data:**

**JSON Export** (Raw data):
```bash
# Via dashboard: Reports → Export → JSON
# Or via API:
curl http://localhost:8080/api/v1/snapshots/export \
  --date-from 2026-08-01 \
  --date-to 2026-08-02 \
  --format json \
  --output snapshots.json
```

**CSV Export** (Spreadsheet):
```bash
# For analysis in Excel/Google Sheets
curl http://localhost:8080/api/v1/anomalies/export \
  --format csv \
  --output anomalies.csv
```

**SIEM Integration**:
```bash
# Automatically export to:
# - Splunk
# - ELK Stack
# - Datadog
# - New Relic
# - Custom webhook
```

### 6️⃣ Live Thread Monitoring

**Monitor specific processes in real-time:**

```bash
# Via dashboard
1. Search for process name
2. Click "Monitor" → "Live Threads"
3. See all threads spawned by process
4. Track resource usage per thread
5. View stack traces (if available)
```

**Thread information includes:**
```
Thread ID
State (running/sleeping/stopped)
CPU time
Memory usage
System calls
Socket connections
```

### 7️⃣ Configuration & Presets

**Customize monitoring behavior:**

```yaml
# /etc/netsentinel/agent.yaml

agent:
  verbose: false
  hostname: auto

collector:
  interval: 30s          # Collection frequency
  snapshot_buffer: 100   # Keep last 100 snapshots
  
detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled
  shadow_api_detection: enabled

export:
  json: enabled
  csv: enabled
  siem_webhook: "https://your-siem.com/webhook"
  
dashboard:
  port: 3000
  auth_enabled: true
  max_alerts: 1000
```

**Preset configurations:**

```
🛡️  SECURITY (Default)
    - All detection enabled
    - Aggressive anomaly scoring
    - Real-time alerts

🔧 DEVELOPMENT
    - Anomaly detection disabled
    - Logging only
    - Ignore known patterns

📊 COMPLIANCE
    - Full audit logging
    - PDF reports enabled
    - Evidence preservation

⚡ PERFORMANCE
    - Minimal anomaly detection
    - Efficient memory usage
    - Lightweight reporting
```

### 8️⃣ Compliance & Audit Features

**Built-in compliance support:**

✅ **Audit Trail**
- All operations logged
- Immutable event records
- Timestamp verification
- User action tracking

✅ **Evidence Collection**
- Automatic evidence gathering
- Report generation
- Data retention policies
- Compliance reports

✅ **Standards Support**
- SOC2 Type II
- GDPR Article 33
- HIPAA Security Rule
- PCI DSS v3.2

### 9️⃣ Advanced Features

**Threat Intelligence Integration:**
```bash
# Automatic IP reputation checking
# Domain reputation lookup
# Known malware pattern detection
# C2 communication detection
```

**Machine Learning Anomaly Detection:**
```bash
# Baseline learning (first 7 days)
# Behavioral anomaly scoring
# Statistical outlier detection
# Trend analysis
```

**Incident Response:**
```bash
# One-click evidence collection
# Automated investigation workflows
# Timeline reconstruction
# Forensic snapshots
```

---

## 📚 Feature Usage Examples

### Example 1: Detect Shadow API

```bash
# Agent discovers unauthorized service on port 9999
# Alert appears in dashboard in real-time
# Dashboard shows:
#   - Process name & PID
#   - User running process
#   - Port it's listening on
#   - Parent process chain
#   - First seen timestamp
#
# You can:
#   1. Click "Block Port" → Auto-blocks via iptables
#   2. Click "Kill Process" → Terminates process
#   3. Click "Investigate" → Full forensics
#   4. Click "Export" → Add to threat database
```

### Example 2: Container Escape Detection

```bash
# Agent detects Docker socket access from unexpected process
# CRITICAL alert issued immediately
# PDF report generated (on demand)
# Evidence preserved for forensics
# Compliance report auto-generated
```

### Example 3: Privilege Escalation

```bash
# Non-root process attempts to escalate to root
# Agent blocks escalation
# Alert with full audit trail
# Export to SIEM for correlation
# PDF report documents incident
```

### Example 4: Monthly Compliance Report

```bash
# Go to Dashboard → Reports → Generate Monthly PDF
# Report includes:
#   - All incidents detected
#   - Severity breakdown
#   - Risk metrics
#   - Compliance mapping
#   - Executive summary
# Email to stakeholders
# Archive for audit
```

---

## 🔧 Accessing Advanced Features

### Enable Dashboard (if not already running)

```bash
# 1. Check if dashboard service exists
sudo systemctl status netsentinel-dashboard

# 2. If not, create it:
sudo tee /etc/systemd/system/netsentinel-dashboard.service << 'EOF'
[Unit]
Description=NetSentinel Dashboard
After=netsentinel.service

[Service]
Type=simple
User=netsentinel
ExecStart=/opt/netsentinel/dashboard --port 3000 --agent localhost:8080
Restart=always

[Install]
WantedBy=multi-user.target
EOF

# 3. Enable and start
sudo systemctl daemon-reload
sudo systemctl enable netsentinel-dashboard
sudo systemctl start netsentinel-dashboard

# 4. Access at http://localhost:3000
```

### Enable PDF Report Generation

```bash
# 1. Check if report service is running
curl http://localhost:8080/api/v1/health

# 2. Generate report via API
curl -X POST http://localhost:8080/api/v1/reports/generate \
  --data '{
    "type": "audit",
    "date_from": "2026-08-01",
    "date_to": "2026-08-02",
    "format": "pdf"
  }' \
  --output report.pdf
```

### Enable SIEM Export

```bash
# Edit configuration
sudo nano /etc/netsentinel/agent.yaml

# Add SIEM webhook:
export:
  siem_webhook: "https://your-splunk.com/webhook"
  siem_token: "your-api-token"
  auto_export: true

# Restart agent
sudo systemctl restart netsentinel
```

### View Live Threads

```bash
# Via dashboard:
1. Go to Dashboard
2. Search for process name
3. Click "Live Threads"
4. See all threads in real-time
5. Monitor resource usage per thread
```

---

## 📞 Feature Support

**All features included in your license:**

✅ Real-time agent monitoring (unlimited)  
✅ Web dashboard (multi-user support)  
✅ Real-time alerts (unlimited)  
✅ PDF report generation (unlimited)  
✅ JSON/CSV export (unlimited)  
✅ Live thread monitoring (unlimited)  
✅ SIEM integration (unlimited webhooks)  
✅ Compliance reporting (built-in)  

**Premium features** (available with upgrade):
- Machine learning anomaly detection
- Threat intelligence correlation
- Automated incident response
- Advanced forensics

---

## 🎊 Installation Complete!

Once you see:
```
[netsentinel-agent] ✅ NetSentinel Agent Ready (Licensed for 100 nodes)
[netsentinel-agent] Agent monitoring active.
```

**You are done! NetSentinel is now monitoring your infrastructure.** 🚀

### What Happens Next:

1. **Agent runs** - Collects data every 30 seconds
2. **Dashboard displays** - Real-time topology at http://localhost:3000
3. **Alerts stream** - WebSocket delivery to dashboard
4. **Reports ready** - PDF generation on demand
5. **Data exported** - JSON/CSV/SIEM formats available

---

**Version**: 1.0.0  
**Last Updated**: August 2, 2026  
**Support**: support@netsentinel.io  
**Features**: Full suite included with license  
