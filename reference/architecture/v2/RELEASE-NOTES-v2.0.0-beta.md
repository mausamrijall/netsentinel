# NetSentinel v2.0.0-beta — Release Notes

**Tag:** `v2.0.0-beta` · **Commit:** `a2ec56d` · **Previous release:** `v1.0.0-production` (`395e8af`)
**Scope:** 131 files changed, ~36,500 insertions, ~900 deletions

---

## What this release actually is

`v1.0.0-production` did not compile. Module resolution was broken, `go.sum` was
missing, and three packages (`pkg/ebpf`, `pkg/tpm`, `internal/telemetry`) failed
against the APIs they imported. Because `internal/telemetry` did not build, its
test suite had never run once.

**v2.0.0-beta is the first tag where `go build ./...` and `go test ./...` both
exit 0**, and the first where the deployment path works end to end. Most of the
work below is not new features — it is making the already-written v2 code
compile, then fixing the real defects that surfaced once tests could run.

Read the "Known limitations" section before deploying. Several subsystems are
present and tested but not yet wired into the running agent.

---

## New in v2: the three security tiers

These packages are new since v1 and are documented in detail in the design specs
alongside this file. They build and pass tests. **None of them is imported by
the agent or server yet** — see Known limitations.

### eBPF kernel probes (`pkg/ebpf`)

Ring-0 detection at the syscall boundary, so process hiding via `/proc` hooking
does not evade it. Adds C probes for `execve`, `connect` and `listen`, a
ring-buffer event consumer, capability negotiation, event deduplication and
namespace resolution for container attribution.

See `01-EBPF-KERNEL-PROBES.md`.

### TPM 2.0 hardware trust (`pkg/tpm`)

Seals the allowlist against TPM PCR state so that even root cannot silently
alter it. Includes sealed-blob storage, an append-only audit log, a signed
heartbeat, and a software fallback for hosts with no TPM.

See `02-TPM-HARDWARE-TRUST.md`.

### Formal safety invariants (`pkg/formal`)

Machine-checked invariants over remediation actions, so a policy cannot be
constructed that kills PID 1 or quarantines a port the allowlist protects.

See `03-FORMAL-VERIFICATION.md`.

---

## Security fixes

Each of these was a live defect in code that shipped under `v1.0.0-production`.

### Forgeable agent tokens (`ca34c6a`)

`AuthManager` derived tokens as `fmt.Sprintf("token_%d_%s", time.Now().Unix(), agentID)`.
Anyone who knew an agent ID could forge a valid token for it. Worse, two
refreshes within the same second produced an identical string, so rotation
overwrote the prior entry instead of replacing it.

Tokens now come from `crypto/rand`. Tests assert that a token embeds neither the
agent ID nor a timestamp, and that a same-second refresh actually rotates.

### Path traversal in export download (`893a1cd`)

`handleDownloadExport` passed the `format` and `id` query parameters straight
into `filepath.Join`, which resolves `..`. A request for
`?format=/../../../../etc/passwd` served that file's real contents over the API.

`format` is now checked against the mime-type allowlist it already needed, and
`id` must equal its own `filepath.Base` with no path separators. The regression
test prints the response body, so a reintroduced traversal fails loudly.

### Data race in token validation (`ca34c6a`)

`ValidateToken` mutated `info.LastUsed` while holding only a read lock, racing on
concurrent validation of the same token. Now takes a write lock; the fix is
covered by a `-race` test.

### API key leaked through snapshot responses (`e39b3fe`)

Both snapshot endpoints serialized `db.SnapshotRecord` directly to the wire. It
carries no JSON tags — so responses were PascalCase — and its joined
`AgentNode` would have exposed that agent's `APIKey` to any snapshot reader.
Added an explicit `SnapshotResponse` DTO.

---

## Correctness fixes

### Empty CSV exports (`893a1cd`)

`SnapshotRecord.ExportAsCSV` (in `internal/db/schema.go`) used `defer w.Flush()`
and then returned `buf.String()`. Deferred calls run *after* the return
expression is evaluated, so the `csv.Writer` buffer was still unflushed when the
string was read — every CSV export came back empty.

This is the true root cause of what the plan file recorded as "missing endpoint."
The endpoint existed all along.

### Non-deterministic state hash broke delta reporting (`e3bb52d`)

`delta.go` and `delta_optimized.go` hashed a PID map without sorting its keys.
Go randomizes map iteration order, so an unchanged host produced a different
SHA-256 on every cycle. Every heartbeat was therefore misclassified as a state
change, defeating the bandwidth reduction the delta engine exists to provide.
Keys are now sorted before hashing.

### Mock symbolic execution replaced with real tests (`e3bb52d`)

`pkg/formal/symbolic_execution.go` (415 lines) asserted properties against a
mock engine, so it proved nothing about the real code. Deleted and replaced with
integration tests against the actual `inspector.RemediationEngine`, plus edge
cases for nil anomalies, zero PIDs and unknown process types.

### Server lifecycle and shutdown (`c9e3443`)

`cmd/server` hand-rolled its startup instead of using the mgo lifecycle, and its
HTTP server never shut down cleanly. Rewired onto the real lifecycle; `main.go`
went from 218 lines to 126.

### Blocking anomaly broadcast (`ca34c6a`)

`BroadcastAnomaly` became reachable from the ingestion path for the first time
once telemetry compiled. A full channel buffer on a gateway that was never
started would have stalled snapshot processing permanently. Now a non-blocking
send.

### Report generation (`da50648`)

`internal/report` called `gofpdf` with wrong signatures. Corrected, and given
rendering tests that assert real PDF output rather than absence of error.

---

## Dashboard

The dashboard was written against a different API contract than the gateway
serves. Every panel was broken in a different way.

### Every request 404'd (`11a1d63`)

`next.config.js` declared `NEXT_PUBLIC_API_URL` in an `env` block defaulting to
`.../api/v1`. That block takes priority over `.env.local`, so each component's
`/api/v1/...` path became `/api/v1/api/v1/...`. The same override silently
reverted `start.sh`'s host-IP detection back to localhost.

### Response envelope not unwrapped (`11a1d63`)

With URLs fixed the requests landed, exposing the next layer: `useAPI` stored
the raw `{success, data}` envelope while every caller types the result as the
payload. `NodeOverview` called `.reduce` on an object and took the whole page
down with a client-side exception. The hook now unwraps.

### Infinite recursion in useAPI (`94df447`)

The fetch callback was named `fetch`, shadowing the global inside its own body
and recursing until the stack overflowed.

### Panels realigned to real routes and payloads (`e39b3fe`, `e48d5a2`)

- **NodeOverview** fetched `/api/v1/agents`, which does not exist — the gateway
  serves `/nodes`. It also read camelCase fields and an `online`/`offline` status
  vocabulary, where `HostInfo` is snake_case and the heartbeat monitor writes
  `active`/`inactive`/`critical`. Its `reduce` seeded from the previous stats, so
  every refresh re-added every agent.
- **ProcessTopology** asked `/snapshots/current` for a process table. That route
  takes a `host_id` and returns snapshot records, and the per-process detail it
  wanted (cpu, threads, `isAnomalous`) exists nowhere in the Go model. Rather
  than mock a process table, it now shows the snapshot summary the backend can
  actually produce.
- **AnomalyTimeline** used camelCase keys, a nested process object, a
  `description` field the API never sends, and `timestamp` instead of
  `first_seen` — which is why every entry rendered "Invalid Date".

### Severity casing is mixed backend-side (`e48d5a2`)

Worth calling out because it is not a naming slip. The anomaly detector writes
lowercase (`"critical"`) but the dead-man's switch writes `"CRITICAL"`. Any
fixed-case comparison silently drops one population. Both the filter and the
color lookup now normalize case.

### PDF export made reachable (`3fbf6de`, `94df447`)

`jspdf` and `html2canvas` were declared in `package.json` but never installed, so
`pdf-generator.ts` could not resolve either import and the build failed.
Installing them surfaced a type error the missing modules had masked
(`setProperties` takes keywords as a comma-separated string, not an array).
`html2canvas` was then dropped — nothing in the module captures a DOM element.

The module also had no caller, so the export path was unreachable regardless of
correctness. Added a button that fetches nodes, anomalies and per-host
snapshots, maps the envelope and snake_case fields onto what `generatePDF`
expects, and surfaces failures instead of swallowing them.

---

## Deployment (`start.sh`)

### Systemd unit could not find the binary (`72589f8`)

`ExecStart` is now interpolated from the same `AGENT_DEST` variable the install
copies to, so the unit and the binary location cannot drift apart. This is the
`203/EXEC` failure.

`Restart=on-failure` became `Restart=always` — a security agent exiting cleanly
is still a monitoring gap — bounded by `StartLimitBurst` so a misconfigured
agent surfaces as `failed` rather than looping forever. Added an optional
`EnvironmentFile`, `ReadWritePaths` for the log directory (`ProtectSystem=strict`
makes `/var` read-only), and `RestrictAddressFamilies`, which is safe because the
collector only reads `/proc` and opens no netlink sockets.

Install now runs the binary with `-version` before declaring success, so an
architecture mismatch reports itself instead of surfacing as a bare `203/EXEC`.

> `StartLimitIntervalSec` and `StartLimitBurst` belong in `[Unit]`. Under
> `[Service]` systemd **silently ignores them**, which `systemd-analyze verify`
> caught during development — the crash-loop guard would have been inert.

### gRPC port was never opened (`72589f8`)

Firewall provisioning covered 8080 and 3000 but not gRPC 50051. Agents submit
telemetry over gRPC, so leaving it closed made remote agents look silent and
tripped the dead-man's switch. The `iptables` path now tests with `-C` before
`-I`, since plain `-A` stacked a duplicate ACCEPT on every re-run, and warns when
nothing will persist the rules across a reboot.

### Dashboard menu option was dead on arrival (`72589f8`)

`get_host_ip` was called but never defined. Under `set -e` that aborts with exit
127. Now defined: it asks the routing table for the real egress source address.
`hostname -I` was wrong here because it also returns docker and lxc bridge
addresses in no guaranteed order. It returns 0 even when detection fails, so
callers can fall back rather than dying.

### Config menu edited a file nothing reads (`a2ec56d`)

`do_config` wrote `/etc/netsentinel/config.json`. `cmd/agent` defaults `-config`
to `/etc/netsentinel/agent.yaml`, and nothing in the Go tree reads
`config.json` — so every edit made through the menu was silently discarded.
Install also never created `agent.yaml` despite the unit passing it to `-config`.

`do_config` now manages `agent.yaml`, and `write_default_config` (called from
install) creates it, preserving an existing file on reinstall. Help text and the
PDF fallback hint interpolate the real ports instead of assuming 8080/3000.

---

## Known limitations

Please read this section. Several things are present and tested but not yet
live.

### The agent does not collect anything yet

`cmd/agent/main.go` starts, verifies its license and enters its loop, but the
loop body is TODO: configuration loading, collector initialization, detector
initialization, snapshot collection, anomaly detection and reporting are all
unimplemented. Nothing populates snapshots.

A consequence worth knowing: **`agent.yaml` is written and validated but not yet
read by the agent**, because config loading is one of those TODOs.

### The three v2 security tiers are not wired in

`pkg/ebpf`, `pkg/tpm` and `pkg/formal` compile and pass tests, but **no
non-test code imports any of them**. They are libraries awaiting integration,
not active defenses in this build. See `04-INTEGRATION-ROADMAP.md`.

### Systemd hardening is statically verified, not runtime-proven

The unit passes `systemd-analyze verify` with no warnings, and each hardening
directive was checked against what the code actually does. But it has not been
validated by a live `systemctl start` on a booted host. Do that on first
deployment and check `journalctl -u netsentinel`.

### Unused schema field

`AnomalyRecord.ProcessPID` exists and is read in one place but is never written,
so it is always 0. The dashboard deliberately does not display it rather than
show a misleading PID 0.

---

## Verification performed

```
go build ./...   # exit 0
go test ./...    # exit 0
```

Test coverage spans `internal/collector`, `internal/db`, `internal/inspector`,
`internal/license`, `internal/report`, `internal/telemetry`, `pkg/ebpf` and
`pkg/formal` (25 test files).

Several fixes were **falsified before landing** — the fix was reverted to
confirm the new test actually fails:

- Restoring the timestamp-based token scheme fails `TestTokensAreUnpredictable`
- Restoring `RLock` in `ValidateToken` trips `-race`
- Reverting the map sort in `delta.go` fails on iteration 0
- Reverting the traversal guard makes the test print `/etc/passwd` back from the
  HTTP response body

Dashboard fixes were verified by driving a real Chromium session rather than by
inspection: the export button downloads a 4,956-byte PDF whose contents match
the served fixtures, and the anomaly timeline renders all fixtures with no
`Invalid Date`, `undefined` or `NaN`, with the `CRITICAL` filter correctly
matching both severity casings.

`start.sh` changes were verified with `bash -n`, by rendering the systemd unit
and running `systemd-analyze verify`, by parsing the generated `agent.yaml` as
YAML with non-default ports, and by tests covering IP detection, port coverage
and `iptables` idempotency across repeated runs.

---

## Upgrading from v1.0.0-production

`v1.0.0-production` could not be built, so there is no meaningful binary upgrade
path — this is a fresh install.

```bash
git fetch --tags
git checkout v2.0.0-beta
sudo ./start.sh      # option 1: install
```

Note that `do_config` now manages `agent.yaml`. If you previously hand-edited
`/etc/netsentinel/config.json`, those settings were never being read by the
agent; carry anything you actually want over to `agent.yaml`.

Remediation defaults to `dry_run` in the generated config: actions are logged,
never executed.
