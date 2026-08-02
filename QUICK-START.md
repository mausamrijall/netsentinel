# NetSentinel Quick Start Card

**Print this page and keep it handy!** 📌

---

## ⚡ 30-Second Install

```bash
# 1. Extract
tar -xzf netsentinel-deployment.tar.gz && cd netsentinel-deployment

# 2. Verify
sha256sum -c CHECKSUMS.txt

# 3. Install
sudo ./start.sh --install

# Done! Service running. Access: http://localhost:3000
```

---

## 🎮 One Command for Everything

```bash
sudo ./start.sh
```

Then pick from menu:
- **1** = Install
- **2** = Status
- **3** = Start
- **4** = Stop
- **5** = Restart
- **6** = Live logs
- **7** = Dashboard
- **8** = Reports
- **9** = License
- **10** = Config
- **11** = Debug
- **12** = Help
- **13** = Reinstall
- **14** = Update
- **0** = Exit

---

## ✅ Quick Checks

```bash
# Status dashboard
sudo ./start.sh --status

# Is service running?
sudo systemctl status netsentinel

# View live logs
sudo journalctl -u netsentinel -f

# Test agent manually
./bin/netsentinel-agent-linux-amd64 -license /etc/netsentinel/license.json -v
```

---

## 🔑 License Commands

```bash
# View license
sudo ./start.sh → 9 → 1

# Renew license
sudo ./start.sh → 9 → 2

# Upload new license
sudo ./start.sh → 9 → 3

# Check when expires
jq .expires_at /etc/netsentinel/license.json

# Check company ID
jq .company_id /etc/netsentinel/license.json
```

---

## 📊 Dashboard

Open browser: **http://localhost:3000**

Or via menu:
```bash
sudo ./start.sh → 7
```

Features:
- Live topology
- Real-time alerts
- Reports & export
- Configuration

---

## 🆘 If Something Goes Wrong

### Service won't start
```bash
sudo systemctl status netsentinel
sudo journalctl -u netsentinel -p err
sudo ./start.sh → 11 → 5  # Error report
```

### License rejected
```bash
jq . /etc/netsentinel/license.json  # Check validity
date +%s  # Compare with expires_at
contact: support@netsentinel.io  # Request renewal
```

### Network/port issues
```bash
sudo netstat -tuln | grep 3000    # Check port
sudo ufw allow 3000/tcp            # Allow port
sudo firewall-cmd --add-port=3000/tcp  # Firewall
```

### Want fresh start
```bash
sudo ./start.sh → 13  # Reinstall (auto-backup)
```

---

## 🔧 Configuration

Edit settings:
```bash
sudo ./start.sh → 10 → 2
# Then save, service auto-restarts
```

Or manually:
```bash
sudo nano /etc/netsentinel/agent.yaml
sudo systemctl restart netsentinel
```

Common settings:
```yaml
collector:
  interval: 30s          # Collection frequency
  
detection:
  anomaly_engine: enabled
  
dashboard:
  port: 3000
```

---

## 📈 Export Data

```bash
# PDF report
sudo ./start.sh → 8 → 1

# JSON data
sudo ./start.sh → 8 → 2

# CSV spreadsheet
sudo ./start.sh → 8 → 3

# SIEM integration
sudo ./start.sh → 8 → 4
```

---

## 🔄 Update & Reinstall

### Update to new version
```bash
sudo ./start.sh → 14
# Follow prompts, auto-rollback if fails
```

### Fresh reinstall
```bash
sudo ./start.sh → 13
# Keeps license & config, clean binary
```

### Downgrade (rollback)
```bash
sudo cp /opt/netsentinel/agent.backup-YYYYMMDD /opt/netsentinel/agent
sudo systemctl restart netsentinel
```

---

## 📍 Important Paths

```
/opt/netsentinel/agent              Binary location
/etc/netsentinel/license.json       License file
/etc/netsentinel/agent.yaml         Configuration
/etc/systemd/system/netsentinel.service  Service definition
~/.claude/netsentinel/              Logs (if used)
```

---

## 🚀 Day-to-Day Commands

### Morning (system check)
```bash
sudo ./start.sh --status
# Should show: Service RUNNING ✓
```

### Monitor overnight
```bash
# Terminal 1 - Watch logs
sudo journalctl -u netsentinel -f

# Terminal 2 - Keep running in background
sudo systemctl status netsentinel
```

### Export weekly report
```bash
sudo ./start.sh → 8 → 1
# Select 7-day period
# Download PDF to share
```

### Check license status
```bash
sudo ./start.sh → 9 → 4
# Shows: Company ID, Nodes, Days remaining
```

---

## 📞 Getting Help

**Built-in help:**
```bash
./start.sh --help
sudo ./start.sh → 12
```

**Documentation:**
- README.md - Quick start (READ FIRST)
- START_GUIDE.md - Detailed menu guide
- INSTALL.md - Feature list
- FIX-SUMMARY.md - Common issues

**Support:**
- Email: support@netsentinel.io
- Slack: For enterprise customers
- GitHub: Report issues

---

## 🔐 Security Reminders

✅ **Keep license file secure:**
```bash
ls -la /etc/netsentinel/license.json
# Should show: -rw------- (mode 0600)
```

✅ **Backup before major changes:**
```bash
sudo cp /etc/netsentinel/license.json /backup/license-$(date +%Y%m%d).json
```

✅ **Update regularly:**
```bash
sudo ./start.sh → 14
```

✅ **Monitor license expiration:**
```bash
# Set calendar reminder 30 days before expiration
jq .expires_at /etc/netsentinel/license.json
```

---

## ⚙️ Troubleshooting Flow

```
Problem? → Check status → View logs → Generate diagnostic

sudo ./start.sh --status
    ↓
sudo journalctl -u netsentinel -n 20
    ↓
sudo ./start.sh → 11 → 5
    ↓
Email diagnostic to support@netsentinel.io
```

---

## 🎯 Common Scenarios

### Scenario 1: License About to Expire
```bash
Check: sudo ./start.sh → 9 → 4
Renew: sudo ./start.sh → 9 → 2
Upload: sudo ./start.sh → 9 → 3
```

### Scenario 2: High Memory Usage
```bash
Check: top -p $(pgrep -f netsentinel)
Edit: sudo ./start.sh → 10 → 2
Set: collector.snapshot_buffer: 50
Save & restart
```

### Scenario 3: Can't Access Dashboard
```bash
Check port: sudo netstat -tuln | grep 3000
Check service: sudo systemctl status netsentinel
Allow firewall: sudo ufw allow 3000/tcp
Test: curl http://localhost:3000
```

### Scenario 4: Service Crashed
```bash
Check logs: sudo journalctl -u netsentinel -p err
Diagnose: sudo ./start.sh → 11 → 5
Restart: sudo systemctl restart netsentinel
Monitor: sudo journalctl -u netsentinel -f
```

---

## 📋 Pre-Deployment Checklist

- [ ] Extract package
- [ ] Verify checksums: `sha256sum -c CHECKSUMS.txt`
- [ ] Run installer: `sudo ./start.sh --install`
- [ ] Verify status: `sudo ./start.sh --status` (should show RUNNING)
- [ ] Test dashboard: `http://localhost:3000`
- [ ] Generate first report: `sudo ./start.sh → 8 → 1`
- [ ] Bookmark guides: README.md, START_GUIDE.md
- [ ] Set license renewal reminder (30 days before expiry)

---

## 📞 Contact & Resources

| Resource | Use For |
|----------|---------|
| ./start.sh --help | In-terminal quick help |
| README.md | First-time users |
| START_GUIDE.md | Detailed operations |
| INSTALL.md | Feature reference |
| FIX-SUMMARY.md | Troubleshooting |
| support@netsentinel.io | Technical support |
| http://localhost:3000 | Live dashboard |

---

**Version:** 1.0.1 (Fixed)  
**Last Updated:** August 2, 2026  
**Keep Handy:** Print this card!

🚀 **Happy Monitoring!**
