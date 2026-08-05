package telemetry

import (
	"testing"
	"time"

	"netsentinel/internal/db"
)

// TestBroadcastAnomalyDoesNotBlockWithoutStart pins the non-blocking send.
// BroadcastAnomaly is called from the telemetry ingestion path, but the
// broadcast channel is only drained once Start runs. A blocking send would
// stall snapshot processing permanently after the buffer filled.
func TestBroadcastAnomalyDoesNotBlockWithoutStart(t *testing.T) {
	hs := &HTTPServer{broadcaster: NewAlertBroadcaster()}
	record := &db.AnomalyRecord{ID: 1, AnomalyType: "unmapped_port", Severity: "high"}

	done := make(chan struct{})
	go func() {
		// Well past the channel's 100-slot buffer.
		for i := 0; i < 500; i++ {
			hs.BroadcastAnomaly(record)
		}
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("BroadcastAnomaly blocked with no reader draining the channel")
	}
}

func TestBroadcastAnomalyDeliversToRunningBroadcaster(t *testing.T) {
	hs := &HTTPServer{broadcaster: NewAlertBroadcaster()}
	hs.BroadcastAnomaly(&db.AnomalyRecord{ID: 7, AnomalyType: "shadow_endpoint", Severity: "critical"})

	select {
	case msg := <-hs.broadcaster.broadcast:
		resp, ok := msg.(AnomalyResponse)
		if !ok {
			t.Fatalf("broadcast carried %T, want AnomalyResponse", msg)
		}
		if resp.ID != 7 {
			t.Errorf("ID = %d, want 7", resp.ID)
		}
		if resp.Type != "shadow_endpoint" {
			t.Errorf("Type = %q, want shadow_endpoint", resp.Type)
		}
	case <-time.After(time.Second):
		t.Fatal("anomaly was dropped despite free buffer capacity")
	}
}
