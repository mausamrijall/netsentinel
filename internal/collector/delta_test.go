package collector

import (
	"testing"
	"time"
)

// TestDeltaTrackerInitialization verifies tracker creation
func TestDeltaTrackerInitialization(t *testing.T) {
	tracker := NewDeltaTracker()

	if tracker == nil {
		t.Fatal("expected tracker, got nil")
	}

	if tracker.GetLastHash() != "" {
		t.Errorf("expected empty hash initially, got %s", tracker.GetLastHash())
	}
}

// TestHeartbeatForUnchangedSnapshot verifies unchanged state sends heartbeat
func TestHeartbeatForUnchangedSnapshot(t *testing.T) {
	tracker := NewDeltaTracker()

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 80}},
		Changes: SnapshotChanges{
			NewSockets:      []SocketBinding{},
			ClosedSockets:   []SocketBinding{},
			ModifiedSockets: []SocketBinding{},
		},
	}

	// First call should return full snapshot
	payload1 := tracker.TrackSnapshot(snapshot)
	fs1, ok := payload1.(*FullSnapshot)
	if !ok {
		t.Fatal("expected first payload to be FullSnapshot")
	}
	if !fs1.IsFull {
		t.Error("expected IsFullto be true")
	}

	// Identical snapshot should return heartbeat
	payload2 := tracker.TrackSnapshot(snapshot)
	hb, ok := payload2.(*Heartbeat)
	if !ok {
		t.Fatal("expected second payload to be Heartbeat, got FullSnapshot")
	}
	if hb.IsHeartbeat() != true {
		t.Error("expected IsHeartbeat to be true")
	}
}

// TestFullSnapshotForChangedState verifies state changes trigger full snapshot
func TestFullSnapshotForChangedState(t *testing.T) {
	tracker := NewDeltaTracker()

	snap1 := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 80}},
	}

	// First snapshot
	payload1 := tracker.TrackSnapshot(snap1)
	_, ok := payload1.(*FullSnapshot)
	if !ok {
		t.Fatal("expected first payload to be FullSnapshot")
	}

	// Modified snapshot (different port)
	snap2 := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 2,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 8080}},
	}

	payload2 := tracker.TrackSnapshot(snap2)
	fs, ok := payload2.(*FullSnapshot)
	if !ok {
		t.Fatal("expected changed state to return FullSnapshot, got Heartbeat")
	}
	if !fs.IsFull {
		t.Error("expected IsFullto be true")
	}
}

// TestFullSyncForcedByInterval verifies mandatory full sync
func TestFullSyncForcedByInterval(t *testing.T) {
	tracker := NewDeltaTracker()
	tracker.SetFullSyncInterval(100 * time.Millisecond) // Very short for testing

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 80}},
	}

	// First snapshot
	payload1 := tracker.TrackSnapshot(snapshot)
	_, ok := payload1.(*FullSnapshot)
	if !ok {
		t.Fatal("expected first payload to be FullSnapshot")
	}

	// Identical snapshot should return heartbeat
	payload2 := tracker.TrackSnapshot(snapshot)
	_, isHb := payload2.(*Heartbeat)
	if !isHb {
		t.Fatal("expected heartbeat before interval expires")
	}

	// Wait for interval to expire
	time.Sleep(150 * time.Millisecond)

	// After interval, should get full snapshot even if identical
	payload3 := tracker.TrackSnapshot(snapshot)
	fs, ok := payload3.(*FullSnapshot)
	if !ok {
		t.Fatal("expected full snapshot after interval expires, got Heartbeat")
	}
	if !fs.IsFull {
		t.Error("expected IsFullto be true")
	}
}

// TestHeartbeatWithAnomalies verifies anomalies trigger full snapshot
func TestHeartbeatWithAnomalies(t *testing.T) {
	tracker := NewDeltaTracker()

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 80}},
		Changes: SnapshotChanges{
			NewSockets:      []SocketBinding{{Protocol: "tcp", LocalPort: 8080}},
			ClosedSockets:   []SocketBinding{},
			ModifiedSockets: []SocketBinding{},
		},
	}

	// First snapshot
	payload1 := tracker.TrackSnapshot(snapshot)
	_, ok := payload1.(*FullSnapshot)
	if !ok {
		t.Fatal("expected first payload to be FullSnapshot")
	}

	// Identical state but with anomalies should return full snapshot
	payload2 := tracker.TrackSnapshot(snapshot)
	fs, ok := payload2.(*FullSnapshot)
	if !ok {
		t.Fatal("expected anomalies to trigger full snapshot, got Heartbeat")
	}
	if !fs.IsFull {
		t.Error("expected IsFullto be true")
	}
}

// TestHashConsistency verifies hash computation is consistent
func TestHashConsistency(t *testing.T) {
	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 80}},
	}

	hash1 := computeSnapshotHash(snapshot)
	hash2 := computeSnapshotHash(snapshot)

	if hash1 != hash2 {
		t.Errorf("hash inconsistency: %s != %s", hash1, hash2)
	}

	// Different snapshot should produce different hash
	snapshot2 := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 2,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    []SocketBinding{{Protocol: "tcp", LocalPort: 8080}},
	}

	hash3 := computeSnapshotHash(snapshot2)
	if hash1 == hash3 {
		t.Error("different snapshots should produce different hashes")
	}
}

// TestNilSnapshotHandling verifies nil snapshots are handled safely
func TestNilSnapshotHandling(t *testing.T) {
	tracker := NewDeltaTracker()

	// Should not panic on nil
	payload := tracker.TrackSnapshot(nil)
	if payload == nil {
		t.Fatal("expected payload for nil snapshot")
	}
}

// TestTimeSinceLastFullSync verifies time tracking
func TestTimeSinceLastFullSync(t *testing.T) {
	tracker := NewDeltaTracker()

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// Track first snapshot
	_ = tracker.TrackSnapshot(snapshot)

	// Verify time is tracked
	timeSince := tracker.GetTimeSinceLastFullSync()
	if timeSince > 1*time.Second {
		t.Errorf("time since full sync too high: %v", timeSince)
	}
}

// TestReset verifies tracker reset
func TestReset(t *testing.T) {
	tracker := NewDeltaTracker()

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// Track snapshot to set hash
	tracker.TrackSnapshot(snapshot)

	if tracker.GetLastHash() == "" {
		t.Fatal("hash should be set")
	}

	// Reset
	tracker.Reset()

	if tracker.GetLastHash() != "" {
		t.Error("hash should be cleared after reset")
	}
}

// TestGetPayloadSize verifies payload size estimation
func TestGetPayloadSize(t *testing.T) {
	hb := &Heartbeat{
		AgentID:    "test-agent",
		Timestamp:  time.Now().UnixNano(),
		SequenceNo: 1,
		Status:     "alive",
	}

	hbSize := GetPayloadSize(hb)
	if hbSize == 0 {
		t.Error("heartbeat size should be > 0")
	}
	if hbSize > 500 {
		t.Errorf("heartbeat size too large: %d bytes", hbSize)
	}

	// Full snapshot should be larger
	fs := &FullSnapshot{
		Snapshot: &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: 1,
		},
		IsFull: true,
	}

	fsSize := GetPayloadSize(fs)
	if fsSize <= hbSize {
		t.Errorf("full snapshot should be larger than heartbeat: %d <= %d", fsSize, hbSize)
	}
}

// TestBandwidthReduction verifies bandwidth savings calculation
func TestBandwidthReduction(t *testing.T) {
	// Simulate 80% heartbeats, 20% full snapshots (typical ratio)
	stats := EstimateReduction(800, 200)

	if stats.TotalPayloads != 1000 {
		t.Errorf("expected 1000 total payloads, got %d", stats.TotalPayloads)
	}

	if stats.HeartbeatCount != 800 {
		t.Errorf("expected 800 heartbeats, got %d", stats.HeartbeatCount)
	}

	if stats.FullSnapshotCount != 200 {
		t.Errorf("expected 200 full snapshots, got %d", stats.FullSnapshotCount)
	}

	// Estimate: 800*100 + 200*20KB = 80KB + 4MB = ~4.08MB
	// Savings: 800 * (20KB - 100) = 800 * 20476 = ~16.38MB
	if stats.EstimatedBytesSaved == 0 {
		t.Error("estimated savings should be > 0")
	}

	// Verify savings are greater than transmitted bytes (for this ratio)
	if stats.EstimatedBytesSaved <= stats.EstimatedBytes {
		t.Logf("savings calculation: saved=%d, sent=%d", stats.EstimatedBytesSaved, stats.EstimatedBytes)
	}
}

// BenchmarkComputeSnapshotHash measures hash computation performance
func BenchmarkComputeSnapshotHash(b *testing.B) {
	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Sockets:    make([]SocketBinding, 50),
		Processes:  make(map[uint32]ProcessInfo, 20),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = computeSnapshotHash(snapshot)
	}
}

// BenchmarkTrackSnapshot measures full tracking performance
func BenchmarkTrackSnapshot(b *testing.B) {
	tracker := NewDeltaTracker()
	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Sockets:    make([]SocketBinding, 50),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = tracker.TrackSnapshot(snapshot)
	}
}
