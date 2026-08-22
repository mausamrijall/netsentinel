# NetSentinel Control Center - start.sh Guide

**Complete unified command for NetSentinel installation, management, monitoring, and operations**

---

## 📋 Overview

`start.sh` is a comprehensive interactive terminal UI that handles all NetSentinel operations:

- ✅ Installation & Setup
- ✅ Service Control (Start/Stop/Restart)
- ✅ Real-time Monitoring & Logs
- ✅ Dashboard Access
- ✅ License Management & Renewal
- ✅ Configuration Management (including Passive/Active execution mode)
- ✅ Data Export (PDF, JSON, CSV, SIEM)
- ✅ Troubleshooting & Diagnostics

---

## 🚀 Quick Start

### First Time Installation

```bash
# Download and extract deployment package
tar -xzf netsentinel-deployment.tar.gz
cd netsentinel

# Run installation (interactive)
sudo ./start.sh --install

# Follow on-screen prompts to complete setup
```

### Daily Operations

```bash
# Interactive menu (all operations)
sudo ./start.sh

# Check status quickly
sudo ./start.sh --status

# Get help
./start.sh --help
```

---

## 📖 Command Reference

### Command-Line Options

```bash
# Interactive menu (default)
sudo ./start.sh

# Show system status (no interaction needed)
sudo ./start.sh --status

# Run installation wizard
sudo ./start.sh --install

# Show help & quick reference
./start.sh --help
```

### The `netsentinel` Command (callable from anywhere)

After installation, `start.sh` is copied to `/opt/netsentinel/netsentinel`
and symlinked as `/usr/local/bin/netsentinel`, so every mode below can be
run from any directory without pointing at the script:

```bash
# Generate a PDF security report in the current directory
netsentinel --export pdf

# Export a CSV process snapshot
netsentinel --export csv

# Export a full JSON archive
netsentinel --export json

# Write the report to a specific directory
netsentinel --export pdf --output /tmp/reports

# Service control
netsentinel --start
netsentinel --stop
netsentinel --restart

# Set execution mode (passive = monitor/report, active = remediate)
netsentinel --mode active

# Status, logs, monitoring
netsentinel --status
netsentinel --logs
netsentinel --monitor

# Setup/launch the web dashboard
netsentinel --dashboard

# Version and help
netsentinel --version
netsentinel --help
```

Every non-interactive mode exits with a status code (0 on success) so it
can be scripted and used in cron jobs, e.g. a nightly PDF report:

```bash
0 2 * * * netsentinel --export pdf --output /var/backups/netsentinel
```

---

## 🎯 Main Menu Options

### 1️⃣ Installation / Setup

**For First-Time Users**

Automated installation wizard that:
- ✓ Checks for license file
- ✓ Validates binary
- ✓ Verifies license cryptographically
- ✓ Creates default configuration
- ✓ Sets up systemd auto-start service
- ✓ Installs the `netsentinel` command (`/usr/local/bin/netsentinel`)

```bash
# Interactive installer
sudo ./start.sh
→ Select Option 1

# Or directly
sudo ./start.sh --install
```

**What it does:**
1. Asks for license.json path (if not found)
2. Asks for agent binary path (if not found)
3. Verifies license signature
4. Creates configuration files
5. Offers to set up systemd service
6. Starts service automatically (optional)

---

### 2️⃣ Status & Health

**System Health Dashboard**

Shows complete status of:
- Installation status (binary, license, config)
- Service status (running, memory usage, PID)
- Network status (API port, dashboard port)
- Last 5 log lines

```bash
sudo ./start.sh --status
```

**Output includes:**
```
✓ Agent binary: /opt/netsentinel/agent
✓ License file: /etc/netsentinel/license.json
✓ Configuration: /etc/netsentinel/agent.yaml
✓ Service: RUNNING
  PID: 12345
  Memory: 42MB
  Mode: passive
✓ API Port (8080): LISTENING
✓ Dashboard Port (3000): LISTENING
```

---

### 3️⃣ Start Service

**Start the NetSentinel monitoring agent**

```bash
sudo ./start.sh
→ Select Option 3: Start Service
```

Features:
- Checks if already running (won't start twice)
- Waits for service to initialize
- Shows success/failure message
- Displays process ID

---

### 4️⃣ Stop Service

**Safely stop the monitoring agent**

```bash
sudo ./start.sh
→ Select Option 4: Stop Service
```

Features:
- Prompts for confirmation
- Graceful shutdown (SIGTERM)
- Confirms service stopped
- Service is removed from auto-start by default

---

### 5️⃣ Restart Service

**Restart with configuration changes**

```bash
sudo ./start.sh
→ Select Option 5: Restart Service
```

Use after:
- Updating configuration file
- Renewing license
- System updates

---

### 6️⃣ Live Monitor

**Watch logs in real-time as events occur**

```bash
sudo ./start.sh
→ Select Option 6: Live Monitor
```

Shows:
- Real-time agent startup
- Live socket discoveries
- Anomaly detections
- Configuration changes

**Exit:** Press `Ctrl+C` to stop

Example output:
```
[netsentinel-agent] PHASE 1: License Verification
[netsentinel-agent] ✅ License Verification PASSED
[netsentinel-agent] PHASE 5: Agent Ready
[netsentinel-agent] Agent monitoring active.
TCP 0.0.0.0:22 LISTEN (sshd, pid=1234)
TCP 127.0.0.1:3000 LISTEN (dashboard, pid=5678)
```

---

### 7️⃣ Dashboard (Web UI)

**Open real-time web dashboard**

```bash
sudo ./start.sh
→ Select Option 7: Dashboard
```

Features:
- Opens browser automatically (if available)
- Shows live topology
- Displays real-time alerts
- View metrics and trends
- Search and filter capabilities

**Access:**
- Local: http://localhost:3000
- Remote: http://<server-ip>:3000

---

### 8️⃣ Export & Reports

**Generate and export data in multiple formats**

```bash
# Interactive menu
sudo ./start.sh
→ Select Option 8: Export & Reports

# Or directly from anywhere
netsentinel --export pdf
netsentinel --export csv
netsentinel --export json
netsentinel --export pdf --output /tmp/reports
```

Reports are generated **locally by the agent binary** from a live snapshot — no server or database connection is required, so exports work on every installed agent.

**Sub-options:**

#### Generate PDF Audit Report
```
Title: Custom title (default: NetSentinel Audit Report)
Period: 1-30 days (default: 7)
Output: /tmp/netsentinel-report-YYYYMMDD-HHMMSS.pdf
```

Includes:
- Executive summary
- All anomalies detected
- Severity breakdown
- Compliance mappings
- Risk metrics

#### Export JSON Snapshots
```
Output: /tmp/netsentinel-snapshots-YYYYMMDD-HHMMSS.json
Format: Complete snapshot data with all details
```

Use for:
- Data analysis
- Historical comparison
- System integration
- Backup and archival

#### Export CSV Data
```
Output: /tmp/netsentinel-data-YYYYMMDD-HHMMSS.csv
Format: Tabular format for spreadsheets
Columns: timestamp, protocol, address, port, state, process, pid, anomaly_type
```

Use for:
- Excel/Google Sheets analysis
- Trend analysis
- Reporting

#### Export SIEM Format
```
Integrations: Splunk, ELK, Datadog, New Relic, Webhook
```

Provides:
- Configuration examples
- API tokens setup
- Webhook URLs

---

### 9️⃣ License Management

**Manage licenses, renewals, and updates**

```bash
sudo ./start.sh
→ Select Option 9: License Management
```

**Sub-options:**

#### View Current License
Shows:
- Company ID
- License Key
- Max Nodes
- Expiration Date
- Days Remaining
- License Status

#### Renew License
Provides:
- Email address: support@netsentinel.io
- Company ID to reference
- Steps to renew

#### Upload New License
Process:
1. Receives new LICENSE.json from admin
2. Verifies signature
3. Installs to /etc/netsentinel/
4. Restarts service automatically

#### License Info
Displays:
- License summary
- Validity status
- Node capacity
- Expiration countdown

---

### 🔟 Configuration

**Manage NetSentinel settings**

```bash
sudo ./start.sh
→ Select Option 10: Configuration
```

**Sub-options:**

#### View Configuration
Shows current settings in:
```yaml
agent:
  verbose: false
  hostname: auto
  mode: passive          # passive = monitor + report only
                         # active  = monitor + auto-remediate

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled

remediation:
  mode: dry_run          # dry_run = simulate actions, log only
                         # enforce = actually block/kill

export:
  json: enabled
  csv: enabled
```

#### Set Operating Mode (passive / active)
Controls whether the agent only **monitors** or also **remediates** anomalies:

| Mode    | Behavior |
|---------|----------|
| `passive` | Monitor + report only. Anomalies are detected and logged; remediation actions are simulated (dry-run). **Recommended default.** |
| `active`  | Monitor AND remediate. Detected anomalies trigger enforcement actions (block, kill, quarantine). |

> ⚠️ **Warning:** Active mode executes enforcement actions. Review the allowlist and high-risk port rules before switching to `active`.

To change modes:
```bash
sudo ./start.sh
→ Option 10: Configuration
→ Option 5: Set Agent Mode (passive/active)
→ Enter passive or active
```

The agent restarts automatically with the new mode. You can verify the change with:
```bash
sudo ./start.sh
→ Option 2: Status & Health   # shows Mode
```

#### Edit Configuration
Opens editor (nano/vim) to modify:
- Collection interval
- Operating mode (passive/active)
- Anomaly detection sensitivity
- Export formats
- Dashboard port
- Authentication

After save:
- Automatically validates syntax
- Restarts service with new config
- Confirms changes applied

#### Reset to Defaults
Restores:
- Default collection intervals
- All detection enabled
- Passive operating mode
- Standard ports
- Basic export formats

#### View Advanced Settings
Shows:
- All available configuration options
- Examples for each setting
- SIEM integration examples
- Performance tuning tips

**Common configurations:**

```yaml
# Fast collection (60s interval)
collector:
  interval: 60s

# Aggressive detection
detection:
  anomaly_score_threshold: 50

# Enable auto-remediation
agent:
  mode: active
remediation:
  mode: enforce

# Export to Splunk
export:
  siem_webhook: https://splunk.internal:8088
  siem_token: YOUR_TOKEN

# Custom dashboard port
dashboard:
  port: 9000
```

---

### 1️⃣1️⃣ Logs & Debugging

**View, search, and export logs**

```bash
sudo ./start.sh
→ Select Option 11: Logs & Debugging
```

**Sub-options:**

#### View Recent Logs
Shows last 20 log entries:
- Startup messages
- Configuration loads
- Socket discoveries
- Anomalies detected
- Errors (if any)

#### Follow Live Logs
Real-time log streaming:
- Continuously displays new entries
- Updates as events occur
- Press `Ctrl+C` to exit

#### Search Logs
Find specific entries:
- Search by anomaly type
- Find errors by keyword
- Date range filtering
- Process name search

#### Export Logs
Save complete logs to file:
- Useful for support tickets
- Long-term archival
- Compliance records
- Forensic analysis

Output: `/tmp/netsentinel-logs-YYYYMMDD-HHMMSS.txt`

#### Error Report
Generate diagnostic bundle:
- System information
- Installation status
- Service status
- Recent errors
- Configuration summary

Use for:
- Support requests
- Troubleshooting
- Incident analysis

---

### 1️⃣2️⃣ Help & Information

**Quick reference and troubleshooting**

```bash
./start.sh --help
# or
sudo ./start.sh
→ Select Option 12: Help
```

Displays:
- Quick start guide
- Common commands
- Troubleshooting steps
- Support contact info
- Documentation links

---

## 🔧 Common Workflows

### Complete Fresh Installation

```bash
# 1. Extract package
tar -xzf netsentinel-deployment.tar.gz
cd netsentinel

# 2. Run installer
sudo ./start.sh --install

# 3. Verify installation
sudo ./start.sh --status

# 4. Open dashboard
sudo ./start.sh
→ Option 7: Dashboard
```

### License Renewal

```bash
# 1. Receive new license from admin
# 2. Update license
sudo ./start.sh
→ Option 9: License Management
→ Option 3: Upload New License
→ Provide path to new LICENSE.json

# Service auto-restarts with new license
# Old license backed up automatically
```

### Configuration Tuning

```bash
# 1. Edit configuration
sudo ./start.sh
→ Option 10: Configuration
→ Option 2: Edit Configuration

# 2. Modify settings (e.g., increase detection sensitivity)
# 3. Save file (Ctrl+X in nano, :wq in vim)
# 4. Service auto-restarts with new config
# 5. Verify changes
sudo ./start.sh --status
```

### Enable Auto-Remediation (Active Mode)

```bash
# 1. Review allowlist and high-risk port rules first
sudo ./start.sh
→ Option 10: Configuration
→ Option 5: Set Agent Mode (passive/active)
→ Enter: active

# 2. Verify mode took effect
sudo ./start.sh --status
→ Mode: active

# 3. Optionally enforce remediation actions in agent.yaml:
#    agent:
#      mode: active
#    remediation:
#      mode: enforce
```

### Generate Compliance Report

```bash
# 1. Generate report
sudo ./start.sh
→ Option 8: Export & Reports
→ Option 1: Generate PDF Audit Report
→ Select date range (e.g., 30 days)

# 2. Report generated to /tmp/
# 3. Download and share with compliance team
# 4. Reports include compliance mappings (SOC2, GDPR, HIPAA, PCI DSS)
```

### Troubleshooting Service Issues

```bash
# 1. Check status
sudo ./start.sh --status
→ Look at "Service Status" section

# 2. View recent logs
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 1: View Recent Logs

# 3. Follow live logs (if service is running)
sudo ./start.sh
→ Option 6: Live Monitor

# 4. Generate diagnostic report
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 5: Error Report

# 5. Contact support with diagnostic report
```

### Daily Operations

```bash
# Check system health (morning routine)
sudo ./start.sh --status

# Review last night's alerts
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 1: View Recent Logs

# Verify service is running
sudo systemctl status netsentinel

# Monitor live for an hour (in background)
sudo ./start.sh --status
```

---

## 💡 Pro Tips

### Keyboard Shortcuts

```
Ctrl+C    - Exit live monitor or logs
Ctrl+X    - Exit nano editor (use then Y to save)
:wq       - Exit vim editor (save and quit)
:q!       - Exit vim without saving
```

### Service Management Without Menu

```bash
# These work independently of the script
sudo systemctl start netsentinel
sudo systemctl stop netsentinel
sudo systemctl restart netsentinel
sudo systemctl status netsentinel
sudo systemctl enable netsentinel
sudo systemctl disable netsentinel

# Or use the netsentinel command (installed to /usr/local/bin)
netsentinel --start
netsentinel --stop
netsentinel --restart
netsentinel --status
```

### Log Viewing Shortcuts

```bash
# Last 20 lines
sudo journalctl -u netsentinel -n 20

# Last hour
sudo journalctl -u netsentinel --since "1 hour ago"

# Errors only
sudo journalctl -u netsentinel -p err

# Real-time follow
sudo journalctl -u netsentinel -f
```

### Configuration File Locations

```
/opt/netsentinel/agent              ← Binary
/etc/netsentinel/license.json       ← License
/etc/netsentinel/agent.yaml         ← Configuration
/var/log/netsentinel/               ← Logs (if file-based)
/etc/systemd/system/netsentinel.service ← Service definition
```

### Ports Used

```
3000  - Dashboard web UI
8080  - API server
9000+ - Additional services (as configured)
```

---

## 🆘 Troubleshooting

### "License file not found" during install

**Solution:**
```bash
# Check if license exists
ls -la /etc/netsentinel/license.json

# If missing, provide path when prompted
# Or manually copy:
sudo cp /path/to/LICENSE.json /etc/netsentinel/license.json
sudo chmod 600 /etc/netsentinel/license.json
```

### "License verification failed"

**Possible causes:**
- License file corrupted or modified
- License expired
- Wrong binary for license

**Solution:**
```bash
# Contact admin for new license
# View expiration:
jq . /etc/netsentinel/license.json

# Request renewal if expired
sudo ./start.sh
→ Option 9: License Management
→ Option 2: Renew License
```

### Service won't start

**Debug steps:**
```bash
# 1. Check status
sudo ./start.sh --status

# 2. View errors
sudo journalctl -u netsentinel -p err

# 3. Verify license
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v

# 4. Check configuration
cat /etc/netsentinel/agent.yaml

# 5. View full diagnostic report
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 5: Error Report
```

### Can't access dashboard

**Check:**
```bash
# Is service running?
sudo systemctl status netsentinel

# Is port listening?
sudo netstat -tuln | grep 3000

# Firewall allowing 3000?
sudo ufw allow 3000/tcp
# or in iptables:
sudo iptables -A INPUT -p tcp --dport 3000 -j ACCEPT
```

### Report export fails (PDF/CSV/JSON)

**Possible causes:**
- Agent binary not installed
- Running an older version of `start.sh`

**Solution:**
```bash
# Reports are generated locally by the agent binary — no server needed.
# Verify the binary exists and is executable:
ls -l /opt/netsentinel/agent

# If missing, reinstall:
sudo ./start.sh --install

# Then retry the export:
sudo ./start.sh
→ Option 8: Export & Reports
```

> Exports use the `export --format pdf|json|csv` subcommand of the agent binary directly. Older binaries (pre-2.0.1) do not support these subcommands — reinstall with the current version.

### High memory usage

**Investigate:**
```bash
# Check memory
top -p $(pgrep -f "netsentinel")

# Check config
cat /etc/netsentinel/agent.yaml

# Reduce snapshot buffer:
# Edit config, set: collector.snapshot_buffer: 50

# Restart
sudo systemctl restart netsentinel
```

---

## 📞 Support

- **Email:** support@netsentinel.io
- **Documentation:** https://docs.netsentinel.io
- **Issues:** Create diagnostic report with: `sudo ./start.sh → Logs → Error Report`
- **Slack:** Available for enterprise customers

---

## 📝 License

This control center is part of NetSentinel and follows the same licensing terms as the main product.

---

## 🔄 Updates

To update NetSentinel:

```bash
# 1. Check current version
/opt/netsentinel/agent version

# 2. Download new binary
# 3. Stop service
sudo systemctl stop netsentinel

# 4. Replace binary
sudo cp new-netsentinel-agent /opt/netsentinel/agent
sudo chmod +x /opt/netsentinel/agent

# 5. Start service
sudo systemctl start netsentinel

# 6. Verify
sudo ./start.sh --status
```

---

**Last Updated:** August 17, 2026  
**Version:** 2.0.2-beta
