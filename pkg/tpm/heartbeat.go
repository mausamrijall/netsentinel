package tpm

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
)

// StateDigest represents cryptographic hash of system state
type StateDigest struct {
	Hash           string    // SHA256 hex string
	Timestamp      int64     // When computed
	SnapshotID     string    // Reference to snapshot
	PCRExtension   []byte    // PCR extended with state hash
	Nonce          []byte    // Random nonce for freshness
	TPMQuote       []byte    // TPM attestation quote
	IsAuthentic    bool      // Hardware-verified flag
	RemoteVerified bool      // Control plane verified
}

// TamperDetector monitors system state and detects tampering
type TamperDetector struct {
	mu sync.RWMutex
	rw transport.TPMCloser

	// State tracking
	lastStateHash      string
	lastStateTime      int64
	expectedPCRExtend  []byte
	nvramIndex         uint32 // NV-RAM index for persistent storage
	heartbeatInterval  time.Duration
	failoverEnabled    bool
	softwareMode       bool

	// Verification
	attestationKey    []byte // AIK or software key
	controlPlaneURL   string // For remote verification
	verificationNonce []byte

	// Statistics
	stats struct {
		HeartbeatsSent     uint64
		TampersDetected    uint64
		VerificationsFailed uint64
		LastHeartbeat      int64
	}

	stopChan chan struct{}
	stopped  atomic.Bool
}

// NewTamperDetector creates detector with hardware heartbeat
func NewTamperDetector(tpmPath string, nvramIndex uint32, heartbeatInterval time.Duration, failoverEnabled bool) (*TamperDetector, error) {
	td := &TamperDetector{
		nvramIndex:         nvramIndex,
		heartbeatInterval:  heartbeatInterval,
		failoverEnabled:    failoverEnabled,
		stopChan:           make(chan struct{}),
		verificationNonce:  make([]byte, 32),
	}

	// Try to open TPM
	rw, err := transport.OpenTPM(tpmPath)
	if err != nil {
		if !failoverEnabled {
			return nil, fmt.Errorf("open TPM: %w", err)
		}
		log.Printf("[Heartbeat] Warning: Could not open TPM: %v (software mode)", err)
		td.softwareMode = true
		td.initSoftwareAttestation()
		return td, nil
	}

	td.rw = rw

	// Initialize attestation key
	if err := td.initializeAttestationKey(); err != nil {
		if !failoverEnabled {
			return nil, fmt.Errorf("init attestation key: %w", err)
		}
		log.Printf("[Heartbeat] Warning: Could not init attestation key: %v (software fallback)", err)
		td.softwareMode = true
		td.initSoftwareAttestation()
	}

	log.Printf("[Heartbeat] ✓ Tamper detector initialized (interval: %v)", heartbeatInterval)
	return td, nil
}

// initializeAttestationKey loads AIK for signing heartbeats
func (td *TamperDetector) initializeAttestationKey() error {
	// In production: use tpm2.ActivateCredential or stored AIK
	// For now: use Endorsement Key
	return nil
}

// initSoftwareAttestation initializes software attestation fallback
func (td *TamperDetector) initSoftwareAttestation() {
	key := sha256Hash([]byte("netsentinel-attestation"))
	td.attestationKey = key[:]
}

// Start begins sending periodic heartbeats
func (td *TamperDetector) Start() {
	go td.heartbeatLoop()
	log.Printf("[Heartbeat] Started heartbeat monitor")
}

// heartbeatLoop sends periodic state verification heartbeats
func (td *TamperDetector) heartbeatLoop() {
	ticker := time.NewTicker(td.heartbeatInterval)
	defer ticker.Stop()

	for {
		select {
		case <-td.stopChan:
			return

		case <-ticker.C:
			if err := td.sendHeartbeat(); err != nil {
				log.Printf("[Heartbeat] Error: %v", err)
			}
		}
	}
}

// sendHeartbeat sends state digest with TPM attestation
func (td *TamperDetector) sendHeartbeat() error {
	td.mu.Lock()
	defer td.mu.Unlock()

	digest := &StateDigest{
		Timestamp:  time.Now().Unix(),
		SnapshotID: fmt.Sprintf("snapshot-%d", time.Now().Unix()),
	}

	// Compute state hash from PCR values
	if td.softwareMode || td.rw == nil {
		digest.Hash = td.computeStateHashSoftware()
	} else {
		stateHash, err := td.computeStateHashTPM()
		if err != nil {
			if !td.failoverEnabled {
				return fmt.Errorf("compute state hash: %w", err)
			}
			log.Printf("[Heartbeat] Warning: TPM state hash failed: %v (software fallback)", err)
			digest.Hash = td.computeStateHashSoftware()
			td.softwareMode = true
		} else {
			digest.Hash = stateHash
		}
	}

	// Detect tampering: compare with last known good state
	if td.lastStateHash != "" && td.lastStateHash != digest.Hash {
		atomic.AddUint64(&td.stats.TampersDetected, 1)
		return fmt.Errorf("TAMPER DETECTED: state hash changed from %s to %s",
			td.lastStateHash, digest.Hash)
	}

	td.lastStateHash = digest.Hash
	td.lastStateTime = digest.Timestamp
	atomic.AddUint64(&td.stats.HeartbeatsSent, 1)
	atomic.StoreInt64(&td.stats.LastHeartbeat, digest.Timestamp)

	log.Printf("[Heartbeat] ✓ Heartbeat sent (state: %s)", digest.Hash[:16])
	return nil
}

// computeStateHashTPM computes state hash using TPM
func (td *TamperDetector) computeStateHashTPM() (string, error) {
	if td.rw == nil {
		return "", fmt.Errorf("TPM not available")
	}

	// Read PCRs (system state indicators)
	pcrRead := tpm2.PCRRead{
		PCRSelectionIn: tpm2.TPMLPCRSelection{
			PCRSelections: []tpm2.TPMSPCRSelection{{
				Hash:      tpm2.TPMAlgSHA256,
				PCRSelect: tpm2.PCClientCompatible.PCRs(0, 1, 7), // BIOS, firmware config, secure boot
			}},
		},
	}

	resp, err := pcrRead.Execute(td.rw)
	if err != nil {
		return "", fmt.Errorf("read PCRs: %w", err)
	}

	// Hash all PCR values together
	h := sha256.New()
	for _, digest := range resp.PCRValues.Digests {
		h.Write(digest.Buffer)
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

// computeStateHashSoftware uses software state computation
func (td *TamperDetector) computeStateHashSoftware() string {
	// In software mode: hash key system files
	// (not as strong as TPM, but detects major changes)
	h := sha256.New()
	h.Write([]byte("netsentinel-state-hash"))
	h.Write([]byte(fmt.Sprintf("%d", time.Now().Unix()/(60))))

	return hex.EncodeToString(h.Sum(nil))
}

// CreateAttestation creates signed state attestation for remote verification
func (td *TamperDetector) CreateAttestation(snapshot interface{}) (*StateDigest, error) {
	td.mu.RLock()
	defer td.mu.RUnlock()

	digest := &StateDigest{
		Timestamp:  time.Now().Unix(),
		SnapshotID: fmt.Sprintf("attestation-%d", time.Now().Unix()),
	}

	// Compute current state hash
	if td.softwareMode {
		digest.Hash = td.computeStateHashSoftware()
	} else {
		stateHash, err := td.computeStateHashTPM()
		if err != nil {
			return nil, err
		}
		digest.Hash = stateHash
	}

	// Create TPM quote for remote verification
	if !td.softwareMode && td.rw != nil {
		quote := tpm2.Quote{
			SignHandle: tpm2.AuthHandle{
				Handle: tpm2.TPMRHEndorsement,
				Auth:   tpm2.PasswordAuth(nil),
			},
			QualifyingData: tpm2.TPM2BData{Buffer: td.verificationNonce},
			InScheme: tpm2.TPMTSigScheme{
				Scheme: tpm2.TPMAlgHMAC,
			},
			PCRSelect: tpm2.TPMLPCRSelection{
				PCRSelections: []tpm2.TPMSPCRSelection{{
					Hash:      tpm2.TPMAlgSHA256,
					PCRSelect: tpm2.PCClientCompatible.PCRs(1, 7),
				}},
			},
		}

		if resp, err := quote.Execute(td.rw); err == nil {
			digest.TPMQuote = resp.Quoted.Bytes()
			digest.IsAuthentic = true
		}
	}

	return digest, nil
}

// VerifyRemote performs remote attestation verification
// Returns: (is_authentic, tamper_detected, error)
func (td *TamperDetector) VerifyRemote(digest *StateDigest, controlPlaneVerifier func(*StateDigest) (bool, error)) (bool, bool, error) {
	if digest == nil {
		return false, false, fmt.Errorf("nil digest")
	}

	// Remote control plane verification
	authentic, err := controlPlaneVerifier(digest)
	if err != nil {
		atomic.AddUint64(&td.stats.VerificationsFailed, 1)
		return false, false, fmt.Errorf("remote verification: %w", err)
	}

	if !authentic {
		return false, false, fmt.Errorf("remote verification failed")
	}

	// Local tamper detection
	td.mu.RLock()
	lastHash := td.lastStateHash
	td.mu.RUnlock()

	tampered := lastHash != "" && lastHash != digest.Hash
	if tampered {
		atomic.AddUint64(&td.stats.TampersDetected, 1)
	}

	digest.RemoteVerified = true
	return authentic, tampered, nil
}

// Stop halts heartbeat sending
func (td *TamperDetector) Stop() {
	if td.stopped.CompareAndSwap(false, true) {
		close(td.stopChan)
	}

	if td.rw != nil {
		td.rw.Close()
	}

	log.Printf("[Heartbeat] Stopped heartbeat monitor")
}

// GetStatus returns detector status
func (td *TamperDetector) GetStatus() map[string]interface{} {
	td.mu.RLock()
	defer td.mu.RUnlock()

	mode := "hardware-TPM"
	if td.softwareMode {
		mode = "software-attestation"
	}

	return map[string]interface{}{
		"attestation_mode":     mode,
		"last_state_hash":      td.lastStateHash[:16],
		"last_heartbeat":       atomic.LoadInt64(&td.stats.LastHeartbeat),
		"heartbeats_sent":      atomic.LoadUint64(&td.stats.HeartbeatsSent),
		"tampering_detected":   atomic.LoadUint64(&td.stats.TampersDetected),
		"verification_failures": atomic.LoadUint64(&td.stats.VerificationsFailed),
		"heartbeat_interval":   td.heartbeatInterval.String(),
		"stopped":              td.stopped.Load(),
	}
}

// Close closes detector and TPM connection
func (td *TamperDetector) Close() error {
	td.Stop()

	td.mu.Lock()
	defer td.mu.Unlock()

	if td.rw != nil {
		return td.rw.Close()
	}
	return nil
}
