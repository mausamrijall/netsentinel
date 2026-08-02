#!/bin/bash
# NetSentinel Obfuscated Build Script
# Builds hardened binaries using garble for reverse-engineering protection
# Falls back to standard Go build if garble is unavailable

set -e

# Configuration
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
BIN_DIR="${PROJECT_ROOT}/bin"
VERSION="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo 'dev')}"
BUILD_TIME=$(date -u '+%Y-%m-%d_%H:%M:%S')

# Default public key (can be overridden via -ldflags)
ED25519_PUBLIC_KEY="${ED25519_PUBLIC_KEY:-YOUR_ED25519_PUBLIC_KEY_BASE64}"

# LDFLAGS for version and license key injection
# Note: Must use full package path for ldflags: netsentinel/internal/license.PublicKeyEd25519
LDFLAGS="-X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME} -X netsentinel/internal/license.PublicKeyEd25519=${ED25519_PUBLIC_KEY} -s -w"

# Color codes for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

echo -e "${GREEN}NetSentinel Obfuscated Build Pipeline${NC}"
echo "========================================"
echo "Version:       ${VERSION}"
echo "Build Time:    ${BUILD_TIME}"
echo "Binary Dir:    ${BIN_DIR}"
echo ""

# Create bin directory
mkdir -p "${BIN_DIR}"

# Check if garble is installed
if command -v garble &> /dev/null; then
    echo -e "${GREEN}✓ garble found${NC} - Building with obfuscation..."

    # Build agent with garble
    echo "  Building netsentinel-agent (Linux amd64, obfuscated)..."
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 garble -literals -tiny build \
        -trimpath \
        -ldflags="${LDFLAGS}" \
        -o "${BIN_DIR}/netsentinel-agent-linux-amd64" \
        "${PROJECT_ROOT}/cmd/agent" 2>/dev/null || {
        echo -e "${YELLOW}⚠ Garble build failed, falling back to standard build${NC}"
        CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
            -trimpath \
            -ldflags="${LDFLAGS}" \
            -o "${BIN_DIR}/netsentinel-agent-linux-amd64" \
            "${PROJECT_ROOT}/cmd/agent"
    }
    echo -e "  ${GREEN}✓ netsentinel-agent-linux-amd64${NC}"

    # Build agent ARM64 (if cross-compilation desired)
    echo "  Building netsentinel-agent (Linux arm64, obfuscated)..."
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 garble -literals -tiny build \
        -trimpath \
        -ldflags="${LDFLAGS}" \
        -o "${BIN_DIR}/netsentinel-agent-linux-arm64" \
        "${PROJECT_ROOT}/cmd/agent" 2>/dev/null || {
        echo -e "${YELLOW}⚠ Garble build failed for ARM64, falling back${NC}"
        CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build \
            -trimpath \
            -ldflags="${LDFLAGS}" \
            -o "${BIN_DIR}/netsentinel-agent-linux-arm64" \
            "${PROJECT_ROOT}/cmd/agent"
    }
    echo -e "  ${GREEN}✓ netsentinel-agent-linux-arm64${NC}"

    # Build server with garble (if applicable)
    if [ -f "${PROJECT_ROOT}/cmd/server/main.go" ]; then
        echo "  Building netsentinel-server (Linux amd64, obfuscated)..."
        CGO_ENABLED=0 GOOS=linux GOARCH=amd64 garble -literals -tiny build \
            -trimpath \
            -ldflags="${LDFLAGS}" \
            -o "${BIN_DIR}/netsentinel-server-linux-amd64" \
            "${PROJECT_ROOT}/cmd/server" 2>/dev/null || {
            echo -e "${YELLOW}⚠ Garble server build failed, falling back${NC}"
            CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
                -trimpath \
                -ldflags="${LDFLAGS}" \
                -o "${BIN_DIR}/netsentinel-server-linux-amd64" \
                "${PROJECT_ROOT}/cmd/server"
        }
        echo -e "  ${GREEN}✓ netsentinel-server-linux-amd64${NC}"
    fi

else
    echo -e "${YELLOW}⚠ garble not found${NC} - Building without obfuscation"
    echo "  To enable obfuscation: go install github.com/burrowers/garble@latest"
    echo ""

    # Fallback: standard Go build with symbol stripping
    echo "  Building netsentinel-agent (Linux amd64, stripped)..."
    CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
        -trimpath \
        -ldflags="${LDFLAGS}" \
        -o "${BIN_DIR}/netsentinel-agent-linux-amd64" \
        "${PROJECT_ROOT}/cmd/agent"
    echo -e "  ${GREEN}✓ netsentinel-agent-linux-amd64${NC}"

    echo "  Building netsentinel-agent (Linux arm64, stripped)..."
    CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build \
        -trimpath \
        -ldflags="${LDFLAGS}" \
        -o "${BIN_DIR}/netsentinel-agent-linux-arm64" \
        "${PROJECT_ROOT}/cmd/agent"
    echo -e "  ${GREEN}✓ netsentinel-agent-linux-arm64${NC}"

    if [ -f "${PROJECT_ROOT}/cmd/server/main.go" ]; then
        echo "  Building netsentinel-server (Linux amd64, stripped)..."
        CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
            -trimpath \
            -ldflags="${LDFLAGS}" \
            -o "${BIN_DIR}/netsentinel-server-linux-amd64" \
            "${PROJECT_ROOT}/cmd/server"
        echo -e "  ${GREEN}✓ netsentinel-server-linux-amd64${NC}"
    fi
fi

echo ""
echo "Binary Output:"
echo "=============="
ls -lh "${BIN_DIR}"/ 2>/dev/null || echo "No binaries produced"

echo ""
echo -e "${GREEN}Build Complete${NC}"
echo ""
echo "Usage:"
echo "  Agent:   ${BIN_DIR}/netsentinel-agent-linux-amd64 -license /path/to/license.json"
echo "  Server:  ${BIN_DIR}/netsentinel-server-linux-amd64"
echo ""
echo "Security Features:"
echo "  ✓ Symbols stripped (-s -w)"
echo "  ✓ Path trimmed (-trimpath)"
if command -v garble &> /dev/null; then
    echo "  ✓ Code obfuscated with garble (-literals -tiny)"
else
    echo "  ✗ Code NOT obfuscated (garble not found)"
fi
echo "  ✓ Ed25519 license verification embedded"
echo ""
