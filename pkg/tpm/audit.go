package tpm

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/google/go-tpm/tpm2"
	"github.com/google/go-tpm/tpm2/transport"
)

// AuditEntry represents a hardware-signed security event
type AuditEntry struct {
	Timestamp        int64          `json:"timestamp"`         // Unix timestamp
	EntryID          string         `json:"entry_id"`          // UUID or counter
	EventType        string         `json:"event_type"`        // "anomaly_detected", "config_changed", etc.
	Severity         int            `json:"severity"`          // 1-10 scale
	Description      string         `json:"description"`       // Human-readable event
	SourcePID        uint32         `json:"source_pid"`        // Process that triggered event
	SourceBinary     string         `json:"source_binary"`     // Binary name/path
	DestinationIP    string         `json:"destination_ip"`    // For network anomalies
	DestinationPort  uint16         `json:"destination_port"`  // For network anomalies
	Evidence         string         `json:"evidence"`          // Why this is anomalous
	CounterID        uint64         `json:"counter_id"`        // Monotonic counter (anti-replay)
	PCRSnapshot      []byte         `json:"pcr_snapshot"`      // PCR state at event time
	TPMQuote         []byte         `json:"tpm_quote"`         // TPM attestation quote
	TPMSignature     []byte         `json:"tpm_signature"`     // TPM signature (HMAC or RSA)
	SignatureAlgo    string         `json:"signature_algo"`    // "HMAC-SHA256" or "RSA-PKCS"
	ControlPlaneID   string         `json:"control_plane_id"`  // Identifying the receiver
}

// AuditLogger handles TPM-signed immutable audit logging
type AuditLogger struct {
	mu              sync.RWMutex
	rw              transport.TPMCloser
	entries         []*AuditEntry
	outputPath      string
	counterValue    uint64
	failoverEnabled bool
	softwareMode    bool
	softwareKey     []byte

	// Statistics
	stats struct {
		EntriesLogged     uint64
		EntriesDropped    uint64
		FailoverActivated bool
	}
}

// NewAuditLogger creates audit logger with TPM backing
func NewAuditLogger(tpmPath, outputPath string, failoverEnabled bool) (*AuditLogger, error) {
	al := &AuditLogger{
		outputPath:      outputPath,
		entries:         make([]*AuditEntry, 0, 10000),
		failoverEnabled: failoverEnabled,
	}

	// Try to open TPM
	rw, err := transport.OpenTPM(tpmPath)
	if err != nil {
		if !failoverEnabled {
			return nil, fmt.Errorf("open TPM: %w", err)
		}
		log.Printf("[Audit] Warning: Could not open TPM: %v (failover enabled)", err)
		al.softwareMode = true
		al.initSoftwareKey()
		return al, nil
	}

	al.rw = rw
	log.Printf("[Audit] ✓ TPM audit logging initialized")
	return al, nil
}

// LogEvent records security event with TPM signature
func (al *AuditLogger) LogEvent(eventType string, severity int, description, evidence string, opts ...interface{}) error {
	al.mu.Lock()
	defer al.mu.Unlock()

	entry := &AuditEntry{
		Timestamp:   time.Now().Unix(),
		EntryID:     fmt.Sprintf("%d-%d", time.Now().Unix(), al.counterValue),
		EventType:   eventType,
		Severity:    severity,
		Description: description,
		Evidence:    evidence,
		CounterID:   al.counterValue,
	}

	// Parse optional arguments
	for i := 0; i < len(opts); i += 2 {
		key, ok := opts[i].(string)
		if !ok {
			continue
		}
		val := opts[i+1]

		switch key {
		case "pid":
			if v, ok := val.(uint32); ok {
				entry.SourcePID = v
			}
		case "binary":
			if v, ok := val.(string); ok {
				entry.SourceBinary = v
			}
		case "dest_ip":
			if v, ok := val.(string); ok {
				entry.DestinationIP = v
			}
		case "dest_port":
			if v, ok := val.(uint16); ok {
				entry.DestinationPort = v
			}
		case "control_plane":
			if v, ok := val.(string); ok {
				entry.ControlPlaneID = v
			}
		}
	}

	// Sign entry with TPM
	if al.softwareMode {
		if err := al.signWithSoftware(entry); err != nil {
			al.stats.EntriesDropped++
			return fmt.Errorf("sign entry: %w", err)
		}
	} else {
		if err := al.signWithTPM(entry); err != nil {
			if !al.failoverEnabled {
				al.stats.EntriesDropped++
				return fmt.Errorf("sign with TPM: %w", err)
			}
			// Fallback to software
			log.Printf("[Audit] Warning: TPM signing failed: %v (using software fallback)", err)
			al.softwareMode = true
			al.stats.FailoverActivated = true
			al.initSoftwareKey()
			if err := al.signWithSoftware(entry); err != nil {
				al.stats.EntriesDropped++
				return fmt.Errorf("software sign: %w", err)
			}
		}
	}

	// Append to log
	al.entries = append(al.entries, entry)
	al.counterValue++
	al.stats.EntriesLogged++

	// Periodically flush to disk. Call flushLocked directly: LogEvent already
	// holds al.mu (write lock), so a public Flush would deadlock on RLock.
	if al.stats.EntriesLogged%100 == 0 {
		if err := al.flushLocked(); err != nil {
			log.Printf("[Audit] Warning: Flush failed: %v", err)
		}
	}

	log.Printf("[AUDIT] %s [%d/%d] %s", eventType, severity, 10, description)
	return nil
}

// signWithTPM signs entry using TPM's Attestation Identity Key
func (al *AuditLogger) signWithTPM(entry *AuditEntry) error {
	if al.rw == nil {
		return fmt.Errorf("TPM not available")
	}

	// The quote binds the entry to the TPM: the serialized entry is hashed into
	// the qualifying data, so the resulting signature covers this entry's
	// contents and not just the PCR state.
	entryJSON, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal entry: %w", err)
	}
	qualifying := sha256.Sum256(entryJSON)

	quote := tpm2.Quote{
		SignHandle: tpm2.AuthHandle{
			Handle: tpm2.TPMRHEndorsement,
			Auth:   tpm2.PasswordAuth(nil),
		},
		QualifyingData: tpm2.TPM2BData{Buffer: qualifying[:]},
		InScheme: tpm2.TPMTSigScheme{
			Scheme: tpm2.TPMAlgHMAC,
		},
		PCRSelect: tpm2.TPMLPCRSelection{
			PCRSelections: []tpm2.TPMSPCRSelection{{
				Hash:      tpm2.TPMAlgSHA256,
				PCRSelect: tpm2.PCClientCompatible.PCRs(1, 7), // BIOS config + secure boot
			}},
		},
	}

	// Execute quote
	resp, err := quote.Execute(al.rw)
	if err != nil {
		return fmt.Errorf("TPM quote: %w", err)
	}

	entry.TPMQuote = resp.Quoted.Bytes()
	entry.TPMSignature = tpm2.Marshal(&resp.Signature)
	entry.SignatureAlgo = "HMAC-SHA256"

	// Capture PCR state
	pcrRead := tpm2.PCRRead{
		PCRSelectionIn: tpm2.TPMLPCRSelection{
			PCRSelections: []tpm2.TPMSPCRSelection{{
				Hash:      tpm2.TPMAlgSHA256,
				PCRSelect: tpm2.PCClientCompatible.PCRs(0, 1, 7),
			}},
		},
	}

	pcrResp, err := pcrRead.Execute(al.rw)
	if err != nil {
		return fmt.Errorf("TPM PCR read: %w", err)
	}
	for _, digest := range pcrResp.PCRValues.Digests {
		entry.PCRSnapshot = append(entry.PCRSnapshot, digest.Buffer...)
	}

	log.Printf("[Audit] Entry signed with TPM (counter: %d)", entry.CounterID)
	return nil
}

// signWithSoftware signs entry with HMAC-SHA256 software fallback
func (al *AuditLogger) signWithSoftware(entry *AuditEntry) error {
	if len(al.softwareKey) == 0 {
		al.initSoftwareKey()
	}

	// Serialize entry
	entryJSON, _ := json.Marshal(entry)

	// HMAC-SHA256 signature
	sig := hmacSHA256(al.softwareKey, entryJSON)
	entry.TPMSignature = sig
	entry.SignatureAlgo = "HMAC-SHA256-software"

	return nil
}

// initSoftwareKey initializes software signing key
func (al *AuditLogger) initSoftwareKey() {
	hostname, _ := os.Hostname()
	key := sha256Hash([]byte("netsentinel-audit-" + hostname))
	al.softwareKey = key[:]
}

// Flush writes all entries to disk
func (al *AuditLogger) Flush() error {
	al.mu.RLock()
	defer al.mu.RUnlock()
	return al.flushLocked()
}

// flushLocked writes all entries to disk. Caller must already hold al.mu.
func (al *AuditLogger) flushLocked() error {
	entries := al.entries

	if len(entries) == 0 {
		return nil
	}

	// Marshal to JSON
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	// Write to file
	if err := os.WriteFile(al.outputPath, data, 0600); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	log.Printf("[Audit] Flushed %d entries to %s", len(entries), al.outputPath)
	return nil
}

// Export returns all entries as JSON
func (al *AuditLogger) Export() ([]byte, error) {
	al.mu.RLock()
	defer al.mu.RUnlock()

	return json.MarshalIndent(al.entries, "", "  ")
}

// Count returns number of audit entries
func (al *AuditLogger) Count() int {
	al.mu.RLock()
	defer al.mu.RUnlock()

	return len(al.entries)
}

// GetStats returns audit statistics
func (al *AuditLogger) GetStats() map[string]interface{} {
	al.mu.RLock()
	defer al.mu.RUnlock()

	mode := "hardware-TPM"
	if al.softwareMode {
		mode = "software-HMAC"
	}

	return map[string]interface{}{
		"entries_logged":       al.stats.EntriesLogged,
		"entries_dropped":      al.stats.EntriesDropped,
		"signing_mode":         mode,
		"failover_activated":   al.stats.FailoverActivated,
		"counter_value":        al.counterValue,
		"entries_in_memory":    len(al.entries),
		"output_file":          al.outputPath,
	}
}

// Close closes audit logger and flushes
func (al *AuditLogger) Close() error {
	if err := al.Flush(); err != nil {
		return fmt.Errorf("final flush: %w", err)
	}

	if al.rw != nil {
		return al.rw.Close()
	}

	return nil
}

// Helper functions

func hmacSHA256(key, data []byte) []byte {
	h := sha256.New()
	h.Write(key)
	h.Write(data)
	return h.Sum(nil)
}

func sha256Hash(data []byte) [32]byte {
	return sha256.Sum256(data)
}
