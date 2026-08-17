#!/bin/bash

###############################################################################
# NetSentinel Management & Control Center
# Single command for install, monitor, manage, and operate NetSentinel
# Usage: ./start.sh [--interactive|--install|--status|--help]
###############################################################################

set -e

# Color codes for beautiful terminal output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
MAGENTA='\033[0;35m'
CYAN='\033[0;36m'
WHITE='\033[1;37m'
GRAY='\033[0;37m'
NC='\033[0m' # No Color
BOLD='\033[1m'

# Configuration
INSTALL_DIR="/opt/netsentinel"
CONFIG_DIR="/etc/netsentinel"
LOG_DIR="/var/log/netsentinel"
LICENSE_FILE="${CONFIG_DIR}/license.json"
CONFIG_FILE="${CONFIG_DIR}/agent.yaml"
BINARY="${INSTALL_DIR}/agent"
SERVICE_NAME="netsentinel"
DASHBOARD_PORT=3000
API_PORT=8080

###############################################################################
# Utility Functions
###############################################################################

log_info() {
    echo -e "${BLUE}[INFO]${NC} $*"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $*"
}

log_warning() {
    echo -e "${YELLOW}[⚠]${NC} $*"
}

log_error() {
    echo -e "${RED}[✗]${NC} $*"
}

log_header() {
    echo ""
    echo -e "${BOLD}${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo -e "${BOLD}${CYAN}  $*${NC}"
    echo -e "${BOLD}${CYAN}═══════════════════════════════════════════════════════════════${NC}"
    echo ""
}

log_section() {
    echo ""
    echo -e "${MAGENTA}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${MAGENTA} $*${NC}"
    echo -e "${MAGENTA}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""
}

spinner() {
    local pid=$1
    local delay=0.1
    local spinstr='|/-\'
    while kill -0 $pid 2>/dev/null; do
        local temp=${spinstr#?}
        printf " [%c]  " "$spinstr"
        spinstr=$temp${spinstr%"$temp"}
        sleep $delay
        printf "\b\b\b\b\b\b"
    done
    printf "    \b\b\b\b"
}

check_root() {
    if [[ $EUID -ne 0 ]]; then
        log_error "This operation requires root privileges"
        echo "Run with: sudo ./start.sh"
        exit 1
    fi
}

check_installed() {
    if [[ ! -f "$BINARY" ]]; then
        log_error "NetSentinel not installed at $BINARY"
        log_info "Run: sudo ./start.sh --install"
        return 1
    fi
    return 0
}

check_systemd() {
    if ! command -v systemctl &> /dev/null; then
        log_error "systemd not found"
        return 1
    fi
    return 0
}

pause_menu() {
    echo ""
    read -p "Press Enter to continue..."
}

###############################################################################
# Menu System
###############################################################################

show_main_menu() {
    clear
    log_header "NetSentinel Control Center"

    echo -e "${WHITE}Select an option:${NC}"
    echo ""
    echo -e "${GREEN}1.${NC}  🚀 Install / Setup"
    echo -e "${GREEN}2.${NC}  📊 Status & Health"
    echo -e "${GREEN}3.${NC}  ▶️  Start Service"
    echo -e "${GREEN}4.${NC}  ⏹️  Stop Service"
    echo -e "${GREEN}5.${NC}  🔄 Restart Service"
    echo -e "${GREEN}6.${NC}  📈 Live Monitor"
    echo -e "${GREEN}7.${NC}  🌐 Dashboard (Web UI)"
    echo -e "${GREEN}8.${NC}  📄 Export & Reports"
    echo -e "${GREEN}9.${NC}  🔑 License Management"
    echo -e "${GREEN}10.${NC} ⚙️  Configuration"
    echo -e "${GREEN}11.${NC} 📋 Logs & Debugging"
    echo -e "${GREEN}12.${NC} ℹ️  Help & Info"
    echo -e "${GREEN}13.${NC} 🔄 Reinstall"
    echo -e "${GREEN}14.${NC} ⬆️  Update Version"
    echo -e "${RED}0.${NC}  Exit"
    echo ""
    read -p "Enter choice [0-14]: " choice
}

###############################################################################
# Installation & Setup
###############################################################################

install_netsentinel() {
    log_header "NetSentinel Installation Wizard"

    check_root || return 1

    # Check if already installed
    if [[ -f "$BINARY" ]]; then
        log_warning "NetSentinel appears to be already installed"
        read -p "Continue with reinstall? (y/N): " -n 1 -r
        echo
        [[ ! $REPLY =~ ^[Yy]$ ]] && return 0
    fi

    # Step 1: Check license file
    log_section "Step 1: License Verification"
    if [[ ! -f "$LICENSE_FILE" ]]; then
        log_error "License file not found at $LICENSE_FILE"
        echo ""
        log_info "Please provide your license file:"
        read -p "Path to LICENSE.json: " license_path

        if [[ ! -f "$license_path" ]]; then
            log_error "File not found: $license_path"
            return 1
        fi

        log_info "Copying license file..."
        mkdir -p "$CONFIG_DIR"
        cp "$license_path" "$LICENSE_FILE"
        chmod 600 "$LICENSE_FILE"
        log_success "License installed"
    else
        log_success "License file found: $LICENSE_FILE"
    fi

    # Step 2: Check binary
    log_section "Step 2: Binary Installation"
    if [[ ! -f "$BINARY" ]]; then
        log_error "Binary not found"
        echo ""
        log_info "Please provide the NetSentinel agent binary:"
        read -p "Path to netsentinel-agent-linux-amd64: " binary_path

        if [[ ! -f "$binary_path" ]]; then
            log_error "File not found: $binary_path"
            return 1
        fi

        log_info "Installing binary..."
        mkdir -p "$INSTALL_DIR"
        cp "$binary_path" "$BINARY"
        chmod +x "$BINARY"
        log_success "Binary installed to $BINARY"
    else
        log_success "Binary found: $BINARY"
    fi

    # Step 3: Verify license
    log_section "Step 3: License Verification"
    log_info "Verifying license..."
    if "$BINARY" -license "$LICENSE_FILE" -v 2>&1 | grep -q "License Verification PASSED"; then
        log_success "License verification PASSED"
    else
        log_error "License verification FAILED"
        log_info "Make sure your license is valid and not expired"
        return 1
    fi

    # Step 4: Create config (if needed)
    log_section "Step 4: Configuration"
    if [[ ! -f "$CONFIG_FILE" ]]; then
        log_info "Creating default configuration..."
        mkdir -p "$CONFIG_DIR"
        cat > "$CONFIG_FILE" << 'EOF'
agent:
  verbose: false
  hostname: auto
  mode: passive

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

dashboard:
  port: 3000
  auth_enabled: false
EOF
        log_success "Configuration created at $CONFIG_FILE"
    else
        log_success "Configuration exists at $CONFIG_FILE"
    fi

    # Step 5: Setup systemd service
    log_section "Step 5: Systemd Service Setup"
    read -p "Setup auto-start service? (Y/n): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Nn]$ ]]; then
        log_info "Creating systemd service..."
        check_root || return 1

        cat > /etc/systemd/system/netsentinel.service << EOF
[Unit]
Description=NetSentinel Security Agent
After=network.target

[Service]
Type=simple
User=root
ExecStart=$BINARY -license $LICENSE_FILE
Restart=always
RestartSec=10
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

        systemctl daemon-reload
        log_success "Systemd service created"

        read -p "Enable and start service now? (Y/n): " -n 1 -r
        echo
        if [[ ! $REPLY =~ ^[Nn]$ ]]; then
            systemctl enable "$SERVICE_NAME"
            systemctl start "$SERVICE_NAME"
            sleep 2
            log_success "Service started"
        fi
    fi

    log_section "Installation Complete!"
    log_success "NetSentinel is ready"
    echo ""
    log_info "Next steps:"
    echo "  1. Check status: sudo ./start.sh --status"
    echo "  2. View dashboard: http://localhost:3000"
    echo "  3. Check logs: journalctl -u netsentinel -f"
    echo ""
    pause_menu
}

###############################################################################
# Status & Health
###############################################################################

show_status() {
    log_header "NetSentinel System Status"

    echo -e "${WHITE}Installation Status:${NC}"
    if [[ -f "$BINARY" ]]; then
        echo -e "  ${GREEN}✓${NC} Agent binary: $BINARY"
        local size=$(du -h "$BINARY" | cut -f1)
        echo -e "    Size: $size"
    else
        echo -e "  ${RED}✗${NC} Agent binary: NOT INSTALLED"
    fi

    if [[ -f "$LICENSE_FILE" ]]; then
        echo -e "  ${GREEN}✓${NC} License file: $LICENSE_FILE"
        local company=$(jq -r '.company_id' "$LICENSE_FILE" 2>/dev/null || echo "unknown")
        local expires=$(jq -r '.expires_at' "$LICENSE_FILE" 2>/dev/null || echo "unknown")
        if [[ "$company" != "unknown" ]]; then
            echo -e "    Company: $company"
            echo -e "    Expires: $(date -d @$expires 2>/dev/null || echo 'unknown')"
        fi
    else
        echo -e "  ${RED}✗${NC} License file: NOT FOUND"
    fi

    if [[ -f "$CONFIG_FILE" ]]; then
        echo -e "  ${GREEN}✓${NC} Configuration: $CONFIG_FILE"
    else
        echo -e "  ${YELLOW}~${NC} Configuration: DEFAULT (will be created)"
    fi

    echo ""
    echo -e "${WHITE}Service Status:${NC}"
    if check_systemd; then
        local status=$(systemctl is-active "$SERVICE_NAME" 2>/dev/null || echo "inactive")
        if [[ "$status" == "active" ]]; then
            echo -e "  ${GREEN}✓${NC} Service: RUNNING"
            systemctl status "$SERVICE_NAME" --no-pager -n 5 | tail -4 | sed 's/^/    /'

            local pid=$(pgrep -f "$BINARY" || echo "")
            if [[ -n "$pid" ]]; then
                echo -e "    PID: $pid"
                local memory=$(ps -p "$pid" -o rss= 2>/dev/null || echo "N/A")
                if [[ "$memory" != "N/A" ]]; then
                    echo -e "    Memory: $((memory/1024))MB"
                fi
            fi
        else
            echo -e "  ${YELLOW}~${NC} Service: INACTIVE"
        fi
    else
        echo -e "  ${RED}✗${NC} systemd: NOT AVAILABLE"
    fi

    echo ""
    echo -e "${WHITE}Network Status:${NC}"
    if netstat -tuln 2>/dev/null | grep -q ":$API_PORT "; then
        echo -e "  ${GREEN}✓${NC} API Port ($API_PORT): LISTENING"
    else
        echo -e "  ${YELLOW}~${NC} API Port ($API_PORT): NOT LISTENING"
    fi

    if netstat -tuln 2>/dev/null | grep -q ":$DASHBOARD_PORT "; then
        echo -e "  ${GREEN}✓${NC} Dashboard Port ($DASHBOARD_PORT): LISTENING"
    else
        echo -e "  ${YELLOW}~${NC} Dashboard Port ($DASHBOARD_PORT): NOT LISTENING"
    fi

    echo ""
    echo -e "${WHITE}Logs (Last 5 lines):${NC}"
    if check_systemd; then
        journalctl -u "$SERVICE_NAME" -n 5 --no-pager 2>/dev/null | sed 's/^/  /'
    elif [[ -d "$LOG_DIR" ]]; then
        tail -5 "$LOG_DIR"/*.log 2>/dev/null | sed 's/^/  /' || echo "  No logs found"
    fi

    echo ""
    pause_menu
}

###############################################################################
# Service Control
###############################################################################

start_service() {
    log_header "Starting NetSentinel Service"

    check_root || return 1
    check_installed || return 1
    check_systemd || return 1

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_warning "Service is already running"
        pause_menu
        return 0
    fi

    log_info "Starting service..."
    systemctl start "$SERVICE_NAME"

    # Wait for service to start
    sleep 2

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_success "Service started successfully"
    else
        log_error "Failed to start service"
        log_info "Check logs: journalctl -u netsentinel -n 20"
    fi

    pause_menu
}

stop_service() {
    log_header "Stopping NetSentinel Service"

    check_root || return 1
    check_systemd || return 1

    if ! systemctl is-active --quiet "$SERVICE_NAME"; then
        log_warning "Service is not running"
        pause_menu
        return 0
    fi

    read -p "Stop the NetSentinel service? (y/N): " -n 1 -r
    echo
    [[ ! $REPLY =~ ^[Yy]$ ]] && return 0

    log_info "Stopping service..."
    systemctl stop "$SERVICE_NAME"

    sleep 1

    if ! systemctl is-active --quiet "$SERVICE_NAME"; then
        log_success "Service stopped"
    else
        log_error "Failed to stop service"
    fi

    pause_menu
}

restart_service() {
    log_header "Restarting NetSentinel Service"

    check_root || return 1
    check_installed || return 1
    check_systemd || return 1

    log_info "Restarting service..."
    systemctl restart "$SERVICE_NAME"

    sleep 2

    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_success "Service restarted successfully"
    else
        log_error "Failed to restart service"
    fi

    pause_menu
}

###############################################################################
# Live Monitor
###############################################################################

live_monitor() {
    log_header "NetSentinel Live Monitor"

    check_installed || return 1

    log_info "Displaying live logs (Press Ctrl+C to exit)..."
    echo ""

    if check_systemd; then
        journalctl -u "$SERVICE_NAME" -f --no-pager
    else
        log_error "systemd not available for live monitoring"
        pause_menu
    fi
}

###############################################################################
# Dashboard
###############################################################################

open_dashboard() {
    log_header "NetSentinel Dashboard"

    check_installed || return 1

    echo -e "${WHITE}Dashboard URL:${NC}"
    echo -e "  ${CYAN}http://localhost:$DASHBOARD_PORT${NC}"
    echo ""

    read -p "Open dashboard in browser? (Y/n): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Nn]$ ]]; then
        if command -v xdg-open &> /dev/null; then
            xdg-open "http://localhost:$DASHBOARD_PORT" &
        elif command -v open &> /dev/null; then
            open "http://localhost:$DASHBOARD_PORT" &
        else
            log_warning "Could not open browser automatically"
            log_info "Please visit: http://localhost:$DASHBOARD_PORT"
        fi
    fi

    pause_menu
}

###############################################################################
# Export & Reports
###############################################################################

# Resolve the agent binary: prefer installed path, fall back to the package's
# netsentinel-agent-linux-amd64 in the same directory as this script.
resolve_binary() {
    if [[ -x "$BINARY" ]]; then
        echo "$BINARY"
    elif [[ -x "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/netsentinel-agent-linux-amd64" ]]; then
        echo "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/netsentinel-agent-linux-amd64"
    else
        echo ""
    fi
}

export_menu() {
    clear
    log_header "Export & Reports"

    echo -e "${WHITE}Select export type:${NC}"
    echo ""
    echo -e "${GREEN}1.${NC}  Generate PDF Audit Report"
    echo -e "${GREEN}2.${NC}  Export JSON Snapshots"
    echo -e "${GREEN}3.${NC}  Export CSV Data"
    echo -e "${GREEN}4.${NC}  Export SIEM Format"
    echo -e "${RED}0.${NC}  Back to Main Menu"
    echo ""
    read -p "Enter choice [0-4]: " export_choice

    case $export_choice in
        1) generate_pdf_report ;;
        2) export_json ;;
        3) export_csv ;;
        4) export_siem ;;
        0) return ;;
        *) log_error "Invalid choice"; pause_menu ;;
    esac
}

generate_pdf_report() {
    log_section "Generate PDF Audit Report"

    read -p "Report title [NetSentinel Audit Report]: " title
    title=${title:-"NetSentinel Audit Report"}

    read -p "Date range (days back) [1-30]: " days
    days=${days:-7}

    local bin
    bin=$(resolve_binary)
    if [[ -z "$bin" ]]; then
        log_error "NetSentinel binary not found"
        log_info "Install it first (./start.sh --install) or place netsentinel-agent-linux-amd64 next to this script"
        pause_menu
        return 1
    fi

    log_info "Generating PDF report..."
    log_info "Title: $title"
    log_info "Period: Last $days days"

    # Real report generation from the live-collected snapshot
    local output="/tmp/netsentinel-report-$(date +%Y%m%d-%H%M%S).pdf"

    if "$bin" export --format pdf --output "$output"; then
        log_success "Report generated: $output"
        echo -e "  ${CYAN}File: $output${NC}"
        echo -e "  ${CYAN}Size: $(du -h "$output" | cut -f1)${NC}"
        echo ""
    else
        log_error "Report generation failed"
    fi

    pause_menu
}

export_json() {
    log_section "Export JSON Snapshots"

    local bin
    bin=$(resolve_binary)
    if [[ -z "$bin" ]]; then
        log_error "NetSentinel binary not found"
        pause_menu
        return 1
    fi

    local output="/tmp/netsentinel-snapshots-$(date +%Y%m%d-%H%M%S).json"

    log_info "Exporting live snapshot to JSON..."

    if "$bin" export --format json --output "$output"; then
        log_success "Snapshots exported: $output"
        echo -e "  ${CYAN}File: $output${NC}"
        echo ""
    else
        log_error "JSON export failed"
    fi

    pause_menu
}

export_csv() {
    log_section "Export CSV Data"

    local bin
    bin=$(resolve_binary)
    if [[ -z "$bin" ]]; then
        log_error "NetSentinel binary not found"
        pause_menu
        return 1
    fi

    local output="/tmp/netsentinel-data-$(date +%Y%m%d-%H%M%S).csv"

    log_info "Exporting live data to CSV..."

    if "$bin" export --format csv --output "$output"; then
        log_success "Data exported: $output"
        echo -e "  ${CYAN}File: $output${NC}"
        echo ""
    else
        log_error "CSV export failed"
    fi

    pause_menu
}

export_siem() {
    log_section "Export SIEM Format"

    log_info "Configuring SIEM export..."
    log_info "Supported: Splunk, ELK, Datadog, New Relic"
    echo ""

    echo -e "${WHITE}SIEM Integration Examples:${NC}"
    echo ""
    echo -e "${CYAN}1. Splunk HTTP Event Collector:${NC}"
    echo "   curl -k https://splunk.internal:8088/services/collector \\"
    echo "     -H 'Authorization: Splunk YOUR-TOKEN' \\"
    echo "     -d '{\"event\": \"netsentinel snapshot\"}'"
    echo ""
    echo -e "${CYAN}2. Datadog Agent:${NC}"
    echo "   logs:"
    echo "     - type: file"
    echo "       path: /var/log/netsentinel/agent.log"
    echo "       service: netsentinel"
    echo "       source: go"
    echo ""
    echo -e "${CYAN}3. Generic Webhook:${NC}"
    echo "   Edit /etc/netsentinel/agent.yaml:"
    echo "   export:"
    echo "     siem_webhook: https://your-siem.com/webhook"
    echo ""

    pause_menu
}

###############################################################################
# License Management
###############################################################################

license_menu() {
    clear
    log_header "License Management"

    echo -e "${WHITE}Select option:${NC}"
    echo ""
    echo -e "${GREEN}1.${NC}  View Current License"
    echo -e "${GREEN}2.${NC}  Renew License"
    echo -e "${GREEN}3.${NC}  Upload New License"
    echo -e "${GREEN}4.${NC}  License Info"
    echo -e "${RED}0.${NC}  Back to Main Menu"
    echo ""
    read -p "Enter choice [0-4]: " license_choice

    case $license_choice in
        1) view_license ;;
        2) renew_license ;;
        3) upload_license ;;
        4) license_info ;;
        0) return ;;
        *) log_error "Invalid choice"; pause_menu ;;
    esac
}

view_license() {
    log_section "Current License"

    if [[ ! -f "$LICENSE_FILE" ]]; then
        log_error "License file not found: $LICENSE_FILE"
        pause_menu
        return 1
    fi

    echo -e "${WHITE}License Details:${NC}"
    echo ""
    jq . "$LICENSE_FILE" 2>/dev/null | sed 's/^/  /' || cat "$LICENSE_FILE" | sed 's/^/  /'

    echo ""
    pause_menu
}

renew_license() {
    log_section "Renew License"

    check_root || return 1

    log_warning "To renew your license:"
    echo ""
    echo "1. Contact NetSentinel support: support@netsentinel.io"
    echo "2. Provide your company ID: $(jq -r '.company_id' "$LICENSE_FILE" 2>/dev/null || echo 'unknown')"
    echo "3. Receive new LICENSE.json file"
    echo "4. Upload using option 3 in this menu"
    echo ""

    pause_menu
}

upload_license() {
    log_section "Upload New License"

    check_root || return 1

    echo "Provide path to new license file:"
    read -p "Path to LICENSE.json: " new_license

    if [[ ! -f "$new_license" ]]; then
        log_error "File not found: $new_license"
        pause_menu
        return 1
    fi

    log_info "Verifying new license..."
    if "$BINARY" -license "$new_license" -v 2>&1 | grep -q "License Verification PASSED"; then
        log_info "License verified. Installing..."
        mkdir -p "$CONFIG_DIR"
        cp "$new_license" "$LICENSE_FILE"
        chmod 600 "$LICENSE_FILE"
        log_success "License updated"

        log_info "Restarting service..."
        if check_systemd; then
            systemctl restart "$SERVICE_NAME"
            sleep 2
            log_success "Service restarted with new license"
        fi
    else
        log_error "License verification failed"
        log_info "Make sure the license file is valid and not expired"
    fi

    pause_menu
}

license_info() {
    log_section "License Information"

    if [[ ! -f "$LICENSE_FILE" ]]; then
        log_error "License file not found"
        pause_menu
        return 1
    fi

    local company=$(jq -r '.company_id' "$LICENSE_FILE" 2>/dev/null || echo "unknown")
    local key=$(jq -r '.license_key' "$LICENSE_FILE" 2>/dev/null || echo "unknown")
    local nodes=$(jq -r '.max_nodes' "$LICENSE_FILE" 2>/dev/null || echo "unknown")
    local expires=$(jq -r '.expires_at' "$LICENSE_FILE" 2>/dev/null || echo "unknown")

    echo -e "${WHITE}License Summary:${NC}"
    echo ""
    echo -e "  ${CYAN}Company ID:${NC}     $company"
    echo -e "  ${CYAN}License Key:${NC}    $key"
    echo -e "  ${CYAN}Max Nodes:${NC}      $nodes"

    if [[ "$expires" != "unknown" ]]; then
        local exp_date=$(date -d @"$expires" '+%Y-%m-%d %H:%M:%S UTC' 2>/dev/null || echo "unknown")
        local exp_remaining=$(( ($expires - $(date +%s)) / 86400 ))
        echo -e "  ${CYAN}Expires:${NC}       $exp_date"
        if [[ $exp_remaining -gt 0 ]]; then
            echo -e "  ${GREEN}Days Left:${NC}      $exp_remaining days"
        else
            echo -e "  ${RED}Status:${NC}        EXPIRED"
        fi
    fi

    echo ""
    pause_menu
}

###############################################################################
# Configuration Management
###############################################################################

config_menu() {
    clear
    log_header "Configuration Management"

    echo -e "${WHITE}Select option:${NC}"
    echo ""
    echo -e "${GREEN}1.${NC}  View Configuration"
    echo -e "${GREEN}2.${NC}  Edit Configuration"
    echo -e "${GREEN}3.${NC}  Reset to Defaults"
    echo -e "${GREEN}4.${NC}  View Advanced Settings"
    echo -e "${GREEN}5.${NC}  Set Agent Mode (passive/active)"
    echo -e "${RED}0.${NC}  Back to Main Menu"
    echo ""
    read -p "Enter choice [0-5]: " config_choice

    case $config_choice in
        1) view_config ;;
        2) edit_config ;;
        3) reset_config ;;
        4) advanced_config ;;
        5) set_agent_mode ;;
        0) return ;;
        *) log_error "Invalid choice"; pause_menu ;;
    esac
}

view_config() {
    log_section "Current Configuration"

    if [[ ! -f "$CONFIG_FILE" ]]; then
        log_warning "Configuration file not found. Using defaults."
        pause_menu
        return 0
    fi

    echo -e "${WHITE}File: $CONFIG_FILE${NC}"
    echo ""
    cat "$CONFIG_FILE" | sed 's/^/  /'

    echo ""
    pause_menu
}

edit_config() {
    log_section "Edit Configuration"

    check_root || return 1

    if [[ ! -f "$CONFIG_FILE" ]]; then
        mkdir -p "$CONFIG_DIR"
        cat > "$CONFIG_FILE" << 'EOF'
agent:
  verbose: false
  hostname: auto
  mode: passive

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

dashboard:
  port: 3000
  auth_enabled: false
EOF
        log_success "Created default configuration"
    fi

    log_info "Opening editor: $CONFIG_FILE"
    ${EDITOR:-nano} "$CONFIG_FILE"

    log_info "Restarting service to apply changes..."
    if check_systemd; then
        systemctl restart "$SERVICE_NAME"
        sleep 2
        log_success "Service restarted with new configuration"
    fi

    pause_menu
}

reset_config() {
    log_section "Reset Configuration to Defaults"

    check_root || return 1

    read -p "Reset configuration to defaults? (y/N): " -n 1 -r
    echo
    [[ ! $REPLY =~ ^[Yy]$ ]] && return 0

    mkdir -p "$CONFIG_DIR"
    cat > "$CONFIG_FILE" << 'EOF'
agent:
  verbose: false
  hostname: auto
  mode: passive

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

dashboard:
  port: 3000
  auth_enabled: false
EOF

    log_success "Configuration reset to defaults"
    log_info "Restarting service..."
    if check_systemd; then
        systemctl restart "$SERVICE_NAME"
        sleep 2
        log_success "Service restarted"
    fi

    pause_menu
}

set_agent_mode() {
    log_section "Set Agent Operating Mode"

    check_root || return 1

    mkdir -p "$CONFIG_DIR"
    if [[ ! -f "$CONFIG_FILE" ]]; then
        cat > "$CONFIG_FILE" << 'EOF'
agent:
  verbose: false
  hostname: auto
  mode: passive

collector:
  interval: 30s
  snapshot_buffer: 100

detection:
  anomaly_engine: enabled
  docker_protection: enabled
  privilege_watch: enabled

remediation:
  mode: dry_run

export:
  json: enabled
  csv: enabled

dashboard:
  port: 3000
  auth_enabled: false
EOF
    fi

    local current
    current=$(grep -E '^\s*mode:' "$CONFIG_FILE" | head -1 | awk '{print $2}')
    [ -z "$current" ] && current="passive"

    echo -e "${WHITE}Current mode: ${BOLD}$current${NC}"
    echo ""
    echo -e "${CYAN}passive${NC}  - Monitor and report only (recommended)."
    echo "             Anomalies are logged; remediation actions are dry-run."
    echo -e "${CYAN}active${NC}   - Monitor AND remediate."
    echo "             Anomalies trigger enforcement actions (block, kill, quarantine)."
    echo ""
    log_warning "Active mode enforces actions. Ensure the allowlist is correct first."
    echo ""

    read -p "Enter mode [passive/active] (Q to cancel): " new_mode
    case "$new_mode" in
        passive|active)
            # Replace the first mode: line (agent.mode) with the new value.
            sed -i "0,/^\s*mode:/s/\s*mode:.*/  mode: $new_mode/" "$CONFIG_FILE"
            log_success "Mode set to: $new_mode"
            log_info "Restarting service to apply changes..."
            if check_systemd; then
                systemctl restart "$SERVICE_NAME"
                sleep 2
                log_success "Service restarted"
            else
                log_warning "systemd not detected — restart the agent manually"
            fi
            ;;
        Q|q)
            return
            ;;
        *)
            log_error "Invalid mode. Use 'passive' or 'active'."
            sleep 1
            set_agent_mode
            ;;
    esac

    pause_menu
}

advanced_config() {
    log_section "Advanced Configuration Options"

    echo -e "${WHITE}Common Advanced Settings:${NC}"
    echo ""
    echo -e "${CYAN}1. Collection Interval:${NC}"
    echo "   agent:"
    echo "     interval: 30s              # How often to collect data"
    echo ""
    echo -e "${CYAN}2. Operating Mode (passive/active):${NC}"
    echo "   agent:"
    echo "     mode: passive              # passive = monitor + report only"
    echo "     mode: active               # active  = monitor + auto-remediate"
    echo "   remediation:"
    echo "     mode: dry_run              # dry_run = simulate actions, log only"
    echo "     mode: enforce              # enforce = actually block/kill"
    echo ""
    echo -e "${CYAN}3. Anomaly Detection:${NC}"
    echo "   detection:"
    echo "     anomaly_engine: enabled    # Enable/disable anomaly detection"
    echo "     docker_protection: enabled # Monitor Docker socket access"
    echo "     privilege_watch: enabled   # Detect privilege escalation"
    echo ""
    echo -e "${CYAN}4. Export Formats:${NC}"
    echo "   export:"
    echo "     json: enabled              # Export to JSON"
    echo "     csv: enabled               # Export to CSV"
    echo "     siem_webhook: https://...  # Send to SIEM"
    echo ""
    echo -e "${CYAN}5. Dashboard:${NC}"
    echo "   dashboard:"
    echo "     port: 3000                 # Dashboard port"
    echo "     auth_enabled: false        # Enable authentication"
    echo ""

    pause_menu
}

###############################################################################
# Logs & Debugging
###############################################################################

logs_menu() {
    clear
    log_header "Logs & Debugging"

    echo -e "${WHITE}Select option:${NC}"
    echo ""
    echo -e "${GREEN}1.${NC}  View Recent Logs"
    echo -e "${GREEN}2.${NC}  Follow Live Logs"
    echo -e "${GREEN}3.${NC}  Search Logs"
    echo -e "${GREEN}4.${NC}  Export Logs"
    echo -e "${GREEN}5.${NC}  Error Report"
    echo -e "${RED}0.${NC}  Back to Main Menu"
    echo ""
    read -p "Enter choice [0-5]: " logs_choice

    case $logs_choice in
        1) view_recent_logs ;;
        2) follow_logs ;;
        3) search_logs ;;
        4) export_logs ;;
        5) error_report ;;
        0) return ;;
        *) log_error "Invalid choice"; pause_menu ;;
    esac
}

view_recent_logs() {
    log_section "Recent Logs (Last 20 lines)"

    if check_systemd; then
        journalctl -u "$SERVICE_NAME" -n 20 --no-pager
    elif [[ -d "$LOG_DIR" ]]; then
        tail -20 "$LOG_DIR"/*.log 2>/dev/null || log_error "No logs found"
    else
        log_error "No log source available"
    fi

    echo ""
    pause_menu
}

follow_logs() {
    log_section "Following Live Logs (Ctrl+C to exit)"

    if check_systemd; then
        journalctl -u "$SERVICE_NAME" -f --no-pager
    else
        log_error "systemd not available"
        pause_menu
    fi
}

search_logs() {
    log_section "Search Logs"

    read -p "Search term: " search_term

    if check_systemd; then
        journalctl -u "$SERVICE_NAME" --grep="$search_term" --no-pager | tail -20
    else
        log_error "systemd not available for searching"
    fi

    echo ""
    pause_menu
}

export_logs() {
    log_section "Export Logs"

    local output="/tmp/netsentinel-logs-$(date +%Y%m%d-%H%M%S).txt"

    log_info "Exporting logs..."

    if check_systemd; then
        journalctl -u "$SERVICE_NAME" --no-pager > "$output"
    elif [[ -d "$LOG_DIR" ]]; then
        cat "$LOG_DIR"/*.log > "$output"
    else
        log_error "No logs to export"
        pause_menu
        return 1
    fi

    log_success "Logs exported: $output"
    echo -e "  ${CYAN}File: $output${NC}"
    echo -e "  ${CYAN}Size: $(du -h "$output" | cut -f1)${NC}"
    echo ""

    pause_menu
}

error_report() {
    log_section "Error Diagnostic Report"

    local output="/tmp/netsentinel-diagnostics-$(date +%Y%m%d-%H%M%S).txt"

    {
        echo "=== NetSentinel Diagnostic Report ==="
        echo "Generated: $(date)"
        echo ""
        echo "=== System Info ==="
        uname -a
        echo ""
        echo "=== Installation Status ==="
        [[ -f "$BINARY" ]] && echo "✓ Binary installed" || echo "✗ Binary missing"
        [[ -f "$LICENSE_FILE" ]] && echo "✓ License found" || echo "✗ License missing"
        [[ -f "$CONFIG_FILE" ]] && echo "✓ Config found" || echo "✗ Config missing"
        echo ""
        echo "=== Service Status ==="
        if check_systemd; then
            systemctl status "$SERVICE_NAME" --no-pager || echo "Service not running"
        fi
        echo ""
        echo "=== Recent Errors ==="
        if check_systemd; then
            journalctl -u "$SERVICE_NAME" -p err -n 10 --no-pager || echo "No errors found"
        fi
    } > "$output"

    log_success "Diagnostic report generated: $output"
    echo ""
    cat "$output"
    echo ""

    pause_menu
}

###############################################################################
# Reinstall & Update
###############################################################################

reinstall_netsentinel() {
    log_header "Reinstall NetSentinel"

    check_root || return 1
    check_systemd || return 1

    read -p "This will reinstall NetSentinel. Continue? (y/N): " -n 1 -r
    echo
    [[ ! $REPLY =~ ^[Yy]$ ]] && return 0

    # Step 1: Backup current installation
    log_section "Step 1: Backup Current Installation"
    local backup_dir="/tmp/netsentinel-backup-$(date +%Y%m%d-%H%M%S)"
    mkdir -p "$backup_dir"

    log_info "Backing up current installation..."
    [[ -f "$BINARY" ]] && cp "$BINARY" "$backup_dir/agent-backup"
    [[ -f "$LICENSE_FILE" ]] && cp "$LICENSE_FILE" "$backup_dir/license-backup.json"
    [[ -f "$CONFIG_FILE" ]] && cp "$CONFIG_FILE" "$backup_dir/config-backup.yaml"

    log_success "Backup created at: $backup_dir"

    # Step 2: Stop service
    log_section "Step 2: Stopping Service"
    log_info "Stopping NetSentinel service..."
    systemctl stop "$SERVICE_NAME" 2>/dev/null || true
    sleep 1
    log_success "Service stopped"

    # Step 3: Remove old installation
    log_section "Step 3: Removing Old Installation"
    log_info "Removing old binary..."
    rm -f "$BINARY"
    log_success "Old installation removed"

    # Step 4: Reinstall
    log_section "Step 4: Fresh Installation"
    install_netsentinel

    log_section "Reinstallation Complete!"
    log_success "NetSentinel has been reinstalled"
    log_info "Backup available at: $backup_dir"
    echo ""

    pause_menu
}

update_version() {
    log_header "Update NetSentinel Version"

    check_root || return 1
    check_systemd || return 1

    echo -e "${WHITE}Current Version:${NC}"
    "$BINARY" -version 2>/dev/null || echo "Unable to determine version"

    echo ""
    log_info "To update NetSentinel:"
    echo ""
    echo "1. Download new deployment package from:"
    echo "   https://netsentinel.io/downloads"
    echo ""
    echo "2. Extract new package:"
    echo "   tar -xzf netsentinel-deployment-new.tar.gz"
    echo ""
    echo "3. Stop current service:"
    echo "   sudo systemctl stop netsentinel"
    echo ""
    echo "4. Backup current binary:"
    echo "   sudo cp /opt/netsentinel/agent /opt/netsentinel/agent.backup"
    echo ""
    echo "5. Install new binary:"
    echo "   sudo cp netsentinel-deployment/netsentinel-agent-linux-amd64 /opt/netsentinel/agent"
    echo "   sudo chmod +x /opt/netsentinel/agent"
    echo ""
    echo "6. Start service:"
    echo "   sudo systemctl start netsentinel"
    echo ""
    echo "7. Verify update:"
    echo "   sudo ./start.sh --status"
    echo ""

    read -p "Do you have a new binary ready to install? (y/N): " -n 1 -r
    echo
    if [[ ! $REPLY =~ ^[Yy]$ ]]; then
        pause_menu
        return 0
    fi

    log_section "Installing New Version"

    read -p "Path to new netsentinel-agent binary: " binary_path

    if [[ ! -f "$binary_path" ]]; then
        log_error "File not found: $binary_path"
        pause_menu
        return 1
    fi

    # Backup current
    log_info "Backing up current binary..."
    cp "$BINARY" "${BINARY}.backup-$(date +%Y%m%d-%H%M%S)"

    # Stop service
    log_info "Stopping service..."
    systemctl stop "$SERVICE_NAME"
    sleep 1

    # Install new
    log_info "Installing new version..."
    cp "$binary_path" "$BINARY"
    chmod +x "$BINARY"

    # Start service
    log_info "Starting service..."
    systemctl start "$SERVICE_NAME"
    sleep 2

    # Verify
    if systemctl is-active --quiet "$SERVICE_NAME"; then
        log_success "Update completed successfully!"
        log_info "New version:"
        "$BINARY" -version 2>/dev/null || echo "Unknown"
    else
        log_error "Service failed to start after update"
        log_warning "Rolling back to previous version..."
        cp "${BINARY}.backup"* "$BINARY"
        systemctl start "$SERVICE_NAME"
    fi

    pause_menu
}

###############################################################################
# Help & Information
###############################################################################

show_help() {
    log_header "NetSentinel Help & Information"

    cat << 'EOF'

╔═══════════════════════════════════════════════════════════════════════════╗
║                       NetSentinel Quick Start                             ║
╚═══════════════════════════════════════════════════════════════════════════╝

📦 INSTALLATION
  sudo ./start.sh --install

🚀 START SERVICE
  sudo ./start.sh --status
  sudo systemctl start netsentinel

🌐 ACCESS DASHBOARD
  http://localhost:3000

📊 MONITOR LIVE
  sudo journalctl -u netsentinel -f

🔑 LICENSE MANAGEMENT
  • View: sudo ./start.sh (→ License Management → View)
  • Renew: Contact support@netsentinel.io
  • Upload: sudo ./start.sh (→ License Management → Upload)

⚙️ CONFIGURATION
  sudo nano /etc/netsentinel/agent.yaml
  sudo systemctl restart netsentinel
  • Set Mode: ./start.sh (→ Configuration → Set Agent Mode)

📄 EXPORT DATA
  • PDF Reports: ./start.sh (→ Export & Reports → PDF)
  • JSON Export: ./start.sh (→ Export → JSON)
  • CSV Export: ./start.sh (→ Export → CSV)
  • Generated locally by the agent binary — no server required

📋 LOGS & DEBUG
  journalctl -u netsentinel -n 50
  ./start.sh (→ Logs & Debugging → Follow Live)

🆘 TROUBLESHOOTING
  1. Check status: sudo systemctl status netsentinel
  2. View logs: journalctl -u netsentinel -n 20
  3. Verify license: sudo ./start.sh (→ License → View Current)
  4. Restart service: sudo systemctl restart netsentinel

📞 SUPPORT
  Email: support@netsentinel.io
  Docs: https://docs.netsentinel.io
  Status: https://status.netsentinel.io

EOF

    pause_menu
}

###############################################################################
# Main Loop
###############################################################################

main() {
    # Parse command line arguments
    case "${1:-}" in
        --install)
            install_netsentinel
            exit 0
            ;;
        --status)
            show_status
            exit 0
            ;;
        --help)
            show_help
            exit 0
            ;;
        --interactive|"")
            ;;
        *)
            echo "Usage: $0 [--install|--status|--interactive|--help]"
            exit 1
            ;;
    esac

    # Interactive menu loop
    while true; do
        show_main_menu

        case $choice in
            1) install_netsentinel ;;
            2) show_status ;;
            3) start_service ;;
            4) stop_service ;;
            5) restart_service ;;
            6) live_monitor ;;
            7) open_dashboard ;;
            8) export_menu ;;
            9) license_menu ;;
            10) config_menu ;;
            11) logs_menu ;;
            12) show_help ;;
            13) reinstall_netsentinel ;;
            14) update_version ;;
            0)
                echo ""
                log_info "Goodbye!"
                exit 0
                ;;
            *)
                log_error "Invalid choice"
                pause_menu
                ;;
        esac
    done
}

# Run main function
main "$@"
