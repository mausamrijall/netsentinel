package license

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// TestKeyPair holds test keys for unit tests
type TestKeyPair struct {
	PublicKey  string
	PrivateKey string
}

// generateTestKeyPair creates a test Ed25519 key pair
func generateTestKeyPair(t *testing.T) *TestKeyPair {
	pub, priv, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("Failed to generate test key pair: %v", err)
	}
	return &TestKeyPair{
		PublicKey:  pub,
		PrivateKey: priv,
	}
}

// createTestLicenseFile creates a temporary license file for testing
func createTestLicenseFile(t *testing.T, lic *License) string {
	data, err := json.Marshal(lic)
	if err != nil {
		t.Fatalf("Failed to marshal license: %v", err)
	}

	tmpFile, err := os.CreateTemp("", "license-*.json")
	if err != nil {
		t.Fatalf("Failed to create temp license file: %v", err)
	}
	defer tmpFile.Close()

	if _, err := tmpFile.Write(data); err != nil {
		t.Fatalf("Failed to write license file: %v", err)
	}

	return tmpFile.Name()
}

// TestVerifyLicenseValid tests that a valid license passes verification
func TestVerifyLicenseValid(t *testing.T) {
	keys := generateTestKeyPair(t)

	// Override public key for this test
	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create a valid license (expires 24 hours from now)
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY-001", 10, expiresAt, keys.PrivateKey)
	if err != nil {
		t.Fatalf("Failed to create license: %v", err)
	}

	// Write to temporary file
	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	// Verify license
	verified, err := VerifyLicense(licPath)
	if err != nil {
		t.Fatalf("License verification failed: %v", err)
	}

	// Check license fields
	if verified.CompanyID != "TestCorp" {
		t.Errorf("CompanyID mismatch: expected TestCorp, got %s", verified.CompanyID)
	}
	if verified.MaxNodes != 10 {
		t.Errorf("MaxNodes mismatch: expected 10, got %d", verified.MaxNodes)
	}
}

// TestVerifyLicenseExpired tests that an expired license is rejected
func TestVerifyLicenseExpired(t *testing.T) {
	keys := generateTestKeyPair(t)

	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create an expired license (expired 24 hours ago)
	expiresAt := time.Now().Add(-24 * time.Hour).Unix()
	lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY-002", 10, expiresAt, keys.PrivateKey)
	if err != nil {
		t.Fatalf("Failed to create license: %v", err)
	}

	// Write to temporary file
	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	// Verify license should fail
	_, err = VerifyLicense(licPath)
	if err != ErrLicenseExpired {
		t.Errorf("Expected ErrLicenseExpired, got %v", err)
	}
}

// TestVerifyLicenseInvalidSignature tests that altered signatures are rejected
func TestVerifyLicenseInvalidSignature(t *testing.T) {
	keys := generateTestKeyPair(t)

	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create a valid license
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY-003", 10, expiresAt, keys.PrivateKey)
	if err != nil {
		t.Fatalf("Failed to create license: %v", err)
	}

	// Tamper with the signature
	lic.Signature = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

	// Write to temporary file
	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	// Verify license should fail
	_, err = VerifyLicense(licPath)
	if err != ErrInvalidSignature {
		t.Errorf("Expected ErrInvalidSignature, got %v", err)
	}
}

// TestVerifyLicenseAlteredPayload tests that altered license data is detected
func TestVerifyLicenseAlteredPayload(t *testing.T) {
	keys := generateTestKeyPair(t)

	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create a valid license
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY-004", 10, expiresAt, keys.PrivateKey)
	if err != nil {
		t.Fatalf("Failed to create license: %v", err)
	}

	// Alter the license data (change MaxNodes)
	lic.MaxNodes = 100

	// Write to temporary file
	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	// Verify license should fail (signature won't match altered data)
	_, err = VerifyLicense(licPath)
	if err != ErrInvalidSignature {
		t.Errorf("Expected ErrInvalidSignature for altered payload, got %v", err)
	}
}

// TestVerifyLicenseMissing tests that missing license file is handled
func TestVerifyLicenseMissing(t *testing.T) {
	_, err := VerifyLicense("/nonexistent/path/to/license.json")
	if err != ErrMissingLicense {
		t.Errorf("Expected ErrMissingLicense, got %v", err)
	}
}

// TestVerifyLicenseInvalidJSON tests that malformed JSON is rejected
func TestVerifyLicenseInvalidJSON(t *testing.T) {
	// Create temporary file with invalid JSON
	tmpFile, err := os.CreateTemp("", "license-*.json")
	if err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	defer tmpFile.Close()
	defer os.Remove(tmpFile.Name())

	tmpFile.WriteString("{ invalid json ]")
	tmpFile.Close()

	// Verify should fail
	_, err = VerifyLicense(tmpFile.Name())
	if err != ErrInvalidFormat {
		t.Errorf("Expected ErrInvalidFormat, got %v", err)
	}
}

// TestVerifyLicenseInvalidPublicKey tests that invalid public keys are rejected
func TestVerifyLicenseInvalidPublicKey(t *testing.T) {
	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = "invalid_base64!@#$"
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create any license
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic := &License{
		CompanyID:  "TestCorp",
		LicenseKey: "TEST-KEY",
		MaxNodes:   10,
		ExpiresAt:  expiresAt,
		Signature:  "valid_base64_signature_here=",
	}

	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	_, err := VerifyLicense(licPath)
	if err != ErrInvalidPublicKey {
		t.Errorf("Expected ErrInvalidPublicKey, got %v", err)
	}
}

// TestSignatureVerificationWithDifferentKey tests that licenses cannot be verified with wrong key
func TestSignatureVerificationWithDifferentKey(t *testing.T) {
	// Generate two different key pairs
	keys1 := generateTestKeyPair(t)
	keys2 := generateTestKeyPair(t)

	// Create license with keys1
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY-005", 10, expiresAt, keys1.PrivateKey)
	if err != nil {
		t.Fatalf("Failed to create license: %v", err)
	}

	// Try to verify with keys2 (wrong key)
	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys2.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	licPath := createTestLicenseFile(t, lic)
	defer os.Remove(licPath)

	_, err = VerifyLicense(licPath)
	if err != ErrInvalidSignature {
		t.Errorf("Expected ErrInvalidSignature when using wrong public key, got %v", err)
	}
}

// TestConstructSignedData tests the deterministic signed data construction
func TestConstructSignedData(t *testing.T) {
	data1 := constructSignedData("TestCorp", "KEY", 10, 1000)
	data2 := constructSignedData("TestCorp", "KEY", 10, 1000)
	data3 := constructSignedData("TestCorp", "KEY", 20, 1000) // Different MaxNodes

	// Same inputs should produce same output
	if string(data1) != string(data2) {
		t.Error("Same inputs produced different signed data")
	}

	// Different inputs should produce different output
	if string(data1) == string(data3) {
		t.Error("Different inputs produced same signed data")
	}
}

// TestLicenseWithMaxNodes tests that MaxNodes is correctly stored and retrieved
func TestLicenseWithMaxNodes(t *testing.T) {
	keys := generateTestKeyPair(t)

	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create licenses with different MaxNodes values
	expiresAt := time.Now().Add(24 * time.Hour).Unix()

	for _, maxNodes := range []int{1, 5, 10, 100, 1000} {
		lic, err := CreateLicense("TestCorp", "TEST-LICENSE-KEY", maxNodes, expiresAt, keys.PrivateKey)
		if err != nil {
			t.Fatalf("Failed to create license with MaxNodes=%d: %v", maxNodes, err)
		}

		licPath := createTestLicenseFile(t, lic)
		defer os.Remove(licPath)

		verified, err := VerifyLicense(licPath)
		if err != nil {
			t.Fatalf("Failed to verify license with MaxNodes=%d: %v", maxNodes, err)
		}

		if verified.MaxNodes != maxNodes {
			t.Errorf("MaxNodes mismatch for value %d: got %d", maxNodes, verified.MaxNodes)
		}
	}
}

// BenchmarkVerifyLicense benchmarks license verification performance
func BenchmarkVerifyLicense(b *testing.B) {
	keys := generateTestKeyPair(&testing.T{})

	oldKey := PublicKeyEd25519
	PublicKeyEd25519 = keys.PublicKey
	defer func() { PublicKeyEd25519 = oldKey }()

	// Create a valid license
	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	lic, _ := CreateLicense("TestCorp", "TEST-LICENSE-KEY", 10, expiresAt, keys.PrivateKey)

	licPath := createTestLicenseFile(&testing.T{}, lic)
	defer os.Remove(licPath)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		VerifyLicense(licPath)
	}
}

// BenchmarkSignLicense benchmarks license signing performance
func BenchmarkSignLicense(b *testing.B) {
	keys := generateTestKeyPair(&testing.T{})
	expiresAt := time.Now().Add(24 * time.Hour).Unix()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		SignLicense("TestCorp", "TEST-LICENSE-KEY", 10, expiresAt, keys.PrivateKey)
	}
}

// BenchmarkGenerateKeyPair benchmarks key pair generation
func BenchmarkGenerateKeyPair(b *testing.B) {
	for i := 0; i < b.N; i++ {
		GenerateKeyPair()
	}
}
