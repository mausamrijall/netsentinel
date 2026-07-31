package license

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// License represents a NetSentinel license with cryptographic signature
type License struct {
	CompanyID  string `json:"company_id"`
	LicenseKey string `json:"license_key"`
	MaxNodes   int    `json:"max_nodes"`
	ExpiresAt  int64  `json:"expires_at"`
	Signature  string `json:"signature"`
}

// Error types for license verification
type LicenseError string

const (
	ErrLicenseExpired     LicenseError = "license expired"
	ErrInvalidSignature   LicenseError = "invalid signature"
	ErrMissingLicense     LicenseError = "license file not found"
	ErrInvalidFormat      LicenseError = "invalid license format"
	ErrInvalidPublicKey   LicenseError = "invalid public key"
	ErrVerificationFailed LicenseError = "license verification failed"
)

func (e LicenseError) Error() string {
	return string(e)
}

// PublicKeyEd25519 is the embedded Ed25519 public key (32 bytes, base64 encoded)
// This can be overridden at build time via -ldflags
var PublicKeyEd25519 = "YOUR_ED25519_PUBLIC_KEY_BASE64"

// VerifyLicense reads and verifies a license file at the given path
// Returns the License struct if valid, error otherwise
func VerifyLicense(licensePath string) (*License, error) {
	// Check if license file exists
	data, err := os.ReadFile(licensePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrMissingLicense
		}
		return nil, fmt.Errorf("failed to read license file: %w", err)
	}

	// Parse JSON license
	var lic License
	if err := json.Unmarshal(data, &lic); err != nil {
		return nil, ErrInvalidFormat
	}

	// Verify signature
	if err := verifySignature(&lic); err != nil {
		return nil, err
	}

	// Check expiration
	if time.Now().Unix() > lic.ExpiresAt {
		return nil, ErrLicenseExpired
	}

	return &lic, nil
}

// verifySignature verifies the Ed25519 signature of the license
func verifySignature(lic *License) error {
	// Decode public key from base64
	pubKeyBytes, err := base64.StdEncoding.DecodeString(PublicKeyEd25519)
	if err != nil {
		return ErrInvalidPublicKey
	}

	// Validate public key length (Ed25519 public key is 32 bytes)
	if len(pubKeyBytes) != ed25519.PublicKeySize {
		return ErrInvalidPublicKey
	}

	pubKey := ed25519.PublicKey(pubKeyBytes)

	// Construct the signed data (deterministic order)
	signedData := constructSignedData(lic.CompanyID, lic.LicenseKey, lic.MaxNodes, lic.ExpiresAt)

	// Decode signature from base64
	signature, err := base64.StdEncoding.DecodeString(lic.Signature)
	if err != nil {
		return ErrInvalidSignature
	}

	// Verify signature (Ed25519 signature is 64 bytes)
	if len(signature) != ed25519.SignatureSize {
		return ErrInvalidSignature
	}

	// Verify using Ed25519
	if !ed25519.Verify(pubKey, signedData, signature) {
		return ErrInvalidSignature
	}

	return nil
}

// constructSignedData constructs the deterministic data to be signed
// Format: "CompanyID|LicenseKey|MaxNodes|ExpiresAt"
func constructSignedData(companyID, licenseKey string, maxNodes int, expiresAt int64) []byte {
	data := fmt.Sprintf("%s|%s|%d|%d", companyID, licenseKey, maxNodes, expiresAt)
	return []byte(data)
}

// GenerateKeyPair generates an Ed25519 key pair for testing/initial setup
// This should only be used during development, never in production
func GenerateKeyPair() (publicKey, privateKey string, err error) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return "", "", err
	}

	pubKeyB64 := base64.StdEncoding.EncodeToString(pub)
	privKeyB64 := base64.StdEncoding.EncodeToString(priv)

	return pubKeyB64, privKeyB64, nil
}

// SignLicense signs a license with the private key (for license generation)
// Returns the base64-encoded signature
func SignLicense(companyID, licenseKey string, maxNodes int, expiresAt int64, privateKeyB64 string) (string, error) {
	// Decode private key
	privKeyBytes, err := base64.StdEncoding.DecodeString(privateKeyB64)
	if err != nil {
		return "", fmt.Errorf("invalid private key: %w", err)
	}

	// Create Ed25519 private key (seed is first 32 bytes of private key)
	privKey := ed25519.NewKeyFromSeed(privKeyBytes[:32])

	// Sign the data
	signedData := constructSignedData(companyID, licenseKey, maxNodes, expiresAt)
	signature := ed25519.Sign(privKey, signedData)

	// Encode signature as base64
	signatureB64 := base64.StdEncoding.EncodeToString(signature)
	return signatureB64, nil
}

// CreateLicense creates a new signed license
func CreateLicense(companyID, licenseKey string, maxNodes int, expiresAt int64, privateKeyB64 string) (*License, error) {
	sig, err := SignLicense(companyID, licenseKey, maxNodes, expiresAt, privateKeyB64)
	if err != nil {
		return nil, err
	}

	return &License{
		CompanyID:  companyID,
		LicenseKey: licenseKey,
		MaxNodes:   maxNodes,
		ExpiresAt:  expiresAt,
		Signature:  sig,
	}, nil
}
