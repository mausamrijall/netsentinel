# NetSentinel — Overview & Measured Performance

**Audience**: Security operators, platform engineers, and anyone evaluating NetSentinel before deployment.
**Purpose**: Explain what NetSentinel does, how it stops unauthorized activity, and how fast it actually runs — with benchmark numbers measured on the code in this repository, not marketing estimates.

---

## 1. What NetSentinel Is

NetSentinel is a zero-dependency, host-resident Linux security agent paired with a control plane. It watches two things continuously:

1. **What processes run** (process execution and identity).
2. **What sockets are bound** (TCP, UDP, and Unix domain sockets such as `docker.sock`).

It then correlates that live state against the routes your reverse proxy (Nginx) declares. Any listening socket that is not covered by a declared route, or any process binding sockets outside its allowlist, is a **shadow endpoint** — the kind of thing attackers use to receive traffic that never passes through your front door.

NetSentinel's job is to find those endpoints the moment they appear and either alert or, in enforce mode, stop them.

## 2. The Threat Model (What "Stops Hackers" Means)

NetSentinel is not a firewall and does not scan for vulnerabilities. It defends a specific, high-value attack pattern:

| Threat | How NetSentinel catches it |
|---|---|
| **Shadow API endpoint** — an attacker drops a listener on an undeclared port behind your proxy | Inspector correlates every listening socket against declared Nginx routes; sockets without a matching route are flagged as `unmapped_port` / `shadow_endpoint` |
| **Unauthorized socket execution** — a process binds a socket it has no business owning | The eBPF detector compares every `connect`/`bind`/`listen` against the process allowlist (`sshd`, your app, etc.) and flags the rest as `unauthorized_socket` |
| **Docker socket hijacking** — a compromised container reaches `docker.sock` | Unix socket monitoring detects a non-allowlisted process bound to `docker.sock` and raises `docker_socket_hijack` (CRITICAL) |
| **Rogue IPC endpoint** — malware binds a custom Unix socket | `rogue_unix_socket` anomaly: any Unix socket not on the safe-system list and not allowlisted |
| **Privilege / permission escalation via sockets** | `unix_socket_perm_esc` anomaly when a process gains socket access it should not have |
| **Data exfiltration over a tunnel** — an agent spawning `minerd`-style miners or a random binary phoning home | Every process that opens an outbound connection is checked against the allowlist; unknown binaries (e.g. `/tmp/.x/evil`) are flagged as `unauthorized process` |

Detection is layered: the **eBPF detector** (fast path, event-driven) and the **inspector** (correlation path, snapshot-driven) cross-check each other, and both feed the **audit trail** and optional **remediation**.

## 3. How Detection Actually Works

### 3.1 eBPF detector (fast path)

The detector hooks `connect`, `bind`, and `listen`. Every event is:

1. Checked against a **namespace-aware allowlist** (allowed binaries and their expected socket endpoints). An event whose `(binary, socket)` pair is allowlisted returns in ~120 ns.
2. If not allowlisted, evaluated for anomaly type and severity, and pushed to a deduplicator so the same offender isn't re-reported every second.
3. Emitted into a **ring buffer** that the collector drains with zero allocation on the steady-state path.

Denied paths are fast enough that they do not perturb a busy host even under sustained scanning.

### 3.2 Collector (state path)

Every collection cycle (default 30 s) the collector:

- Parses `/proc/<pid>/stat` for every process.
- Parses `/proc/net/tcp`, `tcp6`, `udp`, `udp6`, and Unix socket tables.
- Computes a SHA-256 hash of the full state (`delta.go`).

If the hash is unchanged since the last cycle, the agent sends a ~100-byte **heartbeat** instead of a ~20 KB **full snapshot**. During stable operation this yields ~99.5% bandwidth reduction (see `reference/docs/NETSENTINEL_WHITEPAPER.md`, Theorem 1), so 100+ agents can report without stampeding the control plane. A mandatory full sync every hour guarantees eventual consistency even if a hash collision were ever exploited.

### 3.3 Inspector (correlation path)

The evaluator (`internal/inspector/evaluator.go`) combines socket snapshots, the process table, the Nginx route map, and the allowlist to produce typed anomalies with severity and confidence. Unix socket anomalies are implemented in `internal/inspector/unix_anomaly.go`; remediation is implemented in `internal/inspector/remediation.go`.

### 3.4 Remediation & safety

Every anomaly is logged and can be acted on. The engine defaults to **DRY_RUN** (simulate, log only) — the only safe default. In **ENFORCE** mode (requires a signed policy) it can:

- `quarantine_port`: drop traffic with iptables rules that carry an expiry,
- `kill_process`: SIGTERM → SIGKILL the offending process.

Safety is structural, not aspirational:

- **PID-1 / systemd guard**: processes marked as system-critical are never killed (`getSystemPIDs`, `SafeGuards` flag).
- **Signed policy required**: ENFORCE cannot be enabled by a local config edit alone.
- **Retry with backoff**: remediation retries respect `MaxRetries`/`BackoffDuration` rather than hammering the host.

### 3.5 Audit trail (tamper-evident)

Every anomaly is recorded by the audit logger. On hosts with a TPM 2.0 the entry is signed with the TPM attestation key (bindings to PCR state). On hosts without a TPM (AWS/GCP/Azure images, Docker, Kubernetes nodes), NetSentinel automatically fails over to a software-HMAC signer (`pkg/tpm/software_fallback.go`) — same audit format, no gap in coverage.

## 4. Measured Performance

All numbers below were produced by running the benchmark suite in this repository (`go test -bench=. -benchmem -count=1`) on a 2-CPU Linux environment. They are indicative of hot-path cost on this repo's code, not vendor claims; reproduce with the same commands on your hardware.

### 4.1 Detection fast path — `pkg/ebpf`

| Benchmark | ns/op | B/op | allocs/op | What it measures |
|---|---|---|---|---|
| AllowlistIsAllowed | 63.8 | 0 | 0 | allowlist membership check |
| DetectProcessAnomaly — allowed (sshd) | 122.9 | 4 | 1 | allowlisted process: denied path is skipped |
| DetectProcessAnomaly — denied (minerd) | 7,262 | 192 | 9 | full anomaly evaluation for a rejected binary |
| DetectConnectionAnomaly | 6,908 | 188 | 9 | suspicious outbound connection |
| DetectListeningAnomaly — denied | 6,934 | 165 | 8 | rejected listener |
| DetectListeningAnomaly — unexpected port (nginx on 9001) | 7,574 | 120 | 6 | listener not matching declared port |
| ProcessEventDispatch | 139.3 | 5 | 1 | dispatch of a single ring-buffer event |
| ResolveNamespace | 21.6 | 0 | 0 | namespace resolution (steady state) |
| IsInSameContainer | 49.1 | 0 | 0 | container-boundary check |
| DeduplicatorCheckAndRecord | 136.0 | 0 | 0 | de-dupe of a repeated offender |

Read: a host can evaluate roughly 130,000+ events/s of **denied** process anomalies and ~8M events/s of allowlisted traffic on one core — detection never becomes the bottleneck during an attack.

### 4.2 State collection — `internal/collector`

| Benchmark | ns/op | B/op | allocs/op | What it measures |
|---|---|---|---|---|
| ParseSocketFile (full `/proc/net/tcp` table) | 41,984 | 71,246 | 55 | parse one socket table file |
| UnixSocketParsing | 61,002 | 66,680 | 16 | parse Unix socket table |
| ParseAddrIPv4 / ParseAddrIPv6 | 640 / 458 | 48 / 51 | 3 | parse a single address entry |
| ParseState | 827 | 616 | 3 | parse a single state row |
| CollectAllProcesses | 6,579,276 (~6.6 ms) | 597,591 | 4,261 | full `/proc` scan of all processes |
| ParseStatFile | 3,331 | 576 | 4 | parse one process stat file |
| ComputeSnapshotHash | 86,249 | 10,584 | 104 | SHA-256 over full socket state |
| TrackSnapshot / EstimateSnapshotSize | 85,261 / 0.4 | 10,633 / 0 | 105 / 0 | delta-engine bookkeeping |
| RingBufferAppend / FetchAll | 71.7 / 842 | 0 / 416 | 0 / 1 | event transport |
| EventEmission / EventReception | 16.1 / 19.0 | 0 | 0 | zero-allocation event path |
| ReporterWithJitter | 5,693 | 336 | 6 | heartbeat/snapshot scheduling with jitter |
| DelayCalculation | 87.7 | 0 | 0 | backoff/jitter math |

Read: a full collection cycle (all processes + all socket tables + hash) completes in the low-millisecond range, well inside the 30 s cycle budget even on busy hosts, and keeps the agent under its ~50 MB memory target.

### 4.3 Audit & attestation — `pkg/tpm`

| Benchmark | ns/op | B/op | allocs/op | What it measures |
|---|---|---|---|---|
| SealAllowlistSoftware | 35,899 | 872 | 11 | seal allowlist with software-fallback key |
| SignWithSoftware | 1,984 | 512 | 6 | HMAC-sign an audit entry (no TPM) |
| VerifySignatureSoftware | 2,054 | 512 | 6 | verify a signed entry |
| ComputeStateHashSoftware | 39,157 | 3,656 | 17 | state hash for attestation |
| AuditLogEventSoftware | 294,897 | 9,550 | 8 | full audit event path: marshal, sign, periodic flush to disk |

Read: the full tamper-evident audit path costs ~0.3 ms per event including its disk flush — it can run on every anomaly without slowing detection.

### 4.4 Report generation — `internal/report`

| Benchmark | ns/op | B/op | allocs/op | What it measures |
|---|---|---|---|---|
| GenerateJSON | 41,931 | 3,812 | 12 | structured JSON report |
| GenerateCSV | 401,544 | 5,625 | 51 | CSV export |
| GeneratePDF | 1,824,676 (~1.8 ms) | 2,501,940 | 849 | PDF rendering |
| NewLiveAuditReport | 19,720 | 10,689 | 62 | assemble a live audit report from snapshot source |

Read: report generation is operator-triggered, not on the detection path; even the heaviest output (PDF) completes in ~2 ms.

### 4.5 How to reproduce

```bash
go test -bench=. -benchmem -count=1 -run='^$' ./pkg/ebpf/ ./internal/collector/ ./pkg/tpm/ ./internal/report/
```

## 5. Where the Numbers Come From (Basis for These Claims)

- **Detection**: `pkg/ebpf/detector_test.go` — benchmarks of the real anomaly engine used at runtime (`detector.go`).
- **Collection**: `internal/collector/socket_test.go` — benchmarks of the real `/proc/net/*` parsers and delta engine (`socket.go`, `delta.go`).
- **Audit**: `pkg/tpm/software_fallback_test.go` and `pkg/tpm/audit_test.go` — benchmarks and regression tests of the audit logger and software fallback.
- **Reports**: `internal/report/generator_test.go` — benchmarks of the real report generators.

## 6. Relationship to Other Docs

- Architecture & math: `reference/docs/NETSENTINEL_WHITEPAPER.md`
- Feature positioning: `reference/docs/PRODUCT-OVERVIEW.md`, `reference/docs/FEATURE-COMPARISON.md`
- Deployment: `reference/docs/DEPLOYMENT-GUIDE.md`
- Quick start: `README.md` / `delivery/test-company/START_GUIDE.md`

---

*Numbers in section 4 were captured on 2026-08-18 with `-count=1` on a 2-CPU instance. They should be treated as indicative of relative hot-path cost, not as an SLA.*
