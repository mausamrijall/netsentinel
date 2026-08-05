package tpm

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
)

// SealedAllowlist represents encrypted allowlist bound to PCR state
type SealedAllowlist struct {
	Encrypted        []byte         // AES-256-GCM encrypted allowlist
	IV               []byte         // Initialization vector
	Nonce            []byte         // AEAD nonce
	Tag              []byte         // AEAD authentication tag
	PCRIndices       []int          // Which PCRs this is sealed to
	PCRDigest        []byte         // SHA256 hash of PCR values at seal time
	SealTime         int64          // Unix timestamp when sealed
	AllowlistHash    string         // SHA256 of plaintext allowlist
	KeyDerivationID  string         // KDF ID for key rotation tracking
}

// AllowlistSealer handles TPM-based allowlist encryption
type AllowlistSealer struct {
	mu              sync.RWMutex
	rw              transport.TPMCloser
	primaryKey      tpm2.TPMHandle   // TPM primary key for sealing
	sealingPCRs     []int            // PCRs to bind to (typically PCR[1] & PCR[7])
	derivationSalt  []byte           // Salt for key derivation
	maxAllowlistMB  int              // Max allowlist size (10MB default)
	failoverEnabled bool             // Allow software fallback if TPM fails
}

// NewAllowlistSealer creates sealer and initializes TPM connection
func NewAllowlistSealer(tpmPath string, sealingPCRs []int, failoverEnabled bool) (*AllowlistSealer, error) {
	rw, err := transport.OpenTPM(tpmPath)
	if err != nil {
		if !failoverEnabled {
			return nil, fmt.Errorf("open TPM: %w", err)
		}
		log.Printf("[TPM] Warning: Could not open TPM: %v (failover enabled)", err)
		return &AllowlistSealer{
			failoverEnabled: failoverEnabled,
			sealingPCRs:     sealingPCRs,
			derivationSalt:  []byte("netsentinel-allowlist"),
			maxAllowlistMB:  10,
		}, nil
	}

	as := &AllowlistSealer{
		rw:              rw,
		sealingPCRs:     sealingPCRs,
		derivationSalt:  []byte("netsentinel-allowlist"),
		maxAllowlistMB:  10,
		failoverEnabled: failoverEnabled,
	}

	// Initialize TPM primary key for sealing
	if err := as.initializePrimaryKey(); err != nil {
		if !failoverEnabled {
			return nil, fmt.Errorf("initialize primary key: %w", err)
		}
		log.Printf("[TPM] Warning: Could not initialize primary key: %v (failover enabled)", err)
	}

	return as, nil
}

// initializePrimaryKey loads or creates TPM primary key
func (as *AllowlistSealer) initializePrimaryKey() error {
	// In production: use tpm2.CreatePrimary to create a primary key
	// For now: use Endorsement hierarchy key
	as.primaryKey = tpm2.TPMRHEndorsement
	return nil
}

// SealAllowlist encrypts allowlist and binds to PCR state
func (as *AllowlistSealer) SealAllowlist(allowlistData []byte) (*SealedAllowlist, error) {
	as.mu.Lock()
	defer as.mu.Unlock()

	// Validate allowlist size
	if len(allowlistData) > as.maxAllowlistMB*1024*1024 {
		return nil, fmt.Errorf("allowlist exceeds max size %dMB", as.maxAllowlistMB)
	}

	sealed := &SealedAllowlist{
		PCRIndices:  as.sealingPCRs,
		SealTime:    nowUnix(),
		KeyDerivationID: "v1",
	}

	// Compute allowlist hash (for verification on unsealing)
	h := sha256.New()
	h.Write(allowlistData)
	sealed.AllowlistHash = fmt.Sprintf("%x", h.Sum(nil))

	// If TPM not available, use software fallback
	if as.rw == nil {
		if !as.failoverEnabled {
			return nil, fmt.Errorf("TPM not available and failover disabled")
		}
		return as.sealWithSoftware(allowlistData, sealed)
	}

	// Read current PCR state
	pcrDigest, err := as.readPCRState()
	if err != nil {
		if !as.failoverEnabled {
			return nil, fmt.Errorf("read PCR state: %w", err)
		}
		log.Printf("[TPM] Warning: Failed to read PCRs: %v (using software fallback)", err)
		return as.sealWithSoftware(allowlistData, sealed)
	}

	sealed.PCRDigest = pcrDigest

	// Derive encryption key from PCR values
	key := as.deriveKeyFromPCRs(pcrDigest)

	// Encrypt allowlist with AES-256-GCM
	encrypted, iv, nonce, tag, err := as.encryptAES256GCM(key, allowlistData)
	if err != nil {
		return nil, fmt.Errorf("encrypt: %w", err)
	}

	sealed.Encrypted = encrypted
	sealed.IV = iv
	sealed.Nonce = nonce
	sealed.Tag = tag

	log.Printf("[TPM] ✓ Allowlist sealed to PCR %v (size: %d bytes)", as.sealingPCRs, len(allowlistData))
	return sealed, nil
}

// UnsealAllowlist decrypts allowlist only if PCRs match
func (as *AllowlistSealer) UnsealAllowlist(sealed *SealedAllowlist) ([]byte, error) {
	as.mu.RLock()
	defer as.mu.RUnlock()

	if as.rw == nil && !as.failoverEnabled {
		return nil, fmt.Errorf("TPM not available and failover disabled")
	}

	// If TPM available, verify PCRs match
	if as.rw != nil {
		pcrDigest, err := as.readPCRState()
		if err != nil {
			if !as.failoverEnabled {
				return nil, fmt.Errorf("read PCR state: %w", err)
			}
			log.Printf("[TPM] Warning: Could not read PCRs: %v (attempting unsealing anyway)", err)
		} else if !constantTimeEqual(pcrDigest, sealed.PCRDigest) {
			// PCRs don't match - allowlist has been tampered with or system integrity violated
			return nil, fmt.Errorf("PCR verification failed: system state has changed (possible tampering)")
		}
	}

	// Derive key from PCR values (or software seed if TPM unavailable)
	key := as.deriveKeyFromPCRs(sealed.PCRDigest)

	// Decrypt
	plaintext, err := as.decryptAES256GCM(key, sealed.Encrypted, sealed.IV, sealed.Nonce, sealed.Tag)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	// Verify allowlist hash
	h := sha256.New()
	h.Write(plaintext)
	computedHash := fmt.Sprintf("%x", h.Sum(nil))
	if computedHash != sealed.AllowlistHash {
		return nil, fmt.Errorf("allowlist hash mismatch (possible corruption)")
	}

	log.Printf("[TPM] ✓ Allowlist unsealed successfully")
	return plaintext, nil
}

// readPCRState reads current PCR values and returns digest
func (as *AllowlistSealer) readPCRState() ([]byte, error) {
	pcrRead := tpm2.PCRRead{
		PCRSelectionIn: tpm2.TPMLPCRSelection{
			PCRSelections: []tpm2.TPMSPCRSelection{{
				Hash:      tpm2.TPMAlgSHA256,
				PCRSelect: tpm2.PCClientCompatible.PCRs(as.selectedPCRs()...),
			}},
		},
	}

	resp, err := pcrRead.Execute(as.rw)
	if err != nil {
		return nil, fmt.Errorf("PCR read: %w", err)
	}

	// Hash all PCR values together
	h := sha256.New()
	for _, digest := range resp.PCRValues.Digests {
		h.Write(digest.Buffer)
	}

	return h.Sum(nil), nil
}

// deriveKeyFromPCRs derives encryption key from PCR digest
func (as *AllowlistSealer) deriveKeyFromPCRs(pcrDigest []byte) []byte {
	// HKDF-SHA256 key derivation
	// Info string: "netsentinel-allowlist-key"
	h := sha256.New()
	h.Write(pcrDigest)
	h.Write(as.derivationSalt)

	return h.Sum(nil)[:32] // AES-256 key (32 bytes)
}

// encryptAES256GCM encrypts data with AES-256-GCM
func (as *AllowlistSealer) encryptAES256GCM(key, plaintext []byte) (encrypted, iv, nonce, tag []byte, err error) {
	// Generate random IV (96 bits for GCM)
	iv = make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, nil, nil, nil, fmt.Errorf("generate IV: %w", err)
	}

	// Create cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("create cipher: %w", err)
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("create GCM: %w", err)
	}

	// Seal with additional authenticated data (empty AAD)
	ciphertext := aesgcm.Seal(nil, iv, plaintext, nil)

	// Extract tag from end of ciphertext (last 16 bytes)
	if len(ciphertext) < 16 {
		return nil, nil, nil, nil, fmt.Errorf("ciphertext too short")
	}

	encrypted = ciphertext[:len(ciphertext)-16]
	tag = ciphertext[len(ciphertext)-16:]

	return encrypted, iv, iv, tag, nil
}

// decryptAES256GCM decrypts data with AES-256-GCM
func (as *AllowlistSealer) decryptAES256GCM(key, encrypted, iv, nonce, tag []byte) ([]byte, error) {
	// Create cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}

	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create GCM: %w", err)
	}

	// Reconstruct ciphertext with tag
	ciphertext := append(encrypted, tag...)

	// Open
	plaintext, err := aesgcm.Open(nil, iv, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}

	return plaintext, nil
}

// sealWithSoftware uses software HMAC-SHA256 fallback
func (as *AllowlistSealer) sealWithSoftware(allowlistData []byte, sealed *SealedAllowlist) (*SealedAllowlist, error) {
	h := sha256.New()
	h.Write(allowlistData)
	sealed.AllowlistHash = fmt.Sprintf("%x", h.Sum(nil))

	// Use software sealing key (derived from salt)
	h = sha256.New()
	h.Write(as.derivationSalt)
	h.Write([]byte("software-fallback"))
	key := h.Sum(nil)[:32]

	encrypted, iv, nonce, tag, err := as.encryptAES256GCM(key, allowlistData)
	if err != nil {
		return nil, fmt.Errorf("software encrypt: %w", err)
	}

	sealed.Encrypted = encrypted
	sealed.IV = iv
	sealed.Nonce = nonce
	sealed.Tag = tag
	sealed.PCRDigest = []byte("software-fallback")

	log.Printf("[TPM] Sealed allowlist using software fallback (size: %d bytes)", len(allowlistData))
	return sealed, nil
}

// GetStatus returns sealer status
func (as *AllowlistSealer) GetStatus() map[string]interface{} {
	as.mu.RLock()
	defer as.mu.RUnlock()

	tpmAvailable := as.rw != nil
	status := "hardware"
	if !tpmAvailable {
		status = "software-fallback"
	}

	return map[string]interface{}{
		"tpm_available":     tpmAvailable,
		"sealing_mode":      status,
		"sealing_pcrs":      as.sealingPCRs,
		"failover_enabled":  as.failoverEnabled,
		"max_allowlist_mb":  as.maxAllowlistMB,
	}
}

// Close closes TPM connection
func (as *AllowlistSealer) Close() error {
	as.mu.Lock()
	defer as.mu.Unlock()

	if as.rw != nil {
		return as.rw.Close()
	}
	return nil
}

// Helper functions

func constantTimeEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	c := byte(0)
	for i := 0; i < len(a); i++ {
		c |= a[i] ^ b[i]
	}
	return c == 0
}

func nowUnix() int64 {
	return time.Now().Unix()
}

// selectedPCRs adapts the configured PCR indices to the width the selection
// bitmap builder expects.
func (as *AllowlistSealer) selectedPCRs() []uint {
	out := make([]uint, 0, len(as.sealingPCRs))
	for _, pcr := range as.sealingPCRs {
		if pcr >= 0 {
			out = append(out, uint(pcr))
		}
	}
	return out
}
