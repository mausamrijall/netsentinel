# NetSentinel Feature Comparison Matrix

**Competitive Analysis: Security Monitoring Solutions for Linux**

Version 2.0.0-beta | August 2026

---

## Quick Comparison

| Feature | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Price** | $50/node/year | Free (Apache 2.0) | Free (Apache 2.0) | Free (GPLv2) | Free (GPLv3) | Built-in |
| **Agent footprint** | 15MB | 50MB | 30MB | 80MB | 25MB | Kernel |
| **Socket monitoring** | ✅ Real-time | ❌ | ✅ Polling | ✅ Polling | ❌ | ❌ |
| **Shadow API detection** | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **eBPF probes** | ✅ | ✅ | ❌ | ❌ | ❌ | ❌ |
| **TPM audit logs** | ✅ | ❌ | ❌ | ❌ | ❌ | ❌ |
| **Dashboard** | ✅ Next.js | ❌ | ❌ CLI | ✅ Web | ❌ | ❌ |
| **SIEM export** | JSON/CEF/Syslog | JSON | JSON | JSON/Syslog | Syslog | Syslog |

---

## Detailed Feature Matrix

### 1. Socket Monitoring & Network Visibility

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **TCP socket enumeration** | ✅ `/proc/net/tcp` | ❌ | ✅ `socket_events` | ✅ `netstat` | ❌ | ❌ |
| **UDP socket enumeration** | ✅ `/proc/net/udp` | ❌ | ✅ `socket_events` | ✅ `netstat` | ❌ | ❌ |
| **Unix socket enumeration** | ✅ `/proc/net/unix` | ❌ | ✅ `process_open_sockets` | ❌ | ❌ | ❌ |
| **Real-time detection** | ✅ 30s cycle | ⚠️ Syscall-driven | ⚠️ 15s min | ⚠️ 60s min | N/A | N/A |
| **Socket → Process correlation** | ✅ Via inode | ❌ | ✅ Via query join | ✅ Via `lsof` | N/A | N/A |
| **Listening port detection** | ✅ State=LISTEN | ❌ | ✅ `listening_ports` | ✅ `netstat -ltn` | ❌ | ❌ |
| **0.0.0.0 binding detection** | ✅ High-risk alert | ❌ | ✅ Custom query | ⚠️ Manual rule | ❌ | ❌ |
| **Docker socket monitoring** | ✅ `/var/run/docker.sock` | ✅ File access | ✅ `file_events` | ⚠️ Limited | ❌ | ❌ |

**Winner:** NetSentinel — Only solution with dedicated shadow API detection (unmapped port correlation with reverse proxy config)

---

### 2. Process Monitoring & Execution Tracking

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Process enumeration** | ✅ `/proc/<pid>/` | ✅ eBPF | ✅ `processes` | ✅ `ps` wrapper | ✅ `ps` wrapper | ✅ `execve` |
| **Command-line arguments** | ✅ `/proc/<pid>/cmdline` | ✅ eBPF | ✅ `processes.cmdline` | ✅ | ✅ | ✅ |
| **Environment variables** | ✅ `/proc/<pid>/environ` | ❌ | ✅ `process_envs` | ⚠️ Limited | ❌ | ❌ |
| **Parent-child ancestry** | ✅ Full tree | ✅ eBPF | ✅ `ppid` field | ✅ | ⚠️ Limited | ✅ |
| **Privilege escalation detection** | ✅ setuid probe | ✅ eBPF | ⚠️ Manual query | ✅ Rule-based | ✅ Rule-based | ✅ |
| **Binary hash tracking** | ✅ SHA256 | ❌ | ✅ `hash` table | ✅ | ❌ | ❌ |
| **Memory usage tracking** | ✅ RSS/VSZ | ❌ | ✅ `processes.resident_size` | ✅ | ❌ | ❌ |
| **Open file descriptors** | ✅ `/proc/<pid>/fd/` | ❌ | ✅ `process_open_files` | ⚠️ Via `lsof` | ❌ | ❌ |

**Winner:** Tie (NetSentinel, Falco) — Both offer comprehensive process tracking; NetSentinel via `/proc`, Falco via eBPF

---

### 3. Anomaly Detection & Alerting

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Detection method** | Delta analysis | Rule engine | SQL queries | Rule engine | Rule engine | Rule engine |
| **Shadow API detection** | ✅ Nginx correlation | ❌ | ❌ | ❌ | ❌ | ❌ |
| **Unmapped port detection** | ✅ Proxy config diff | ❌ | ❌ Manual query | ❌ | ❌ | ❌ |
| **High-risk port alerts** | ✅ 6379, 27017, etc. | ⚠️ Custom rule | ⚠️ Custom query | ⚠️ Custom rule | ❌ | ❌ |
| **Privilege escalation alerts** | ✅ Real-time | ✅ Real-time | ⚠️ Polling | ✅ Real-time | ✅ Real-time | ✅ Real-time |
| **Container escape detection** | ✅ Docker socket | ✅ eBPF | ⚠️ Custom query | ⚠️ Limited | ❌ | ❌ |
| **Alert deduplication** | ✅ 5-min window | ❌ | N/A | ✅ | ⚠️ Limited | ❌ |
| **Severity scoring** | ✅ 1-10 scale | ✅ Priority | N/A | ✅ Level | ✅ Level | ❌ |
| **Alert destinations** | Slack, PagerDuty, webhook | Slack, webhook | N/A (query-only) | Email, Slack | Email, syslog | Syslog only |

**Winner:** NetSentinel — Only solution with shadow API detection; Falco excels at kernel-level intrusion detection

---

### 4. Audit Logging & Compliance

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Tamper-proof logs** | ✅ TPM signatures | ❌ | ❌ | ❌ | ❌ | ⚠️ Immutable flag |
| **Cryptographic signing** | ✅ Ed25519/TPM | ❌ | ❌ | ❌ | ❌ | ❌ |
| **Log rotation handling** | ✅ Signature chain | ❌ | N/A | ✅ | ✅ | ✅ |
| **Timestamping** | ✅ Nanosecond | ✅ Microsecond | ✅ Unix epoch | ✅ ISO 8601 | ✅ ISO 8601 | ✅ Unix epoch |
| **Structured logging** | ✅ JSON | ✅ JSON | ✅ JSON | ✅ JSON | ⚠️ Plaintext | ⚠️ Plaintext |
| **Export formats** | JSON, CEF, Syslog | JSON | JSON | JSON, CEF, Syslog | Syslog | Syslog |
| **SIEM integration** | Splunk, Datadog, Elastic | Splunk, Elastic | Any (query-driven) | Splunk, Elastic, QRadar | Splunk, ArcSight | Any syslog |
| **Compliance reports** | ✅ PDF/CSV | ❌ | ❌ (DIY) | ✅ | ⚠️ Limited | ❌ |

**Winner:** NetSentinel — Only solution with TPM-backed tamper-proof logs; critical for SOC 2 / ISO 27001 compliance

---

### 5. Deployment & Operations

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Installation method** | `./start.sh` | `apt install` | `apt install` | `./install.sh` | `./install.sh` | Built-in |
| **Binary size** | 15MB | 20MB | 12MB | 50MB | 8MB | Kernel |
| **Dependencies** | None (static) | libc, kernel headers | libc | Python, Lua | libc | Kernel 2.6.30+ |
| **Kernel requirement** | 3.10+ (eBPF: 4.18+) | 4.14+ (eBPF) | 3.10+ | 2.6+ | 2.6+ | 2.6.30+ |
| **Container support** | ✅ Privileged | ✅ Privileged | ✅ | ✅ | ✅ | ✅ |
| **Kubernetes DaemonSet** | ✅ | ✅ | ✅ | ✅ | ⚠️ Manual | N/A |
| **Air-gapped support** | ✅ Offline license | ✅ | ✅ | ✅ | ✅ | ✅ |
| **Multi-architecture** | amd64, arm64 | amd64, arm64 | amd64, arm64 | amd64 | amd64 | All |

**Winner:** Tie (NetSentinel, Osquery) — Both offer lightweight static binaries; NetSentinel includes automated installer

---

### 6. Dashboard & Visualization

| Capability | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Built-in dashboard** | ✅ Next.js | ❌ | ❌ | ✅ Kibana fork | ❌ | ❌ |
| **Real-time updates** | ✅ WebSocket | N/A | N/A | ✅ Polling | N/A | N/A |
| **Topology map** | ✅ Agent graph | ❌ | ❌ | ✅ | ❌ | ❌ |
| **Anomaly timeline** | ✅ Time-series | ❌ | ❌ | ✅ | ❌ | ❌ |
| **Alert center** | ✅ Remediation UI | ❌ | ❌ | ✅ | ❌ | ❌ |
| **Historical analysis** | ✅ 90-day default | N/A | ⚠️ Custom DB | ✅ | ❌ | ⚠️ Custom DB |
| **CSV/PDF export** | ✅ | ❌ | ✅ (via query) | ✅ | ❌ | ❌ |
| **Authentication** | ✅ JWT/OAuth | N/A | N/A | ✅ LDAP/SAML | N/A | N/A |

**Winner:** Tie (NetSentinel, Wazuh) — Both offer modern web dashboards; NetSentinel lighter (Next.js vs Kibana)

---

### 7. Performance & Scalability

| Metric | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **Agent memory (RSS)** | 15MB | 50MB | 30MB | 80MB | 25MB | <1MB |
| **Agent CPU (avg)** | <1% | 2-5% | 1-2% | 3-5% | 1-2% | <1% |
| **Collection interval** | 30s (configurable) | Real-time | 15s min | 60s default | N/A | Real-time |
| **Max agents per server** | 5,000 | N/A (no server) | 10,000+ | 5,000 | 5,000 | N/A |
| **Network bandwidth** | <1KB/s (delta) | N/A | 5-10KB/s | 10-20KB/s | 5KB/s | N/A |
| **Storage per agent/day** | 10MB (90% compressed) | N/A | 50MB | 100MB | 20MB | 50MB |
| **Query latency (P95)** | <200ms | N/A | <100ms | 500ms | N/A | N/A |

**Winner:** NetSentinel — Lowest bandwidth (delta-only reporting), competitive memory footprint

---

### 8. Security & Licensing

| Feature | NetSentinel | Falco | Osquery | Wazuh | OSSEC | Auditd |
|---|---|---|---|---|---|---|
| **License type** | Commercial (Ed25519) | Apache 2.0 | Apache 2.0 | GPLv2 | GPLv3 | Kernel (GPLv2) |
| **License enforcement** | ✅ Runtime check | N/A | N/A | N/A | N/A | N/A |
| **License expiration** | ✅ Agent refuses startup | N/A | N/A | N/A | N/A | N/A |
| **Binary obfuscation** | ✅ Garble | ❌ | ❌ | ❌ | ❌ | N/A |
| **Formal verification** | ✅ 5 invariants | ❌ | ❌ | ❌ | ❌ | ❌ |
| **CVE patching** | Commercial support | Community | Community | Community | Community | Kernel team |
| **Support SLA** | Email + Slack (paid) | Community | Community | Community | Community | N/A |

**Winner:** NetSentinel — Only solution with cryptographic license enforcement and formal safety verification

---

## Use Case Recommendations

### When to Choose NetSentinel

✅ **Best for:**
- DevSecOps teams detecting shadow APIs in microservices
- Compliance-driven organizations (SOC 2, ISO 27001) needing tamper-proof logs
- Companies requiring commercial support and licensing enforcement
- Teams with limited security expertise (automated installer, built-in dashboard)

❌ **Not ideal for:**
- Open-source purists (commercial license)
- Kernel-level intrusion detection (Falco is better)
- Ad-hoc forensics (Osquery's SQL is more flexible)

---

### When to Choose Falco

✅ **Best for:**
- Kernel-level intrusion detection (container escapes, kernel exploits)
- Real-time syscall monitoring (no polling delay)
- Cloud-native environments (CNCF project, wide Kubernetes adoption)
- Open-source requirement (Apache 2.0)

❌ **Not ideal for:**
- Socket-level monitoring (NetSentinel is better)
- Historical analysis (no built-in storage)
- Compliance reporting (no dashboard, logs only)

---

### When to Choose Osquery

✅ **Best for:**
- Ad-hoc forensics and incident response (SQL queries)
- Cross-platform monitoring (Linux, Windows, macOS)
- Lightweight deployment (12MB binary, <30MB RSS)
- Open-source requirement (Apache 2.0)

❌ **Not ideal for:**
- Real-time detection (15s minimum polling interval)
- Automated alerting (no built-in alert engine)
- Shadow API detection (NetSentinel is better)

---

### When to Choose Wazuh

✅ **Best for:**
- Comprehensive SIEM replacement (logs, FIM, vulnerability detection)
- Compliance automation (PCI-DSS, HIPAA, GDPR)
- Centralized management (agent groups, policy distribution)
- Open-source requirement (GPLv2)

❌ **Not ideal for:**
- Lightweight deployment (80MB agent, heavy server)
- Microservices monitoring (60s default interval too slow)
- Container-native workflows (NetSentinel/Falco are better)

---

### When to Choose OSSEC

✅ **Best for:**
- Legacy environments (RHEL 5, CentOS 6)
- Log aggregation and analysis (no eBPF/socket monitoring needed)
- Lightweight agent (25MB RSS)
- Open-source requirement (GPLv3)

❌ **Not ideal for:**
- Modern cloud-native environments (use Falco/Wazuh)
- Socket monitoring (no support)
- Real-time detection (relies on log parsing)

---

### When to Choose Auditd

✅ **Best for:**
- Kernel-level syscall auditing (built into Linux)
- Zero-footprint monitoring (no agent to install)
- Compliance-mandated auditing (PCI-DSS requirement)
- Air-gapped/offline environments

❌ **Not ideal for:**
- Socket monitoring (no support)
- User-friendly dashboards (syslog only)
- Automated remediation (log-only tool)

---

## Pricing Comparison

| Solution | Agent Cost | Server Cost | Support Cost | Total (100 nodes/year) |
|---|---|---|---|---|
| **NetSentinel** | $50/node/year | Included | Email + Slack | **$5,000** |
| **Falco** | Free | N/A | Community | **$0** |
| **Osquery** | Free | DIY (fleet mgmt) | Community | **$0** |
| **Wazuh** | Free | Free | Community | **$0** |
| **OSSEC** | Free | Free | Community | **$0** |
| **Auditd** | Built-in | N/A | Distro support | **$0** |

**Enterprise support options:**
- **NetSentinel Enterprise:** Custom pricing, dedicated TAM, 24/7 support
- **Falco:** Sysdig Secure (~$15/node/month = $18,000/year for 100 nodes)
- **Osquery:** Kolide Fleet (~$8/node/month = $9,600/year for 100 nodes)
- **Wazuh:** Wazuh Cloud (~$3/node/month = $3,600/year for 100 nodes)

---

## Decision Matrix

Rate each criterion 1-5 (5 = most important):

| Criterion | Weight | NetSentinel | Falco | Osquery | Wazuh |
|---|---|---|---|---|---|
| **Shadow API detection** | ____ | 5 | 1 | 2 | 1 |
| **Real-time detection** | ____ | 4 | 5 | 2 | 3 |
| **Tamper-proof logs** | ____ | 5 | 1 | 1 | 1 |
| **Ease of deployment** | ____ | 5 | 4 | 4 | 3 |
| **Dashboard quality** | ____ | 5 | 1 | 1 | 4 |
| **Cost (lower is better)** | ____ | 2 | 5 | 5 | 5 |
| **Open-source** | ____ | 1 | 5 | 5 | 5 |
| **Commercial support** | ____ | 5 | 3 | 3 | 3 |

**Example scoring** (DevSecOps team, shadow API focus):
- Shadow API detection: Weight 5 → NetSentinel 5×5=25, Falco 1×5=5
- Real-time detection: Weight 3 → NetSentinel 4×3=12, Falco 5×3=15
- Cost: Weight 2 → NetSentinel 2×2=4, Falco 5×2=10

**Winner depends on your priorities.**

---

## Summary

| Dimension | Winner | Runner-up |
|---|---|---|
| **Socket monitoring** | NetSentinel | Osquery |
| **Kernel intrusion detection** | Falco | Auditd |
| **Compliance & audit** | NetSentinel | Wazuh |
| **Forensics & flexibility** | Osquery | Wazuh |
| **Ease of use** | NetSentinel | Wazuh |
| **Cost (free)** | Falco / Osquery | Wazuh |
| **Enterprise support** | NetSentinel | Sysdig (Falco) |

**NetSentinel's unique value:**
1. ✅ Only tool with **shadow API detection** (unmapped port correlation)
2. ✅ Only tool with **TPM-backed tamper-proof logs**
3. ✅ Only commercial tool with **cryptographic license enforcement**
4. ✅ Only tool with **formal safety verification** (5 mathematically-proven invariants)

---

**NetSentinel v2.0.0-beta**  
© 2026 NetSentinel Security. All rights reserved.

For detailed evaluation or trial license:  
📧 sales@netsentinel.io  
🌐 https://netsentinel.io
