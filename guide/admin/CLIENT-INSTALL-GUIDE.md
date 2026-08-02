# NetSentinel - Client Installation Guide

**For: End Users / System Administrators at Client Companies**

This guide walks you through setting up NetSentinel on your Linux systems.

---

## What You're Getting

You received:
- `netsentinel-agent-linux-amd64` — The monitoring agent (compiled binary, 15MB)
- `LICENSE.json` — Your unique license file (digitally signed)
- `INSTALL.md` — This guide
- `CHECKSUMS.txt` — File verification

---

## Prerequisites

✅ **Linux system** (Ubuntu 18.04+, CentOS 8+, Debian 10+)  
✅ **Root or sudo access** (for system placement)  
✅ **~100MB disk space** (for binary + logs)  
✅ **Network connectivity** (for sending data, if desired)  
✅ **No Windows or macOS** (Linux only)  

---

## Installation (5 Steps)

### Step 1: Extract Package (2 minutes)

Extract the received tarball:
```bash
cd ~/Downloads

# List what you have
ls -lah netsentinel-*

# Extract
tar -xzf netsentinel-deployment.tar.gz

# Verify extraction
ls -la netsentinel-agent-linux-amd64 LICENSE.json CHECKSUMS.txt
```

### Step 2: Verify Integrity (1 minute)

Verify files weren't corrupted during download:
```bash
# Go to extracted directory
cd netsentinel-*/ || cd $(ls -d netsentinel-* | head -1)

# Verify checksums
sha256sum -c CHECKSUMS.txt
```

**Expected output:**
```
netsentinel-agent-linux-amd64 ... OK
LICENSE.json ... OK
```

If you see "OK" for both, files are intact. ✅

### Step 3: Create System Directories (2 minutes)

Create directories for NetSentinel:
```bash
# Create binary directory
sudo mkdir -p /opt/netsentinel

# Create config directory
sudo mkdir -p /etc/netsentinel

# Create log directory
sudo mkdir -p /var/log/netsentinel

# Verify
ls -la /opt/netsentinel /etc/netsentinel /var/log/netsentinel
```

### Step 4: Install Binary & License (2 minutes)

Copy files to system locations:
```bash
# Copy binary to system location
sudo cp netsentinel-agent-linux-amd64 /opt/netsentinel/agent

# Make it executable
sudo chmod +x /opt/netsentinel/agent

# Copy license to config directory
sudo cp LICENSE.json /etc/netsentinel/license.json

# Set permissions (readable by netsentinel user)
sudo chmod 644 /etc/netsentinel/license.json

# Verify installation
ls -lah /opt/netsentinel/agent /etc/netsentinel/license.json
```

**Expected output:**
```
-rwxr-xr-x netsentinel-agent-linux-amd64
-rw-r--r-- LICENSE.json
```

### Step 5: Test Run (2 minutes)

Run the agent manually to verify everything works:
```bash
# Run with verbose output
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v
```

**You should see (5 phases)**:
```
[netsentinel-agent] ... Starting NetSentinel Agent v1.0.0
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] ... PHASE 1: License Verification
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] ... ✅ License Verification PASSED
[netsentinel-agent] ...    Company ID:  your-company
[netsentinel-agent] ...    License Key: LICENSE-1720000000
[netsentinel-agent] ...    Max Nodes:   100
[netsentinel-agent] ...    Expires:     2025-08-01 (365 days remaining)
━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
[netsentinel-agent] ... PHASE 2: Configuration Loading
[netsentinel-agent] ... ✅ Configuration loaded
...
[netsentinel-agent] ... PHASE 5: Agent Ready
[netsentinel-agent] ... ✅ NetSentinel Agent Ready
[netsentinel-agent] ... Agent monitoring active. Press Ctrl+C to exit.
```

**If you see this, installation successful!** ✅

Press `Ctrl+C` to stop the agent.

---

## Run Options

### Option 1: Manual Start (for testing)

```bash
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v
```

**Flags:**
- `-license` — Path to your license file (required)
- `-v` — Verbose output (optional, for debugging)
- `-version` — Show version and exit

### Option 2: Run in Background

```bash
# Start in background
nohup /opt/netsentinel/agent -license /etc/netsentinel/license.json > /var/log/netsentinel/agent.log 2>&1 &

# Check if running
ps aux | grep netsentinel-agent

# View logs
tail -f /var/log/netsentinel/agent.log
```

### Option 3: Systemd Service (Recommended)

Create a systemd service to auto-start on boot:

**File: `/etc/systemd/system/netsentinel.service`**
```ini
[Unit]
Description=NetSentinel Agent
After=network.target

[Service]
Type=simple
User=root
ExecStart=/opt/netsentinel/agent -license /etc/netsentinel/license.json
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
```

**Create the service file:**
```bash
sudo tee /etc/systemd/system/netsentinel.service << 'EOF'
[Unit]
Description=NetSentinel Agent
After=network.target

[Service]
Type=simple
User=root
ExecStart=/opt/netsentinel/agent -license /etc/netsentinel/license.json
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF
```

**Enable and start the service:**
```bash
# Reload systemd
sudo systemctl daemon-reload

# Enable to start on boot
sudo systemctl enable netsentinel

# Start the service
sudo systemctl start netsentinel

# Check status
sudo systemctl status netsentinel

# View logs
sudo journalctl -u netsentinel -f
```

### Option 4: Docker Container (Optional)

If you prefer containers:

```bash
# Create Dockerfile
cat << 'EOF' > Dockerfile
FROM ubuntu:22.04
RUN mkdir -p /opt/netsentinel /etc/netsentinel /var/log/netsentinel
COPY netsentinel-agent-linux-amd64 /opt/netsentinel/agent
COPY LICENSE.json /etc/netsentinel/license.json
RUN chmod +x /opt/netsentinel/agent
CMD ["/opt/netsentinel/agent", "-license", "/etc/netsentinel/license.json"]
EOF

# Build image
docker build -t netsentinel:1.0 .

# Run container
docker run -d \
  --name netsentinel \
  --restart always \
  netsentinel:1.0

# Check logs
docker logs -f netsentinel
```

---

## Verification

### Check License Status

View your license details:
```bash
cat /etc/netsentinel/license.json | jq .
```

**You should see:**
```json
{
  "company_id": "your-company",
  "license_key": "LICENSE-1720000000",
  "max_nodes": 100,
  "expires_at": 1751536000,
  "signature": "..."
}
```

### Monitor Agent Activity

Check if agent is running:
```bash
# Process check
ps aux | grep netsentinel-agent

# Service status (if using systemd)
sudo systemctl status netsentinel

# View recent logs
tail -50 /var/log/netsentinel/agent.log
```

### License Expiration Check

Calculate days remaining:
```bash
jq '.expires_at' /etc/netsentinel/license.json | \
  xargs -I {} bash -c 'echo "Expires in $(( ( {} - $(date +%s) ) / 86400 )) days"'
```

---

## Common Tasks

### Task 1: Update License (Renewal)

When your license expires, you'll receive a new one:

```bash
# Stop agent
sudo systemctl stop netsentinel

# Replace license
sudo cp new-LICENSE.json /etc/netsentinel/license.json

# Restart agent
sudo systemctl start netsentinel

# Verify
sudo systemctl status netsentinel
```

### Task 2: Change Log Location

To send logs to different location:

**Create a wrapper script:**
```bash
cat << 'EOF' > /opt/netsentinel/run.sh
#!/bin/bash
LOG_DIR="/var/log/netsentinel"
mkdir -p "$LOG_DIR"
exec /opt/netsentinel/agent -license /etc/netsentinel/license.json "$@" \
  >> "$LOG_DIR/agent.log" 2>&1
EOF

chmod +x /opt/netsentinel/run.sh
```

**Update systemd service:**
```bash
sudo systemctl edit netsentinel
# Change ExecStart to: /opt/netsentinel/run.sh
```

### Task 3: Collect Debug Information

If having issues, collect debug info:
```bash
# Create debug report
DEBUG_DIR="/tmp/netsentinel-debug-$(date +%s)"
mkdir -p "$DEBUG_DIR"

# Collect info
cp /etc/netsentinel/license.json "$DEBUG_DIR/"
ps aux | grep netsentinel >> "$DEBUG_DIR/processes.txt"
systemctl status netsentinel >> "$DEBUG_DIR/service-status.txt" 2>&1
journalctl -u netsentinel -n 100 > "$DEBUG_DIR/logs.txt"
uname -a > "$DEBUG_DIR/system.txt"

# Create archive
tar -czf netsentinel-debug.tar.gz "$DEBUG_DIR"

# Send to support
echo "Debug archive ready: netsentinel-debug.tar.gz"
```

### Task 4: Uninstall

To remove NetSentinel:

```bash
# Stop service
sudo systemctl stop netsentinel
sudo systemctl disable netsentinel

# Remove files
sudo rm -rf /opt/netsentinel
sudo rm -rf /etc/netsentinel
sudo rm /etc/systemd/system/netsentinel.service

# Reload systemd
sudo systemctl daemon-reload

# Verify removed
ls /opt/netsentinel 2>&1  # Should show "No such file"
```

---

## Troubleshooting

### Problem: "License verification failed: license expired"

**Cause**: Your license has passed its expiration date  
**Solution**:
1. Contact your admin to request license renewal
2. Once renewed, update the license file:
   ```bash
   sudo cp new-LICENSE.json /etc/netsentinel/license.json
   sudo systemctl restart netsentinel
   ```

### Problem: "Permission denied" when running

**Cause**: Binary doesn't have execute permission  
**Solution**:
```bash
sudo chmod +x /opt/netsentinel/agent
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v
```

### Problem: Agent won't start (exits immediately)

**Cause**: License file missing or invalid  
**Solution**:
```bash
# Verify license exists
ls -la /etc/netsentinel/license.json

# Check it's valid JSON
cat /etc/netsentinel/license.json | jq .

# Check file permissions
sudo chmod 644 /etc/netsentinel/license.json

# Try running with verbose
/opt/netsentinel/agent -license /etc/netsentinel/license.json -v
```

### Problem: "/proc/net/tcp not found"

**Cause**: Running in container or restricted environment  
**Solution**:
1. Ensure running on actual Linux system (not WSL1)
2. Check `/proc` filesystem exists:
   ```bash
   ls -la /proc/net/tcp
   ```
3. If using container, mount `/proc`:
   ```bash
   docker run -v /proc:/proc netsentinel:1.0
   ```

### Problem: High CPU/Memory usage

**Cause**: Excessive processes or connections  
**Solution**:
```bash
# Check resource usage
top -p $(pgrep netsentinel-agent)

# Check system load
uptime

# Restart agent
sudo systemctl restart netsentinel

# Monitor over time
while true; do ps aux | grep netsentinel | grep -v grep; sleep 5; done
```

### Problem: "Can't connect to monitoring server"

**Cause**: Network issue or server endpoint not configured  
**Solution**:
1. Check network connectivity:
   ```bash
   ping 8.8.8.8
   curl -I https://google.com
   ```
2. Check DNS resolution:
   ```bash
   nslookup your-monitoring-server.com
   ```
3. Contact your admin if server endpoint needs updating

---

## Performance & Limits

### System Requirements

- **CPU**: 1+ cores (minimal impact)
- **Memory**: 50-200MB (depending on system size)
- **Disk**: 100MB (binary + logs)
- **Network**: Periodic uploads (10-100KB per report)

### Monitoring Limits

- **Max Nodes**: Specified in your license (1-10000)
- **Max Processes**: 100,000+ processes per node
- **Max Connections**: 100,000+ TCP/UDP connections per node
- **Reporting Interval**: Every 30 seconds

### Performance Benchmarks

- License verification: <100µs
- Socket collection: <50µs per socket
- Memory overhead: <100MB for 10,000 processes
- Disk writes: ~1MB per hour (logs)

---

## Security & Compliance

✅ **License is digitally signed** — Cannot be forged or modified  
✅ **Offline verification** — No phone-home required  
✅ **Air-gapped support** — Works in isolated networks  
✅ **Binary is obfuscated** — Resistant to reverse engineering  
✅ **No credentials in binary** — Only embedded public key  

---

## Getting Help

### If Something Goes Wrong

1. **Check logs**:
   ```bash
   sudo journalctl -u netsentinel -n 50
   ```

2. **Test manually**:
   ```bash
   /opt/netsentinel/agent -license /etc/netsentinel/license.json -v
   ```

3. **Collect debug info**:
   ```bash
   DEBUG_DIR="/tmp/netsentinel-debug-$(date +%s)"
   mkdir -p "$DEBUG_DIR"
   cp /etc/netsentinel/license.json "$DEBUG_DIR/"
   systemctl status netsentinel > "$DEBUG_DIR/status.txt"
   journalctl -u netsentinel -n 100 > "$DEBUG_DIR/logs.txt"
   tar -czf netsentinel-debug.tar.gz "$DEBUG_DIR"
   # Send netsentinel-debug.tar.gz to support
   ```

4. **Contact support** with:
   - Debug archive (see above)
   - Output of: `uname -a`
   - Output of: `cat /etc/os-release`

---

## Next Steps

1. ✅ Extract and verify package
2. ✅ Create system directories
3. ✅ Install binary and license
4. ✅ Test manually
5. ✅ Set up systemd service (recommended)
6. ✅ Verify license in use
7. ✅ Monitor logs

---

## Support Contact

If you need help:
- **Email**: support@netsenti nel.io
- **Documentation**: See included guides
- **Logs**: Check `/var/log/netsentinel/agent.log`
- **Verification**: Run `/opt/netsentinel/agent -version`

---

**Installation Complete!** 🎉

Your NetSentinel agent is now monitoring your system.

