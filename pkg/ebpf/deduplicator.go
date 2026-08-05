package ebpf

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// EventFingerprint uniquely identifies an event for deduplication
type EventFingerprint struct {
	Hash      string    // SHA256 of canonical event state
	PID       uint32    // Process ID
	Type      string    // Event type (process, connection, listen)
	Timestamp time.Time // First seen time
	SeenCount uint32    // Number of times seen
}

// Deduplicator handles event deduplication in dual-mode (eBPF + /proc)
type Deduplicator struct {
	mu          sync.RWMutex
	fingerprints map[string]*EventFingerprint

	// Configuration
	ttl               time.Duration // How long to keep fingerprints
	maxFingerprints   int          // Max fingerprints to track
	cleanupInterval   time.Duration

	// Statistics
	stats struct {
		EventsProcessed  uint64
		EventsDuplicated uint64
		EventsNew        uint64
		FingerprintsHeld uint64
	}
}

// NewDeduplicator creates new deduplicator instance
func NewDeduplicator(ttl time.Duration, maxFingerprints int) *Deduplicator {
	d := &Deduplicator{
		fingerprints:     make(map[string]*EventFingerprint),
		ttl:              ttl,
		maxFingerprints:  maxFingerprints,
		cleanupInterval:  ttl / 2,
	}

	// Start periodic cleanup
	go d.cleanupLoop()

	return d
}

// ProcessEventHash computes canonical hash for a process event
// Captures: PID, filename, UID - these uniquely identify a process execution
func ProcessEventHash(e *ProcessEvent) string {
	h := sha256.New()
	fmt.Fprintf(h, "proc:%d:%s:%d", e.PID, string(cstring(e.Filename[:])), e.UID)
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// ConnectEventHash computes canonical hash for a connection event
// Captures: PID, src IP, src port, dst IP, dst port
func ConnectEventHash(e *ConnectEvent) string {
	h := sha256.New()
	fmt.Fprintf(h, "conn:%d:%d:%d:%d:%d",
		e.PID, e.SAddr, e.SPort, e.DAddr, e.DPort)
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// ListenEventHash computes canonical hash for a listening socket
// Captures: PID, port, address
func ListenEventHash(e *ListenEvent) string {
	h := sha256.New()
	fmt.Fprintf(h, "listen:%d:%d:%d",
		e.PID, e.Port, e.Addr)
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// IsDuplicate checks if event is duplicate
// Returns: (isDuplicate, fingerprint)
func (d *Deduplicator) IsDuplicate(hash, eventType string, pid uint32) (bool, *EventFingerprint) {
	d.mu.RLock()
	defer d.mu.RUnlock()

	fp, exists := d.fingerprints[hash]
	if !exists {
		return false, nil
	}

	// Check if fingerprint is still fresh
	if time.Since(fp.Timestamp) > d.ttl {
		return false, nil
	}

	return true, fp
}

// RecordEvent records event fingerprint for deduplication
// Returns: (isNew, fingerprint)
func (d *Deduplicator) RecordEvent(hash, eventType string, pid uint32) (bool, *EventFingerprint) {
	d.mu.Lock()
	defer d.mu.Unlock()

	fp, exists := d.fingerprints[hash]
	if exists {
		// Update existing fingerprint
		fp.SeenCount++
		if time.Since(fp.Timestamp) > d.ttl {
			// Expired, treat as new
			fp.Timestamp = time.Now()
			fp.SeenCount = 1
			return true, fp
		}
		return false, fp
	}

	// New fingerprint
	fp = &EventFingerprint{
		Hash:      hash,
		PID:       pid,
		Type:      eventType,
		Timestamp: time.Now(),
		SeenCount: 1,
	}

	d.fingerprints[hash] = fp

	// Check if we're at capacity
	if len(d.fingerprints) > d.maxFingerprints {
		d.evictOldest()
	}

	return true, fp
}

// CheckAndRecord atomically checks for duplicate and records fingerprint
func (d *Deduplicator) CheckAndRecord(hash, eventType string, pid uint32) (bool, *EventFingerprint) {
	d.mu.Lock()
	defer d.mu.Unlock()

	// Check existing
	fp, exists := d.fingerprints[hash]
	if exists && time.Since(fp.Timestamp) <= d.ttl {
		fp.SeenCount++
		return false, fp // Duplicate
	}

	// New or expired - record it
	if exists {
		fp.Timestamp = time.Now()
		fp.SeenCount = 1
	} else {
		fp = &EventFingerprint{
			Hash:      hash,
			PID:       pid,
			Type:      eventType,
			Timestamp: time.Now(),
			SeenCount: 1,
		}
		d.fingerprints[hash] = fp
	}

	// Evict if at capacity
	if len(d.fingerprints) > d.maxFingerprints {
		d.evictOldest()
	}

	return true, fp // New
}

// evictOldest removes oldest fingerprint (must hold lock)
func (d *Deduplicator) evictOldest() {
	var oldest string
	var oldestTime time.Time

	for hash, fp := range d.fingerprints {
		if oldestTime.IsZero() || fp.Timestamp.Before(oldestTime) {
			oldest = hash
			oldestTime = fp.Timestamp
		}
	}

	if oldest != "" {
		delete(d.fingerprints, oldest)
	}
}

// cleanupLoop periodically removes expired fingerprints
func (d *Deduplicator) cleanupLoop() {
	ticker := time.NewTicker(d.cleanupInterval)
	defer ticker.Stop()

	for range ticker.C {
		d.cleanup()
	}
}

// cleanup removes expired fingerprints
func (d *Deduplicator) cleanup() {
	d.mu.Lock()
	defer d.mu.Unlock()

	now := time.Now()
	for hash, fp := range d.fingerprints {
		if now.Sub(fp.Timestamp) > d.ttl {
			delete(d.fingerprints, hash)
		}
	}
}

// GetStats returns deduplication statistics
func (d *Deduplicator) GetStats() map[string]uint64 {
	d.mu.RLock()
	defer d.mu.RUnlock()

	return map[string]uint64{
		"events_processed":   d.stats.EventsProcessed,
		"events_duplicated":  d.stats.EventsDuplicated,
		"events_new":         d.stats.EventsNew,
		"fingerprints_held":  uint64(len(d.fingerprints)),
	}
}

// Clear removes all fingerprints
func (d *Deduplicator) Clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fingerprints = make(map[string]*EventFingerprint)
}

// Count returns number of tracked fingerprints
func (d *Deduplicator) Count() int {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return len(d.fingerprints)
}
