package tpm

import (
	"io"
	"log"
	"sync"
	"testing"
	"time"
)

// TestAuditLoggerFlushNoDeadlock ensures LogEvent does not deadlock when the
// periodic flush fires (every 100 entries). Regression: LogEvent held the write
// lock while Flush took a read lock, hanging the logger at the 100th entry.
func TestAuditLoggerFlushNoDeadlock(t *testing.T) {
	silenceLogging := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(silenceLogging)

	logger, err := NewAuditLogger("/dev/null", "/tmp/netsentinel-test-audit.json", true)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 500; i++ {
			if err := logger.LogEvent(
				"anomaly_detected",
				9,
				"unauthorized process",
				"regression deadlock test",
				"pid", uint32(1),
			); err != nil {
				t.Errorf("LogEvent: %v", err)
				return
			}
		}
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("LogEvent deadlocked during periodic flush")
	}
}

func TestAuditLoggerConcurrentLogEvent(t *testing.T) {
	silenceLogging := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(silenceLogging)

	logger, err := NewAuditLogger("/dev/null", "/tmp/netsentinel-test-audit.json", true)
	if err != nil {
		t.Fatal(err)
	}
	defer logger.Close()

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 300; i++ {
				if err := logger.LogEvent(
					"anomaly_detected",
					9,
					"unauthorized process",
					"concurrent test",
					"pid", uint32(1),
				); err != nil {
					t.Errorf("LogEvent: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()

	if got := logger.Count(); got != 1200 {
		t.Fatalf("Count() = %d, want 1200", got)
	}
}
