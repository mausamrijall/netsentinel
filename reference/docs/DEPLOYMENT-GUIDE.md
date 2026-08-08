# NetSentinel Deployment Guide

**Production Deployment for Linux Infrastructure**

Version 2.0.0-beta | August 2026

---

## Table of Contents

1. [Pre-Deployment Planning](#pre-deployment-planning)
2. [System Requirements](#system-requirements)
3. [Installation Methods](#installation-methods)
4. [Configuration](#configuration)
5. [Network Setup](#network-setup)
6. [High Availability](#high-availability)
7. [Monitoring & Maintenance](#monitoring--maintenance)
8. [Troubleshooting](#troubleshooting)

---

## Pre-Deployment Planning

### Architecture Decisions

**Deployment topology:**

| Topology | Hosts | Use Case | Complexity |
|---|---|---|---|
| **Standalone** | 1-10 | Development, small teams | Low |
| **Centralized** | 10-1000 | Single datacenter/region | Medium |
| **Federated** | 1000+ | Multi-region, global | High |
| **Air-Gapped** | Any | Classified environments | Medium |

**Sizing guide:**

| Agents | Control Plane Specs | Database Size (90 days) |
|---|---|---|
| 10 | 2 CPU, 4GB RAM, 20GB disk | 5GB |
| 100 | 4 CPU, 8GB RAM, 100GB disk | 50GB |
| 500 | 8 CPU, 16GB RAM, 500GB disk | 250GB |
| 1000 | 16 CPU, 32GB RAM, 1TB disk | 500GB |
| 5000 | 32 CPU, 64GB RAM, 2TB disk | 2.5TB |

### License Planning

**Request trial license:**
```bash
# Contact sales with:
# - Company name
# - Number of nodes
# - Deployment timeline

Email: sales@netsentinel.io
Subject: NetSentinel Trial License Request - [Your Company]

Body:
Company: Acme Corporation
Nodes: 100 Linux servers
Environment: Production (AWS us-east-1)
Timeline: 30-day trial starting 2026-08-15
Contact: John Smith (john@acme.com)
```

**License delivery:**
- Receive deployment package: `netsentinel-deployment-v2.0.0-beta.tar.gz`
- Package includes license baked into binaries (no separate key file)
- Verify checksums: `sha256sum -c CHECKSUMS.txt`

---

## System Requirements

### Agent Requirements (per monitored host)

**Operating System:**
- Ubuntu 18.04+ / Debian 10+
- RHEL 7+ / CentOS 7+ / Rocky Linux 8+
- Amazon Linux 2
- Kernel 3.10+ (eBPF requires 4.18+)

**Hardware:**
- CPU: 1 core minimum (2+ recommended)
- Memory: 50MB RSS typical (100MB peak)
- Disk: 20MB binary + 100MB logs
- Network: <1KB/s egress (delta reporting)

**Privileges:**
- Must run as root (access to `/proc`, `/sys`, eBPF)
- Systemd required (service management)

### Control Plane Requirements

**Operating System:**
- Ubuntu 20.04+ / Debian 11+
- Kernel 4.9+

**Hardware:**
```
Agents     CPU    Memory    Disk        Network
------     ---    ------    ----        -------
10         2      4GB       20GB        10Mbps
100        4      8GB       100GB       50Mbps
500        8      16GB      500GB       100Mbps
1000       16     32GB      1TB         200Mbps
5000       32     64GB      2TB         500Mbps
```

**Software:**
- PostgreSQL 14+ with TimescaleDB 2.10+ extension
- Node.js 18+ (for dashboard)
- Nginx (optional, for reverse proxy)

---

## Installation Methods

### Method 1: Automated Installer (Recommended)

**Single-command installation:**
```bash
# Extract deployment package
tar -xzf netsentinel-deployment-v2.0.0-beta.tar.gz
cd netsentinel-deployment-v2.0.0-beta

# Verify checksums
sha256sum -c CHECKSUMS.txt

# Install agent (creates systemd service, firewall rules, config)
sudo ./start.sh --install

# Verify installation
sudo systemctl status netsentinel
```

**What the installer does:**
1. Detects OS and architecture (Ubuntu/Debian/RHEL, amd64/arm64)
2. Installs dependencies (if missing): `curl`, `jq`, `ufw/firewalld`
3. Copies binary to `/opt/netsentinel/agent`
4. Copies license to `/opt/netsentinel/LICENSE.json`
5. Creates config at `/etc/netsentinel/agent.yaml`
6. Installs systemd service at `/etc/systemd/system/netsentinel.service`
7. Opens firewall ports: 8080 (API), 3000 (dashboard)
8. Starts and enables service

**Verification:**
```bash
# Check agent is running
sudo systemctl is-active netsentinel
# Output: active

# Check logs
sudo journalctl -u netsentinel -n 20
# Should show: "Agent Ready", "CYCLE" logs every 30s

# Verify license
sudo /opt/netsentinel/agent -version
# Output: NetSentinel Agent 2.0.0-beta (Licensed for 100 nodes)
```

### Method 2: Manual Installation

**Step-by-step:**

1. **Copy binaries:**
```bash
# Detect architecture
ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
esac

# Copy agent binary
sudo mkdir -p /opt/netsentinel
sudo cp "netsentinel-agent-linux-${ARCH}" /opt/netsentinel/agent
sudo chmod +x /opt/netsentinel/agent

# Copy license
sudo cp LICENSE.json /opt/netsentinel/LICENSE.json
sudo chmod 600 /opt/netsentinel/LICENSE.json
```

2. **Create configuration:**
```bash
sudo mkdir -p /etc/netsentinel
sudo cat > /etc/netsentinel/agent.yaml << 'EOF'
agent:
  verbose: false
  hostname: auto
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

logging:
  level: info
  file: /var/log/netsentinel/agent.log

dashboard:
  port: 3000
  auth_enabled: false

tpm:
  device: /dev/tpm0
  audit_log: /var/log/netsentinel/audit.json
  software_fallback: true

ebpf:
  probes_path: /etc/netsentinel/probes/
  allowlist_path: /etc/netsentinel/allowlist.json
  fallback_enabled: true

telemetry:
  enabled: false
  server_url: http://localhost:8080
  api_key: ""
  timeout: 10s
EOF

sudo chmod 600 /etc/netsentinel/agent.yaml
```

3. **Create systemd service:**
```bash
sudo cat > /etc/systemd/system/netsentinel.service << 'EOF'
[Unit]
Description=NetSentinel Security Agent
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=60
StartLimitBurst=3

[Service]
Type=simple
User=root
ExecStart=/opt/netsentinel/agent \
  -license /opt/netsentinel/LICENSE.json \
  -config /etc/netsentinel/agent.yaml
Restart=on-failure
RestartSec=10s

# Security hardening
ProtectSystem=strict
ProtectHome=true
NoNewPrivileges=false
PrivateTmp=true
ReadWritePaths=/var/log/netsentinel /etc/netsentinel

# Resource limits
MemoryMax=100M
TasksMax=50

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable netsentinel
sudo systemctl start netsentinel
```

4. **Create log directory:**
```bash
sudo mkdir -p /var/log/netsentinel
sudo chmod 750 /var/log/netsentinel
```

5. **Open firewall ports:**
```bash
# Ubuntu/Debian (ufw)
sudo ufw allow out 8080/tcp comment "NetSentinel telemetry"
sudo ufw allow in 3000/tcp comment "NetSentinel dashboard"

# RHEL/CentOS (firewalld)
sudo firewall-cmd --permanent --add-port=8080/tcp
sudo firewall-cmd --permanent --add-port=3000/tcp
sudo firewall-cmd --reload
```

### Method 3: Docker Container

**Run agent in privileged container:**
```bash
docker run -d \
  --name netsentinel-agent \
  --privileged \
  --pid=host \
  --network=host \
  -v /proc:/host/proc:ro \
  -v /sys:/host/sys:ro \
  -v /var/run/docker.sock:/var/run/docker.sock:ro \
  -v /etc/netsentinel:/etc/netsentinel:ro \
  -v /var/log/netsentinel:/var/log/netsentinel:rw \
  netsentinel/agent:2.0.0-beta \
    -license /etc/netsentinel/LICENSE.json \
    -config /etc/netsentinel/agent.yaml
```

**Notes:**
- `--privileged` required for eBPF probes
- `--pid=host` required to see host processes
- `--network=host` required to see host sockets
- Mount `/proc` and `/sys` read-only from host
- **Not recommended for production** (prefer native systemd deployment)

### Method 4: Kubernetes DaemonSet

**Deploy as DaemonSet (one pod per node):**
```yaml
apiVersion: apps/v1
kind: DaemonSet
metadata:
  name: netsentinel-agent
  namespace: kube-system
spec:
  selector:
    matchLabels:
      app: netsentinel-agent
  template:
    metadata:
      labels:
        app: netsentinel-agent
    spec:
      hostPID: true
      hostNetwork: true
      containers:
      - name: agent
        image: netsentinel/agent:2.0.0-beta
        securityContext:
          privileged: true
        volumeMounts:
        - name: proc
          mountPath: /host/proc
          readOnly: true
        - name: sys
          mountPath: /host/sys
          readOnly: true
        - name: docker-sock
          mountPath: /var/run/docker.sock
          readOnly: true
        - name: config
          mountPath: /etc/netsentinel
          readOnly: true
        - name: logs
          mountPath: /var/log/netsentinel
        env:
        - name: NODE_NAME
          valueFrom:
            fieldRef:
              fieldPath: spec.nodeName
      volumes:
      - name: proc
        hostPath:
          path: /proc
      - name: sys
        hostPath:
          path: /sys
      - name: docker-sock
        hostPath:
          path: /var/run/docker.sock
      - name: config
        configMap:
          name: netsentinel-config
      - name: logs
        hostPath:
          path: /var/log/netsentinel
          type: DirectoryOrCreate
```

**Create ConfigMap:**
```bash
kubectl create configmap netsentinel-config \
  --from-file=agent.yaml=/etc/netsentinel/agent.yaml \
  --from-file=LICENSE.json=/opt/netsentinel/LICENSE.json \
  -n kube-system
```

---

## Configuration

### Agent Configuration (`/etc/netsentinel/agent.yaml`)

**Minimal configuration:**
```yaml
agent:
  interval: 30s

telemetry:
  enabled: true
  server_url: http://control-plane.example.com:8080
  api_key: your-api-key-here
```

**Production configuration:**
```yaml
agent:
  verbose: false
  hostname: auto  # Or specific hostname
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run  # Options: dry_run, enforce, alert_only

export:
  json: enabled
  csv: enabled

logging:
  level: info  # Options: debug, info, warn, error
  file: /var/log/netsentinel/agent.log

dashboard:
  port: 3000
  auth_enabled: false

tpm:
  device: /dev/tpm0
  audit_log: /var/log/netsentinel/audit.json
  software_fallback: true

ebpf:
  probes_path: /etc/netsentinel/probes/
  allowlist_path: /etc/netsentinel/allowlist.json
  fallback_enabled: true

telemetry:
  enabled: true
  server_url: http://control-plane.example.com:8080
  api_key: sk_prod_a1b2c3d4e5f6
  timeout: 10s
```

### Control Plane Configuration

**Install PostgreSQL + TimescaleDB:**
```bash
# Ubuntu/Debian
sudo apt-get install postgresql-14 postgresql-14-timescaledb

# Enable TimescaleDB extension
sudo -u postgres psql -c "CREATE DATABASE netsentinel;"
sudo -u postgres psql -d netsentinel -c "CREATE EXTENSION IF NOT EXISTS timescaledb;"
```

**Initialize schema:**
```bash
# Run migrations
cd netsentinel-server
./bin/netsentinel-server migrate up
```

**Start server:**
```bash
./bin/netsentinel-server \
  --db-host=localhost \
  --db-port=5432 \
  --db-user=postgres \
  --db-password=yourpassword \
  --db-name=netsentinel \
  --listen=:8080 \
  --dashboard-port=3000
```

**Or via systemd:**
```bash
sudo cat > /etc/systemd/system/netsentinel-server.service << 'EOF'
[Unit]
Description=NetSentinel Control Plane
After=postgresql.service
Requires=postgresql.service

[Service]
Type=simple
User=netsentinel
ExecStart=/opt/netsentinel/server \
  --db-host=localhost \
  --db-port=5432 \
  --db-user=netsentinel \
  --db-password=yourpassword \
  --db-name=netsentinel \
  --listen=:8080 \
  --dashboard-port=3000
Restart=on-failure

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl enable netsentinel-server
sudo systemctl start netsentinel-server
```

### Dashboard Configuration

**Build dashboard:**
```bash
cd dashboard
npm install
npm run build

# Serve with Next.js standalone
node .next/standalone/server.js
```

**Or serve via Nginx:**
```nginx
server {
    listen 80;
    server_name dashboard.example.com;

    location / {
        root /opt/netsentinel/dashboard/out;
        try_files $uri $uri.html $uri/ =404;
    }

    location /api {
        proxy_pass http://localhost:8080;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
    }
}
```

---

## Network Setup

### Firewall Rules

**Agent host (outbound to control plane):**
```bash
# UFW (Ubuntu/Debian)
sudo ufw allow out to 10.0.1.100 port 8080 proto tcp comment "Control Plane"

# Firewalld (RHEL/CentOS)
sudo firewall-cmd --permanent --add-rich-rule='rule family="ipv4" destination address="10.0.1.100/32" port port="8080" protocol="tcp" accept'
sudo firewall-cmd --reload
```

**Control plane (inbound from agents):**
```bash
# Allow agent subnet
sudo ufw allow from 10.0.0.0/16 to any port 8080 proto tcp

# Allow dashboard access (from specific IPs or VPN subnet)
sudo ufw allow from 192.168.1.0/24 to any port 3000 proto tcp
```

### TLS/mTLS Configuration

**Generate certificates:**
```bash
# CA certificate
openssl req -x509 -newkey rsa:4096 -days 3650 -nodes \
  -keyout ca-key.pem -out ca-cert.pem \
  -subj "/CN=NetSentinel CA"

# Server certificate
openssl req -newkey rsa:4096 -nodes \
  -keyout server-key.pem -out server-req.pem \
  -subj "/CN=control-plane.example.com"

openssl x509 -req -in server-req.pem -days 365 \
  -CA ca-cert.pem -CAkey ca-key.pem -CAcreateserial \
  -out server-cert.pem

# Agent certificate (repeat for each agent or use wildcard)
openssl req -newkey rsa:4096 -nodes \
  -keyout agent-key.pem -out agent-req.pem \
  -subj "/CN=agent-01.example.com"

openssl x509 -req -in agent-req.pem -days 365 \
  -CA ca-cert.pem -CAkey ca-key.pem -CAcreateserial \
  -out agent-cert.pem
```

**Configure agent:**
```yaml
telemetry:
  enabled: true
  server_url: https://control-plane.example.com:8080
  api_key: ""  # Not needed with mTLS
  timeout: 10s
  tls:
    enabled: true
    ca_cert: /etc/netsentinel/ca-cert.pem
    client_cert: /etc/netsentinel/agent-cert.pem
    client_key: /etc/netsentinel/agent-key.pem
```

**Configure server:**
```bash
./bin/netsentinel-server \
  --listen=:8080 \
  --tls-cert=/etc/netsentinel/server-cert.pem \
  --tls-key=/etc/netsentinel/server-key.pem \
  --tls-ca=/etc/netsentinel/ca-cert.pem \
  --require-client-cert
```

---

## High Availability

### Multi-Region Deployment

**Architecture:**
```
                  ┌────────────────┐
                  │  Global Load   │
                  │    Balancer    │
                  └────────┬───────┘
                           │
         ┌─────────────────┼─────────────────┐
         │                 │                 │
         ▼                 ▼                 ▼
  ┌─────────────┐   ┌─────────────┐   ┌─────────────┐
  │Control Plane│   │Control Plane│   │Control Plane│
  │   US-East   │   │   EU-West   │   │    APAC     │
  └──────┬──────┘   └──────┬──────┘   └──────┬──────┘
         │                 │                 │
    Agents (US)       Agents (EU)       Agents (APAC)
```

**DNS-based routing:**
```
# GeoDNS records
control-plane.example.com IN A 10.0.1.100  ; US-East
control-plane.example.com IN A 10.1.1.100  ; EU-West (served to EU clients)
control-plane.example.com IN A 10.2.1.100  ; APAC (served to APAC clients)
```

### Database Replication

**Primary-replica setup (TimescaleDB):**
```bash
# Primary (US-East)
postgresql.conf:
  wal_level = replica
  max_wal_senders = 3
  hot_standby = on

pg_hba.conf:
  host replication replicator 10.1.1.100/32 md5

# Create replication user
CREATE USER replicator REPLICATION LOGIN PASSWORD 'secure-password';

# Replica (EU-West)
recovery.conf:
  standby_mode = on
  primary_conninfo = 'host=10.0.1.100 port=5432 user=replicator password=secure-password'
  trigger_file = '/tmp/postgresql.trigger.5432'
```

**Automated failover (Patroni):**
```yaml
# patroni.yml
scope: netsentinel-cluster
namespace: /service/
name: node1

restapi:
  listen: 0.0.0.0:8008
  connect_address: 10.0.1.100:8008

etcd:
  hosts: 10.0.1.10:2379,10.0.1.11:2379,10.0.1.12:2379

bootstrap:
  dcs:
    ttl: 30
    loop_wait: 10
    retry_timeout: 10
    maximum_lag_on_failover: 1048576
    postgresql:
      use_pg_rewind: true
      parameters:
        wal_level: replica
        hot_standby: on
        max_connections: 100
```

---

## Monitoring & Maintenance

### Health Checks

**Agent health:**
```bash
# Systemd status
sudo systemctl status netsentinel

# Check collection cycles
sudo journalctl -u netsentinel -n 5 | grep CYCLE
# Output: [CYCLE] sockets=45 processes=123 hash=abc123...

# Verify telemetry submission
sudo journalctl -u netsentinel -n 100 | grep "telemetry error"
# No output = telemetry working
```

**Control plane health:**
```bash
# API health check
curl http://localhost:8080/health
# Output: {"status":"ok","version":"2.0.0-beta","uptime":86400}

# Database connection
psql -h localhost -U postgres -d netsentinel -c "SELECT COUNT(*) FROM agent_nodes;"

# TimescaleDB hypertables
psql -h localhost -U postgres -d netsentinel -c "SELECT * FROM timescaledb_information.hypertables;"
```

### Log Rotation

**Agent logs:**
```bash
# /etc/logrotate.d/netsentinel
/var/log/netsentinel/*.log {
    daily
    rotate 7
    compress
    delaycompress
    missingok
    notifempty
    create 640 root root
    postrotate
        systemctl reload netsentinel
    endscript
}
```

**Audit logs (special handling):**
```bash
# Audit logs must preserve signature chain
# Custom rotation script:
/usr/local/bin/rotate-audit-log.sh:
  #!/bin/bash
  AUDIT_LOG="/var/log/netsentinel/audit.json"
  ROTATED="${AUDIT_LOG}.$(date +%Y%m%d)"
  
  # Sign final entry with hash of entire file
  FINAL_HASH=$(sha256sum "$AUDIT_LOG" | awk '{print $1}')
  echo "{\"type\":\"rotation\",\"timestamp\":$(date +%s),\"hash\":\"$FINAL_HASH\"}" >> "$AUDIT_LOG"
  
  # Move to archive
  mv "$AUDIT_LOG" "$ROTATED"
  gzip "$ROTATED"
  
  # Create new log with reference to previous
  echo "{\"type\":\"start\",\"timestamp\":$(date +%s),\"previous\":\"$ROTATED.gz\"}" > "$AUDIT_LOG"
  chmod 600 "$AUDIT_LOG"
```

### Database Maintenance

**Retention policy:**
```sql
-- Drop snapshots older than 90 days
SELECT drop_chunks('snapshots', INTERVAL '90 days');

-- Continuous aggregate (1-hour rollup)
CREATE MATERIALIZED VIEW snapshots_hourly
WITH (timescaledb.continuous) AS
SELECT
  time_bucket('1 hour', timestamp) AS hour,
  agent_id,
  COUNT(*) AS snapshot_count,
  AVG(array_length(sockets, 1)) AS avg_sockets
FROM snapshots
GROUP BY hour, agent_id;

-- Refresh policy (every hour)
SELECT add_continuous_aggregate_policy('snapshots_hourly',
  start_offset => INTERVAL '2 hours',
  end_offset => INTERVAL '1 hour',
  schedule_interval => INTERVAL '1 hour');
```

**Vacuum and analyze:**
```bash
# Cron job (daily at 2am)
0 2 * * * psql -h localhost -U postgres -d netsentinel -c "VACUUM ANALYZE;"
```

---

## Troubleshooting

### Agent Issues

**Problem: Agent fails to start**
```bash
# Check license
sudo /opt/netsentinel/agent -license /opt/netsentinel/LICENSE.json -version
# Output: "FATAL: license expired" or "FATAL: invalid signature"

# Solution: Request new license from sales@netsentinel.io
```

**Problem: No collection cycles in logs**
```bash
# Check if agent is actually running
ps aux | grep netsentinel
# No output = not running

# Check systemd failures
sudo systemctl status netsentinel
sudo journalctl -u netsentinel -n 50

# Common cause: Missing /proc access
ls -la /proc/net/tcp
# If permission denied: Check selinux/apparmor
sudo setenforce 0  # Temporary disable selinux
```

**Problem: Telemetry not reaching server**
```bash
# Check network connectivity
curl -v http://control-plane.example.com:8080/health
# Connection refused = firewall blocking

# Check agent config
grep -A 5 "telemetry:" /etc/netsentinel/agent.yaml
# Verify enabled: true and correct server_url

# Check for telemetry errors
sudo journalctl -u netsentinel | grep "telemetry error"
# Output: "POST snapshot: connection refused" = network issue
```

### Control Plane Issues

**Problem: High database load**
```sql
-- Identify slow queries
SELECT pid, now() - query_start AS duration, query
FROM pg_stat_activity
WHERE state = 'active' AND now() - query_start > interval '1 second'
ORDER BY duration DESC;

-- Kill long-running query
SELECT pg_terminate_backend(pid);
```

**Problem: Disk space exhausted**
```bash
# Check snapshot table size
psql -h localhost -U postgres -d netsentinel -c "SELECT pg_size_pretty(pg_total_relation_size('snapshots'));"

# Drop old partitions
SELECT drop_chunks('snapshots', INTERVAL '30 days');

# Enable compression (TimescaleDB 2.0+)
ALTER TABLE snapshots SET (timescaledb.compress);
SELECT add_compression_policy('snapshots', INTERVAL '7 days');
```

**Problem: Dashboard not loading**
```bash
# Check server is running
curl http://localhost:3000
# Connection refused = Next.js not started

# Check server logs
journalctl -u netsentinel-server -n 50

# Rebuild dashboard
cd dashboard
rm -rf .next
npm run build
```

---

## Next Steps

After deployment:
1. Configure alert destinations (Slack, PagerDuty) in `agent.yaml`
2. Review baseline anomalies (first 24 hours will have false positives)
3. Tune allowlist (`/etc/netsentinel/allowlist.json`) to whitelist legitimate services
4. Set up automated backups (TimescaleDB snapshots)
5. Configure log forwarding to SIEM (Splunk, Datadog)

**Support channels:**
- Documentation: `/reference/docs/`
- Email: support@netsentinel.io
- Slack: https://netsentinel.slack.com
- GitHub Issues: https://github.com/netsentinel/netsentinel/issues

---

**NetSentinel v2.0.0-beta**  
© 2026 NetSentinel Security. All rights reserved.
