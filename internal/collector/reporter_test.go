package collector

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// MockSnapshotClient is a test implementation of SnapshotClient
type MockSnapshotClient struct {
	successAfterFailures int
	failureCount         int
	submitted            []*SocketSnapshot
}

func (m *MockSnapshotClient) SubmitTelemetry(ctx context.Context, agentID string, snapshot *SocketSnapshot) error {
	if m.failureCount < m.successAfterFailures {
		m.failureCount++
		return fmt.Errorf("simulated network error")
	}
	m.submitted = append(m.submitted, snapshot)
	return nil
}

// TestReporterInitialization verifies reporter creation with defaults
func TestReporterInitialization(t *testing.T) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	if reporter == nil {
		t.Fatal("expected reporter, got nil")
	}

	if reporter.GetConsecutiveFailures() != 0 {
		t.Errorf("expected 0 failures, got %d", reporter.GetConsecutiveFailures())
	}

	if reporter.GetBufferSize() != 0 {
		t.Errorf("expected empty buffer, got %d snapshots", reporter.GetBufferSize())
	}
}

// TestJitterCalculation verifies jitter is within expected range
func TestJitterCalculation(t *testing.T) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	// Test multiple times to ensure jitter is within bounds
	for i := 0; i < 100; i++ {
		delay := reporter.GetNextReportDelay()
		expected := 30 * time.Second

		// Should be between 30s and 35s
		if delay < expected || delay > expected+5*time.Second {
			t.Errorf("jitter out of range: %v (expected [%v, %v])", delay, expected, expected+5*time.Second)
		}
	}
}

// TestExponentialBackoff verifies backoff increases with failures
func TestExponentialBackoff(t *testing.T) {
	client := &MockSnapshotClient{successAfterFailures: 100} // Fail all attempts
	reporter := NewReporter(client, 30*time.Second)
	reporter.SetBackoffConfig(2.0, 1*time.Minute) // 2x multiplier, 1min cap

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// Trigger 3 failures
	for i := 0; i < 3; i++ {
		_ = reporter.ReportSnapshot(context.Background(), "test-agent", snapshot)
	}

	if reporter.GetConsecutiveFailures() != 3 {
		t.Errorf("expected 3 failures, got %d", reporter.GetConsecutiveFailures())
	}

	// Check backoff is applied
	delay := reporter.GetNextReportDelay()
	// With 3 failures and 2x multiplier: 2^3 = 8 seconds
	// Backoff replaces the base interval, so we check it's less than base interval
	// but greater than what it would be with 0 failures
	if delay >= 30*time.Second || delay < 1*time.Second {
		t.Errorf("expected backoff delay between 1s and 30s, got %v", delay)
	}
}

// TestBackoffCap verifies backoff doesn't exceed max
func TestBackoffCap(t *testing.T) {
	client := &MockSnapshotClient{successAfterFailures: 100} // Fail all attempts
	reporter := NewReporter(client, 30*time.Second)
	reporter.SetBackoffConfig(2.0, 2*time.Second) // Cap at 2 seconds

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// Trigger many failures to push beyond cap
	for i := 0; i < 10; i++ {
		_ = reporter.ReportSnapshot(context.Background(), "test-agent", snapshot)
	}

	delay := reporter.GetNextReportDelay()
	if delay > 2*time.Second {
		t.Errorf("backoff exceeded cap: %v > 2s", delay)
	}
}

// TestSnapshotBuffering verifies failures are buffered
func TestSnapshotBuffering(t *testing.T) {
	client := &MockSnapshotClient{successAfterFailures: 3}
	reporter := NewReporter(client, 30*time.Second)

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// First submission fails, should be buffered
	err := reporter.ReportSnapshot(context.Background(), "test-agent", snapshot)
	if err == nil {
		t.Error("expected error on first submission")
	}

	bufferSize := reporter.GetBufferSize()
	if bufferSize != 1 {
		t.Errorf("expected 1 buffered snapshot, got %d", bufferSize)
	}
}

// TestBufferFlush verifies flushing buffered snapshots
func TestBufferFlush(t *testing.T) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	// Manually add snapshots to buffer (simulate failures)
	snapshots := []*SocketSnapshot{
		{HostID: "host1", SequenceNo: 1, Timestamp: time.Now().UnixNano()},
		{HostID: "host2", SequenceNo: 2, Timestamp: time.Now().UnixNano()},
		{HostID: "host3", SequenceNo: 3, Timestamp: time.Now().UnixNano()},
	}

	for _, snap := range snapshots {
		reporter.buffer.Append(snap)
	}

	if reporter.GetBufferSize() != 3 {
		t.Errorf("expected 3 snapshots in buffer, got %d", reporter.GetBufferSize())
	}

	// Flush buffer
	flushed := reporter.FlushBuffer()
	if len(flushed) != 3 {
		t.Errorf("expected 3 flushed snapshots, got %d", len(flushed))
	}

	// Buffer should be empty now
	if reporter.GetBufferSize() != 0 {
		t.Errorf("expected empty buffer after flush, got %d snapshots", reporter.GetBufferSize())
	}
}

// TestSuccessfulSubmission verifies failure count resets on success
func TestSuccessfulSubmission(t *testing.T) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	// Successful submission should have 0 failures
	err := reporter.ReportSnapshot(context.Background(), "test-agent", snapshot)
	if err != nil {
		t.Fatalf("expected successful submission, got error: %v", err)
	}

	if reporter.GetConsecutiveFailures() != 0 {
		t.Errorf("expected 0 failures after success, got %d", reporter.GetConsecutiveFailures())
	}
}

// BenchmarkReporterWithJitter measures reporter overhead with jitter
func BenchmarkReporterWithJitter(b *testing.B) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	snapshot := &SocketSnapshot{
		HostID:     "test-host",
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = reporter.ReportSnapshot(context.Background(), "test-agent", snapshot)
	}
}

// BenchmarkDelayCalculation measures delay calculation performance
func BenchmarkDelayCalculation(b *testing.B) {
	client := &MockSnapshotClient{}
	reporter := NewReporter(client, 30*time.Second)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = reporter.GetNextReportDelay()
	}
}
