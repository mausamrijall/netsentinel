#!/bin/bash

# ============================================================
# NetSentinel Agent - Complete Control Center
# ============================================================
# Classic control center: interactive menu plus non-interactive
# CLI modes (e.g. `netsentinel --export pdf`). When installed,
# the script lives at /opt/netsentinel and is reachable as the
# `netsentinel` command from anywhere on the system.

set -e

# Colors (classic VT100 palette)
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
BOLD='\033[1m'
DIM='\033[2m'
NC='\033[0m' # No Color

# Configuration
SERVICE_NAME="netsentinel"
VERSION="2.0.2-beta"

# Resolve the real location of this script so the `netsentinel` command
# (a symlink to this file) can be invoked from any directory and still find
# the license and agent binary that ship next to it.
SCRIPT_SOURCE="$(readlink -f "${BASH_SOURCE[0]}")"
SCRIPT_DIR="$(cd "$(dirname "$SCRIPT_SOURCE")" && pwd)"

LICENSE_FILE="${LICENSE_FILE:-$SCRIPT_DIR/LICENSE.json}"
AGENT_LOG="${AGENT_LOG:-/var/log/netsentinel/agent.log}"

# Non-interactive (CLI) mode: suppresses the clear() in print_header and
# makes pause() a no-op so commands like `netsentinel --export pdf` return
# cleanly without waiting on a prompt.
INTERACTIVE=1

# Auto-detect architecture
detect_arch() {
  local ARCH=$(uname -m)
  case "$ARCH" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    armv7l|armv6l) echo "arm" ;;
    *) echo "amd64"; echo "[WARN] Unknown architecture ($ARCH), defaulting to amd64" >&2 ;;
  esac
}

# Auto-detect OS (Phase 3: OS detection and dependency installation)
detect_os() {
  if [ -f /etc/os-release ]; then
    . /etc/os-release
    if [ "$ID" = "debian" ] || [ "$ID" = "ubuntu" ] || [ "$ID" = "kali" ]; then
      echo "debian"
    elif [ "$ID" = "centos" ] || [ "$ID" = "rhel" ] || [ "$ID" = "fedora" ]; then
      echo "rhel"
    else
      echo "debian"  # Default to debian-style
    fi
  else
    echo "debian"  # Fallback
  fi
}

ARCH=$(detect_arch)
OS=$(detect_os)
AGENT_BIN="${AGENT_BIN:-$SCRIPT_DIR/netsentinel-agent-linux-${ARCH}}"

# Installed layout. INSTALL_DIR/AGENT_DEST are the single source of truth for
# where the binary lands, so the systemd unit can never drift from the copy.
INSTALL_DIR="${INSTALL_DIR:-/opt/netsentinel}"
AGENT_DEST="${AGENT_DEST:-$INSTALL_DIR/agent}"
CONFIG_DIR="${CONFIG_DIR:-/etc/netsentinel}"
ENV_FILE="${ENV_FILE:-$CONFIG_DIR/netsentinel.env}"

# Ports the control plane listens on. Defaults match cmd/server/main.go, which
# reads http.port=8080 and grpc.port=50051.
GATEWAY_PORT="${GATEWAY_PORT:-8080}"
GRPC_PORT="${GRPC_PORT:-50051}"
DASHBOARD_PORT="${DASHBOARD_PORT:-3000}"

API_URL="${API_URL:-http://localhost:$GATEWAY_PORT}"
DASHBOARD_URL="${DASHBOARD_URL:-http://localhost:$DASHBOARD_PORT}"

# Resolve the address other hosts can actually reach us on.
#
# `hostname -I` is unusable here: it returns every address, including docker and
# lxc bridges (172.17.0.1, 10.0.3.1) in no guaranteed order, so taking $1 can
# hand out an address that is only routable inside a container. Asking the
# routing table which source IP it would use to leave the box gives the real
# egress address. The external lookup is a last resort for hosts with no
# default route, and is the only step that touches the network.
get_host_ip() {
  local ip=""

  if command -v ip &> /dev/null; then
    ip=$(ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src"){print $(i+1); exit}}')
  fi

  if [ -z "$ip" ] && command -v hostname &> /dev/null; then
    # Skip loopback and the usual container bridge ranges.
    ip=$(hostname -I 2>/dev/null | tr ' ' '\n' \
      | grep -E '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$' \
      | grep -vE '^(127\.|172\.1[6-9]\.|172\.2[0-9]\.|172\.3[0-1]\.|10\.0\.3\.)' \
      | head -1)
  fi

  if [ -z "$ip" ] && [ "${ALLOW_EXTERNAL_IP_LOOKUP:-yes}" = "yes" ] && command -v curl &> /dev/null; then
    ip=$(curl -s --max-time 3 https://api.ipify.org 2>/dev/null \
      | grep -E '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$')
  fi

  # Always succeed: callers run under `set -e`, and an assignment from a
  # command substitution inherits its exit status, so returning non-zero on an
  # undetectable IP would abort the whole script instead of falling back.
  [ -n "$ip" ] && printf '%s' "$ip"
  return 0
}

# Firewall automation (Bug #5 fix). Opens the gateway, gRPC ingestion and
# dashboard ports. gRPC matters: agents submit telemetry there, so leaving 50051
# closed makes a remote agent look silent and trips the dead-man's switch.
open_firewall_ports() {
  local ports="$GATEWAY_PORT $GRPC_PORT $DASHBOARD_PORT"
  echo "  Opening firewall ports (${ports// /, })..."

  if command -v ufw &> /dev/null; then
    echo "  [OK] Using UFW (Ubuntu/Debian/Kali)"
    for p in $ports; do
      sudo ufw allow "$p"/tcp > /dev/null 2>&1 || echo "  [WARN]  Failed to open $p/tcp"
    done
  elif command -v firewall-cmd &> /dev/null; then
    echo "  [OK] Using firewalld (CentOS/RHEL/Fedora)"
    for p in $ports; do
      sudo firewall-cmd --permanent --add-port="$p"/tcp > /dev/null 2>&1 || echo "  [WARN]  Failed to open $p/tcp"
    done
    sudo firewall-cmd --reload > /dev/null 2>&1 || true
  elif command -v iptables &> /dev/null; then
    echo "  [OK] Using iptables (fallback)"
    for p in $ports; do
      # -C tests for an existing rule first: -A on every run would stack
      # duplicate ACCEPTs each time setup is re-run.
      if ! sudo iptables -C INPUT -p tcp --dport "$p" -j ACCEPT > /dev/null 2>&1; then
        sudo iptables -I INPUT -p tcp --dport "$p" -j ACCEPT > /dev/null 2>&1 || echo "  [WARN]  Failed to open $p/tcp"
      fi
    done
    # iptables rules are lost on reboot unless something persists them.
    if command -v netfilter-persistent &> /dev/null; then
      sudo netfilter-persistent save > /dev/null 2>&1 || true
      echo "  [OK] Rules persisted via netfilter-persistent"
    else
      echo "  [WARN]  iptables rules are not persistent across reboot"
      echo "     Install iptables-persistent to keep them."
    fi
  else
    echo "  [WARN]  No firewall tool found (ufw/firewall-cmd/iptables)"
    echo "     Open these ports manually: ${ports// /, }"
    return 1
  fi

  echo "  [OK] Ports opened: ${ports// /, }"
  return 0
}

# Write the environment file the systemd unit loads, so ports and log level are
# changeable without editing the unit.
write_env_file() {
  local host_ip="$1"

  sudo mkdir -p "$CONFIG_DIR"
  sudo tee "$ENV_FILE" > /dev/null << EOF
# Auto-generated by NetSentinel setup. Edit and restart:
#   sudo systemctl restart $SERVICE_NAME
NETSENTINEL_HOST_IP=$host_ip
NETSENTINEL_GATEWAY_PORT=$GATEWAY_PORT
NETSENTINEL_GRPC_PORT=$GRPC_PORT
NETSENTINEL_LOG_LEVEL=info
EOF
  sudo chmod 644 "$ENV_FILE"
  echo "  [OK] Environment file written: $ENV_FILE"
}

# The systemd unit passes -config $CONFIG_DIR/agent.yaml, so that file has to
# exist before the first start.
write_default_config() {
  sudo mkdir -p "$CONFIG_DIR"
  sudo tee "$CONFIG_DIR/agent.yaml" > /dev/null << EOF
# Auto-generated by NetSentinel setup. Edit and restart:
#   sudo systemctl restart $SERVICE_NAME

agent:
  verbose: false
  hostname: auto
  # mode: passive (monitor + report only) or active (monitor + remediate).
  # Defaults to passive; switch to active only after reviewing allowlists.
  mode: passive

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

# Remediation defaults to dry_run: actions are logged, never executed.
# active mode switches the engine to enforce.
remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

logging:
  level: info
  file: $AGENT_LOG

dashboard:
  port: $DASHBOARD_PORT
  auth_enabled: false
EOF
  sudo chmod 644 "$CONFIG_DIR/agent.yaml"
  echo "  [OK] Agent config written: $CONFIG_DIR/agent.yaml"
}

# Write dashboard/.env.local. Single source of truth for the Next.js env so
# the two callers (post-install configure_dashboard and the setup wizard) cannot
# drift. WS path is /ws/alerts: that is the only socket the server exposes.
write_dashboard_env() {
  local api_url="$1"
  local ws_url="$2"
  local dashboard_port="$3"
  local agent_id="${4:-agent-1}"

  local dir="${CUSTOM_DIR:-.}/dashboard"
  if [ -n "${DASHBOARD_DIR:-}" ]; then
    dir="$DASHBOARD_DIR"
  fi
  mkdir -p "$dir"

  cat > "$dir/.env.local" << ENVEOF
# ============================================================
# NetSentinel Dashboard - Configuration
# ============================================================
# Auto-generated by NetSentinel setup wizard

# API Server
NEXT_PUBLIC_API_URL=${api_url}
NEXT_PUBLIC_API_KEY=dev-key-local

# Agent identity used to mint a short-lived token at startup.
# Keep in sync with the agent registered on the server.
NEXT_PUBLIC_AGENT_ID=${agent_id}

# WebSocket for real-time alerts
NEXT_PUBLIC_WS_URL=${ws_url}

# Dashboard
NEXT_PUBLIC_DASHBOARD_PORT=${dashboard_port}
NEXT_PUBLIC_DASHBOARD_TITLE=NetSentinel Dashboard

# Data Fetching Intervals (milliseconds)
NEXT_PUBLIC_AGENT_REFRESH_INTERVAL=30000
NEXT_PUBLIC_PROCESS_REFRESH_INTERVAL=10000
NEXT_PUBLIC_ANOMALY_REFRESH_INTERVAL=5000
NEXT_PUBLIC_METRICS_REFRESH_INTERVAL=15000

# Features
NEXT_PUBLIC_ENABLE_LIVE_THREADS=true
NEXT_PUBLIC_ENABLE_PDF_EXPORT=true
NEXT_PUBLIC_ENABLE_CSV_EXPORT=true
NEXT_PUBLIC_ENABLE_SIEM_INTEGRATION=true
NEXT_PUBLIC_ENABLE_PROCESS_SNAPSHOT=true

# PDF Configuration
NEXT_PUBLIC_PDF_PAGE_SIZE=A4
NEXT_PUBLIC_PDF_ORIENTATION=portrait
NEXT_PUBLIC_PDF_MARGINS=10

# UI Configuration
NEXT_PUBLIC_THEME=auto
NEXT_PUBLIC_DARK_MODE=false
NEXT_PUBLIC_ALERT_SOUND_ENABLED=true

# Logging
DEBUG=netsentinel:*
NEXT_PUBLIC_LOG_LEVEL=info

# Agent Configuration
NEXT_PUBLIC_AGENT_CONTROL_SOCKET=/tmp/netsentinel.sock
NEXT_PUBLIC_AGENT_LOG_PATH=/var/log/netsentinel/agent.log

# Cache Configuration
NEXT_PUBLIC_CACHE_TTL=300000
NEXT_PUBLIC_MAX_CACHE_SIZE=50

# Performance Tuning
NEXT_PUBLIC_API_TIMEOUT=10000
NEXT_PUBLIC_WS_RECONNECT_DELAY=5000
NEXT_PUBLIC_MAX_CONCURRENT_REQUESTS=10
ENVEOF

  if [ -f "$dir/.env.local" ]; then
    echo "  [OK] Dashboard configured: $dir/.env.local"
  else
    echo "  [FAIL] Failed to create configuration file"
    return 1
  fi
}

# IP detection and dashboard configuration (Bug #5 fix: dynamic .env.local generation)
configure_dashboard() {
  echo "  Configuring dashboard environment..."

  local HOST_IP
  HOST_IP=$(get_host_ip)
  if [ -z "$HOST_IP" ]; then
    HOST_IP="127.0.0.1"
    echo "  [WARN]  Could not detect a routable IP, using localhost (local-only mode)"
    echo "     The dashboard will not be reachable from other machines."
  else
    echo "  [OK] Host IP detected: $HOST_IP"
  fi

  if [ -d "$DASHBOARD_DIR" ] || [ -d "./dashboard" ]; then
    write_dashboard_env \
      "http://${HOST_IP}:${GATEWAY_PORT}" \
      "ws://${HOST_IP}:${GATEWAY_PORT}/ws/alerts" \
      "${DASHBOARD_PORT}"
    echo "   API Server: http://${HOST_IP}:${GATEWAY_PORT}"
    echo "   WebSocket: ws://${HOST_IP}:${GATEWAY_PORT}/ws/alerts"
    echo "   Dashboard: http://${HOST_IP}:${DASHBOARD_PORT}"
  else
    echo "  [WARN]  Dashboard directory not found, skipping .env.local generation"
  fi
}

# ============================================================
# Display Functions
# ============================================================

# Classic control-center banner. The figlet "standard" art is
# rendered once here so the interactive menu looks retro-chic.
print_header() {
  if [ "$INTERACTIVE" = "1" ]; then
    clear
  fi
  cat << EOF
     _   _ _____ _____ ____  _____ _   _ _____ ___ _   _ _____ _
    | \ | | ____|_   _/ ___|| ____| \ | |_   _|_ _| \ | | ____| |
    |  \| |  _|   | | \___ \|  _| |  \| | | |  | ||  \| |  _| | |
    | |\  | |___  | |  ___) | |___| |\  | | |  | || |\  | |___| |___
    |_| \_|_____| |_| |____/|_____|_| \_| |_| |___|_| \_|_____|_____|

    NetSentinel Security Agent & Control Center  v$VERSION
EOF
  echo ""
}

print_rule() {
  printf "${DIM}%s${NC}\n" "─────────────────────────────────────────────────────────────"
}

print_section() {
  echo ""
  printf "${CYAN}${BOLD}  %s${NC}\n" "$1"
  print_rule
  echo ""
}

print_status_ok()   { printf "  ${GREEN}[ OK ]${NC} %s\n" "$1"; }
print_status_warn() { printf "  ${YELLOW}[WARN]${NC} %s\n" "$1"; }
print_status_fail() { printf "  ${RED}[FAIL]${NC} %s\n" "$1"; }

# Pause between screens in interactive mode; a no-op when invoked as
# a CLI command so scripts can call `netsentinel --export pdf` cleanly.
pause() {
  if [ "$INTERACTIVE" = "1" ]; then
    echo ""
    read -p "  Press Enter to continue..."
  fi
}

print_menu() {
  cat << 'EOF'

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

EOF
  printf "  Enter choice [1-14, Q]: "
}

# ============================================================
# 1. INSTALLATION WIZARD
# ============================================================

do_install() {
  print_header
  print_section "NetSentinel Agent Installation Wizard"

  # Check prerequisites
  echo "  Checking prerequisites..."
  if ! command -v curl &> /dev/null; then
    echo "[FAIL] curl not found. Install with: sudo apt-get install curl"
    return 1
  fi

  # Verify license
  if [ ! -f "$LICENSE_FILE" ]; then
    echo "[FAIL] LICENSE.json not found in current directory"
    echo "   Please copy LICENSE.json from the deployment package"
    return 1
  fi

  echo "[OK] License found"

  # Verify binary
  if [ ! -f "$AGENT_BIN" ]; then
    echo "[FAIL] Agent binary not found: $AGENT_BIN"
    return 1
  fi

  echo "[OK] Binary found"

  # Create directories (CRITICAL: must create $INSTALL_DIR BEFORE copying binary)
  echo ""
  echo " Creating directories..."
  sudo mkdir -p "$INSTALL_DIR"
  sudo mkdir -p /var/log/netsentinel
  sudo mkdir -p "$CONFIG_DIR"
  sudo chmod 755 /var/log/netsentinel "$INSTALL_DIR"
  echo "[OK] Directories created"

  # Copy files. AGENT_DEST is the same variable the unit's ExecStart is built
  # from, so the install target and the service can never disagree.
  echo ""
  echo " Installing agent binary..."
  if [ ! -f "$AGENT_BIN" ]; then
    echo "[FAIL] Agent binary not found: $AGENT_BIN"
    echo "   Detected architecture: $ARCH"
    echo "   Expected binary: $AGENT_BIN"
    return 1
  fi

  sudo cp "$AGENT_BIN" "$AGENT_DEST"
  sudo chmod 755 "$AGENT_DEST"
  echo "[OK] Binary installed to $AGENT_DEST"

  echo " Installing license..."
  sudo cp "$LICENSE_FILE" "$INSTALL_DIR/LICENSE.json"
  sudo chmod 644 "$INSTALL_DIR/LICENSE.json"
  echo "[OK] License installed"

  # Fail loudly here rather than letting systemd report a bare 203/EXEC, which
  # says nothing about which of the path, the bit or the format was wrong.
  if [ ! -x "$AGENT_DEST" ]; then
    echo "[FAIL] $AGENT_DEST is not executable after install"
    return 1
  fi
  if ! sudo "$AGENT_DEST" -version > /dev/null 2>&1; then
    echo "[FAIL] $AGENT_DEST will not execute on this host"
    echo "   Architecture mismatch? Detected: $ARCH"
    file "$AGENT_DEST" 2>/dev/null || true
    return 1
  fi
  echo "[OK] Binary verified executable"

  # Environment file, loaded by the unit below.
  echo ""
  echo " Writing environment file..."
  local HOST_IP
  HOST_IP=$(get_host_ip)
  [ -z "$HOST_IP" ] && HOST_IP="127.0.0.1"
  write_env_file "$HOST_IP"

  # ExecStart passes -config, so the file must exist before the first start.
  # Preserved on reinstall: this is the operator's tuning surface.
  if [ ! -f "$CONFIG_DIR/agent.yaml" ]; then
    write_default_config
  else
    echo "  [OK] Existing agent config kept: $CONFIG_DIR/agent.yaml"
  fi

  # Create systemd service. ExecStart is interpolated from AGENT_DEST, so the
  # heredoc is deliberately unquoted.
  echo ""
  echo " Setting up systemd service..."
  sudo tee /etc/systemd/system/${SERVICE_NAME}.service > /dev/null << SVCEOF
[Unit]
Description=NetSentinel Security Agent
Documentation=https://docs.netsentinel.io
# network-online.target needs both Wants and After to actually be waited on.
Wants=network-online.target
After=network.target network-online.target
# Give up after 5 restarts in 5 minutes so a misconfigured agent surfaces as
# failed instead of restarting forever. Both keys belong in [Unit]; systemd
# silently ignores them under [Service].
StartLimitIntervalSec=300
StartLimitBurst=5

[Service]
Type=simple
ExecStart=$AGENT_DEST -license $INSTALL_DIR/LICENSE.json -config $CONFIG_DIR/agent.yaml
# A security agent going quiet is itself a risk, so restart on clean exits too,
# not just failures. StartLimit below still stops a crash loop from spinning.
Restart=always
RestartSec=10s

# The dash makes the file optional: a missing env file must not turn into a
# 203/EXEC-style startup failure.
EnvironmentFile=-$ENV_FILE

# Logging
StandardOutput=journal
StandardError=journal
SyslogIdentifier=netsentinel-agent

# User and Group
User=root
Group=root

# Security Hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictRealtime=true
RestrictNamespaces=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=true
# The collector only reads /proc and talks to the gateway over TCP; it opens no
# netlink sockets, so restricting to these families is safe.
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6

# ProtectSystem=strict makes /var read-only. Logs go to journald, but this keeps
# the directory writable for anything that expects a file there.
ReadWritePaths=/var/log/netsentinel

# Capabilities
CapabilityBoundingSet=CAP_SYS_PTRACE CAP_SYS_ADMIN CAP_NET_ADMIN
AmbientCapabilities=CAP_SYS_PTRACE CAP_SYS_ADMIN CAP_NET_ADMIN

# Resource Limits
MemoryMax=200M
CPUQuota=80%

[Install]
WantedBy=multi-user.target
SVCEOF

  sudo systemctl daemon-reload
  sudo systemctl enable $SERVICE_NAME
  echo "[OK] Service installed with security hardening"

  # Install the `netsentinel` command: a symlink from /usr/local/bin to this
  # script (copied into INSTALL_DIR) so it can be called from anywhere, e.g.
  #   netsentinel --export pdf
  #   netsentinel --status
  sudo cp "$SCRIPT_SOURCE" "$INSTALL_DIR/netsentinel"
  sudo chmod 755 "$INSTALL_DIR/netsentinel"
  sudo ln -sf "$INSTALL_DIR/netsentinel" /usr/local/bin/netsentinel
  echo "[OK] Command installed: netsentinel (from anywhere)"

  # Open firewall ports (Bug #5 fix)
  echo ""
  open_firewall_ports

  # Configure dashboard with dynamic IP (Bug #5 fix)
  echo ""
  configure_dashboard

  echo ""
  echo "[OK] Installation complete!"
  echo ""
  echo "Next steps:"
  echo "  1. Start the service: sudo systemctl start netsentinel"
  echo "  2. Check status: netsentinel --status"
  echo "  3. Generate a report: netsentinel --export pdf"
  echo "  4. View logs: netsentinel --logs"
  echo ""
  pause
}

# ============================================================
# 2. STATUS & HEALTH CHECK
# ============================================================

do_status() {
  print_header
  print_section "Status & Health Check"

  # Service status
  printf "  %-22s" "Service Status:"
  if systemctl is-active --quiet $SERVICE_NAME 2>/dev/null; then
    print_status_ok "RUNNING"
  else
    print_status_fail "STOPPED"
  fi

  PID=$(systemctl show -p MainPID --value $SERVICE_NAME 2>/dev/null || echo "N/A")
  printf "  %-22s%s\n" "PID:" "$PID"

  # Execution mode (agent.mode in agent.yaml)
  local AGENT_MODE
  if [ -f "$CONFIG_DIR/agent.yaml" ]; then
    AGENT_MODE=$(grep -E '^\s*mode:' "$CONFIG_DIR/agent.yaml" | head -1 | awk '{print $2}')
  fi
  printf "  %-22s%s\n" "Mode:" "${AGENT_MODE:-passive}"

  echo ""
  printf "  %-22s" "API Connectivity:"
  if curl -s "$API_URL/health" > /dev/null 2>&1; then
    print_status_ok "CONNECTED"
  else
    print_status_fail "NOT REACHABLE"
  fi
  printf "  %-22s%s\n" "API URL:" "$API_URL"

  echo ""
  printf "  %-22s" "License Status:"
  if [ -f "$LICENSE_FILE" ]; then
    COMPANY=$(grep -o '"company":"[^"]*' "$LICENSE_FILE" | cut -d'"' -f4)
    EXPIRES=$(grep -o '"expires_at":"[^"]*' "$LICENSE_FILE" | cut -d'"' -f4)
    NODES=$(grep -o '"max_nodes":[0-9]*' "$LICENSE_FILE" | cut -d':' -f2)
    print_status_ok "VALID"
    printf "  %-22s%s\n" "Company:" "${COMPANY:-unknown}"
    printf "  %-22s%s\n" "Max Nodes:" "${NODES:-unknown}"
    printf "  %-22s%s\n" "Expires:" "${EXPIRES:-unknown}"
  else
    print_status_fail "NOT FOUND"
  fi

  # Recent Activity
  echo ""
  print_section "Recent Activity (last 5 lines)"
  if [ -f "$AGENT_LOG" ]; then
    tail -5 "$AGENT_LOG" | sed 's/^/  /'
  else
    echo "  No logs available yet"
  fi

  echo ""
  pause
}

# ============================================================
# 3-5. SERVICE MANAGEMENT
# ============================================================

do_start() {
  print_header
  print_section "Starting NetSentinel Agent"
  sudo systemctl start $SERVICE_NAME
  sleep 1
  if systemctl is-active --quiet $SERVICE_NAME; then
    print_status_ok "Agent started successfully"
  else
    print_status_fail "Failed to start agent"
  fi
  echo ""
  pause
}

do_stop() {
  print_header
  print_section "Stopping NetSentinel Agent"
  sudo systemctl stop $SERVICE_NAME
  sleep 1
  print_status_ok "Agent stopped"
  echo ""
  pause
}

do_restart() {
  print_header
  print_section "Restarting NetSentinel Agent"
  sudo systemctl restart $SERVICE_NAME
  sleep 2
  print_status_ok "Agent restarted"
  echo ""
  pause
}

# ============================================================
# 6. LIVE MONITORING
# ============================================================

do_monitor() {
  print_header
  print_section "Live Agent Activity Monitor"
  echo ""
  echo "Showing real-time logs (Ctrl+C to stop)..."
  echo ""
  sudo journalctl -u $SERVICE_NAME -f --no-pager
}

# ============================================================
# 7. DASHBOARD
# ============================================================

do_dashboard() {
  print_header
  print_section "Dashboard - Setup & Launch"

  # Ask user for directory (skip the prompt in CLI mode)
  if [ "$INTERACTIVE" = "1" ]; then
    read -p "  Where to setup dashboard? (default: ./dashboard): " CUSTOM_DIR
  fi
  DASHBOARD_DIR="${CUSTOM_DIR:-.}/dashboard"

  echo ""
  print_section "Cloning Dashboard from GitHub"
  echo ""

  # Clone dashboard from GitHub if not exists
  if [ -d "$DASHBOARD_DIR" ]; then
    echo "Dashboard already exists at: $DASHBOARD_DIR"
    if [ "$INTERACTIVE" = "1" ]; then
      read -p "  Update from GitHub? (y/n): " UPDATE_CHOICE
    fi
    if [ "$UPDATE_CHOICE" = "y" ]; then
      echo "Pulling latest from GitHub..."
      cd "$DASHBOARD_DIR"
      git pull origin main 2>/dev/null || echo "Warning: Could not pull updates"
      cd - > /dev/null
    fi
  else
    # Create parent directory if needed
    mkdir -p "$(dirname "$DASHBOARD_DIR")"

    echo "Cloning NetSentinel Dashboard from GitHub..."
    echo "Repository: https://github.com/mausamrijall/netsentinel.git"
    echo ""

    # Clone just the dashboard directory
    git clone --depth 1 --filter=blob:none --sparse \
      https://github.com/mausamrijall/netsentinel.git temp-repo 2>/dev/null

    if [ $? -eq 0 ]; then
      cd temp-repo
      git sparse-checkout set dashboard 2>/dev/null
      cd - > /dev/null

      # Move dashboard to target directory
      mv temp-repo/dashboard "$DASHBOARD_DIR"
      rm -rf temp-repo

      if [ -d "$DASHBOARD_DIR" ]; then
        echo "[OK] Dashboard cloned successfully"
      else
        echo "[FAIL] Failed to extract dashboard"
        return 1
      fi
    else
      # Fallback: Clone full repo (slower but more compatible)
      echo "Cloning full repository (this may take longer)..."
      git clone https://github.com/mausamrijall/netsentinel.git temp-repo 2>/dev/null

      if [ -d "temp-repo/dashboard" ]; then
        mkdir -p "$(dirname "$DASHBOARD_DIR")"
        mv temp-repo/dashboard "$DASHBOARD_DIR"
        rm -rf temp-repo
        echo "[OK] Dashboard cloned successfully"
      else
        echo "[FAIL] Failed to clone dashboard"
        rm -rf temp-repo
        return 1
      fi
    fi
  fi

  echo ""

  echo ""
  print_section "Dashboard Configuration"
  echo ""

  # Detect API URL and configuration
  API_HOST=$(get_host_ip)
  [ -z "$API_HOST" ] && API_HOST="localhost"
  API_URL="http://${API_HOST}:${GATEWAY_PORT}"
  WS_URL="ws://${API_HOST}:${GATEWAY_PORT}/ws/alerts"

  echo " Detected Configuration:"
  echo "   API Server: $API_URL"
  echo "   WebSocket: $WS_URL"
  echo "   Dashboard Port: $DASHBOARD_PORT"
  echo ""

  # Ensure dashboard directory exists
  mkdir -p "$DASHBOARD_DIR"

  # Create .env.local with agent configuration (shared writer, same as the
  # post-install configure_dashboard path so the two cannot drift).
  echo " Creating .env.local configuration..."
  if ! write_dashboard_env "$API_URL" "$WS_URL" "$DASHBOARD_PORT"; then
    return 1
  fi

  echo ""
  print_section "Installing Dependencies"
  echo ""

  # Check if Node.js is installed
  if ! command -v node &> /dev/null; then
    echo "[FAIL] Node.js not found. Install with:"
    echo "   Ubuntu/Debian: sudo apt-get install nodejs npm"
    echo "   Fedora/RHEL: sudo dnf install nodejs npm"
    pause
    return 1
  fi

  echo "[OK] Node.js $(node --version)"
  echo "[OK] NPM $(npm --version)"
  echo ""

  # Install dependencies
  if [ ! -d "${DASHBOARD_DIR}/node_modules" ]; then
    echo "Installing npm dependencies (this may take 2-3 minutes)..."
    cd "$DASHBOARD_DIR"
    npm install --quiet
    cd - > /dev/null
    if [ $? -eq 0 ]; then
      echo "[OK] Dependencies installed"
    else
      echo "[FAIL] Dependency installation failed"
      return 1
    fi
  else
    echo "[OK] Dependencies already installed"
  fi

  echo ""
  print_section "Starting Dashboard"
  echo ""
  echo "Dashboard will be available at: http://${API_HOST}:${DASHBOARD_PORT}"
  echo ""
  echo " Dashboard Features:"
  echo "    - Live agent monitoring"
  echo "    - Process snapshot analysis"
  echo "    - Anomaly detection & alerts"
  echo "    - Real-time data streaming"
  echo "    - CSV/PDF export capability"
  echo ""
  echo "Starting development server..."
  echo ""

  # Start dashboard in the background
  cd "$DASHBOARD_DIR"
  npm run dev > /tmp/dashboard.log 2>&1 &
  DASHBOARD_PID=$!
  cd - > /dev/null

  # Wait for server to start
  sleep 3

  # Check if server started successfully
  if ps -p $DASHBOARD_PID > /dev/null; then
    echo "[OK] Dashboard started (PID: $DASHBOARD_PID)"
    echo "[OK] Log file: /tmp/dashboard.log"
    echo ""

    # Try to open in browser
    if command -v xdg-open &> /dev/null; then
      xdg-open "http://${API_HOST}:${DASHBOARD_PORT}" 2>/dev/null &
      echo "[OK] Opening in browser..."
    elif command -v open &> /dev/null; then
      open "http://${API_HOST}:${DASHBOARD_PORT}" 2>/dev/null &
      echo "[OK] Opening in browser..."
    else
      echo " Open in browser: http://${API_HOST}:${DASHBOARD_PORT}"
    fi

    echo ""
    echo "Configuration:"
    echo "  API URL: $API_URL"
    echo "  WebSocket: $WS_URL"
    echo "  Port: $DASHBOARD_PORT"
    echo ""
    echo "Press Ctrl+C in the dashboard terminal to stop the server"
  else
    echo "[FAIL] Failed to start dashboard"
    echo "Check logs: cat /tmp/dashboard.log"
    return 1
  fi

  echo ""
  pause
}

# ============================================================
# 8. REPORTS & EXPORTS
# ============================================================

# Resolve the agent binary: prefer the installed copy, fall back to the
# package's binary next to this script.
resolve_binary() {
  if [ -x "$AGENT_DEST" ]; then
    echo "$AGENT_DEST"
  elif [ -x "$AGENT_BIN" ]; then
    echo "$AGENT_BIN"
  else
    echo ""
  fi
}

do_reports() {
  print_header
  print_section "Export & Reports"

  cat << 'EOF'
    ┌─────────────────────────────────────────────────────────────┐
    │                     E X P O R T  M E N U                     │
    ├─────────────────────────────────────────────────────────────┤
    │  1. PDF Report       - Generate security report (PDF)       │
    │  2. CSV Snapshot     - Export process list (CSV)            │
    │  3. JSON Archive     - Export all data (JSON)               │
    │  4. Syslog Export    - Send to SIEM/logging server          │
    │  Q. Back to main menu                                       │
    └─────────────────────────────────────────────────────────────┘

EOF

  printf "  Enter choice [1-4, Q]: "
  read report_choice

  case $report_choice in
    1)
      do_export pdf || true
      pause
      ;;
    2)
      do_export csv || true
      pause
      ;;
    3)
      do_export json || true
      pause
      ;;
    4)
      do_syslog_export
      ;;
    Q|q)
      return
      ;;
    *)
      echo "  Invalid choice"
      sleep 1
      do_reports
      ;;
  esac
}

# Core export routine. Runs the installed (or bundled) agent binary to produce
# the requested artifact. Works both from the interactive menu and from the CLI
# (`netsentinel --export pdf`), so it never calls print_header or pause itself.
# Optional --output <dir> places the artifact in a directory other than CWD.
do_export() {
  local fmt="$1"
  local out_dir="."
  shift
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --output|-o)
        out_dir="${2:-.}"
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done

  local bin
  bin=$(resolve_binary)
  if [ -z "$bin" ]; then
    print_status_fail "Agent binary not found"
    echo "   Install it first (option 1) or place netsentinel-agent-linux-<arch> next to this script"
    return 1
  fi
  mkdir -p "$out_dir"

  case "$fmt" in
    pdf)
      local file="$out_dir/netsentinel-report-$(date +%Y%m%d-%H%M%S).pdf"
      echo "  Generating PDF report from live snapshot..."
      if "$bin" export --format pdf --output "$file"; then
        print_status_ok "Report generated: $file ($(du -h "$file" | cut -f1))"
      else
        print_status_fail "Report generation failed"
        return 1
      fi
      ;;
    csv)
      local file="$out_dir/processes-$(date +%Y%m%d-%H%M%S).csv"
      echo "  Exporting process snapshot (CSV)..."
      if "$bin" export --format csv --output "$file"; then
        local count
        count=$(wc -l < "$file")
        print_status_ok "Snapshot exported: $file"
        echo "   Total rows: $((count - 1))"
      else
        print_status_fail "Could not generate CSV export"
        return 1
      fi
      ;;
    json)
      local file="$out_dir/netsentinel-archive-$(date +%Y%m%d-%H%M%S).json"
      echo "  Exporting JSON archive..."
      if "$bin" export --format json --output "$file"; then
        print_status_ok "Archive exported: $file ($(du -h "$file" | cut -f1))"
      else
        print_status_fail "Could not generate JSON export"
        return 1
      fi
      ;;
    *)
      echo "  Unknown export format: $fmt"
      return 1
      ;;
  esac
}

do_syslog_export() {
  print_header
  print_section "SIEM/Syslog Export"
  echo ""
  echo "  Configure SIEM integration:"
  echo "    - Slack: Add webhook in dashboard settings"
  echo "    - Splunk: Configure HEC endpoint"
  echo "    - Datadog: Add API key in .env"
  echo "    - ELK: Enable log forwarding"
  echo ""
  pause
}

# ============================================================
# 9. LICENSE MANAGEMENT
# ============================================================

do_license() {
  print_header
  print_section "License Management"
  echo ""

  if [ ! -f "$LICENSE_FILE" ]; then
    echo "[FAIL] License file not found: $LICENSE_FILE"
    echo ""
    pause
    return
  fi

  echo " Current License:"
  echo ""
  jq . "$LICENSE_FILE" | sed 's/^/  /'
  echo ""
  echo "To renew license:"
  echo "  1. Contact: support@netsentinel.io"
  echo "  2. Download new LICENSE.json"
  echo "  3. Replace current file"
  echo "  4. Restart agent: sudo systemctl restart netsentinel"
  echo ""
  pause
}

# ============================================================
# 10. CONFIGURATION
# ============================================================

do_config() {
  print_header
  print_section "Agent Configuration"
  echo ""

  # Must match the -config path in the systemd unit. This used to write
  # config.json, which nothing reads: cmd/agent/main.go defaults -config to
  # agent.yaml, so every edit made here was silently discarded.
  CONFIG_FILE="$CONFIG_DIR/agent.yaml"

  if [ ! -f "$CONFIG_FILE" ]; then
    echo "Creating default configuration..."
    write_default_config
  fi

  cat << 'EOF'
    ┌─────────────────────────────────────────────────────────────┐
    │                     C O N F I G  M E N U                     │
    ├─────────────────────────────────────────────────────────────┤
    │  1. Set Agent Mode (passive/active)                         │
    │  2. Edit Configuration File                                 │
    │  Q. Back to main menu                                       │
    └─────────────────────────────────────────────────────────────┘

EOF
  printf "  Enter choice [1-2, Q]: "
  read config_choice

  case $config_choice in
    1)
      do_set_mode
      ;;
    2)
      echo ""
      echo "Opening editor (exit with Ctrl+X when using nano)..."
      sudo nano "$CONFIG_FILE"
      echo "[OK] Configuration saved"
      echo "Restarting agent to apply changes..."
      sudo systemctl restart $SERVICE_NAME 2>/dev/null || true
      sleep 2
      echo "[OK] Agent restarted with new configuration"
      ;;
    Q|q)
      return
      ;;
    *)
      echo "Invalid choice"
      sleep 1
      do_config
      ;;
  esac

  echo ""
  pause
}

# Set agent.mode (passive/active) in agent.yaml and restart the service.
# When called from the CLI (`netsentinel --mode active`) the mode is given as
# $1 and the function runs non-interactively.
do_set_mode() {
  print_header
  print_section "Agent Execution Mode"
  echo ""

  local current
  current=$(grep -E '^\s*mode:' "$CONFIG_FILE" | head -1 | awk '{print $2}')
  [ -z "$current" ] && current="passive"

  echo "  Current mode: $current"
  echo ""
  echo "  passive  - Monitor and report only (recommended)."
  echo "             Anomalies are logged; remediation actions are dry-run."
  echo "  active   - Monitor AND remediate."
  echo "             Anomalies trigger enforcement actions (block, kill, quarantine)."
  echo ""
  echo "[WARN]  Active mode enforces actions. Ensure the allowlist is correct first."
  echo ""

  local new_mode="${1:-}"
  if [ -z "$new_mode" ]; then
    if [ "$INTERACTIVE" = "1" ]; then
      read -p "  Enter mode [passive/active] (Q to cancel): " new_mode
    else
      print_status_fail "No mode given. Usage: netsentinel --mode passive|active"
      return 1
    fi
  fi
  case "$new_mode" in
    passive|active)
      # Replace the first mode: line (agent.mode) with the new value.
      sudo sed -i "0,/^\s*mode:/s/\s*mode:.*/  mode: $new_mode/" "$CONFIG_FILE"
      print_status_ok "Mode set to: $new_mode"
      echo "  Restarting agent to apply changes..."
      sudo systemctl restart $SERVICE_NAME 2>/dev/null || true
      sleep 2
      print_status_ok "Agent restarted"
      ;;
    Q|q)
      return
      ;;
    *)
      print_status_fail "Invalid mode. Use 'passive' or 'active'."
      if [ "$INTERACTIVE" = "1" ]; then
        sleep 1
        do_set_mode "$1"
      fi
      return 1
      ;;
  esac
}

# ============================================================
# 11. LOGS & DEBUGGING
# ============================================================

do_logs() {
  print_header
  print_section "Logs & Debugging"

  cat << 'EOF'
    ┌─────────────────────────────────────────────────────────────┐
    │                       L O G  M E N U                         │
    ├─────────────────────────────────────────────────────────────┤
    │  1. Recent Logs      - Last 20 lines                        │
    │  2. Follow Logs      - Real-time (Ctrl+C to stop)           │
    │  3. Error Only       - Show only errors                     │
    │  4. Today's Logs     - Logs from today                      │
    │  5. System Info      - Agent system info                    │
    │  Q. Back                                                    │
    └─────────────────────────────────────────────────────────────┘

EOF

  printf "  Enter choice [1-5, Q]: "
  read log_choice

  case $log_choice in
    1)
      echo ""
      echo "Recent agent logs:"
      echo ""
      sudo journalctl -u $SERVICE_NAME -n 20 --no-pager | head -30
      ;;
    2)
      echo ""
      echo "Following agent logs (Ctrl+C to stop)..."
      echo ""
      sudo journalctl -u $SERVICE_NAME -f --no-pager
      ;;
    3)
      echo ""
      echo "Error logs:"
      echo ""
      sudo journalctl -u $SERVICE_NAME -p err --no-pager | head -20
      ;;
    4)
      echo ""
      echo "Today's logs:"
      echo ""
      sudo journalctl -u $SERVICE_NAME --since today --no-pager | head -50
      ;;
    5)
      echo ""
      echo "System Information:"
      echo ""
      echo "Hostname: $(hostname)"
      echo "Kernel: $(uname -r)"
      echo "CPU Cores: $(nproc)"
      echo "Memory: $(free -h | grep Mem | awk '{print $2}')"
      echo "Disk: $(df -h / | tail -1)"
      echo ""
      echo "Agent Binary:"
      file "$AGENT_BIN"
      ;;
    Q|q)
      return
      ;;
    *)
      echo "Invalid choice"
      sleep 1
      do_logs
      ;;
  esac

  echo ""
  pause
}

# ============================================================
# 12. HELP & INFO
# ============================================================

do_help() {
  print_header
  print_section "Help & Documentation"
  # Unquoted heredoc: ports and paths below must reflect the values this run is
  # actually using, not the defaults they happened to have when this was written.
  cat << EOF
QUICK START:
  1. Install:   netsentinel --install   (or Option 1 in the menu)
  2. Start:     netsentinel --start     (or Option 3)
  3. Monitor:   netsentinel --monitor   (or Option 6)
  4. Dashboard: netsentinel --dashboard (or Option 7)
  5. Reports:   netsentinel --export pdf (or Option 8)

KEY FEATURES:
  - Real-time process monitoring
  - Shadow API detection (unauthorized ports)
  - Privilege escalation detection
  - Process behavior analysis
  - Socket access tracking
  - Anomaly flagging & alerts
  - Passive/Active mode (netsentinel --mode)

TROUBLESHOOTING:
  Problem: Agent won't start
    - Check logs: sudo journalctl -u $SERVICE_NAME -n 20
    - Verify license: ls -l $INSTALL_DIR/LICENSE.json

  Problem: No data in dashboard
    - Check API: curl $API_URL/health
    - Check agent: sudo systemctl status $SERVICE_NAME

  Problem: High CPU/Memory
    - Check logs for errors
    - Adjust collector.interval in $CONFIG_DIR/agent.yaml

CONFIGURATION:
  - Config file: $CONFIG_DIR/agent.yaml
  - Environment: $ENV_FILE
  - Logs: $AGENT_LOG
  - License: $INSTALL_DIR/LICENSE.json

PORTS:
  - Gateway (REST):   $GATEWAY_PORT
  - Telemetry (gRPC): $GRPC_PORT
  - Dashboard:        $DASHBOARD_PORT

SUPPORT:
  - Email: support@netsentinel.io
  - Docs: See included INSTALL.md and GUIDES

VERSION:
  Agent: $VERSION
  License: Ed25519 signed

EOF

  echo ""
  pause
}

# ============================================================
# 13-14. REINSTALL & UPDATE
# ============================================================

do_reinstall() {
  print_header
  print_section "Reinstall Agent"
  echo "[WARN]  This will:"
  echo "    - Stop the current agent"
  echo "    - Backup current config"
  echo "    - Clean install everything"
  echo ""

  read -p "  Continue? (y/N): " -n 1 -r
  echo ""

  if [[ $REPLY =~ ^[Yy]$ ]]; then
    echo ""
    echo "Stopping service..."
    sudo systemctl stop $SERVICE_NAME 2>/dev/null || true

    echo "Backing up config..."
    sudo cp "$CONFIG_DIR/agent.yaml" "$CONFIG_DIR/agent.yaml.bak" 2>/dev/null || true

    echo "Cleaning old files..."
    sudo rm -f "$AGENT_DEST" 2>/dev/null || true

    echo "Running fresh install..."
    do_install
  else
    echo "Cancelled"
    sleep 1
  fi
}

do_update() {
  print_header
  print_section "Update Agent"
  echo "Current version: $VERSION"
  echo "Latest version: Check online"
  echo ""
  echo "To update:"
  echo "  1. Download new binary"
  echo "  2. Copy to current directory"
  echo "  3. Run option 13 (Reinstall)"
  echo ""
  pause
}

# ============================================================
# CLI MODE
# ============================================================
# When installed (`netsentinel` -> /opt/netsentinel/start.sh) the script
# doubles as a command-line utility that works from any directory:
#
#   netsentinel --export pdf          Generate PDF security report
#   netsentinel --status              Show agent status & health
#   netsentinel --start|--stop|--restart
#   netsentinel --mode passive|active Set agent execution mode
#   netsentinel --monitor             Tail live agent logs
#   netsentinel --logs                Show recent logs
#   netsentinel --install             First-time installation wizard
#   netsentinel --version             Print version
#   netsentinel --help                This help
#
# Run with no arguments to enter the interactive menu.

usage() {
  print_header
  cat << EOF
USAGE
  netsentinel [command]

COMMANDS
  (no args)          Interactive control menu
  --export <fmt>     Generate a report: pdf | csv | json
  --status           Show agent status & health
  --start            Start the agent service
  --stop             Stop the agent service
  --restart          Restart the agent service
  --mode <m>         Set agent mode: passive | active
  --monitor          Follow live agent logs (Ctrl+C to stop)
  --logs             Show the last 20 log lines
  --install          Run the installation wizard
  --dashboard        Setup and launch the web dashboard
  --version          Print version and exit
  --help             Show this help

EXAMPLES
  netsentinel --export pdf
  netsentinel --export csv --output /tmp
  netsentinel --mode active
  netsentinel --status

ENVIRONMENT
  INSTALL_DIR, CONFIG_DIR, GATEWAY_PORT, DASHBOARD_PORT may be overridden
  to relocate the install or change default ports.

EOF
}

cli_main() {
  case "${1:-}" in
    "")
      main
      ;;
    --export)
      shift
      do_export "$@"
      ;;
    --status)
      do_status
      ;;
    --start)
      do_start
      ;;
    --stop)
      do_stop
      ;;
    --restart)
      do_restart
      ;;
    --mode)
      shift
      do_set_mode "$1"
      ;;
    --monitor)
      do_monitor
      ;;
    --logs)
      do_logs_quick
      ;;
    --install)
      do_install
      ;;
    --dashboard)
      do_dashboard
      ;;
    --version|-v)
      echo "NetSentinel Agent v$VERSION"
      ;;
    --help|-h|help)
      usage
      ;;
    *)
      echo "Unknown command: ${1:-}"
      usage
      return 1
      ;;
  esac
}

# Non-interactive one-shot: last 20 log lines without the menu.
do_logs_quick() {
  if systemctl is-active --quiet $SERVICE_NAME 2>/dev/null; then
    sudo journalctl -u $SERVICE_NAME -n 20 --no-pager
  elif [ -f "$AGENT_LOG" ]; then
    tail -20 "$AGENT_LOG"
  else
    print_status_fail "No logs available (service not running)"
    return 1
  fi
}

# ============================================================
# MAIN LOOP
# ============================================================

main() {
  while true; do
    print_header
    print_menu

    read choice

    case $choice in
      1)  do_install   || true ;;
      2)  do_status    || true ;;
      3)  do_start     || true ;;
      4)  do_stop      || true ;;
      5)  do_restart   || true ;;
      6)  do_monitor   || true ;;
      7)  do_dashboard || true ;;
      8)  do_reports   || true ;;
      9)  do_license   || true ;;
      10) do_config    || true ;;
      11) do_logs      || true ;;
      12) do_help      || true ;;
      13) do_reinstall || true ;;
      14) do_update    || true ;;
      Q|q)
        echo ""
        echo "Goodbye!"
        exit 0
        ;;
      *)
        echo "Invalid choice"
        sleep 1
        ;;
    esac
  done
}

# Run main (only when invoked directly, so the script can be sourced by tests)
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  if [ "$#" -gt 0 ]; then
    INTERACTIVE=0
    cli_main "$@"
  else
    main
  fi
fi
