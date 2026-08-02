#!/bin/bash
# NetSentinel License Generation Utility
# Generates and signs license files with Ed25519 cryptographic verification

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"
UTILITY_PATH="${PROJECT_ROOT}/bin/license-util"

# Color codes
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

# Helper functions
usage() {
    cat << EOF
${GREEN}NetSentinel License Generator${NC}

Usage: $0 [command] [options]

Commands:
  generate-keys       Generate a new Ed25519 key pair
  create-license      Create and sign a license file
  verify-license      Verify an existing license file
  display-keys        Display key pair information

Options:
  -h, --help         Show this help message

Examples:
  # Generate new keys (saved to ./keys directory)
  $0 generate-keys

  # Create a license for TestCorp, 10 nodes, valid for 365 days
  $0 create-license \\
    --company TestCorp \\
    --nodes 10 \\
    --days 365 \\
    --private-key ./keys/private.key \\
    --output license.json

  # Verify a license
  $0 verify-license --license license.json

EOF
}

# Build utility if it doesn't exist
build_utility() {
    if [ ! -f "$UTILITY_PATH" ]; then
        echo -e "${BLUE}Building license utility...${NC}"
        mkdir -p "${PROJECT_ROOT}/bin"
        cd "${PROJECT_ROOT}"
        go build -o "$UTILITY_PATH" ./cmd/license-util
        echo -e "${GREEN}✓ Utility built${NC}"
    fi
}

# Check if utility is available
ensure_utility() {
    build_utility

    if [ ! -f "$UTILITY_PATH" ]; then
        echo -e "${RED}Error: Could not build license utility${NC}"
        echo "Please ensure Go is installed and you're in the project directory"
        exit 1
    fi
}

# Generate Ed25519 key pair
generate_keys() {
    ensure_utility

    KEYS_DIR="${PROJECT_ROOT}/keys"
    mkdir -p "${KEYS_DIR}"

    "$UTILITY_PATH" generate-keys "$KEYS_DIR"
}

# Create a signed license
create_license() {
    ensure_utility

    # Pass all arguments to the utility
    "$UTILITY_PATH" create-license "$@"
}

# Verify a license
verify_license() {
    ensure_utility

    # Pass all arguments to the utility
    "$UTILITY_PATH" verify-license "$@"
}

# Display keys
display_keys() {
    ensure_utility

    "$UTILITY_PATH" display-keys
}

# Main
if [ $# -eq 0 ]; then
    usage
    exit 1
fi

COMMAND="$1"
shift

case "$COMMAND" in
    generate-keys)
        generate_keys "$@"
        ;;
    create-license)
        create_license "$@"
        ;;
    verify-license)
        verify_license "$@"
        ;;
    display-keys)
        display_keys "$@"
        ;;
    -h|--help)
        usage
        ;;
    *)
        echo -e "${RED}Unknown command: $COMMAND${NC}"
        usage
        exit 1
        ;;
esac
