# 📦 NetSentinel Client Deployment Guide

**For customers receiving the NetSentinel agent package**

---

## 📋 What Clients Receive

When you deploy NetSentinel to clients, they receive:

```
netsentinel-deployment/
├── start.sh                 ← Main control script
├── bin/
│   ├── netsentinel-agent-linux-amd64    ← Agent binary
│   └── netsentinel-agent-linux-arm64    ← ARM alternative
├── LICENSE.json             ← License file
├── DASHBOARD_INTEGRATION.md ← Setup docs
└── TEST_INSTRUCTIONS.md     ← Testing guide
```

**NOT INCLUDED**: Dashboard code (cloned on-demand from GitHub)

---

## 🚀 Client Deployment Steps

### **Step 1: Prepare Package for Client**

```bash
# Create deployment package
mkdir netsentinel-deployment
cd netsentinel-deployment

# Copy agent binaries
cp ~/AI/netsentinel/bin/netsentinel-agent-linux-* ./bin/

# Copy start.sh
cp ~/AI/netsentinel/start.sh ./

# Copy license
cp ~/AI/netsentinel/LICENSE.json ./

# Copy documentation
cp ~/AI/netsentinel/DASHBOARD_INTEGRATION.md ./
cp ~/AI/netsentinel/DASHBOARD_SETUP_GUIDE.md ./

# Create README
cat > README.md << 'EOF'
# NetSentinel - Security Monitoring Agent

## Quick Start

1. **Install Agent**:
   ```bash
   sudo ./start.sh
   Select: 1. Install & Setup
   ```

2. **Start Dashboard** (optional):
   ```bash
   ./start.sh
   Select: 7. Dashboard Web UI
   (Dashboard will be cloned from GitHub)
   ```

3. **Monitor**:
   - Open http://localhost:3000
   - Agent status will show connected
   - View live process monitoring

## Package Contents

- `start.sh` - Main control script
- `bin/netsentinel-agent-linux-*` - Agent binaries
- `LICENSE.json` - License key
- Documentation files

## System Requirements

- Ubuntu 20.04+, Debian 11+, Kali Linux
- Node.js 16+ (for dashboard only)
- 500MB disk space
- Internet connection (for initial setup)

## Support

See DASHBOARD_SETUP_GUIDE.md for detailed instructions.
EOF

# Package it
tar czf netsentinel-client-deployment.tar.gz *
ls -lh netsentinel-client-deployment.tar.gz
```

### **Step 2: Send to Client**

```bash
# Share the package
netsentinel-client-deployment.tar.gz  (~5 MB)

# Or provide GitHub link for dashboard
# https://github.com/mausamrijall/netsentinel.git
```

---

## 📥 Client Installation Process

### **What Client Does:**

```bash
# 1. Extract package
tar xzf netsentinel-client-deployment.tar.gz
cd netsentinel-deployment

# 2. Install agent
sudo ./start.sh
# Select: 1. Install & Setup
# System auto-configures everything

# 3. (Optional) Launch dashboard
./start.sh
# Select: 7. Dashboard Web UI
# System will:
#   - Prompt for installation directory
#   - Clone dashboard from GitHub
#   - Auto-configure with system IP
#   - Install npm dependencies
#   - Start development server
#   - Open in browser
```

---

## 🔄 Dashboard Auto-Setup Flow

When client selects Option 7:

```
┌─────────────────────────────────────┐
│ User selects: 7. Dashboard Web UI   │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Ask: Where to install dashboard?    │
│ Default: ./dashboard                │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Clone from GitHub:                  │
│ github.com/mausamrijall/netsentinel │
│ (sparse checkout for speed)         │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Auto-Detect System Configuration:   │
│ - Get local IP address              │
│ - API URL: http://IP:8080           │
│ - WebSocket: ws://IP:8080/ws/alerts        │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Generate .env.local with:           │
│ - API connection info               │
│ - Feature flags (PDF, CSV, SIEM)    │
│ - Refresh intervals                 │
│ - UI configuration                  │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Check Node.js Installation:         │
│ - node --version                    │
│ - npm --version                     │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Install npm dependencies:           │
│ npm install (2-3 minutes)           │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Start development server:           │
│ npm run dev                         │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ Open in default browser:            │
│ http://localhost:3000               │
└─────────────────────────────────────┘
              ↓
┌─────────────────────────────────────┐
│ ✓ Dashboard Ready!                  │
│   Shows live agent data             │
│   Real-time anomalies               │
│   Export capabilities               │
└─────────────────────────────────────┘
```

---

## 💾 Package Contents Explained

### **start.sh** (~10KB)
Main control script with options:
1. Install/Setup
2. Status & Health
3. Start Service
4. Stop Service
5. Restart Service
6. Live Monitor
7. **Dashboard Web UI** ← Clones from GitHub
8. Export & Reports
9-14. Other options

### **Agent Binaries** (~2.4MB each)
- `netsentinel-agent-linux-amd64` - For x86_64 systems
- `netsentinel-agent-linux-arm64` - For ARM systems

Script auto-detects and uses correct binary.

### **LICENSE.json** (~1KB)
- Licensing information
- Customer details
- Expiration dates
- Node limits

### **Documentation**
- DASHBOARD_SETUP_GUIDE.md - Full dashboard documentation
- DASHBOARD_INTEGRATION.md - Integration details
- TEST_INSTRUCTIONS.md - Testing procedures

---

## 🌐 Dashboard on Client Machine

After Option 7 completes:

```
Client Machine:
├── ./netsentinel-deployment/        (Original package)
│   ├── start.sh
│   ├── bin/netsentinel-agent-*
│   ├── LICENSE.json
│   └── documentation/
│
├── ./dashboard/                     (Cloned from GitHub)
│   ├── .env.local                   (Auto-generated)
│   ├── src/                         (Dashboard code)
│   ├── node_modules/                (Dependencies)
│   └── package.json
│
├── /opt/netsentinel/                (Agent installation)
│   ├── agent                        (Binary)
│   └── LICENSE.json
│
├── /var/log/netsentinel/            (Logs)
│   └── agent.log
│
└── /etc/netsentinel/                (Config)
    └── (systemd service config)
```

---

## 🔧 Configuration Details

### Auto-Generated `.env.local`

The system automatically creates this based on client's system:

```env
# Detected from client machine
NEXT_PUBLIC_API_URL=http://192.168.1.100:8080
NEXT_PUBLIC_WS_URL=ws://192.168.1.100:8080/ws/alerts

# Default settings
NEXT_PUBLIC_API_KEY=dev-key-local
NEXT_PUBLIC_DASHBOARD_PORT=3000

# Data refresh intervals
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=30000
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=10000
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000

# Features enabled
NEXT_PUBLIC_ENABLE_PDF_EXPORT=true
NEXT_PUBLIC_ENABLE_CSV_EXPORT=true
NEXT_PUBLIC_ENABLE_SIEM_INTEGRATION=true

# Theme
NEXT_PUBLIC_THEME=auto
NEXT_PUBLIC_DARK_MODE=false
NEXT_PUBLIC_ALERT_SOUND_ENABLED=true
```

Client can edit this file later to customize.

---

## 🎯 Multi-Client Deployment

### **Deploy to 10+ Clients**

```bash
#!/bin/bash

# Create deployment package once
./package_client_deployment.sh

# Distribute to clients
for client in client1 client2 client3; do
  scp netsentinel-client-deployment.tar.gz user@$client:/home/user/
  ssh user@$client "tar xzf netsentinel-client-deployment.tar.gz"
done

# Each client then runs:
# cd netsentinel-deployment
# sudo ./start.sh (option 1)
# ./start.sh (option 7 for dashboard)
```

### **Benefits**

✓ Single package for all clients  
✓ Each client auto-configures for their system  
✓ Dashboard cloned fresh on each client  
✓ Easy updates (git pull from GitHub)  
✓ No need to redistribute package for updates  

---

## 📊 Verifying Client Installation

After client installation, verify:

```bash
# Check 1: Agent running
systemctl status netsentinel
# Should show: active (running)

# Check 2: API responds
curl http://localhost:8080/health
# Should show: {"success":true,"message":"server healthy"}

# Check 3: Dashboard running
curl http://localhost:3000
# Should return HTML (dashboard page)

# Check 4: Agent connected
curl http://localhost:8080/api/v1/nodes
# Should show the agent in the list

# Check 5: Snapshots collected
curl http://localhost:8080/api/v1/snapshots/localhost
# Should show socket/process data
```

---

## 🔄 Updating Clients

When you release updates:

### **Option A: Agent Update**
```bash
# Client updates agent:
sudo ./start.sh
# Select: 14. Update Version
# Or manually copy new binary to bin/
```

### **Option B: Dashboard Update**
```bash
# Client updates dashboard:
cd ./dashboard
git pull origin main
npm install
npm run dev
```

### **Option C: Script Update**
```bash
# Client updates start.sh:
cp new-start.sh ./start.sh
chmod +x start.sh
./start.sh (option 1)
```

---

## 🚨 Troubleshooting for Clients

### **Agent won't start**
```bash
sudo systemctl status netsentinel
sudo journalctl -u netsentinel -n 20
```

### **Dashboard won't launch**
```bash
# Check Node.js
node --version
npm --version

# Check logs
cat /tmp/dashboard.log

# Restart dashboard
pkill -f "next dev"
cd dashboard
npm run dev
```

### **Can't reach dashboard**
```bash
# Check API connection
curl http://localhost:8080/health

# Check dashboard running
ps aux | grep "next dev"

# Check port
netstat -tlnp | grep 3000
```

---

## 📝 Client Checklist

When deploying to clients, verify they have:

- [ ] Linux (Ubuntu 20.04+, Debian 11+, Kali)
- [ ] Internet connection (for GitHub clone)
- [ ] Git installed (`which git`)
- [ ] sudo access (for agent installation)
- [ ] Node.js 16+ installed (for dashboard)
- [ ] 2GB free disk space
- [ ] Firewall allows 8080 (API) and 3000 (dashboard)

---

## 📦 Example Deployment Package Structure

```
netsentinel-client-deployment.tar.gz
│
└─ netsentinel-deployment/
   ├── README.md                          (Quick start)
   ├── start.sh                           (Main script)
   ├── LICENSE.json                       (License)
   ├── DASHBOARD_SETUP_GUIDE.md          (Full docs)
   ├── DASHBOARD_INTEGRATION.md          (Integration)
   ├── TEST_INSTRUCTIONS.md              (Testing)
   └── bin/
       ├── netsentinel-agent-linux-amd64  (x86_64)
       └── netsentinel-agent-linux-arm64  (ARM)
```

---

## ✅ Success Criteria

Client installation is successful when:

✓ Agent installed at `/opt/netsentinel/agent`  
✓ Systemd service running: `systemctl status netsentinel`  
✓ API responding: `curl http://localhost:8080/health`  
✓ Dashboard cloned from GitHub  
✓ Dashboard running on http://localhost:3000  
✓ Agent shows in dashboard as "connected"  
✓ Process snapshots updating in real-time  
✓ Anomalies detected and displayed  

---

**Version**: 1.0  
**For NetSentinel**: Production Deployment  
**Last Updated**: August 5, 2026
