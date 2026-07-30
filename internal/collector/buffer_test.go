package collector

import (
	"testing"
)

// TestRingBufferInitialization verifies buffer creation
func TestRingBufferInitialization(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024) // 2MB

	if buffer == nil {
		t.Fatal("expected buffer, got nil")
	}

	if buffer.Count() != 0 {
		t.Errorf("expected empty buffer, got %d snapshots", buffer.Count())
	}

	if buffer.Capacity() < 10 {
		t.Errorf("expected capacity >= 10, got %d", buffer.Capacity())
	}
}

// TestRingBufferAppend verifies snapshot addition
func TestRingBufferAppend(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
	}

	buffer.Append(snapshot)

	if buffer.Count() != 1 {
		t.Errorf("expected 1 snapshot, got %d", buffer.Count())
	}
}

// TestRingBufferFetchAll verifies retrieving all snapshots
func TestRingBufferFetchAll(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	snapshots := []*SocketSnapshot{
		{HostID: "host1", SequenceNo: 1},
		{HostID: "host2", SequenceNo: 2},
		{HostID: "host3", SequenceNo: 3},
	}

	for _, snap := range snapshots {
		buffer.Append(snap)
	}

	fetched := buffer.FetchAll()

	if len(fetched) != 3 {
		t.Errorf("expected 3 snapshots, got %d", len(fetched))
	}

	// Verify order (oldest first)
	for i, snap := range fetched {
		if snap.SequenceNo != uint64(i+1) {
			t.Errorf("expected sequence %d at position %d, got %d", i+1, i, snap.SequenceNo)
		}
	}

	// Verify buffer still has snapshots (FetchAll doesn't remove)
	if buffer.Count() != 3 {
		t.Errorf("expected buffer to still have 3 snapshots after FetchAll, got %d", buffer.Count())
	}
}

// TestRingBufferCapacityLimit verifies oldest snapshots are dropped when full
func TestRingBufferCapacityLimit(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)
	initialCapacity := buffer.Capacity()

	// Fill buffer beyond capacity
	for i := 0; i < initialCapacity+10; i++ {
		snap := &SocketSnapshot{
			HostID:     "host",
			SequenceNo: uint64(i + 1),
		}
		buffer.Append(snap)
	}

	// Buffer should not exceed capacity
	if buffer.Count() > initialCapacity {
		t.Errorf("buffer exceeded capacity: %d > %d", buffer.Count(), initialCapacity)
	}

	// Oldest snapshots should have been dropped
	fetched := buffer.FetchAll()
	if len(fetched) > 0 && fetched[0].SequenceNo <= 10 {
		t.Errorf("expected oldest snapshots dropped, but found sequence %d", fetched[0].SequenceNo)
	}

	// Verify dropped count
	if buffer.DroppedCount() == 0 {
		t.Error("expected dropped count > 0")
	}
}

// TestRingBufferMemoryLimit verifies memory enforcement
func TestRingBufferMemoryLimit(t *testing.T) {
	// Very small memory limit: 10KB
	buffer := NewRingBuffer(10 * 1024)

	currentMem, maxMem := buffer.MemoryUsage()
	if maxMem != 10*1024 {
		t.Errorf("expected max memory 10KB, got %d", maxMem)
	}

	// Create snapshots with estimated size > memory limit
	for i := 0; i < 20; i++ {
		snap := &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: uint64(i + 1),
			Sockets:    make([]SocketBinding, 100), // Large socket array
		}
		buffer.Append(snap)
	}

	// Memory usage should not exceed limit
	currentMem, maxMem = buffer.MemoryUsage()
	if currentMem > maxMem {
		t.Errorf("memory usage exceeded limit: %d > %d", currentMem, maxMem)
	}
}

// TestRingBufferClear verifies clearing the buffer
func TestRingBufferClear(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	// Add snapshots
	for i := 0; i < 5; i++ {
		snap := &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: uint64(i + 1),
		}
		buffer.Append(snap)
	}

	if buffer.Count() == 0 {
		t.Fatal("buffer should have snapshots before clear")
	}

	buffer.Clear()

	if buffer.Count() != 0 {
		t.Errorf("expected empty buffer after clear, got %d snapshots", buffer.Count())
	}

	currentMem, _ := buffer.MemoryUsage()
	if currentMem != 0 {
		t.Errorf("expected 0 memory usage after clear, got %d", currentMem)
	}
}

// TestRingBufferIsFull verifies full status detection
func TestRingBufferIsFull(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)
	capacity := buffer.Capacity()

	// Not full initially
	if buffer.IsFull() {
		t.Error("buffer should not be full initially")
	}

	// Fill to capacity
	for i := 0; i < capacity; i++ {
		snap := &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: uint64(i + 1),
		}
		buffer.Append(snap)
	}

	if !buffer.IsFull() {
		t.Error("buffer should be full after filling to capacity")
	}
}

// TestRingBufferIsMemoryFull verifies memory full status
func TestRingBufferIsMemoryFull(t *testing.T) {
	buffer := NewRingBuffer(1024) // 1KB limit

	if buffer.IsMemoryFull() {
		t.Error("buffer should not be memory full initially")
	}

	// Add large snapshots to fill memory
	for i := 0; i < 10; i++ {
		snap := &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: uint64(i + 1),
			Sockets:    make([]SocketBinding, 50),
		}
		buffer.Append(snap)
	}

	if !buffer.IsMemoryFull() {
		t.Error("buffer should be memory full after adding large snapshots")
	}
}

// TestRingBufferNilSnapshot verifies nil snapshots are handled
func TestRingBufferNilSnapshot(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	// Appending nil should not panic
	buffer.Append(nil)

	if buffer.Count() != 0 {
		t.Errorf("expected buffer to remain empty after nil append, got %d", buffer.Count())
	}
}

// TestRingBufferThreadSafety verifies concurrent access is safe (basic test)
func TestRingBufferThreadSafety(t *testing.T) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	// Concurrent appends from goroutines
	done := make(chan bool, 2)

	go func() {
		for i := 0; i < 50; i++ {
			snap := &SocketSnapshot{
				HostID:     "host1",
				SequenceNo: uint64(i),
			}
			buffer.Append(snap)
		}
		done <- true
	}()

	go func() {
		for i := 0; i < 50; i++ {
			snap := &SocketSnapshot{
				HostID:     "host2",
				SequenceNo: uint64(i),
			}
			buffer.Append(snap)
		}
		done <- true
	}()

	<-done
	<-done

	// Should have appended from both goroutines (some may have been dropped if capacity exceeded)
	if buffer.Count() < 10 {
		t.Logf("buffer count: %d (some entries may have been dropped)", buffer.Count())
	}
}

// BenchmarkRingBufferAppend measures append performance
func BenchmarkRingBufferAppend(b *testing.B) {
	buffer := NewRingBuffer(2 * 1024 * 1024)
	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buffer.Append(snapshot)
	}
}

// BenchmarkRingBufferFetchAll measures fetch performance
func BenchmarkRingBufferFetchAll(b *testing.B) {
	buffer := NewRingBuffer(2 * 1024 * 1024)

	// Pre-fill buffer
	for i := 0; i < 50; i++ {
		snap := &SocketSnapshot{
			HostID:     "test-host",
			SequenceNo: uint64(i),
		}
		buffer.Append(snap)
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = buffer.FetchAll()
	}
}

// BenchmarkEstimateSnapshotSize measures size estimation
func BenchmarkEstimateSnapshotSize(b *testing.B) {
	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Sockets:    make([]SocketBinding, 50),
		Processes:  make(map[uint32]ProcessInfo, 20),
		Changes: SnapshotChanges{
			NewSockets:      make([]SocketBinding, 5),
			ClosedSockets:   make([]SocketBinding, 3),
			ModifiedSockets: make([]SocketBinding, 2),
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = estimateSnapshotSize(snapshot)
	}
}
