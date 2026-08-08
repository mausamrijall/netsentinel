# NetSentinel Product Overview

**Enterprise-Grade Linux Security Agent & Control Plane**

NetSentinel is a real-time security monitoring platform that detects unauthorized network activity, shadow APIs, and privilege escalation on Linux systems. Built for security teams managing distributed infrastructure, NetSentinel provides complete visibility into every socket binding, process execution, and network connection across your fleet.

---

## What NetSentinel Does

NetSentinel monitors three attack surfaces that traditional tools miss:

### 1. **Shadow API Detection**
Detects services binding to ports that bypass your reverse proxy or API gateway:
- Microservices starting debug endpoints on alternate ports
- Developers exposing internal APIs directly to the internet
- Containerized services with unmapped ports accessible from the host

**Example**: Your Node.js app runs on port 3000 behind Nginx (port 443). A developer adds a `/debug` endpoint on port 3001 for testing. NetSentinel detects the new binding, flags it as "unmapped port", and alerts your team before it reaches production.

### 2. **Process & Privilege Monitoring**
Tracks every process execution with full ancestry chains:
- Which user spawned which process
- Command-line arguments and environment variables
- Privilege escalation attempts (non-root → root transitions)
- Unauthorized binary execution

**Example**: A compromised service account attempts `sudo bash` to escalate privileges. NetSentinel captures the attempt, logs the full command chain, and triggers an alert to your SIEM.

### 3. **Socket-Level Network Analysis**
Real-time visibility into all TCP/UDP/Unix socket activity:
- Which process owns which connection
- Inbound vs outbound traffic patterns
- High-risk port bindings (Redis 6379, MongoDB 27017, etc.)
- Docker socket access (`/var/run/docker.sock`)

---

## How It Works

```
┌─────────────────────────────────────────────────────────────────┐
│                         Agent (per host)                        │
│  • Reads /proc/net/tcp, /proc/<pid>/cmdline, /proc/<pid>/status│
│  • eBPF probes for process exec, socket bind, privilege changes │
│  • TPM-signed audit logs (tamper-proof)                         │
│  • Sends snapshot every 30s to Control Plane                    │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ gRPC/HTTP (encrypted)
                 ▼
┌─────────────────────────────────────────────────────────────────┐
│                      Control Plane (server)                     │
│  • TimescaleDB for time-series socket snapshots                 │
│  • Anomaly detection engine (delta analysis)                    │
│  • Alert dispatch to Slack, Datadog, Splunk                     │
│  • REST API + WebSocket for real-time dashboard                 │
└────────────────┬────────────────────────────────────────────────┘
                 │
                 │ WebSocket
                 ▼
┌─────────────────────────────────────────────────────────────────┐
│                    Dashboard (Next.js/React)                    │
│  • Live topology map (all agents + connections)                 │
│  • Anomaly timeline with drill-down                             │
│  • Alert center with remediation workflows                      │
│  • Export: CSV, JSON, PDF reports                               │
└─────────────────────────────────────────────────────────────────┘
```

---

## Key Features

### Security & Compliance
- **Ed25519 cryptographic licensing** — each agent verifies its license signature on startup
- **TPM-backed audit logs** — immutable logs signed by Trusted Platform Module (or HMAC fallback)
- **Formal safety invariants** — 5 mathematically-proven properties checked at runtime
- **Code obfuscation** — binaries stripped, hardened, and obfuscated (garble)
- **Zero-trust by default** — no plaintext secrets, no hardcoded keys, all communication encrypted

### Deployment
- **Single static binary** — no dependencies, works on any modern Linux (kernel 3.10+)
- **Systemd integration** — hardened unit file with `ProtectSystem=strict`, `ReadWritePaths` isolation
- **Multi-architecture** — amd64 and arm64 builds included in deployment packages
- **Automated installer** — `sudo ./start.sh --install` handles systemd, firewall, config, and verification
- **Air-gapped support** — offline license verification, no phone-home required

### Observability
- **Real-time dashboard** — live updates via WebSocket, no refresh needed
- **Historical analysis** — TimescaleDB stores snapshots for 90 days (configurable retention)
- **SIEM integration** — JSON/CEF/Syslog export to Splunk, Datadog, Elastic
- **Alerting** — Slack, email, webhook, PagerDuty integration
- **Reporting** — Scheduled PDF/CSV reports for compliance audits

### Performance
- **<15MB memory per agent** — lightweight footprint suitable for containers
- **<1% CPU overhead** — collection cycle runs every 30s (configurable)
- **Delta-only reporting** — only state changes transmitted, reducing bandwidth by 95%
- **Buffered submission** — agents queue snapshots locally during network outages

---

## Use Cases

### 1. **DevSecOps Teams**
Detect shadow APIs and debug endpoints before they reach production:
- Developer spins up Flask debug server on port 5000 alongside production app
- NetSentinel flags "unmapped port 5000" within 30 seconds
- Alert routed to #security-alerts Slack channel

### 2. **Compliance & Audit**
Prove which services ran on which ports at which times:
- Export full socket history for last 90 days as CSV
- Filter by port, process name, or time range
- Generate PDF compliance report for SOC 2 / ISO 27001 audit

### 3. **Incident Response**
Reconstruct attack timeline from agent logs:
- Attacker gains shell access, runs `/tmp/payload.sh`
- NetSentinel logs: process exec, parent PID, command args, timestamp
- IR team replays attack sequence from tamper-proof TPM-signed audit trail

### 4. **Container Security**
Monitor Docker socket access and container escapes:
- Process inside container binds to host port (port forwarding)
- Process accesses `/var/run/docker.sock` (container breakout vector)
- NetSentinel alerts on Docker socket access by non-root process

---

## Deployment Models

### **Option A: Centralized Control Plane**
- 1 server running Control Plane (TimescaleDB + API + Dashboard)
- N agents reporting to server (1 agent per monitored host)
- Best for: 10-1000 hosts, centralized logging, SOC teams

### **Option B: Federated (Multi-Region)**
- 1 Control Plane per region (US-East, EU-West, APAC)
- Agents report to nearest region
- Cross-region federation for global view
- Best for: 1000+ hosts, latency-sensitive environments

### **Option C: Air-Gapped (Offline)**
- Control Plane deployed on isolated network segment
- Agents submit snapshots via one-way data diode
- License verification works offline (Ed25519 signature check)
- Best for: classified environments, financial institutions

---

## Licensing

NetSentinel uses **node-based licensing** with cryptographic signature verification:

| License Type | Max Nodes | Duration | Support | Price |
|---|---|---|---|---|
| **Trial** | 10 | 30 days | Community | Free |
| **Monthly** | 50-500 | 30 days | Email | $5/node/month |
| **Annual** | 50-5000 | 365 days | Email + Slack | $50/node/year |
| **Enterprise** | Unlimited | Custom | Dedicated TAM | Contact sales |

**License Features:**
- Ed25519 digital signatures prevent forgery
- Embedded in agent binary at build time (no separate key file)
- Expiration enforced at agent startup (agent refuses to run with expired license)
- Company-specific: each license file includes `company_id`, `max_nodes`, `expires_at`

---

## Getting Started

### 1. Request Trial License
Contact: sales@netsentinel.io  
Provide: Company name, number of nodes, duration  
Receive: Deployment package with license baked in

### 2. Deploy Agent
```bash
# Extract package
tar -xzf netsentinel-deployment-v2.0.0-beta.tar.gz
cd netsentinel-deployment-v2.0.0-beta

# Verify checksums
sha256sum -c CHECKSUMS.txt

# Install (creates systemd service, opens firewall ports, writes config)
sudo ./start.sh --install

# Check status
sudo systemctl status netsentinel
```

### 3. Access Dashboard
Navigate to: `http://<agent-host>:3000`  
Default auth: disabled (enable in `/etc/netsentinel/agent.yaml`)

### 4. Configure Alerts
Edit `/etc/netsentinel/agent.yaml`:
```yaml
alerts:
  slack_webhook: https://hooks.slack.com/services/YOUR/WEBHOOK
  email: security@yourcompany.com
```

Restart agent: `sudo systemctl restart netsentinel`

---

## Support & Resources

- **Documentation**: [reference/docs/](../docs/)
- **API Reference**: [reference/docs/API_GUIDE.md](../docs/API_GUIDE.md)
- **Dashboard Guide**: [reference/docs/DASHBOARD_GUIDE.md](../docs/DASHBOARD_GUIDE.md)
- **Admin Operations**: [reference/licensing/ADMIN_GUIDE.md](../licensing/ADMIN_GUIDE.md)
- **GitHub Issues**: https://github.com/netsentinel/netsentinel/issues
- **Email Support**: support@netsentinel.io
- **Slack Community**: https://netsentinel.slack.com

---

## System Requirements

### Agent (per monitored host)
- **OS**: Linux kernel 3.10+ (Ubuntu 18.04+, Debian 10+, RHEL 7+, CentOS 7+)
- **CPU**: 1 core (recommended 2+ for heavy workloads)
- **Memory**: 50MB RSS (up to 100MB with large process tables)
- **Disk**: 10MB binary + 50MB logs (rotated daily)
- **Privileges**: Must run as root (requires access to `/proc`, `/sys`, eBPF)

### Control Plane (server)
- **OS**: Linux kernel 4.9+ (Ubuntu 20.04+, Debian 11+)
- **CPU**: 4 cores (8+ recommended for 500+ agents)
- **Memory**: 4GB (8GB+ recommended)
- **Disk**: 50GB+ for TimescaleDB (10MB per agent per day, 90-day retention)
- **Network**: Inbound TCP 8080 (API), 3000 (dashboard)

### Dashboard
- **Browser**: Chrome 90+, Firefox 88+, Safari 14+, Edge 90+
- **Resolution**: 1280x720 minimum (1920x1080 recommended)
- **JavaScript**: Required (no fallback)

---

## Frequently Asked Questions

**Q: Does NetSentinel require kernel modules?**  
A: No. NetSentinel uses eBPF (BPF Type Format) which requires no kernel module compilation. It works on any kernel 4.18+ with BTF enabled. For older kernels (3.10-4.17), NetSentinel falls back to `/proc` parsing only (no eBPF).

**Q: Can I run NetSentinel in Docker?**  
A: Yes, but the container must run with `--privileged` and `--pid=host` to access `/proc` on the host. We recommend deploying the agent directly on the host OS for best security posture.

**Q: How much bandwidth does an agent consume?**  
A: <1KB/s on average with delta-only reporting. Full snapshot is ~20KB every 30s, but unchanged states send only a 100-byte heartbeat. Over a 24-hour period with typical churn, expect ~50MB/day per agent.

**Q: Can I customize the anomaly detection rules?**  
A: Yes. Edit `/etc/netsentinel/agent.yaml` → `detection` section. You can:
- Add ports to the "high-risk" list (triggers immediate alert)
- Whitelist specific processes or users
- Adjust sensitivity thresholds for delta analysis
- Disable specific detection types (e.g., Docker socket monitoring)

**Q: What happens if the Control Plane goes offline?**  
A: Agents buffer snapshots locally (up to 100 snapshots = ~2MB) and retry with exponential backoff. When the server returns, buffered snapshots are submitted in order. No data loss unless the agent restarts before the buffer is drained.

**Q: Does NetSentinel support Windows or macOS?**  
A: Not yet. Linux-only in v2.0.0-beta. Windows and macOS support planned for v2.2 (Q4 2026).

**Q: Can I integrate with my existing SIEM?**  
A: Yes. NetSentinel supports:
- **Syslog** (RFC 5424) → Splunk, Elastic
- **JSON webhook** → Datadog, Sumo Logic
- **CEF format** → ArcSight, QRadar
- **CSV/JSON export** → manual import to any tool

Configure in `agent.yaml` → `export` section.

---

**NetSentinel v2.0.0-beta** — Released 2026-08-08  
© 2026 NetSentinel Security. All rights reserved.
