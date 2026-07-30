package collector

import (
	"sync"
)

// RingBuffer is a thread-safe, fixed-capacity circular buffer for snapshots
// Memory is capped at a hard limit (~2MB for ~100 snapshots at 20KB each)
type RingBuffer struct {
	snapshots    []*SocketSnapshot
	capacity     int
	head         int   // Write position
	tail         int   // Read position (oldest)
	count        int   // Current number of snapshots
	maxMemory    int64 // Hard memory limit (bytes)
	currentMem   int64 // Current memory usage (bytes)
	mu           sync.RWMutex
	droppedCount int64 // Total snapshots dropped due to capacity
}

// NewRingBuffer creates a new ring buffer with specified max memory size
func NewRingBuffer(maxMemory int64) *RingBuffer {
	// Calculate capacity (assume ~20KB per snapshot)
	const avgSnapshotSize = 20 * 1024
	capacity := int(maxMemory / avgSnapshotSize)
	if capacity < 10 {
		capacity = 10 // Minimum 10 snapshots
	}

	return &RingBuffer{
		snapshots: make([]*SocketSnapshot, capacity),
		capacity: capacity,
		maxMemory: maxMemory,
	}
}

// Append adds a snapshot to the buffer, dropping oldest if full or over memory limit
func (rb *RingBuffer) Append(snap *SocketSnapshot) {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if snap == nil {
		return
	}

	// Estimate snapshot size (conservative)
	snapSize := estimateSnapshotSize(snap)

	// Drop oldest snapshots if capacity/memory exceeded
	for (rb.count >= rb.capacity || rb.currentMem+snapSize > rb.maxMemory) && rb.count > 0 {
		oldSnap := rb.snapshots[rb.tail]
		rb.currentMem -= estimateSnapshotSize(oldSnap)
		rb.tail = (rb.tail + 1) % rb.capacity
		rb.count--
		rb.droppedCount++
	}

	// Add new snapshot
	rb.snapshots[rb.head] = snap
	rb.currentMem += snapSize
	rb.head = (rb.head + 1) % rb.capacity
	rb.count++
}

// FetchAll returns all snapshots in order (oldest first) without removing them
func (rb *RingBuffer) FetchAll() []*SocketSnapshot {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	if rb.count == 0 {
		return nil
	}

	result := make([]*SocketSnapshot, rb.count)
	for i := 0; i < rb.count; i++ {
		result[i] = rb.snapshots[(rb.tail+i)%rb.capacity]
	}
	return result
}

// Clear empties the buffer
func (rb *RingBuffer) Clear() {
	rb.mu.Lock()
	defer rb.mu.Unlock()

	rb.head = 0
	rb.tail = 0
	rb.count = 0
	rb.currentMem = 0
}

// Count returns current number of snapshots in buffer
func (rb *RingBuffer) Count() int {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.count
}

// Capacity returns maximum number of snapshots the buffer can hold
func (rb *RingBuffer) Capacity() int {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.capacity
}

// MemoryUsage returns current and max memory usage
func (rb *RingBuffer) MemoryUsage() (current, max int64) {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.currentMem, rb.maxMemory
}

// DroppedCount returns total number of snapshots dropped due to capacity limits
func (rb *RingBuffer) DroppedCount() int64 {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.droppedCount
}

// IsFull returns true if buffer is at capacity
func (rb *RingBuffer) IsFull() bool {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	return rb.count >= rb.capacity
}

// IsMemoryFull returns true if current memory usage is near max
func (rb *RingBuffer) IsMemoryFull() bool {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	// Consider 90% of max as "full" to trigger earlier drops
	return rb.currentMem > (rb.maxMemory * 90 / 100)
}

// estimateSnapshotSize conservatively estimates memory size of a snapshot
func estimateSnapshotSize(snap *SocketSnapshot) int64 {
	if snap == nil {
		return 0
	}

	// Base size: host ID, sequence number, timestamp, hash
	size := int64(256 + 8 + 8 + 64)

	// Add size for sockets (assume 64 bytes per socket on average)
	size += int64(len(snap.Sockets) * 64)

	// Add size for processes (assume 512 bytes per process)
	size += int64(len(snap.Processes) * 512)

	// Add size for changes
	size += int64((len(snap.Changes.NewSockets) + len(snap.Changes.ClosedSockets) + len(snap.Changes.ModifiedSockets)) * 64)

	return size
}
