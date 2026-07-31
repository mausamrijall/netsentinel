package collector

import (
	"context"
	"testing"
	"time"
)

// TestUnixSocketTypeConversion verifies socket type parsing
func TestUnixSocketTypeConversion(t *testing.T) {
	tests := []struct {
		name      string
		typeField string
		expected  UnixSocketType
	}{
		{"DGRAM", "1", UnixDgram},
		{"STREAM", "2", UnixStream},
		{"SEQPACKET", "5", UnixSeqpacket},
		{"UNKNOWN", "99", UnixStream}, // Default to stream
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseUnixSocketType(tt.typeField)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

// TestUnixSocketStateConversion verifies state parsing
func TestUnixSocketStateConversion(t *testing.T) {
	tests := []struct {
		name      string
		stateField string
		expected  string
	}{
		{"UNBOUND", "-1", "UNBOUND"},
		{"CLOSE", "0", "CLOSE"},
		{"BOUND", "1", "BOUND"},
		{"LISTEN", "2", "LISTEN"},
		{"UNKNOWN", "99", "UNKNOWN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseUnixSocketState(tt.stateField)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}

// TestIsSafeSystemSocket verifies system socket detection
func TestIsSafeSystemSocket(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"systemd journal", "/run/systemd/journal/stdout", true},
		{"syslog", "/dev/log", true},
		{"systemd notify", "/run/systemd/notify", true},
		{"docker socket", "/var/run/docker.sock", false},
		{"custom socket", "/tmp/custom.sock", false},
		{"fastcgi socket", "/var/run/fastcgi.sock", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := IsSafeSystemSocket(tt.path)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// BenchmarkUnixSocketParsing measures /proc/net/unix parsing performance
func BenchmarkUnixSocketParsing(b *testing.B) {
	sc := NewSocketCollector()
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = sc.CollectUnixSockets(ctx)
	}
}

// BenchmarkUnixSocketTypeConversion measures type conversion performance
func BenchmarkUnixSocketTypeConversion(b *testing.B) {
	types := []string{"1", "2", "5"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, t := range types {
			_ = parseUnixSocketType(t)
		}
	}
}

// BenchmarkUnixSocketStateConversion measures state conversion performance
func BenchmarkUnixSocketStateConversion(b *testing.B) {
	states := []string{"-1", "0", "1", "2", "99"}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, s := range states {
			_ = parseUnixSocketState(s)
		}
	}
}

// TestUnixSocketCollectionIntegration tests collecting actual Unix sockets
// This test runs against the live /proc filesystem
func TestUnixSocketCollectionIntegration(t *testing.T) {
	sc := NewSocketCollector()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	sockets, err := sc.CollectUnixSockets(ctx)
	if err != nil {
		t.Fatalf("CollectUnixSockets failed: %v", err)
	}

	// Some sockets should exist (systemd journal, etc.)
	if len(sockets) == 0 {
		t.Logf("Warning: No Unix sockets found (possible container environment)")
		return // Skip further checks in restricted environments
	}

	// Verify each socket has required fields
	for i, socket := range sockets {
		if socket.Path == "" {
			t.Errorf("Socket %d: empty path", i)
		}
		if socket.State != "LISTEN" {
			t.Errorf("Socket %d: unexpected state %s", i, socket.State)
		}
		if socket.Timestamp == 0 {
			t.Errorf("Socket %d: zero timestamp", i)
		}
	}

	t.Logf("Collected %d Unix sockets", len(sockets))
}

// TestUnixSocketContextCancellation tests that context cancellation is respected
func TestUnixSocketContextCancellation(t *testing.T) {
	sc := NewSocketCollector()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	_, err := sc.CollectUnixSockets(ctx)
	if err != context.Canceled {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

// Note: hashSocketPath and findProcessByUnixSocketPath are helper functions
// defined in unix_anomaly.go (inspector package), not here in collector.
// These tests are commented out as they belong in the inspector tests.
