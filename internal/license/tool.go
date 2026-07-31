package license

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// GenerateLicenseTool generates a new license and writes it to a file
// This is typically used in a separate license generation utility
func GenerateLicenseTool(companyID, licenseKey string, maxNodes int, validityDays int, privateKeyPath, outputPath string) error {
	// Read private key from file
	privKeyBytes, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read private key: %w", err)
	}
	privKeyB64 := string(privKeyBytes)

	// Calculate expiration timestamp
	expiresAt := time.Now().AddDate(0, 0, validityDays).Unix()

	// Create signed license
	lic, err := CreateLicense(companyID, licenseKey, maxNodes, expiresAt, privKeyB64)
	if err != nil {
		return fmt.Errorf("failed to create license: %w", err)
	}

	// Marshal to JSON
	data, err := json.MarshalIndent(lic, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal license: %w", err)
	}

	// Write to file
	if err := os.WriteFile(outputPath, data, 0644); err != nil {
		return fmt.Errorf("failed to write license file: %w", err)
	}

	return nil
}

// DisplayLicense prints license information in human-readable format
func DisplayLicense(lic *License) {
	fmt.Printf("License Information:\n")
	fmt.Printf("  Company ID:  %s\n", lic.CompanyID)
	fmt.Printf("  License Key: %s\n", lic.LicenseKey)
	fmt.Printf("  Max Nodes:   %d\n", lic.MaxNodes)
	fmt.Printf("  Expires:     %s (Unix: %d)\n",
		time.Unix(lic.ExpiresAt, 0).Format("2006-01-02 15:04:05 MST"),
		lic.ExpiresAt)
	fmt.Printf("  Signature:   %s\n", lic.Signature)

	// Check if expired
	if time.Now().Unix() > lic.ExpiresAt {
		fmt.Printf("  Status:      EXPIRED\n")
	} else {
		daysLeft := (lic.ExpiresAt - time.Now().Unix()) / 86400
		fmt.Printf("  Status:      VALID (%d days remaining)\n", daysLeft)
	}
}
