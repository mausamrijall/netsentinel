# NetSentinel Client Guide

**For users who received a NetSentinel deployment package**

---

## What's in your package

```
netsentinel-<company>-deployment-v<version>/
├── netsentinel-agent-linux-amd64   (agent binary — obfuscated & license-locked)
├── LICENSE.json                    (your unique digital license)
├── start.sh                        (the control center — everything runs from here)
├── CLIENT_GUIDE.md                 (this guide)
├── README.md                       (quick start)
├── START_GUIDE.md                  (full start.sh menu reference)
├── DEPLOYMENT-INFO.txt             (your license & package details)
├── Documentation/                  (full guides: API, dashboard, admin, etc.)
└── CHECKSUMS.txt                   (SHA256 integrity check)
```

Your package is company-specific. The agent binary has your company's
license key embedded and refuses to start without a valid `LICENSE.json`.

---

## Before you start

- Linux (Ubuntu 18.04+, Debian 10+, CentOS 8+, Kali)
- Root / sudo access
- ~100 MB free disk space

---

## Quick install (5 minutes)

```bash
# 1. Extract
tar -xzf netsentinel-<company>-deployment-v<version>.tar.gz
cd netsentinel-<company>-deployment-v<version>

# 2. Verify nothing was corrupted in transit
sha256sum -c CHECKSUMS.txt

# 3. Install the agent (interactive wizard)
sudo ./start.sh --install
```

The installer copies the binary to `/opt/netsentinel`, installs the license to
`/etc/netsentinel/license.json`, creates a systemd service, and starts the agent.

---

## Daily operations

Everything is driven by `start.sh`. Run it with no arguments for the interactive
menu, or use the CLI form:

| Action | Command |
|--------|---------|
| Check status & health | `netsentinel --status` |
| Start the agent | `netsentinel --start` |
| Stop the agent | `netsentinel --stop` |
| Restart the agent | `netsentinel --restart` |
| Live monitoring (follow log) | `netsentinel --monitor` |
| Recent logs | `netsentinel --logs` |
| Export PDF report | `netsentinel --export pdf` |
| Export CSV snapshot | `netsentinel --export csv --output /tmp` |
| Export full JSON archive | `netsentinel --export json` |
| Set execution mode | `netsentinel --mode passive` or `--mode active` |
| Web dashboard | `netsentinel --dashboard` |
| License details | `netsentinel --license` (menu option 9) |
| Version | `netsentinel --version` |
| Help | `netsentinel --help` |

After install the command is available as `netsentinel` from anywhere.

---

## Interactive menu

```
  ┌─────────────────────────────────────────────────────────────┐
  │                      M A I N  M E N U                        │
  ├─────────────────────────────────────────────────────────────┤
  │  1. Install/Setup       8. Export & Reports                 │
  │  2. Status & Health     9. License Management               │
  │  3. Start Service      10. Configuration                    │
  │  4. Stop Service       11. Logs & Debugging                 │
  │  5. Restart Service    12. Help & Info                      │
  │  6. Live Monitor       13. Reinstall                        │
  │  7. Dashboard Web UI   14. Update Version                   │
  ├─────────────────────────────────────────────────────────────┤
  │  Q. Quit                                                    │
  └─────────────────────────────────────────────────────────────┘
```

---

## Your license

Your `LICENSE.json` looks like this:

```json
{
  "company_id": "your-company",
  "license_key": "LICENSE-1234567890",
  "max_nodes": 100,
  "expires_at": 1817185780,
  "signature": "base64-encoded-ed25519-signature"
}
```

- **Offline verification** — no internet needed; the agent verifies locally.
- **Tamper-proof** — any change to the file invalidates the signature and the
  agent refuses to start.
- **Expiration enforced** — the agent stops when the license expires.
- **Node limited** — you can monitor at most `max_nodes` servers.

To view your license: menu option 9 (License Management), or
`jq . /etc/netsentinel/license.json`.

### Why the binary is "locked"

The agent binary is obfuscated (garble), UPX-packed, and embeds the NetSentinel
public key. License checks are part of the binary itself, so you cannot just
edit `LICENSE.json` — and the license cannot be reused on another company's
binary. Contact your vendor for renewals or additional nodes.

---

## Viewing the dashboard (optional)

```bash
netsentinel --dashboard
```

This sets up and launches the web dashboard at http://localhost:3000 and shows
live agent data, anomalies, and alerts.

---

## Troubleshooting

| Problem | Fix |
|---------|-----|
| `license verification failed` | Check license isn't expired: `jq . /etc/netsentinel/license.json`; contact vendor if expired |
| Agent won't start | `sudo ./start.sh --status`, then `journalctl -u netsentinel -n 20` |
| Can't reach dashboard | Confirm agent running: `netsentinel --status`; open http://localhost:3000 |
| `netsentinel` not found | Reinstall: `sudo ./start.sh --install` |
| Need more nodes / renewal | Contact your vendor (license is issued per company) |

---

## Support

- Email: support@netsentinel.io
- Full start.sh reference: `START_GUIDE.md`
- API reference: `Documentation/03-API-GUIDE.md`
- Dashboard guide: `Documentation/04-DASHBOARD-GUIDE.md`
