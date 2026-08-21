# NetSentinel Complete Testing Guide

**Test the entire system (Agent + API + Dashboard) on another Ubuntu machine**

---

## 📦 What to Transfer

From your first machine to the test machine:

1. **Deployment Package** (ready to use)
   ```
   delivery/test-machine-deployment-v1.0.1.tar.gz
   ```

2. **API Server Binary** (optional, if testing API separately)
   ```
   bin/netsentinel-server
   ```

3. **Dashboard Source** (optional, if testing dashboard)
   ```
   dashboard/
   ```

---

## 🚀 Phase 1: Deploy Agent on Test Machine

### Step 1: Extract Package

```bash
# Copy package to test machine (replace IP with your machine)
scp deployment/test-machine-deployment-v1.0.1.tar.gz user@test-machine:/tmp/

# On test machine, extract
cd /tmp
tar -xzf test-machine-deployment-v1.0.1.tar.gz
cd test-machine-deployment-v1.0.1
```

### Step 2: Install Agent

```bash
# Verify checksum (important!)
sha256sum -c CHECKSUMS.txt

# Run installation wizard
sudo ./start.sh

# Select: Option 1 (Install/Setup)
# Follow the wizard
```

### Step 3: Start Agent

```bash
# Start service
sudo systemctl start netsentinel

# Check status
sudo systemctl status netsentinel

# Verify running
ps aux | grep netsentinel-agent
```

### Step 4: Check Logs

```bash
# Live logs
sudo journalctl -u netsentinel -f

# Last 20 lines
sudo journalctl -u netsentinel -n 20

# Watch for:
# ✓ "Started collection cycle"
# ✓ "Found X processes"
# ✓ "Connected to API"
```

---

## 🎯 Phase 2: Configure Agent to API

### Step 1: Find API Server IP

From your first machine:
```bash
hostname -I
# Example: 192.168.1.100
```

### Step 2: Update Agent Config

On test machine:
```bash
# Edit agent config
sudo nano /etc/netsentinel/config.json

# Change:
"endpoint": "http://192.168.1.100:8080"

# Save & restart
sudo systemctl restart netsentinel
```

### Step 3: Verify Connection

```bash
# Check if connecting to API
curl http://192.168.1.100:8080/health

# Should show:
# {"status":"healthy"}
```

---

## 📱 Phase 3: Configure Dashboard

### On Your First Machine (Dashboard)

Edit dashboard configuration:

```bash
cd ~/AI/netsentinel/dashboard

# Edit .env.local
nano .env.local

# Update to test machine's API:
NEXT_PUBLIC_API_URL=http://192.168.1.200:8080
NEXT_PUBLIC_WS_URL=ws://192.168.1.200:8080/ws/alerts
# (Replace 192.168.1.200 with your test machine IP)
```

### Restart Dashboard

```bash
# Kill current dashboard
pkill -f "next dev"

# Restart
npm run dev
```

### Open Dashboard

```bash
http://localhost:3000
```

Wait 30 seconds, you should see:
- ✓ Agent connected (green)
- ✓ Processes listed
- ✓ Agent status updated

---

## ✅ Phase 4: Test All Features

### A. Agent Status (from test machine)

```bash
# Show current status
./start.sh

# Select: Option 2 (Status & Health)

# Should show:
# ✓ Service running
# ✓ API connected
# ✓ License valid
```

### B. Live Monitoring (from test machine)

```bash
# Open another terminal and run:
./start.sh

# Select: Option 6 (Live Monitor)

# Watch live logs streaming
```

### C. Process Snapshot (in dashboard)

```bash
http://localhost:3000
→ Process Snapshot section
→ Should see all processes from test machine
→ Flags any suspicious ones ⚠️
```

### D. Anomalies Detection (in dashboard)

```bash
http://localhost:3000
→ Anomalies Timeline section
→ Should see detected anomalies
→ Severity levels (CRITICAL/HIGH/MEDIUM/LOW)
```

### E. PDF Export (from test machine)

```bash
# From test machine:
./start.sh

# Select: Option 8 (Export & Reports)
# Select: 1 (PDF Report)

# Or use dashboard:
http://localhost:3000 → Click "Reports" → "Generate"
```

### F. CSV Export (in dashboard)

```bash
http://localhost:3000
→ Process Snapshot → "Export CSV"
→ Download process list as spreadsheet
```

---

## 🔍 Detailed Testing Scenarios

### Scenario 1: New Agent Detection

**Test**: Dashboard auto-detects running agent

1. Stop agent: `sudo systemctl stop netsentinel`
2. Check dashboard: `http://localhost:3000`
3. Agent status: ✗ OFFLINE
4. Start agent: `sudo systemctl start netsentinel`
5. Wait 30 seconds
6. Dashboard updates: ✓ ONLINE

**✓ Pass**: Agent status reflects reality

---

### Scenario 2: Process Monitoring

**Test**: Dashboard shows all running processes

1. Create test process:
   ```bash
   # Run something to watch
   sleep 1000 &
   ```

2. Check dashboard:
   ```
   http://localhost:3000
   → Process Snapshot
   → Should show "sleep" process
   ```

3. Kill process:
   ```bash
   pkill sleep
   ```

4. Wait 10 seconds, process disappears from dashboard

**✓ Pass**: Process list auto-updates every 10 seconds

---

### Scenario 3: Anomaly Detection

**Test**: Dashboard flags suspicious activity

1. Try to bind to unauthorized port:
   ```bash
   # This should trigger anomaly
   sudo nc -l 6666 &
   ```

2. Check dashboard → Anomalies
3. Should see: "Unauthorized port binding" (HIGH/CRITICAL)

4. Clean up:
   ```bash
   pkill nc
   ```

**✓ Pass**: Anomalies detected and displayed

---

### Scenario 4: Real-Time Updates

**Test**: Dashboard updates without page refresh

1. Open dashboard: `http://localhost:3000`
2. Keep page open
3. On test machine:
   ```bash
   # Trigger something
   sudo su -c "sleep 100" &
   ```

4. Watch dashboard
5. New process appears automatically (within 10 seconds)
6. No page refresh needed

**✓ Pass**: Real-time updates working

---

### Scenario 5: PDF Generation

**Test**: Can generate PDF reports

**Option A: Via start.sh**
```bash
./start.sh
→ Option 8 (Export & Reports)
→ Option 1 (PDF Report)
→ netsentinel-report-YYYYMMDD-HHMMSS.pdf created
```

**Option B: Via Dashboard**
```bash
http://localhost:3000
→ Reports → Generate
→ Select date range
→ Download PDF
```

**✓ Pass**: PDF generated with current data

---

### Scenario 6: CSV Export

**Test**: Can export process snapshot as CSV

```bash
# Via start.sh
./start.sh
→ Option 8 (Export & Reports)
→ Option 2 (CSV Snapshot)
→ processes-YYYYMMDD-HHMMSS.csv created

# Open in spreadsheet
cat processes-*.csv | head -5
# Should show: PID,Name,User,CPU%,Memory,State
```

**✓ Pass**: CSV contains all processes

---

### Scenario 7: License Verification

**Test**: License file is verified and valid

```bash
./start.sh
→ Option 9 (License Management)
→ Should show:
  {
    "company": "TestMachine",
    "max_nodes": 50,
    "license_type": "trial",
    "expires_at": "2026-09-02T...",
    "status": "VALID"
  }
```

**✓ Pass**: License validated and displayed

---

### Scenario 8: Log Viewing

**Test**: Logs accessible and informative

```bash
./start.sh
→ Option 11 (Logs & Debugging)
→ Option 1 (Recent Logs)
→ Should show last 20 lines
→ Watch for: Collection cycles, Processes found, Anomalies detected
```

**✓ Pass**: Logs show agent activity

---

## 📊 Monitoring with CLI Tool

### From Test Machine

```bash
# One-time status
./start.sh
→ Option 2 (Status & Health)

# Or use direct command
cd /home/user/test-machine-deployment-v1.0.1
sudo ./start.sh --status

# Continuous monitoring
sudo journalctl -u netsentinel -f
```

### From First Machine (Dashboard)

```bash
http://localhost:3000
# Shows:
- Connected agents (test-machine)
- Total processes
- Anomalies detected
- Real-time updates
```

---

## 🔧 Troubleshooting Checklist

### Agent won't start

```bash
# Check logs
sudo journalctl -u netsentinel -n 20

# Check license
ls -la /etc/netsentinel/LICENSE.json

# Check binary
file /opt/netsentinel/agent

# Restart
sudo systemctl restart netsentinel
```

### Dashboard shows "No agents connected"

```bash
# Check API URL in dashboard/.env.local
grep NEXT_PUBLIC_API_URL dashboard/.env.local

# Verify API server running
curl http://192.168.1.100:8080/health

# Check agent config points to API
sudo cat /etc/netsentinel/config.json | grep endpoint
```

### No processes showing in dashboard

```bash
# Check agent is running
sudo systemctl status netsentinel

# Check API has data
curl http://192.168.1.100:8080/api/v1/snapshots/current

# Wait 30 seconds for first sync
```

### Slow dashboard updates

```bash
# Check .env.local intervals
cat dashboard/.env.local | grep INTERVAL

# Reduce intervals for faster updates:
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000
# (5 seconds instead of default)
```

---

## 📈 Performance Expectations

### Agent Resource Usage

- **Memory**: 15-30 MB
- **CPU**: <5% (at rest)
- **Disk I/O**: Minimal

### Dashboard Resource Usage

- **Memory**: 50-100 MB
- **Network**: 100-500 KB/min
- **Browser**: Works on Chrome, Firefox, Safari

### API Server Resource Usage

- **Memory**: 20-50 MB
- **CPU**: 1-10% (depends on agent count)
- **Disk**: ~100 MB for database

---

## ✅ Complete Test Checklist

**Pre-Deployment**
- [ ] Package extracted on test machine
- [ ] Checksums verified
- [ ] License file present

**Agent Installation**
- [ ] Agent starts without errors
- [ ] Service shows as running
- [ ] Logs show collection cycles

**API Connectivity**
- [ ] Agent connects to API server
- [ ] API returns agent status
- [ ] Snapshots being stored

**Dashboard Integration**
- [ ] Dashboard shows connected agents
- [ ] Agent shows online (green)
- [ ] Processes list populated
- [ ] Auto-refreshes every 10 seconds

**Anomaly Detection**
- [ ] Dashboard shows anomalies
- [ ] Severity colors displayed
- [ ] Real-time updates working

**Exports**
- [ ] PDF reports generate successfully
- [ ] CSV exports contain all processes
- [ ] Files have correct format

**Monitoring**
- [ ] start.sh shows current status
- [ ] Live logs can be viewed
- [ ] License info displays correctly

---

## 🎉 Success Criteria

**All tests pass when:**

✅ Agent runs on test machine  
✅ Agent connects to API on first machine  
✅ Dashboard detects agent automatically  
✅ Process list updates every 10 seconds  
✅ Anomalies shown with severity  
✅ PDF reports generate  
✅ CSV exports work  
✅ License verified  
✅ Logs accessible  
✅ Performance acceptable  

---

## 📞 Support

If issues arise:

1. Check logs: `sudo journalctl -u netsentinel -n 50`
2. Verify connectivity: `curl http://api-ip:8080/health`
3. Review documentation in package
4. Contact: support@netsentinel.io

---

**Version**: 1.0.1  
**Created**: August 2, 2026  
**Status**: Complete Test Guide
