# NetSentinel Deployment Package - Complete Setup Guide

**Welcome to NetSentinel! Follow this guide to get monitoring in minutes.**

---

## 📦 What's Inside

Your deployment package contains everything needed:

```
netsentinel-deployment/
├── netsentinel-agent-linux-amd64      (2.3MB - Compiled agent binary)
├── LICENSE.json                       (Unique digital license)
├── start.sh                           (Interactive control center)
├── INSTALL.md                         (Complete feature documentation)
├── START_GUIDE.md                     (Control center user manual)
├── CHECKSUMS.txt                      (File integrity verification)
└── README.md                          (This file)
```

---

## ⚡ 30-Second Quick Start

```bash
# 1. Extract package
tar -xzf netsentinel-deployment.tar.gz
cd netsentinel-deployment

# 2. Run installation (interactive)
sudo ./start.sh --install

# 3. Done! Service is running and monitoring
# Access dashboard: http://localhost:3000
```

---

## 🔐 Verify Package Integrity

Before installing, verify files weren't corrupted:

```bash
cd netsentinel-deployment
sha256sum -c CHECKSUMS.txt

# Expected output:
# netsentinel-agent-linux-amd64: OK
# LICENSE.json: OK
# start.sh: OK
# INSTALL.md: OK
# START_GUIDE.md: OK
```

If any file shows `FAILED`, re-download the package.

---

## 📋 System Requirements

| Requirement | Minimum | Recommended |
|------------|---------|-------------|
| OS | Linux (any distro) | Ubuntu 20.04+, CentOS 8+ |
| Kernel | 4.4+ | 5.10+ |
| RAM | 128 MB | 512 MB |
| Disk | 50 MB | 200 MB |
| CPU | 1 core | 2+ cores |
| Privileges | root (sudo) | Full root access |

**Network:**
- Port 22 (SSH) for installation
- Port 3000 (Dashboard)
- Port 8080 (API)

---

## 🚀 Step-by-Step Installation

### Step 1: Verify Integrity

```bash
cd netsentinel-deployment
sha256sum -c CHECKSUMS.txt
```

### Step 2: Run Installer

```bash
sudo ./start.sh --install
```

**The installer will:**
1. ✅ Check your license (digitally signed)
2. ✅ Install the agent binary to `/opt/netsentinel/`
3. ✅ Create configuration at `/etc/netsentinel/`
4. ✅ Set up systemd auto-start service
5. ✅ Start monitoring immediately

### Step 3: Verify Installation

```bash
# Check status
sudo ./start.sh --status

# Expected output shows:
# ✓ Agent binary installed
# ✓ License verified
# ✓ Service RUNNING
# ✓ Dashboard listening on port 3000
```

### Step 4: Access Dashboard

```bash
# Open in browser
http://localhost:3000

# Or via the menu
sudo ./start.sh
→ Option 7: Dashboard
→ [Automatically opens in browser]
```

---

## 📚 User Guides

### Quick Reference (Start Here)
📖 **File:** `START_GUIDE.md`
- 30-second quick start
- All menu options explained
- Common workflows
- Troubleshooting tips

### Complete Features (For Admins)
📖 **File:** `INSTALL.md`
- All NetSentinel features
- Real-time dashboard
- Alert streaming
- PDF export
- Configuration options
- Compliance support

---

## 🎯 Common Tasks

### Check System Status

```bash
# Via script
sudo ./start.sh --status

# Via command line
sudo systemctl status netsentinel
```

### Monitor in Real-Time

```bash
# View live logs
sudo ./start.sh
→ Option 6: Live Monitor

# Or directly
sudo journalctl -u netsentinel -f
```

### Access Dashboard

```bash
# Automatic (opens browser)
sudo ./start.sh
→ Option 7: Dashboard

# Manual
http://localhost:3000
```

### Generate Reports

```bash
sudo ./start.sh
→ Option 8: Export & Reports
→ Select report type (PDF, JSON, CSV)
```

### Manage License

```bash
# View current license
sudo ./start.sh
→ Option 9: License Management
→ Option 1: View Current License

# Renew expired license
sudo ./start.sh
→ Option 9: License Management
→ Option 2: Renew License

# Upload new license
sudo ./start.sh
→ Option 9: License Management
→ Option 3: Upload New License
```

### Edit Configuration

```bash
sudo ./start.sh
→ Option 10: Configuration
→ Option 2: Edit Configuration

# Modify settings, save, service auto-restarts
```

### Troubleshoot Issues

```bash
# Generate diagnostic report
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 5: Error Report

# View recent errors
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 1: View Recent Logs
```

---

## 🎮 The Control Center (start.sh)

Your all-in-one command for everything:

```bash
# Interactive menu (most common)
sudo ./start.sh

# Check status without menu
sudo ./start.sh --status

# Run installation
sudo ./start.sh --install

# Get help
./start.sh --help
```

### Main Menu Options

```
1.  🚀 Install / Setup              ← For first-time installation
2.  📊 Status & Health              ← System health dashboard
3.  ▶️  Start Service               ← Start monitoring agent
4.  ⏹️  Stop Service                ← Stop monitoring agent
5.  🔄 Restart Service              ← Restart with changes
6.  📈 Live Monitor                 ← Watch logs in real-time
7.  🌐 Dashboard (Web UI)           ← Access web interface
8.  📄 Export & Reports             ← Generate reports (PDF, JSON, CSV)
9.  🔑 License Management           ← License renewal, upload
10. ⚙️  Configuration               ← Edit settings
11. 📋 Logs & Debugging             ← Troubleshooting
12. ℹ️  Help & Info                 ← Quick reference
0.  Exit
```

Each option is interactive and walks you through the process.

---

## 🔑 License Management

Your license is digitally signed and cryptographically verified. It includes:

- **Company ID:** Unique identifier
- **License Key:** Activation code
- **Max Nodes:** Maximum servers you can monitor
- **Expiration:** Subscription end date
- **Signature:** Ed25519 digital signature

### License Expiration

When your license expires:
- Agent stops monitoring
- Dashboard becomes read-only
- No new data is collected

### Renewing Your License

```bash
# 1. Check expiration
sudo ./start.sh
→ Option 9: License Management
→ Option 4: License Info

# 2. If expiring, contact support
Email: support@netsentinel.io
Include: Your Company ID from the license

# 3. Receive new LICENSE.json
# 4. Upload new license
sudo ./start.sh
→ Option 9: License Management
→ Option 3: Upload New License

# 5. Service auto-restarts with new license
```

---

## 📊 Dashboard Features

The web dashboard at `http://localhost:3000` includes:

**Real-Time Monitoring:**
- Live network topology visualization
- Process execution chains
- Socket connection tracking

**Alerts & Events:**
- Real-time anomaly streaming
- Severity filtering (Critical, High, Medium, Low)
- Alert investigation tools

**Reports & Export:**
- PDF audit reports
- JSON/CSV data export
- SIEM webhook integration

**Configuration:**
- Edit settings from dashboard
- Create custom detection rules
- Manage thresholds

---

## 🆘 Troubleshooting

### Installation Issues

**Problem:** "License verification failed"
```bash
# Solution 1: Check license file
jq . /etc/netsentinel/license.json

# Solution 2: Verify it's not expired
date +%s  # Current timestamp
# Compare with "expires_at" field in license

# Solution 3: Request new license
# Contact: support@netsentinel.io
```

**Problem:** "Binary not found"
```bash
# Check installation
ls -la /opt/netsentinel/agent

# If missing, re-extract package:
tar -xzf netsentinel-deployment.tar.gz
sudo ./start.sh --install
```

### Service Issues

**Problem:** "Service won't start"
```bash
# Check status
sudo ./start.sh --status

# View error logs
sudo journalctl -u netsentinel -p err

# Generate diagnostic report
sudo ./start.sh
→ Option 11: Logs & Debugging
→ Option 5: Error Report
```

**Problem:** "Can't access dashboard"
```bash
# Check service is running
sudo systemctl status netsentinel

# Check port is listening
sudo netstat -tuln | grep 3000

# Allow through firewall
sudo ufw allow 3000/tcp
```

### Performance Issues

**Problem:** "High memory usage"
```bash
# Check current usage
top -p $(pgrep -f netsentinel)

# Reduce buffer in configuration
sudo ./start.sh
→ Option 10: Configuration
→ Option 2: Edit Configuration
# Change: collector.snapshot_buffer: 50

# Restart
sudo systemctl restart netsentinel
```

---

## 📞 Getting Help

### Self-Service

1. **Check START_GUIDE.md** - Most common issues covered
2. **Run diagnostics:**
   ```bash
   sudo ./start.sh
   → Option 11: Logs & Debugging
   → Option 5: Error Report
   ```
3. **Search logs:**
   ```bash
   sudo ./start.sh
   → Option 11: Logs & Debugging
   → Option 3: Search Logs
   ```

### Contact Support

**Email:** support@netsentinel.io

**Include in email:**
1. Diagnostic report (from option 11.5)
2. Your Company ID (from license)
3. Description of issue
4. When problem started

**Response time:**
- Critical issues: 1 hour
- High priority: 4 hours
- Standard: 24 hours

---

## 🔄 Updating NetSentinel

To update to a newer version:

```bash
# 1. Get new deployment package from support

# 2. Stop service
sudo systemctl stop netsentinel

# 3. Backup current binary
sudo cp /opt/netsentinel/agent /opt/netsentinel/agent.backup

# 4. Extract new package
tar -xzf new-netsentinel-deployment.tar.gz

# 5. Install new binary
sudo cp netsentinel-deployment/netsentinel-agent-linux-amd64 /opt/netsentinel/agent
sudo chmod +x /opt/netsentinel/agent

# 6. Restart service
sudo systemctl start netsentinel

# 7. Verify
sudo ./start.sh --status
```

---

## 🛡️ Security

### License Security

Your license file is:
- ✅ **Digitally signed** with Ed25519 (cryptographically secure)
- ✅ **Tamper-proof** - Cannot be modified without invalidating signature
- ✅ **Offline verified** - No network call needed for verification
- ✅ **Unique per customer** - Each customer has different signature

### Binary Security

The agent binary is:
- ✅ **Hardened** - Symbol stripping and code obfuscation
- ✅ **Static** - No external dependencies (no C libraries needed)
- ✅ **Verified** - SHA256 checksums provided
- ✅ **Minimal** - Only 2.3 MB with full functionality

### Best Practices

1. **Keep license file secure:**
   ```bash
   # License should have restricted permissions
   ls -la /etc/netsentinel/license.json
   # Should show: -rw------- (mode 0600)
   ```

2. **Monitor service health:**
   ```bash
   # Check regularly
   sudo systemctl status netsentinel
   ```

3. **Keep backups:**
   ```bash
   # Backup license before renewal
   sudo cp /etc/netsentinel/license.json /backup/license-$(date +%Y%m%d).json
   ```

---

## 📈 Performance Expectations

Typical resource usage on a standard server:

| Metric | Usage | Factors |
|--------|-------|---------|
| CPU | 2-5% | Depends on # sockets & processes |
| Memory | 40-100 MB | Buffer size, snapshot count |
| Disk I/O | Minimal | Only during exports |
| Network | <5 Mbps | Depends on dashboard users |

---

## 🎓 Next Steps

1. **Complete Installation** (if not already done)
   ```bash
   sudo ./start.sh --install
   ```

2. **Access Dashboard**
   ```bash
   http://localhost:3000
   ```

3. **Review Live Monitoring**
   ```bash
   sudo ./start.sh
   → Option 6: Live Monitor
   ```

4. **Generate First Report**
   ```bash
   sudo ./start.sh
   → Option 8: Export & Reports
   → Option 1: Generate PDF
   ```

5. **Bookmark START_GUIDE.md**
   - All operations documented there
   - Quick reference for common tasks

---

## 📞 Support & Resources

| Resource | Purpose |
|----------|---------|
| **START_GUIDE.md** | Control center manual |
| **INSTALL.md** | Feature documentation |
| **./start.sh --help** | In-terminal help |
| **support@netsentinel.io** | Email support |
| **http://localhost:3000** | Live dashboard |

---

## 📝 What's Included

Your license includes:

✅ Real-time security monitoring  
✅ Web dashboard (http://localhost:3000)  
✅ Real-time alerts & streaming  
✅ PDF audit reports  
✅ JSON/CSV/SIEM export  
✅ Live thread monitoring  
✅ Configuration management  
✅ Compliance support (SOC2, GDPR, HIPAA, PCI DSS)  
✅ Email support  
✅ 365-day license (or as purchased)  

---

## 🎉 You're All Set!

NetSentinel is now monitoring your infrastructure in real-time.

**Next:** Open your dashboard at `http://localhost:3000`

For detailed information, see `START_GUIDE.md`

---

**Installation Date:** $(date)  
**License Valid Until:** [See /etc/netsentinel/license.json]  
**Support:** support@netsentinel.io  
**Documentation:** See included .md files

Welcome to NetSentinel! 🚀
