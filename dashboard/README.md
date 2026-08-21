# NetSentinel Dashboard

Real-time security monitoring dashboard for the NetSentinel Linux security
agent. This directory is self-contained and can be published as its own public
repository: contributors only need the UI code and the backend API contract,
not the agent source. The agent itself is distributed as a prebuilt binary.

## What this dashboard does

It shows live state collected by NetSentinel agents via the control-plane REST
API and WebSocket:

- **Node overview** — agent/host health, socket and process counts
- **Process topology** — per-host socket snapshots
- **Anomaly timeline** — detected shadow endpoints and unauthorized sockets
- **Alert center** — real-time alerts streamed over WebSocket
- **Export** — PDF / CSV / JSON security reports

## Getting started (development)

Requirements: Node.js 18+ and a running NetSentinel control plane.

```bash
cd dashboard
npm install
cp .env.example .env.local
# point .env.local at your control plane, then:
npm run dev
```

Open http://localhost:3000.

### Environment variables

All client-side configuration uses `NEXT_PUBLIC_*` variables from `.env.local`
(see `.env.example` for every option):

| Variable | Purpose |
|---|---|
| `NEXT_PUBLIC_API_URL` | Base URL of the control plane REST API |
| `NEXT_PUBLIC_WS_URL` | WebSocket alert stream (`/ws/alerts`) |
| `NEXT_PUBLIC_API_KEY` | Agent API key (Bearer credential) |
| `NEXT_PUBLIC_AGENT_ID` | Agent identity used to mint a token at startup |

The dashboard authenticates either with the agent API key directly or with a
short-lived token minted by `POST /api/v1/auth` (the server accepts both).

## Backend API contract

The dashboard only talks to the control plane over HTTP. The contract it relies
on:

- `GET /api/v1/nodes` — list hosts
- `GET /api/v1/snapshots/{host_id}` — socket snapshots per host
- `GET /api/v1/anomalies` — detected anomalies
- `POST /api/v1/anomalies/{id}/resolve` — mark an alert resolved
- `POST /api/v1/auth` — exchange `{agent_id, api_key}` for a token
- `GET /ws/alerts` — real-time anomaly stream (query param `token` or API key)
- `POST /api/v1/exports/json` / `csv`, `GET /api/v1/exports/{id}/download` — reports

All responses are wrapped as `{"success": true, "data": ...}`.

## Running with the prebuilt agent

The agent ships as a static binary (linux-amd64). Fetch a pinned build with:

```bash
./scripts/fetch-agent.sh            # downloads the pinned agent binary
./scripts/fetch-agent.sh --version  # print the pinned version
```

The binary is committed alongside the release for offline delivery; the script
is the canonical way to re-fetch it. See `delivery/test-company/` in the main
repository for the packaged release.

## Contributing

UI improvements and new visualizations are very welcome. See
[CONTRIBUTING.md](CONTRIBUTING.md) for the contribution workflow. Please keep
changes scoped to the `dashboard/` directory; backend and agent changes live in
the main NetSentinel repository.
