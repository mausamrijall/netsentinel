package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"netsentinel/internal/license"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	switch command {
	case "generate-keys":
		generateKeys()
	case "create-license":
		createLicense()
	case "verify-license":
		verifyLicense()
	case "display-keys":
		displayKeys()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `NetSentinel License Utility

Usage: license-util <command> [options]

Commands:
  generate-keys       Generate a new Ed25519 key pair
  create-license      Create and sign a license file
  verify-license      Verify an existing license file
  display-keys        Display key pair information

Examples:
  license-util generate-keys
  license-util create-license --company TestCorp --nodes 10 --days 365 --private-key ./keys/private.key --output license.json
  license-util verify-license --license license.json
`)
}

func generateKeys() {
	// Check for output directory argument
	keysDir := "./keys"
	if len(os.Args) > 2 {
		keysDir = os.Args[2]
	}

	fmt.Println("Generating Ed25519 Key Pair...")

	// Create keys directory
	if err := os.MkdirAll(keysDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create keys directory: %v\n", err)
		os.Exit(1)
	}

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
	fmt.Printf("\n[!] KEEP THE PRIVATE KEY SECRET [!]\n")
	fmt.Printf("Use -X internal/license.PublicKeyEd25519=%s during build\n", pub)
}

func createLicense() {
	fs := flag.NewFlagSet("create-license", flag.ExitOnError)
	company := fs.String("company", "", "Company ID")
	nodes := fs.Int("nodes", 0, "Max nodes")
	days := fs.Int("days", 365, "Validity in days")
	privKeyFile := fs.String("private-key", "", "Private key file path")
	output := fs.String("output", "", "Output license file")

	fs.Parse(os.Args[2:])

	// Validate inputs
	if *company == "" || *nodes == 0 || *privKeyFile == "" || *output == "" {
		fmt.Fprintf(os.Stderr, "Error: Missing required options\n")
		fs.PrintDefaults()
		os.Exit(1)
	}

	if _, err := os.Stat(*privKeyFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error: Private key file not found: %s\n", *privKeyFile)
		os.Exit(1)
	}

	// Generate license key
	licenseKey := "LICENSE-" + strconv.FormatInt(time.Now().Unix(), 10)

	fmt.Println("Creating License...")
	fmt.Printf("  Company ID:   %s\n", *company)
	fmt.Printf("  License Key:  %s\n", licenseKey)
	fmt.Printf("  Max Nodes:    %d\n", *nodes)
	fmt.Printf("  Valid Days:   %d\n", *days)
	fmt.Printf("  Output:       %s\n", *output)

	// Read private key
	privKeyBytes, err := os.ReadFile(*privKeyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to read private key: %v\n", err)
		os.Exit(1)
	}

	// Create license
	expiresAt := time.Now().AddDate(0, 0, *days).Unix()
	lic, err := license.CreateLicense(*company, licenseKey, *nodes, expiresAt, string(privKeyBytes))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create license: %v\n", err)
		os.Exit(1)
	}

	// Marshal license to JSON
	data, err := json.MarshalIndent(lic, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to marshal license: %v\n", err)
		os.Exit(1)
	}

	// Write license file
	if err := os.WriteFile(*output, data, 0644); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to write license: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nLicense created: %s\n\n", *output)
	license.DisplayLicense(lic)
}

func verifyLicense() {
	fs := flag.NewFlagSet("verify-license", flag.ExitOnError)
	licenseFile := fs.String("license", "", "License file to verify")
	pubKeyFile := fs.String("public-key", "", "Public key file (optional, defaults to ./keys/public.key)")

	fs.Parse(os.Args[2:])

	if *licenseFile == "" {
		fmt.Fprintf(os.Stderr, "Error: License file required (--license)\n")
		fs.PrintDefaults()
		os.Exit(1)
	}

	if _, err := os.Stat(*licenseFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error: License file not found: %s\n", *licenseFile)
		os.Exit(1)
	}

	// Try to load public key from file if not provided
	keyPath := *pubKeyFile
	if keyPath == "" {
		keyPath = "./keys/public.key"
	}

	if pubKeyBytes, err := os.ReadFile(keyPath); err == nil {
		license.PublicKeyEd25519 = string(pubKeyBytes)
	}

	fmt.Println("Verifying License...")
	fmt.Printf("  License File: %s\n\n", *licenseFile)

	// Read and verify license
	lic, err := license.VerifyLicense(*licenseFile)
	if err != nil {
		fmt.Printf("Verification FAILED: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Verification PASSED")
	license.DisplayLicense(lic)
}

func displayKeys() {
	pubKeyFile := "./keys/public.key"

	pubKey, err := os.ReadFile(pubKeyFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Keys not found. Run: license-util generate-keys\n")
		os.Exit(1)
	}

	fmt.Println("Public Key:")
	fmt.Println(string(pubKey))
}
