#!/bin/bash
# NetSentinel Agent Installer
# Usage: curl -sSL https://releases.netsentinel.io/install | sh
# Or: bash scripts/install.sh

set -e

INSTALL_DIR="${INSTALL_DIR:-/opt/netsentinel}"
CONFIG_DIR="${CONFIG_DIR:-/etc/netsentinel}"
LOG_DIR="${LOG_DIR:-/var/log/netsentinel}"
SERVICE_NAME="netsentinel-agent"
BINARY_NAME="netsentinel-agent"

COLOR_RED='\033[0;31m'
COLOR_GREEN='\033[0;32m'
COLOR_YELLOW='\033[1;33m'
COLOR_NC='\033[0m'

log_info() {
    echo -e "${COLOR_GREEN}[INFO]${COLOR_NC} $*"
}

log_warn() {
    echo -e "${COLOR_YELLOW}[WARN]${COLOR_NC} $*"
}

log_error() {
    echo -e "${COLOR_RED}[ERROR]${COLOR_NC} $*"
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This installer must be run as root"
        exit 1
    fi
}

detect_os() {
    if [[ "$OSTYPE" == "linux-gnu"* ]]; then
        if grep -q "^NAME=\"Ubuntu\"" /etc/os-release 2>/dev/null; then
            OS="ubuntu"
        elif grep -q "^ID=\"debian\"" /etc/os-release 2>/dev/null; then
            OS="debian"
        elif grep -q "^ID=\"centos\"" /etc/os-release 2>/dev/null; then
            OS="centos"
        elif grep -q "^ID=\"rhel\"" /etc/os-release 2>/dev/null; then
            OS="rhel"
        else
            OS="linux"
        fi
    else
        log_error "Unsupported OS: $OSTYPE"
        exit 1
    fi
    log_info "Detected OS: $OS"
}

detect_arch() {
    local ARCH=$(uname -m)

    case "$ARCH" in
        x86_64|amd64)
            ARCH="amd64"
            ;;
        aarch64|arm64)
            ARCH="arm64"
            ;;
        armv7l|armv6l)
            ARCH="arm"
            ;;
        *)
            log_error "Unsupported architecture: $ARCH"
            exit 1
            ;;
    esac

    log_info "Detected architecture: $ARCH"
}

download_binary() {
    local VERSION="${VERSION:-latest}"

    local URL="https://releases.netsentinel.io/netsentinel-agent-${VERSION}-linux-${ARCH}"

    log_info "Downloading NetSentinel Agent from $URL"

    # Create temp directory for download
    local TEMP_DIR=$(mktemp -d)
    trap "rm -rf $TEMP_DIR" EXIT

    if ! curl -sSL --progress-bar -o "$TEMP_DIR/$BINARY_NAME" "$URL"; then
        log_error "Failed to download agent"
        exit 1
    fi

    chmod +x "$TEMP_DIR/$BINARY_NAME"

    # Verify binary is executable
    if ! file "$TEMP_DIR/$BINARY_NAME" | grep -q "ELF"; then
        log_error "Downloaded file is not a valid ELF binary"
        exit 1
    fi

    # Move binary to final location
    mkdir -p "$INSTALL_DIR"
    mv "$TEMP_DIR/$BINARY_NAME" "$INSTALL_DIR/$BINARY_NAME"

    log_info "Binary installed to $INSTALL_DIR/$BINARY_NAME"
}

create_config() {
    mkdir -p "$CONFIG_DIR"

    # Backup existing config
    if [[ -f "$CONFIG_DIR/config.json" ]]; then
        log_warn "Config already exists at $CONFIG_DIR/config.json"
        cp "$CONFIG_DIR/config.json" "$CONFIG_DIR/config.json.backup.$(date +%s)"
        log_info "Backed up to $CONFIG_DIR/config.json.backup.*"
        return
    fi

    # Prompt for required settings or use environment variables
    SERVER_URL="${SERVER_URL:-}"
    API_TOKEN="${API_TOKEN:-}"

    if [[ -z "$SERVER_URL" ]]; then
        read -p "Enter Ingestion Server URL (e.g., https://netsentinel.example.com): " SERVER_URL
    fi

    if [[ -z "$API_TOKEN" ]]; then
        read -p "Enter API Token (or press Enter to generate): " API_TOKEN
    fi

    if [[ -z "$API_TOKEN" ]]; then
        API_TOKEN=$(openssl rand -hex 16 2>/dev/null || python3 -c "import secrets; print(secrets.token_hex(16))" || dd if=/dev/urandom bs=1 count=16 2>/dev/null | xxd -p)
        log_info "Generated API token: $API_TOKEN"
    fi

    # Generate machine UUID
    MACHINE_UUID=$(cat /etc/machine-id 2>/dev/null || uuidgen 2>/dev/null || echo "unknown-$(date +%s)")

    cat > "$CONFIG_DIR/config.json" <<EOF
{
  "agent_id": "$MACHINE_UUID",
  "server_url": "$SERVER_URL",
  "api_token": "$API_TOKEN",
  "collection_interval": "30s",
  "collection_timeout": "10s",
  "nginx_config_dirs": ["/etc/nginx/sites-enabled", "/etc/nginx/conf.d"],
  "log_level": "info",
  "log_path": "$LOG_DIR/agent.log"
}
EOF

    chmod 600 "$CONFIG_DIR/config.json"
    log_info "Created config at $CONFIG_DIR/config.json"
    log_info "Agent ID: $MACHINE_UUID"
    log_info "Server URL: $SERVER_URL"
    log_info "API Token: $API_TOKEN (save this, it won't be shown again)"
}

create_systemd_service() {
    log_info "Creating systemd service..."

    cat > /etc/systemd/system/${SERVICE_NAME}.service <<'SYSTEMD_EOF'
[Unit]
Description=NetSentinel Security Agent
Documentation=https://docs.netsentinel.io
After=network.target

[Service]
Type=simple
ExecStart=/opt/netsentinel/netsentinel-agent -config /etc/netsentinel/config.json
Restart=on-failure
RestartSec=30s
StandardOutput=journal
StandardError=journal
SyslogIdentifier=netsentinel-agent
User=root
Group=root

# Security hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ProtectKernelTunables=true
ProtectControlGroups=true
ProtectKernelModules=true
RestrictRealtime=true
RestrictNamespaces=true
RestrictSUIDSGID=true
LockPersonality=true
MemoryDenyWriteExecute=true
RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6

# Resource limits
MemoryMax=100M
CPUQuota=50%

# Required for /proc access
CapabilityBoundingSet=CAP_SYS_PTRACE CAP_SYS_ADMIN
AmbientCapabilities=CAP_SYS_PTRACE CAP_SYS_ADMIN

[Install]
WantedBy=multi-user.target
SYSTEMD_EOF

    systemctl daemon-reload
    log_info "Systemd service created"
}

create_log_dir() {
    mkdir -p "$LOG_DIR"
    chmod 755 "$LOG_DIR"
    log_info "Log directory created at $LOG_DIR"
}

install_nginx_allowlist() {
    if ! command -v nginx &> /dev/null; then
        log_warn "Nginx not found, skipping default Nginx allowlist setup"
        return
    fi

    mkdir -p "$CONFIG_DIR/allowlists"

    if [[ -f "$CONFIG_DIR/allowlists/default.json" ]]; then
        log_warn "Default allowlist already exists"
        return
    fi

    cat > "$CONFIG_DIR/allowlists/default.json" <<'ALLOWLIST_EOF'
[
  {
    "binary_path": "/usr/sbin/nginx",
    "user": "www-data",
    "ports": [80, 443],
    "notes": "Nginx reverse proxy (default HTTP/HTTPS ports)"
  },
  {
    "binary_path": "/usr/bin/nginx",
    "user": "www-data",
    "ports": [80, 443],
    "notes": "Nginx reverse proxy alternative path"
  }
]
ALLOWLIST_EOF

    log_info "Created default allowlist for Nginx at $CONFIG_DIR/allowlists/default.json"
}

enable_service() {
    systemctl enable "$SERVICE_NAME"
    log_info "Enabled $SERVICE_NAME on boot"
}

start_service() {
    if systemctl start "$SERVICE_NAME"; then
        log_info "Started $SERVICE_NAME"
    else
        log_error "Failed to start $SERVICE_NAME"
        systemctl status "$SERVICE_NAME" || true
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager || true
        exit 1
    fi
}

verify_installation() {
    sleep 2

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_info "Agent is running successfully"

        echo ""
        echo "=========================================="
        echo "NetSentinel Installation Complete!"
        echo "=========================================="
        echo ""
        systemctl status "$SERVICE_NAME" --no-pager || true
        echo ""
        log_info "Configuration: $CONFIG_DIR/config.json"
        log_info "Logs: $LOG_DIR/agent.log"
        log_info "View logs: journalctl -u $SERVICE_NAME -f"
    else
        log_error "Agent failed to start"
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager || true
        exit 1
    fi
}

main() {
    echo "=================================="
    echo "NetSentinel Agent Installer"
    echo "=================================="
    echo ""

    check_root
    detect_os
    detect_arch
    download_binary
    create_config
    create_log_dir
    create_systemd_service
    install_nginx_allowlist
    enable_service
    start_service
    verify_installation

    echo ""
    log_info "NetSentinel Agent installed and configured successfully!"
    echo ""
}

main "$@"
