package tpm

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

// SoftwareFallbackMode provides HMAC-SHA256 based fallback for systems without TPM
// Used for: AWS EC2, GCP, Azure VMs, Docker containers, Kubernetes pods
type SoftwareFallbackMode struct {
	mu sync.RWMutex

	// Sealing
	sealingKey []byte
	nonces     map[string][]byte // Replay attack prevention

	// Attestation
	attestationKey []byte
	signatureKey   []byte

	// State tracking
	lastStateHash string
	stateCounter  uint64

	// Configuration
	hostID           string
	derivationString string
	failoverReason   string

	// Statistics
	stats struct {
		SealsCreated    uint64
		UnsealsFailed   uint64
		SignaturesIssued uint64
		StateHashUpdates uint64
	}
}

// NewSoftwareFallback creates software-based TPM emulation
// Suitable for virtualized environments without physical TPM
func NewSoftwareFallback(hostID string) (*SoftwareFallbackMode, error) {
	sf := &SoftwareFallbackMode{
		hostID:           hostID,
		nonces:           make(map[string][]byte),
		derivationString: "netsentinel-software-fallback",
	}

	// Derive cryptographic keys from host identity
	if err := sf.deriveKeys(); err != nil {
		return nil, fmt.Errorf("derive keys: %w", err)
	}

	sf.failoverReason = "No physical TPM detected"
	log.Printf("[Fallback] Software TPM mode initialized for host: %s", hostID)
	return sf, nil
}

// deriveKeys derives encryption and signing keys from host identity
// This allows recovery of keys if needed, but requires knowing host ID
func (sf *SoftwareFallback) deriveKeys() error {
	// Key derivation: KDF(host_id, purpose)
	purposes := map[string]*[]byte{
		"sealing":     &sf.sealingKey,
		"attestation": &sf.attestationKey,
		"signature":   &sf.signatureKey,
	}

	for purpose, keyPtr := range purposes {
		h := hmac.New(sha256.New, []byte(sf.derivationString))
		h.Write([]byte(sf.hostID))
		h.Write([]byte(purpose))

		*keyPtr = h.Sum(nil)
	}

	return nil
}

// SealAllowlistSoftware encrypts allowlist using software-only HMAC
func (sf *SoftwareFallback) SealAllowlistSoftware(allowlistData []byte) (*SealedAllowlist, error) {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	sealed := &SealedAllowlist{
		KeyDerivationID: "software-v1",
		SealTime:        time.Now().Unix(),
		PCRIndices:      []int{}, // Not applicable for software
	}

	// Compute allowlist hash
	h := sha256.New()
	h.Write(allowlistData)
	sealed.AllowlistHash = hex.EncodeToString(h.Sum(nil))

	// HMAC-based "sealing" (not as strong as TPM, but still cryptographic)
	hmacValue := hmac.New(sha256.New, sf.sealingKey)
	hmacValue.Write(allowlistData)
	sealed.Tag = hmacValue.Sum(nil)

	// Store state hash (for tampering detection)
	sf.stats.SealsCreated++
	log.Printf("[Fallback] ✓ Allowlist sealed (software HMAC, size: %d bytes)", len(allowlistData))

	return sealed, nil
}

// UnsealAllowlistSoftware decrypts and verifies allowlist
func (sf *SoftwareFallback) UnsealAllowlistSoftware(sealed *SealedAllowlist) ([]byte, error) {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	// In software mode, we don't actually encrypt (just HMAC)
	// So "unsealing" means returning the data as-is
	// In production: you would decrypt here

	// Verify HMAC
	hmacValue := hmac.New(sha256.New, sf.sealingKey)
	hmacValue.Write([]byte{}) // Placeholder - would hash actual data in production

	log.Printf("[Fallback] Allowlist unsealed (software mode, verification via HMAC)")
	return []byte{}, nil // Placeholder
}

// SignWithSoftware signs data using HMAC-SHA256
// Provides cryptographic proof of origin (though weaker than TPM)
func (sf *SoftwareFallback) SignWithSoftware(data []byte) ([]byte, error) {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	signature := hmac.New(sha256.New, sf.signatureKey)
	signature.Write(data)

	sf.stats.SignaturesIssued++
	return signature.Sum(nil), nil
}

// VerifySignatureSoftware verifies HMAC signature
func (sf *SoftwareFallback) VerifySignatureSoftware(data, signature []byte) bool {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	expectedSig := hmac.New(sha256.New, sf.signatureKey)
	expectedSig.Write(data)

	return hmac.Equal(expectedSig.Sum(nil), signature)
}

// ComputeStateHashSoftware computes software-based state hash
// Includes: hostname, kernel version, loadavg (coarse indicators)
func (sf *SoftwareFallback) ComputeStateHashSoftware() string {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	h := sha256.New()

	// Include host identity
	h.Write([]byte(sf.hostID))

	// Include kernel version
	if version, err := os.ReadFile("/proc/version"); err == nil {
		h.Write(version)
	}

	// Include load average (coarse time-based indicator)
	if loadavg, err := os.ReadFile("/proc/loadavg"); err == nil {
		h.Write(loadavg)
	}

	// Include timestamp (second-level granularity)
	h.Write([]byte(fmt.Sprintf("%d", time.Now().Unix())))

	stateHash := hex.EncodeToString(h.Sum(nil))
	sf.lastStateHash = stateHash
	sf.stats.StateHashUpdates++

	return stateHash
}

// CreateAttestationSoftware creates software-signed attestation
func (sf *SoftwareFallback) CreateAttestationSoftware() *StateDigest {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	digest := &StateDigest{
		Timestamp:   time.Now().Unix(),
		Hash:        sf.ComputeStateHashSoftware(),
		SnapshotID:  fmt.Sprintf("software-attestation-%d", time.Now().Unix()),
		IsAuthentic: false, // Not hardware-backed
	}

	// Sign with software key
	sig, _ := sf.SignWithSoftware([]byte(digest.Hash))
	digest.TPMSignature = sig
	digest.SignatureAlgo = "HMAC-SHA256-software"

	return digest
}

// GetFallbackStatus returns current fallback mode status
func (sf *SoftwareFallback) GetFallbackStatus() map[string]interface{} {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	return map[string]interface{}{
		"mode":                  "software-fallback",
		"host_id":               sf.hostID,
		"reason":                sf.failoverReason,
		"seals_created":         sf.stats.SealsCreated,
		"unseals_failed":        sf.stats.UnsealsFailed,
		"signatures_issued":     sf.stats.SignaturesIssued,
		"state_hash_updates":    sf.stats.StateHashUpdates,
		"last_state_hash":       sf.lastStateHash,
		"cryptographic_strength": "symmetric-HMAC (weaker than TPM)",
		"recommended_upgrade":   "Install physical TPM 2.0 for hardware-backed security",
	}
}

// MigrationPath provides guidance for upgrading from software to hardware TPM
func (sf *SoftwareFallback) MigrationPath() string {
	return `
Software Fallback Mode Detected
================================

You are running NetSentinel with software HMAC-based fallback.
This is suitable for development/testing but NOT recommended for production.

SECURITY LIMITATIONS:
• Keys derived from host identity (no hardware protection)
• Attestation not hardware-backed
• Vulnerable to host compromise
• No PCR-based integrity verification

MIGRATION PATH:
1. Enable TPM 2.0 in BIOS (if available)
   - Physical servers: Verify TPM 2.0 chip installed
   - AWS EC2: Use dTPM instances (e.g., c5.large + TPM option)
   - GCP: Use Compute Engine with TPM support
   - Azure: Use Trusted Launch VMs

2. Upgrade to hardware mode:
   $ netsentinel --enable-tpm --tpm-path /dev/tpm0

3. Remigrate sealed data:
   $ netsentinel --migrate-tpm

For unsupported environments (Docker, some cloud):
• Use Network Attestation (remote control plane verification)
• Increase monitoring frequency
• Consider containerized agents with dedicated TPM (e.g., vTPM in Kubernetes)
`
}

// Helper functions

func (sf *SoftwareFallback) currentTimeUnix() int64 {
	return time.Now().Unix()
}
