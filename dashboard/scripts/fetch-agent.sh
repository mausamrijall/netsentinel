#!/usr/bin/env bash
# Fetch the pinned NetSentinel agent binary for the dashboard/agent integration.
#
# The agent is distributed as a prebuilt static binary (no agent source ships
# with the dashboard repo). This script downloads the pinned release build and
# places it next to the script as netsentinel-agent-linux-<arch>.
#
# Usage:
#   ./scripts/fetch-agent.sh            # download pinned agent
#   ./scripts/fetch-agent.sh --version  # print pinned version
#   ./scripts/fetch-agent.sh --help     # this message
#
# Override the download URL with NETSENTINEL_AGENT_BASE_URL if you mirror
# releases elsewhere.

set -euo pipefail

VERSION="2.0.2-beta"

# Base URL for release assets. Overridable so operators can host their own
# mirror; the default is the upstream GitHub release page.
BASE_URL="${NETSENTINEL_AGENT_BASE_URL:-https://github.com/mausamrijall/netsentinel/releases/download}"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DEST_DIR="$(dirname "$SCRIPT_DIR")"

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "amd64" ;;
  esac
}

case "${1:-}" in
  --version)
    echo "$VERSION"
    exit 0
    ;;
  --help|-h)
    sed -n '2,12p' "$0"
    exit 0
    ;;
esac

ARCH="$(detect_arch)"
URL="${BASE_URL}/${VERSION}/netsentinel-agent-linux-${ARCH}"
DEST="${DEST_DIR}/netsentinel-agent-linux-${ARCH}"

echo "Fetching NetSentinel agent ${VERSION} (${ARCH})..."
echo "  ${URL}"

if command -v curl &>/dev/null; then
  curl -fsSL --max-time 120 -o "$DEST" "$URL"
elif command -v wget &>/dev/null; then
  wget -q --timeout=120 -O "$DEST" "$URL"
else
  echo "error: neither curl nor wget available" >&2
  exit 1
fi

chmod +x "$DEST"
echo "  -> ${DEST}"
"$DEST" --version 2>/dev/null || true
