package collector

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"sync"
	"time"
)

// DeltaTracker maintains state and determines whether to send full snapshot or lightweight heartbeat
type DeltaTracker struct {
	lastHash         string        // SHA256 hash of last snapshot state
	lastFullSyncTime time.Time     // When last full snapshot was sent
	fullSyncInterval time.Duration // Mandatory full sync interval (1 hour default)
	mu               sync.RWMutex
}

// Heartbeat is a lightweight payload (~100 bytes) indicating agent liveness
type Heartbeat struct {
	AgentID    string    `json:"agent_id"`
	Timestamp  int64     `json:"timestamp_ns"`
	SequenceNo uint64    `json:"sequence_no"`
	Status     string    `json:"status"` // "alive"
}

// FullSnapshot is the complete state snapshot
type FullSnapshot struct {
	Snapshot *SocketSnapshot `json:"snapshot"`
	IsFull   bool            `json:"is_full"`
}

// DeltaPayload represents either a heartbeat or full snapshot
type DeltaPayload interface {
	IsHeartbeat() bool
}

// IsHeartbeat returns true for heartbeat payloads
func (h *Heartbeat) IsHeartbeat() bool {
	return true
}

// IsHeartbeat returns false for full snapshots
func (f *FullSnapshot) IsHeartbeat() bool {
	return false
}

// NewDeltaTracker creates a new delta tracker
func NewDeltaTracker() *DeltaTracker {
	return &DeltaTracker{
		fullSyncInterval: 1 * time.Hour,
		lastFullSyncTime: time.Now(),
	}
}

// TrackSnapshot determines whether to send a heartbeat or full snapshot
func (dt *DeltaTracker) TrackSnapshot(snap *SocketSnapshot) DeltaPayload {
	dt.mu.Lock()
	defer dt.mu.Unlock()

	// Handle nil snapshot - treat as full snapshot
	if snap == nil {
		return &FullSnapshot{
			Snapshot: nil,
			IsFull:   false,
		}
	}

	// Calculate current snapshot hash
	currentHash := computeSnapshotHash(snap)

	// Time since last full sync
	timeSinceSync := time.Since(dt.lastFullSyncTime)
	forcedFullSync := timeSinceSync >= dt.fullSyncInterval

	// Decision matrix:
	// 1. Unchanged state + within sync interval → Heartbeat
	// 2. Changed state OR time for full sync → Full Snapshot
	// 3. Any anomaly detected → Full Snapshot (anomalies carry context)

	hasAnomalies := len(snap.Changes.NewSockets) > 0 || len(snap.Changes.ClosedSockets) > 0 || len(snap.Changes.ModifiedSockets) > 0

	if currentHash == dt.lastHash && !forcedFullSync && !hasAnomalies {
		// Send lightweight heartbeat
		return &Heartbeat{
			AgentID:    snap.HostID,
			Timestamp:  snap.Timestamp,
			SequenceNo: snap.SequenceNo,
			Status:     "alive",
		}
	}

	// Send full snapshot
	dt.lastHash = currentHash
	dt.lastFullSyncTime = time.Now()

	return &FullSnapshot{
		Snapshot: snap,
		IsFull:   true,
	}
}

// GetLastHash returns the last computed snapshot hash
func (dt *DeltaTracker) GetLastHash() string {
	dt.mu.RLock()
	defer dt.mu.RUnlock()
	return dt.lastHash
}

// GetTimeSinceLastFullSync returns duration since last full snapshot
func (dt *DeltaTracker) GetTimeSinceLastFullSync() time.Duration {
	dt.mu.RLock()
	defer dt.mu.RUnlock()
	return time.Since(dt.lastFullSyncTime)
}

// SetFullSyncInterval updates the mandatory full sync interval
func (dt *DeltaTracker) SetFullSyncInterval(interval time.Duration) {
	dt.mu.Lock()
	defer dt.mu.Unlock()
	if interval > 0 {
		dt.fullSyncInterval = interval
	}
}

// Reset clears tracking state (useful for testing or explicit re-sync)
func (dt *DeltaTracker) Reset() {
	dt.mu.Lock()
	defer dt.mu.Unlock()
	dt.lastHash = ""
	dt.lastFullSyncTime = time.Now()
}

// computeSnapshotHash creates a SHA256 hash of snapshot state
// Hash is computed from socket bindings and processes to detect changes
func computeSnapshotHash(snap *SocketSnapshot) string {
	h := sha256.New()

	// Hash snapshot components for consistent change detection
	if snap == nil {
		return hex.EncodeToString(h.Sum(nil))
	}

	// Include socket bindings in hash
	for _, socket := range snap.Sockets {
		data, _ := json.Marshal(socket)
		h.Write(data)
	}

	// Include process info in hash. Map iteration order is randomized, so PIDs
	// must be sorted or identical snapshots would produce different hashes.
	pids := make([]uint32, 0, len(snap.Processes))
	for pid := range snap.Processes {
		pids = append(pids, pid)
	}
	sort.Slice(pids, func(i, j int) bool { return pids[i] < pids[j] })
	for _, pid := range pids {
		data, _ := json.Marshal(pid)
		h.Write(data)
	}

	return hex.EncodeToString(h.Sum(nil))
}

// GetPayloadSize estimates the size of a payload for bandwidth calculation
func GetPayloadSize(payload DeltaPayload) int {
	if hb, ok := payload.(*Heartbeat); ok {
		// Heartbeat is very small (~100 bytes)
		data, _ := json.Marshal(hb)
		return len(data)
	}

	if fs, ok := payload.(*FullSnapshot); ok {
		// Full snapshot is larger (~20KB)
		if fs.Snapshot != nil {
			// Conservative estimate
			return 20 * 1024
		}
	}

	return 0
}

// BandwidthStats tracks bandwidth reduction from differential reporting
type BandwidthStats struct {
	TotalPayloads       int64
	HeartbeatCount      int64
	FullSnapshotCount   int64
	EstimatedBytes      int64
	EstimatedBytesSaved int64
}

// EstimateReduction calculates theoretical bandwidth savings
func EstimateReduction(heartbeatCount, fullSnapshotCount int64) BandwidthStats {
	const heartbeatSize = 100       // bytes
	const fullSnapshotSize = 20 * 1024 // bytes

	totalPayloads := heartbeatCount + fullSnapshotCount
	estimatedBytes := (heartbeatCount * heartbeatSize) + (fullSnapshotCount * fullSnapshotSize)
	estimatedBytesSaved := heartbeatCount * (fullSnapshotSize - heartbeatSize)

	return BandwidthStats{
		TotalPayloads:       totalPayloads,
		HeartbeatCount:      heartbeatCount,
		FullSnapshotCount:   fullSnapshotCount,
		EstimatedBytes:      estimatedBytes,
		EstimatedBytesSaved: estimatedBytesSaved,
	}
}
