package ebpf

import (
	"testing"
	"time"
)

func TestProcessEventHash(t *testing.T) {
	e1 := &ProcessEvent{
		PID: 1234,
		UID: 1000,
		Filename: [256]byte{},
	}
	copy(e1.Filename[:], "test")

	e2 := &ProcessEvent{
		PID: 1234,
		UID: 1000,
		Filename: [256]byte{},
	}
	copy(e2.Filename[:], "test")

	hash1 := ProcessEventHash(e1)
	hash2 := ProcessEventHash(e2)

	if hash1 != hash2 {
		t.Error("Identical events should produce same hash")
	}

	// Different PID should produce different hash
	e3 := &ProcessEvent{
		PID: 5678,
		UID: 1000,
		Filename: [256]byte{},
	}
	copy(e3.Filename[:], "test")

	hash3 := ProcessEventHash(e3)
	if hash1 == hash3 {
		t.Error("Different events should produce different hash")
	}
}

func TestConnectEventHash(t *testing.T) {
	e1 := &ConnectEvent{
		PID: 1234,
		SAddr: 0x7f000001, // 127.0.0.1
		SPort: 12345,
		DAddr: 0xc0a80001, // 192.168.0.1
		DPort: 80,
	}

	e2 := &ConnectEvent{
		PID: 1234,
		SAddr: 0x7f000001,
		SPort: 12345,
		DAddr: 0xc0a80001,
		DPort: 80,
	}

	hash1 := ConnectEventHash(e1)
	hash2 := ConnectEventHash(e2)

	if hash1 != hash2 {
		t.Error("Identical connection events should produce same hash")
	}

	// Different port should produce different hash
	e3 := &ConnectEvent{
		PID: 1234,
		SAddr: 0x7f000001,
		SPort: 12345,
		DAddr: 0xc0a80001,
		DPort: 443,
	}

	hash3 := ConnectEventHash(e3)
	if hash1 == hash3 {
		t.Error("Different connection events should produce different hash")
	}
}

func TestDeduplicatorRecordAndCheck(t *testing.T) {
	d := NewDeduplicator(1*time.Second, 1000)
	defer d.Clear()

	hash1 := "test-hash-1"

	// First event should be new
	isNew, fp := d.CheckAndRecord(hash1, "process", 1234)
	if !isNew {
		t.Error("First event should be new")
	}
	if fp.SeenCount != 1 {
		t.Errorf("SeenCount should be 1, got %d", fp.SeenCount)
	}

	// Second identical event should be duplicate
	isNew, fp = d.CheckAndRecord(hash1, "process", 1234)
	if isNew {
		t.Error("Duplicate event should not be new")
	}
	if fp.SeenCount != 2 {
		t.Errorf("SeenCount should be 2, got %d", fp.SeenCount)
	}

	// Third event with different hash should be new
	hash2 := "test-hash-2"
	isNew, fp = d.CheckAndRecord(hash2, "connection", 5678)
	if !isNew {
		t.Error("Event with different hash should be new")
	}
}

func TestDeduplicatorExpiry(t *testing.T) {
	d := NewDeduplicator(100*time.Millisecond, 1000)
	defer d.Clear()

	hash := "test-hash"

	// Record event
	isNew, _ := d.CheckAndRecord(hash, "process", 1234)
	if !isNew {
		t.Fatal("First event should be new")
	}

	// Should be duplicate immediately
	isNew, _ = d.CheckAndRecord(hash, "process", 1234)
	if isNew {
		t.Error("Should be duplicate before TTL expires")
	}

	// Wait for TTL to expire
	time.Sleep(150 * time.Millisecond)

	// Should now be new again (expired)
	isNew, _ = d.CheckAndRecord(hash, "process", 1234)
	if !isNew {
		t.Error("Event should be new after TTL expires")
	}
}

func TestDeduplicatorCapacity(t *testing.T) {
	d := NewDeduplicator(10*time.Second, 100) // Max 100 fingerprints
	defer d.Clear()

	// Add 150 events (more than capacity)
	for i := 0; i < 150; i++ {
		hash := string(rune(i))
		d.RecordEvent(hash, "test", uint32(i))
	}

	// Count should not exceed max
	count := d.Count()
	if count > 100 {
		t.Errorf("Count %d exceeds max 100", count)
	}
}

func TestDeduplicatorClear(t *testing.T) {
	d := NewDeduplicator(1*time.Second, 1000)

	// Add events
	d.RecordEvent("hash1", "process", 1234)
	d.RecordEvent("hash2", "connection", 5678)

	if d.Count() != 2 {
		t.Errorf("Expected 2 fingerprints, got %d", d.Count())
	}

	// Clear
	d.Clear()

	if d.Count() != 0 {
		t.Errorf("After clear, count should be 0, got %d", d.Count())
	}
}

func BenchmarkDeduplicatorCheckAndRecord(b *testing.B) {
	d := NewDeduplicator(1*time.Second, 10000)
	defer d.Clear()

	hashes := make([]string, 1000)
	for i := 0; i < 1000; i++ {
		hashes[i] = string(rune(i))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hash := hashes[i%len(hashes)]
		d.CheckAndRecord(hash, "test", uint32(i))
	}
}
