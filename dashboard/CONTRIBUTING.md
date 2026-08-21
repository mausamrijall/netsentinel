# Contributing to the NetSentinel Dashboard

Thanks for contributing to the dashboard! This directory is the UI surface of
NetSentinel. The backend and agent are maintained separately; please keep pull
requests scoped to `dashboard/`.

## Scope of this repository

- UI components, hooks, types, and styling under `src/`
- Dashboard configuration (`.env.example`, `next.config.js`)
- Dashboard CI (`.github/workflows/`)

Out of scope: the Go agent, the control plane server, and the installer
(`start.sh`). Those live in the main NetSentinel repository.

## Development setup

```bash
cd dashboard
npm install
cp .env.example .env.local   # point at a running control plane
npm run dev
```

## Before submitting

1. **Format and typecheck**

   ```bash
   npx tsc --noEmit
   ```

2. **Lint**

   ```bash
   npm run lint
   ```

3. **Build** (catches Next.js config issues)

   ```bash
   npm run build
   ```

4. **Test** (when the change is testable)

   ```bash
   npm test
   ```

All of these run in CI, so a green local run is required before opening a PR.

## Conventions

- Components live in `src/components/`, one component per file.
- Data fetching goes through `src/hooks/useAPI.ts` (polling) and
  `src/hooks/useWebSocket.ts` (live alerts). Do not add new fetch logic that
  bypasses these hooks unless you have a reason and say so in the PR.
- Types shared between components go in `src/types/index.ts`.
- API responses are wrapped as `{success, data}`; `useAPI` unwraps them
  automatically. Never access `result.data` manually from a hook consumer.
- Keep dependencies lean: prefer the standard Next.js/React stack plus the
  existing libs (recharts, cytoscape, jspdf). New heavyweight dependencies need
  justification in the PR.

## Reporting issues

- UI bug: open an issue here with the dashboard error and browser console output.
- Backend/agent bug: file it in the main NetSentinel repository.
