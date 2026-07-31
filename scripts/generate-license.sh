#!/bin/bash
# NetSentinel License Generation Utility
# Generates and signs license files with Ed25519 cryptographic verification

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$SCRIPT_DIR")"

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
  $0 verify-license \\
    --license license.json \\
    --public-key ./keys/public.key

EOF
}

# Generate Ed25519 key pair
generate_keys() {
    echo -e "${BLUE}Generating Ed25519 Key Pair...${NC}"

    KEYS_DIR="${PROJECT_ROOT}/keys"
    mkdir -p "${KEYS_DIR}"

    # Use Go to generate keys
    go run - "${KEYS_DIR}" << 'GOCODE'
package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"netsentinel/internal/license"
)

func main() {
	keysDir := os.Args[1]

	// Generate key pair
	pub, priv, err := license.GenerateKeyPair()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to generate keys: %v\n", err)
		os.Exit(1)
	}

	// Write public key
	pubFile := keysDir + "/public.key"
	if err := os.WriteFile(pubFile, []byte(pub), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write public key: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Public key:  %s\n", pubFile)

	// Write private key (restricted permissions)
	privFile := keysDir + "/private.key"
	if err := os.WriteFile(privFile, []byte(priv), 0600); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write private key: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Private key: %s (mode 0600)\n", privFile)

	// Display keys for reference
	fmt.Printf("\nPublic Key (base64):\n%s\n\n", pub)
	fmt.Printf("Private Key (base64, keep secret):\n%s\n", priv)

	// Instructions
	fmt.Printf("\n%s[!] KEEP THE PRIVATE KEY SECRET [!]%s\n", string([]byte{27}), string([]byte{27}))
	fmt.Printf("Use -X internal/license.PublicKeyEd25519=%s during build\n", pub)
}
GOCODE
}

# Create a signed license
create_license() {
    COMPANY_ID=""
    LICENSE_KEY=""
    MAX_NODES=0
    VALIDITY_DAYS=365
    PRIVATE_KEY_FILE=""
    OUTPUT_FILE=""

    # Parse arguments
    while [[ $# -gt 0 ]]; do
        case $1 in
            --company)
                COMPANY_ID="$2"
                shift 2
                ;;
            --nodes)
                MAX_NODES="$2"
                shift 2
                ;;
            --days)
                VALIDITY_DAYS="$2"
                shift 2
                ;;
            --private-key)
                PRIVATE_KEY_FILE="$2"
                shift 2
                ;;
            --output)
                OUTPUT_FILE="$2"
                shift 2
                ;;
            *)
                echo -e "${RED}Unknown option: $1${NC}"
                usage
                exit 1
                ;;
        esac
    done

    # Validate inputs
    if [ -z "$COMPANY_ID" ] || [ $MAX_NODES -eq 0 ] || [ -z "$PRIVATE_KEY_FILE" ] || [ -z "$OUTPUT_FILE" ]; then
        echo -e "${RED}Error: Missing required options${NC}"
        usage
        exit 1
    fi

    if [ ! -f "$PRIVATE_KEY_FILE" ]; then
        echo -e "${RED}Error: Private key file not found: $PRIVATE_KEY_FILE${NC}"
        exit 1
    fi

    # Generate license key if not provided
    LICENSE_KEY="LICENSE-$(date +%s)"

    echo -e "${BLUE}Creating License...${NC}"
    echo "  Company ID:   $COMPANY_ID"
    echo "  License Key:  $LICENSE_KEY"
    echo "  Max Nodes:    $MAX_NODES"
    echo "  Valid Days:   $VALIDITY_DAYS"
    echo "  Output:       $OUTPUT_FILE"

    # Use Go to create and sign the license
    go run - "$COMPANY_ID" "$LICENSE_KEY" "$MAX_NODES" "$VALIDITY_DAYS" "$PRIVATE_KEY_FILE" "$OUTPUT_FILE" << 'GOCODE'
package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
	"netsentinel/internal/license"
)

func main() {
	company := os.Args[1]
	licenseKey := os.Args[2]
	maxNodes, _ := strconv.Atoi(os.Args[3])
	days, _ := strconv.Atoi(os.Args[4])
	privKeyFile := os.Args[5]
	outputFile := os.Args[6]

	// Read private key
	privKeyBytes, err := os.ReadFile(privKeyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read private key: %v\n", err)
		os.Exit(1)
	}

	// Create license
	expiresAt := time.Now().AddDate(0, 0, days).Unix()
	lic, err := license.CreateLicense(company, licenseKey, maxNodes, expiresAt, string(privKeyBytes))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create license: %v\n", err)
		os.Exit(1)
	}

	// Write license file
	data, err := license.json.MarshalIndent(lic, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to marshal license: %v\n", err)
		os.Exit(1)
	}

	if err := os.WriteFile(outputFile, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write license: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("License created: %s\n", outputFile)
	license.DisplayLicense(lic)
}
GOCODE
}

# Verify a license
verify_license() {
    LICENSE_FILE=""

    # Parse arguments
    while [[ $# -gt 0 ]]; do
        case $1 in
            --license)
                LICENSE_FILE="$2"
                shift 2
                ;;
            --public-key)
                PUBLIC_KEY_FILE="$2"
                shift 2
                ;;
            *)
                echo -e "${RED}Unknown option: $1${NC}"
                usage
                exit 1
                ;;
        esac
    done

    if [ -z "$LICENSE_FILE" ]; then
        echo -e "${RED}Error: License file required (--license)${NC}"
        usage
        exit 1
    fi

    if [ ! -f "$LICENSE_FILE" ]; then
        echo -e "${RED}Error: License file not found: $LICENSE_FILE${NC}"
        exit 1
    fi

    echo -e "${BLUE}Verifying License...${NC}"
    echo "  License File: $LICENSE_FILE"

    # Use Go to verify the license
    go run - "$LICENSE_FILE" "${PUBLIC_KEY_FILE:-}" << 'GOCODE'
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"netsentinel/internal/license"
)

func main() {
	licFile := os.Args[1]
	pubKeyFile := os.Args[2]

	// Set public key if provided
	if pubKeyFile != "" {
		pubKeyBytes, err := os.ReadFile(pubKeyFile)
		if err == nil {
			license.PublicKeyEd25519 = string(pubKeyBytes)
		}
	}

	// Read and verify license
	lic, err := license.VerifyLicense(licFile)
	if err != nil {
		fmt.Printf("Verification FAILED: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Verification PASSED\n\n")
	license.DisplayLicense(lic)
}
GOCODE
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
        generate_keys
        ;;
    create-license)
        create_license "$@"
        ;;
    verify-license)
        verify_license "$@"
        ;;
    display-keys)
        if [ -f "${PROJECT_ROOT}/keys/public.key" ]; then
            echo "Public Key:"
            cat "${PROJECT_ROOT}/keys/public.key"
        else
            echo -e "${RED}Keys not found. Run: $0 generate-keys${NC}"
        fi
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
