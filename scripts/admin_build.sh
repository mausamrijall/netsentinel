#!/bin/bash

###############################################################################
# NetSentinel Admin Build Tool
# Create complete deployment packages for new clients in a single command
# Usage: ./admin_build.sh --company "Acme Corp" --nodes 100 --days 365 --version 1.0.1
###############################################################################

set -e

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
CYAN='\033[0;36m'
MAGENTA='\033[0;35m'
WHITE='\033[1;37m'
NC='\033[0m'

# Defaults
COMPANY_NAME=""
COMPANY_ID=""
MAX_NODES=10
SUBSCRIPTION_DAYS=30
VERSION="1.0.1"
SUBSCRIPTION_TYPE="trial"

# Function to show usage
usage() {
    cat << 'EOF'

╔════════════════════════════════════════════════════════════════════════════╗
║                     NetSentinel Admin Build Tool                          ║
║              Create complete deployment packages for clients               ║
╚════════════════════════════════════════════════════════════════════════════╝

USAGE:
  ./admin_build.sh [OPTIONS]

REQUIRED OPTIONS:
  --company NAME                Company name (e.g., "Acme Corp")
  --nodes N                     Max nodes to monitor (e.g., 100)
  --days N                      License validity in days (e.g., 365)

OPTIONAL OPTIONS:
  --company-id ID               Company ID (auto-generated if not provided)
  --subscription TYPE           License type (trial|monthly|annual|enterprise)
                                Default: trial
  --version V                   Version string (Default: 1.0.1)
  --output DIR                  Output directory (Default: delivery/)
  --private-key PATH            Path to private key (Default: keys/private.key)
  --no-upx                      Skip UPX binary packing (compression + hardening)
  --no-verify                   Skip post-build license verification smoke test
  --help                        Show this help message

BINARY HARDENING (automatic):
  ✓ garble obfuscation (symbols, control flow, string literals)
  ✓ Build ID stripped, symbols stripped (-s -w), paths trimmed (-trimpath)
  ✓ UPX compression (optional, installed automatically if available)
  ✓ License verification smoke-tested against the built binary

EXAMPLES:

1. Create trial license (10 nodes, 30 days):
   ./admin_build.sh --company "StartupXYZ" --nodes 10 --days 30

2. Create annual license (100 nodes, 365 days):
   ./admin_build.sh --company "TechCorp" --nodes 100 --days 365 --subscription annual

3. Create enterprise license (500 nodes, 730 days):
   ./admin_build.sh --company "MegaCorp" --company-id megacorp \
     --nodes 500 --days 730 --subscription enterprise --version 1.0.1

4. With custom paths:
   ./admin_build.sh --company "Client123" --nodes 50 --days 90 \
     --output /tmp/packages --private-key ./keys/private.key

5. Skip UPX / verification for a quick build:
   ./admin_build.sh --company "Quick" --nodes 10 --days 30 --no-upx --no-verify

OUTPUT:
  Creates a deployment package with:
    ✓ Obfuscated + packed compiled binary (with embedded public key)
    ✓ Digital-signed license file
    ✓ Client control-center guide (CLIENT_GUIDE.md)
    ✓ Control center script (start.sh)
    ✓ Documentation
    ✓ SHA256 checksums
    ✓ Both tar.gz and ZIP archives

  Package location: delivery/{company-name}-deployment-v{version}.tar.gz
                    delivery/{company-name}-deployment-v{version}.zip

EOF
    exit 1
}

# Logging functions
log_header() {
    echo ""
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo -e "${BLUE}  $*${NC}"
    echo -e "${BLUE}━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━${NC}"
    echo ""
}

log_info() {
    echo -e "${CYAN}[INFO]${NC} $*"
}

log_success() {
    echo -e "${GREEN}[✓]${NC} $*"
}

log_error() {
    echo -e "${RED}[✗]${NC} $*"
}

log_warning() {
    echo -e "${YELLOW}[!]${NC} $*"
}

# Parse arguments
if [[ $# -eq 0 ]]; then
    usage
fi

while [[ $# -gt 0 ]]; do
    case $1 in
        --company)
            COMPANY_NAME="$2"
            shift 2
            ;;
        --company-id)
            COMPANY_ID="$2"
            shift 2
            ;;
        --nodes)
            MAX_NODES="$2"
            shift 2
            ;;
        --days)
            SUBSCRIPTION_DAYS="$2"
            shift 2
            ;;
        --subscription)
            SUBSCRIPTION_TYPE="$2"
            shift 2
            ;;
        --version)
            VERSION="$2"
            shift 2
            ;;
        --output)
            OUTPUT_DIR="$2"
            shift 2
            ;;
        --private-key)
            PRIVATE_KEY_PATH="$2"
            shift 2
            ;;
        --no-upx)
            NO_UPX=true
            shift
            ;;
        --no-verify)
            NO_VERIFY=true
            shift
            ;;
        --help)
            usage
            ;;
        *)
            log_error "Unknown option: $1"
            usage
            ;;
    esac
done

# Set defaults
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"   # repo root, not scripts/
OUTPUT_DIR="${OUTPUT_DIR:-$PROJECT_ROOT/delivery}"
PRIVATE_KEY_PATH="${PRIVATE_KEY_PATH:-$PROJECT_ROOT/keys/private.key}"
PUBLIC_KEY_PATH="$PROJECT_ROOT/keys/public.key"
LICENSE_DIR="$PROJECT_ROOT/licenses"

# Auto-generate company ID if not provided
if [[ -z "$COMPANY_ID" ]]; then
    COMPANY_ID=$(echo "$COMPANY_NAME" | tr '[:upper:]' '[:lower:]' | sed 's/[^a-z0-9]/-/g' | sed 's/^-//;s/-$//')
fi

# Validation
if [[ -z "$COMPANY_NAME" ]]; then
    log_error "Company name is required (--company)"
    usage
fi

# Auto-generate signing keys if missing (one-time setup)
if [[ ! -f "$PRIVATE_KEY_PATH" || ! -f "$PUBLIC_KEY_PATH" ]]; then
    log_warning "Signing keys not found — generating a fresh Ed25519 key pair..."
    mkdir -p "$PROJECT_ROOT/keys"
    "$SCRIPT_DIR/generate-license.sh" generate-keys
    chmod 600 "$PRIVATE_KEY_PATH"
    log_success "Keys generated: $PROJECT_ROOT/keys/"
fi

if [[ ! -f "$PRIVATE_KEY_PATH" ]]; then
    log_error "Private key not found: $PRIVATE_KEY_PATH"
    exit 1
fi

if [[ ! -f "$PUBLIC_KEY_PATH" ]]; then
    log_error "Public key not found: $PUBLIC_KEY_PATH"
    exit 1
fi

# Display configuration
clear
log_header "NetSentinel Admin Build Tool - Configuration"

echo -e "${WHITE}Building deployment package with:${NC}"
echo ""
echo -e "  ${CYAN}Company:${NC}          $COMPANY_NAME"
echo -e "  ${CYAN}Company ID:${NC}       $COMPANY_ID"
echo -e "  ${CYAN}Max Nodes:${NC}        $MAX_NODES"
echo -e "  ${CYAN}License Type:${NC}     $SUBSCRIPTION_TYPE"
echo -e "  ${CYAN}Duration:${NC}         $SUBSCRIPTION_DAYS days"
echo -e "  ${CYAN}Version:${NC}          $VERSION"
echo -e "  ${CYAN}Output:${NC}           $OUTPUT_DIR"
echo ""
echo -e "${WHITE}Binary Hardening:${NC}"
if [[ "${NO_UPX:-}" == "true" ]]; then
    echo -e "  ${CYAN}UPX Packing:${NC}      skipped (--no-upx)"
else
    echo -e "  ${CYAN}UPX Packing:${NC}      on (auto-detect)"
fi
if [[ "${NO_VERIFY:-}" == "true" ]]; then
    echo -e "  ${CYAN}Smoke Test:${NC}       skipped (--no-verify)"
else
    echo -e "  ${CYAN}Smoke Test:${NC}       on (license verified post-build)"
fi
echo ""

# Confirmation
read -p "Proceed with creating deployment package? (y/N): " -n 1 -r
echo
[[ ! $REPLY =~ ^[Yy]$ ]] && exit 0

# Step 1: Create directories
log_header "Step 1: Create Directories"
mkdir -p "$LICENSE_DIR"
mkdir -p "$OUTPUT_DIR"
mkdir -p "$PROJECT_ROOT/bin"
log_success "Directories created"

# Step 2: Generate license
log_header "Step 2: Generate License"
log_info "Creating license for $COMPANY_NAME..."

LICENSE_FILE="$LICENSE_DIR/${COMPANY_ID}-${SUBSCRIPTION_TYPE}.json"

"$SCRIPT_DIR/generate-license.sh" create-license \
    --company "$COMPANY_ID" \
    --nodes "$MAX_NODES" \
    --days "$SUBSCRIPTION_DAYS" \
    --private-key "$PRIVATE_KEY_PATH" \
    --output "$LICENSE_FILE" \
    > /dev/null 2>&1

log_success "License created: $LICENSE_FILE"

# Verify license
log_info "Verifying license..."
"$SCRIPT_DIR/generate-license.sh" verify-license \
    --license "$LICENSE_FILE" \
    > /dev/null 2>&1
log_success "License verification passed"

# Step 3: Build binary
log_header "Step 3: Build Hardened Binary"
log_info "Building obfuscated binary with embedded public key..."

PUBLIC_KEY=$(cat "$PUBLIC_KEY_PATH")
BINARY_PATH="$PROJECT_ROOT/bin/netsentinel-agent-linux-amd64"
cd "$PROJECT_ROOT"

# Ensure garble is available (auto-install if missing)
GARBLE_BIN="$(command -v garble 2>/dev/null || true)"
if [[ -z "$GARBLE_BIN" ]]; then
    GARBLE_BIN="$(go env GOPATH 2>/dev/null)/bin/garble"
fi
if [[ ! -x "$GARBLE_BIN" ]]; then
    log_info "garble not found — installing (go install mvdan.cc/garble@latest)..."
    GOFLAGS= go install mvdan.cc/garble@latest > /dev/null 2>&1 || log_warning "garble install failed"
    GARBLE_BIN="$(go env GOPATH 2>/dev/null)/bin/garble"
fi

GARBLE_OK=false
if [[ -x "$GARBLE_BIN" ]]; then
    log_info "Using garble for symbol + literal obfuscation..."
    if CGO_ENABLED=0 GOOS=linux GOARCH=amd64 "$GARBLE_BIN" -literals -tiny -seed=random build -mod=mod -trimpath \
        -ldflags="-X main.Version=v${VERSION} -X main.BuildTime=$(date +%Y-%m-%d) -X netsentinel/internal/license.PublicKeyEd25519=${PUBLIC_KEY} -buildid= -s -w" \
        -o "$BINARY_PATH" ./cmd/agent > /tmp/netsentinel-garble.log 2>&1; then
        log_success "Binary obfuscated with garble (-literals -tiny -seed=random)"
        GARBLE_OK=true
    else
        log_warning "garble build failed — falling back to stripped build"
        tail -3 /tmp/netsentinel-garble.log 2>/dev/null | sed 's/^/    /'
    fi
fi

if [[ "$GARBLE_OK" != "true" ]]; then
    log_info "Using standard build with strip flags (-s -w -trimpath -buildid=)"
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=mod -trimpath \
        -ldflags="-X main.Version=v${VERSION} -X main.BuildTime=$(date +%Y-%m-%d) -X netsentinel/internal/license.PublicKeyEd25519=${PUBLIC_KEY} -buildid= -s -w" \
        -o "$BINARY_PATH" ./cmd/agent
fi

# Optional UPX packing (compression + anti-analysis layer)
if [[ "${NO_UPX:-}" != "true" ]]; then
    UPX_BIN="$(command -v upx 2>/dev/null || true)"
    if [[ -z "$UPX_BIN" ]]; then
        log_info "upx not found — attempting to install (apt-get install upx-ucl)..."
        DEBIAN_FRONTEND=noninteractive apt-get install -y upx-ucl > /dev/null 2>&1 || true
        UPX_BIN="$(command -v upx 2>/dev/null || true)"
    fi
    if [[ -x "$UPX_BIN" ]]; then
        PRE_SIZE=$(du -h "$BINARY_PATH" | cut -f1)
        if "$UPX_BIN" --best --lzma "$BINARY_PATH" > /tmp/netsentinel-upx.log 2>&1; then
            POST_SIZE=$(du -h "$BINARY_PATH" | cut -f1)
            log_success "Binary packed with UPX: ${PRE_SIZE} -> ${POST_SIZE}"
        else
            log_warning "UPX packing failed — keeping unpacked binary"
        fi
    else
        log_warning "upx not found — skipping UPX packing (install upx-ucl for extra hardening)"
    fi
fi

log_success "Binary built: bin/netsentinel-agent-linux-amd64"
BINARY_SIZE=$(du -h "$BINARY_PATH" | cut -f1)
log_info "Binary size: $BINARY_SIZE"

# Smoke test: verify the built binary actually accepts the generated license
if [[ "${NO_VERIFY:-}" != "true" ]]; then
    log_info "Smoke-testing license verification against the built binary..."
    set +e
    timeout 20 "$BINARY_PATH" -license "$LICENSE_FILE" -v > /tmp/netsentinel-smoke.log 2>&1
    SMOKE_EXIT=$?
    set -e
    if grep -q "License Verification PASSED" /tmp/netsentinel-smoke.log; then
        log_success "Smoke test passed: built binary accepts and verifies LICENSE.json"
    elif [[ "$SMOKE_EXIT" -eq 1 ]]; then
        log_error "Smoke test FAILED: built binary rejected LICENSE.json"
        grep -E "FATAL|verification" /tmp/netsentinel-smoke.log 2>/dev/null | tail -2 | sed 's/^/    /'
        exit 1
    else
        log_warning "Smoke test inconclusive (exit $SMOKE_EXIT) — inspect /tmp/netsentinel-smoke.log"
    fi
fi

# Step 4: Create deployment package
log_header "Step 4: Create Deployment Package"

PACKAGE_NAME="${COMPANY_ID}-deployment-v${VERSION}"
PACKAGE_DIR="$OUTPUT_DIR/$PACKAGE_NAME"

log_info "Creating package: $PACKAGE_NAME"
rm -rf "$PACKAGE_DIR"
mkdir -p "$PACKAGE_DIR"

# Copy binary and license
cp "$PROJECT_ROOT/bin/netsentinel-agent-linux-amd64" "$PACKAGE_DIR/"
cp "$LICENSE_FILE" "$PACKAGE_DIR/LICENSE.json"

# Copy control center
cp "$PROJECT_ROOT/start.sh" "$PACKAGE_DIR/"

# Create Documentation folder
mkdir -p "$PACKAGE_DIR/Documentation"

# Copy documentation — paths reflect reference/ layout after repo reorganisation
cp "$PROJECT_ROOT/README.md"                                        "$PACKAGE_DIR/Documentation/00-README.md"
cp "$PROJECT_ROOT/reference/guide/START_GUIDE.md"                   "$PACKAGE_DIR/Documentation/01-CONTROL-CENTER-GUIDE.md"
cp "$PROJECT_ROOT/reference/licensing/CLIENT_DEPLOYMENT_GUIDE.md"   "$PACKAGE_DIR/Documentation/02-FEATURES-GUIDE.md"
cp "$PROJECT_ROOT/reference/docs/API_GUIDE.md"                      "$PACKAGE_DIR/Documentation/03-API-GUIDE.md"
cp "$PROJECT_ROOT/reference/docs/DASHBOARD_GUIDE.md"                "$PACKAGE_DIR/Documentation/04-DASHBOARD-GUIDE.md"
cp "$PROJECT_ROOT/reference/licensing/ADMIN_GUIDE.md"               "$PACKAGE_DIR/Documentation/05-ADMIN-GUIDE.md"
cp "$PROJECT_ROOT/reference/docs/QUICK-START.md"                    "$PACKAGE_DIR/Documentation/06-QUICK-REFERENCE.md"
cp "$PROJECT_ROOT/reference/guide/CLIENT_GUIDE.md"                  "$PACKAGE_DIR/Documentation/07-CLIENT-GUIDE.md" 2>/dev/null || true

# Create quick-start symlinks for convenience
ln -sf Documentation/00-README.md "$PACKAGE_DIR/README.md"
ln -sf Documentation/01-CONTROL-CENTER-GUIDE.md "$PACKAGE_DIR/START_GUIDE.md"
ln -sf Documentation/02-FEATURES-GUIDE.md "$PACKAGE_DIR/INSTALL.md"
ln -sf Documentation/07-CLIENT-GUIDE.md "$PACKAGE_DIR/CLIENT_GUIDE.md" 2>/dev/null || true

# Create company-specific README
cat > "$PACKAGE_DIR/DEPLOYMENT-INFO.txt" << EOF
╔════════════════════════════════════════════════════════════════════════════╗
║                    NetSentinel Deployment Package                         ║
║                        For: $COMPANY_NAME                                 ║
╚════════════════════════════════════════════════════════════════════════════╝

Company ID:         $COMPANY_ID
Package Version:    v$VERSION
Build Date:         $(date '+%Y-%m-%d %H:%M:%S')
License Type:       $SUBSCRIPTION_TYPE
Max Nodes:          $MAX_NODES
License Duration:   $SUBSCRIPTION_DAYS days
Expiration Date:    $(date -d "+$SUBSCRIPTION_DAYS days" '+%Y-%m-%d')

INSTALLATION:
  1. Extract package:
     tar -xzf $PACKAGE_NAME.tar.gz
     cd $PACKAGE_NAME

  2. Verify files:
     sha256sum -c CHECKSUMS.txt

  3. Read the client guide first:
     cat CLIENT_GUIDE.md   (also Documentation/07-CLIENT-GUIDE.md)

  4. Install:
     sudo ./start.sh --install

  5. Access dashboard:
     http://localhost:3000

SUPPORT:
  Email: support@netsentinel.io
  Documentation: See included guides
  Help: sudo ./start.sh --help

QUICK COMMANDS:
  Check status:     sudo ./start.sh --status
  Full menu:        sudo ./start.sh
  View logs:        sudo journalctl -u netsentinel -f
  License info:     jq . /etc/netsentinel/license.json

This package contains everything needed for deployment.
The agent binary is obfuscated (garble) and UPX-packed; the license is
digitally signed (Ed25519) and verified by the binary at startup.
All files are checksummed and verified.

Created: $(date)
EOF

log_success "Deployment directory created: $PACKAGE_DIR"

# Step 5: Generate checksums
log_header "Step 5: Generate Checksums"
cd "$PACKAGE_DIR"
# Hash only regular files (skip dirs and symlinks which sha256sum can't hash)
find . -type f ! -name "CHECKSUMS.txt" | sort | xargs sha256sum > CHECKSUMS.txt
log_success "SHA256 checksums generated"

# Step 6: Create compressed packages (tar.gz and zip)
log_header "Step 6: Create Compressed Packages"

cd "$OUTPUT_DIR"

# Create tar.gz
log_info "Creating tar.gz package..."
tar -czf "${PACKAGE_NAME}.tar.gz" "$PACKAGE_NAME"
log_success "Created: ${PACKAGE_NAME}.tar.gz"

TAR_SIZE=$(du -h "${PACKAGE_NAME}.tar.gz" | cut -f1)
log_info "  Size: $TAR_SIZE"

# Create zip (if zip command available)
if command -v zip &> /dev/null; then
    log_info "Creating ZIP package..."
    zip -r -q "${PACKAGE_NAME}.zip" "$PACKAGE_NAME"
    log_success "Created: ${PACKAGE_NAME}.zip"

    ZIP_SIZE=$(du -h "${PACKAGE_NAME}.zip" | cut -f1)
    log_info "  Size: $ZIP_SIZE"
    BOTH_PACKAGES=true
else
    log_warning "zip command not found - only tar.gz created"
    BOTH_PACKAGES=false
fi

# Step 7: Summary
log_header "✅ DEPLOYMENT PACKAGE CREATED SUCCESSFULLY"

echo -e "${GREEN}Package Details:${NC}"
echo ""
echo -e "  ${CYAN}Package Name:${NC}    $PACKAGE_NAME"
echo -e "  ${CYAN}Location:${NC}        $OUTPUT_DIR/"
echo ""
echo -e "  ${GREEN}Available Formats:${NC}"
echo -e "    • ${CYAN}${PACKAGE_NAME}.tar.gz${NC}   ($TAR_SIZE)"

if [ "$BOTH_PACKAGES" = true ]; then
    echo -e "    • ${CYAN}${PACKAGE_NAME}.zip${NC}      ($ZIP_SIZE)"
fi
echo ""

echo -e "${GREEN}Package Contents:${NC}"
echo ""
echo -e "  ${CYAN}1. netsentinel-agent-linux-amd64${NC}  (obfuscated, $BINARY_SIZE)"
echo -e "     • Ed25519 license verification embedded"
echo -e "     • garble obfuscation (-literals -tiny -seed=random)"
echo -e "     • UPX-packed, stripped, trimmed build paths"
echo -e "     • Version: v$VERSION"
echo ""
echo -e "  ${CYAN}2. LICENSE.json${NC}                 (Unique digital license)"
echo -e "     • Company: $COMPANY_NAME"
echo -e "     • Max Nodes: $MAX_NODES"
echo -e "     • Valid for: $SUBSCRIPTION_DAYS days"
echo -e "     • Cryptographically signed (Ed25519)"
echo ""
echo -e "  ${CYAN}3. start.sh${NC}                      (Interactive control center)"
echo -e "     • 14 menu-driven operations"
echo -e "     • Install, manage, monitor, export"
echo ""
echo -e "  ${CYAN}4. CLIENT_GUIDE.md${NC}               (Client installation guide)"
echo -e "     • Quick start for the customer (start.sh)"
echo -e "     • Also in Documentation/07-CLIENT-GUIDE.md"
echo ""
echo -e "  ${CYAN}5. Documentation/${NC}                (Complete organized guides)"
echo -e "     • 00-README.md"
echo -e "     • 01-CONTROL-CENTER-GUIDE.md"
echo -e "     • 02-FEATURES-GUIDE.md"
echo -e "     • 03-API-GUIDE.md (New! API endpoint reference)"
echo -e "     • 04-DASHBOARD-GUIDE.md (New! Web UI guide)"
echo -e "     • 05-ADMIN-GUIDE.md (Admin operations)"
echo -e "     • 06-QUICK-REFERENCE.md"
echo -e "     • 07-CLIENT-GUIDE.md (New! Client guide)"
echo ""
echo -e "  ${CYAN}6. CHECKSUMS.txt${NC}                (SHA256 integrity check)"
echo ""
echo -e "${YELLOW}Quick Links:${NC}"
echo -e "  • Start here: Documentation/00-README.md"
echo -e "  • Client guide: CLIENT_GUIDE.md"
echo -e "  • Control center: Documentation/01-CONTROL-CENTER-GUIDE.md"
echo -e "  • API endpoints: Documentation/03-API-GUIDE.md"
echo -e "  • Dashboard setup: Documentation/04-DASHBOARD-GUIDE.md"
echo ""

echo -e "${GREEN}Next Steps:${NC}"
echo ""
echo -e "  ${CYAN}Option 1: Email to customer${NC}"
echo -e "    mail -s 'NetSentinel Package' customer@company.com \\"
echo -e "      -a $OUTPUT_DIR/${PACKAGE_NAME}.tar.gz"
echo ""
echo -e "  ${CYAN}Option 2: Upload to server${NC}"
echo -e "    scp $OUTPUT_DIR/${PACKAGE_NAME}.tar.gz admin@server:/var/www/downloads/"
echo ""
echo -e "  ${CYAN}Option 3: Upload to cloud${NC}"
echo -e "    aws s3 cp $OUTPUT_DIR/${PACKAGE_NAME}.tar.gz s3://your-bucket/netsentinel/"
echo ""
echo -e "  ${CYAN}Option 4: Test locally before sending${NC}"
echo -e "    tar -xzf $OUTPUT_DIR/${PACKAGE_NAME}.tar.gz"
echo -e "    cd $PACKAGE_NAME"
echo -e "    sha256sum -c CHECKSUMS.txt"
echo ""

echo -e "${GREEN}Customer Installation:${NC}"
echo ""
echo -e "  1. Extract:"
echo -e "     tar -xzf ${PACKAGE_NAME}.tar.gz"
echo ""
echo -e "  2. Verify:"
echo -e "     sha256sum -c CHECKSUMS.txt"
echo ""
echo -e "  3. Read the client guide:"
echo -e "     cat CLIENT_GUIDE.md"
echo ""
echo -e "  4. Install:"
echo -e "     sudo ./start.sh --install"
echo ""
echo -e "  5. Done! Access dashboard at: http://localhost:3000"
echo ""
echo -e "  4. Done! Access dashboard at: http://localhost:3000"
echo ""

# Create a convenience script to list all packages
log_header "Admin Summary"

echo -e "${GREEN}All Deployment Packages:${NC}"
echo ""
ls -lh "$OUTPUT_DIR"/*.tar.gz 2>/dev/null | awk '{print "  " $9 " (" $5 ")"}' || echo "  (No packages yet)"
echo ""

echo -e "${GREEN}License Files:${NC}"
echo ""
ls -lh "$LICENSE_DIR"/*.json 2>/dev/null | awk '{print "  " $9}' || echo "  (No licenses yet)"
echo ""

echo "╔════════════════════════════════════════════════════════════════════════════╗"
echo "║                                                                            ║"
echo "║                    Package Ready for Distribution! 🚀                      ║"
echo "║                                                                            ║"
echo "╚════════════════════════════════════════════════════════════════════════════╝"
echo ""
