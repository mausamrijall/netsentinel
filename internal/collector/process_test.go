package collector

import (
	"context"
	"os"
	"testing"
)

func TestParseCmdline(t *testing.T) {
	tests := []struct {
		name     string
		data     []byte
		expected string
	}{
		{
			name:     "simple command",
			data:     []byte("/bin/bash"),
			expected: "/bin/bash",
		},
		{
			name:     "command with args (null-separated)",
			data:     []byte("/bin/bash\x00-l\x00"),
			expected: "/bin/bash -l",
		},
		{
			name:     "complex command",
			data:     []byte("/usr/bin/python3\x00-u\x00/app/main.py\x00--config\x00/etc/app.conf\x00"),
			expected: "/usr/bin/python3 -u /app/main.py --config /etc/app.conf",
		},
		{
			name:     "empty",
			data:     []byte(""),
			expected: "",
		},
		{
			name:     "only nulls",
			data:     []byte("\x00\x00\x00"),
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseCmdline(tt.data)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestParseStatFile(t *testing.T) {
	tests := []struct {
		name       string
		stat       string
		pid        uint32
		expectPID  uint32
		expectComm string
		expectPPID uint32
	}{
		{
			name:       "simple process",
			stat:       "1 (systemd) S 0 1 1 0 -1 4194304 5000 100 0 0 0 0 0 0 20 0 1 0 1 180000000 50000",
			pid:        1,
			expectPID:  1,
			expectComm: "systemd",
			expectPPID: 0,
		},
		{
			name:       "process with spaces in comm",
			stat:       "100 (bash shell) S 1 100 100 0 -1 4194304 200 50 0 0 1 0 0 0 20 0 1 0 100 200000000 100000",
			pid:        100,
			expectPID:  100,
			expectComm: "bash shell",
			expectPPID: 1,
		},
		{
			name:       "no comm",
			stat:       "50 () S 1 50 50 0 -1 4194304 100 25 0 0 0 0 0 0 20 0 1 0 50 100000000 50000",
			pid:        50,
			expectPID:  50,
			expectComm: "",
			expectPPID: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseStatFile(tt.stat, tt.pid)
			if result.PID != tt.expectPID {
				t.Errorf("PID: got %d, want %d", result.PID, tt.expectPID)
			}
			if result.Comm != tt.expectComm {
				t.Errorf("Comm: got %q, want %q", result.Comm, tt.expectComm)
			}
			if result.PPID != tt.expectPPID {
				t.Errorf("PPID: got %d, want %d", result.PPID, tt.expectPPID)
			}
		})
	}
}

// TestProcessCollectorIntegration tests actual /proc parsing on the current process
func TestProcessCollectorIntegration(t *testing.T) {
	ctx := context.Background()
	pc := NewProcessCollector()

	processes, inodeToPID, err := pc.CollectAllProcesses(ctx)
	if err != nil {
		t.Fatalf("CollectAllProcesses failed: %v", err)
	}

	// Should find at least the current process
	myPID := os.Getpid()
	if _, ok := processes[uint32(myPID)]; !ok {
		t.Errorf("current process (PID %d) not found in processes map", myPID)
	}

	// Verify structure
	for pid, proc := range processes {
		if proc.PID != pid {
			t.Errorf("process: PID mismatch: map key %d != struct PID %d", pid, proc.PID)
		}
		if proc.Comm == "" {
			t.Logf("warning: process %d has empty Comm", pid)
		}
		if proc.Timestamp == 0 {
			t.Errorf("process %d: timestamp = 0", pid)
		}
	}

	// Verify inode map structure
	if len(inodeToPID) > 0 {
		t.Logf("collected %d socket inodes across all processes", len(inodeToPID))
		// Verify bidirectional consistency: all inodes should map to processes we collected
		for inode, pid := range inodeToPID {
			if _, ok := processes[pid]; !ok {
				t.Errorf("inode %d maps to PID %d, but process not found", inode, pid)
			}
		}
	}

	t.Logf("collected %d processes", len(processes))
}

// TestContextCancellationProcess tests that context cancellation is honored
func TestContextCancellationProcess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	pc := NewProcessCollector()
	_, _, err := pc.CollectAllProcesses(ctx)

	if err != context.Canceled {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

// TestCurrentProcessMetadata verifies we can read current process metadata
func TestCurrentProcessMetadata(t *testing.T) {
	pc := NewProcessCollector()

	myPID := uint32(os.Getpid())
	info, _, err := pc.collectProcessInfo(myPID, 0)
	if err != nil {
		t.Fatalf("collectProcessInfo failed: %v", err)
	}

	if info.PID != myPID {
		t.Errorf("PID: got %d, want %d", info.PID, myPID)
	}

	if info.Comm == "" {
		t.Errorf("Comm is empty")
	}

	if info.BinaryPath == "" {
		t.Logf("BinaryPath is empty (might be in restricted environment)")
	}

	// Verify we can read some environment
	env := extractRelevantEnv()
	if len(env) == 0 {
		t.Logf("no environment variables extracted")
	} else {
		t.Logf("extracted %d environment variables", len(env))
	}

	t.Logf("current process: PID=%d, Comm=%q, User=%q", info.PID, info.Comm, info.User)
}

func TestExtractRelevantEnv(t *testing.T) {
	env := extractRelevantEnv()

	// Just verify the function returns a map (doesn't need to have anything specific)
	// since the hardcoded list of "relevant" vars might not all be present
	if env == nil {
		t.Errorf("extractRelevantEnv returned nil")
	}

	// At minimum, we should have captured something or empty map is valid
	t.Logf("extracted %d environment variables", len(env))
}

func BenchmarkCollectAllProcesses(b *testing.B) {
	ctx := context.Background()
	pc := NewProcessCollector()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := pc.CollectAllProcesses(ctx)
		if err != nil {
			b.Fatalf("CollectAllProcesses failed: %v", err)
		}
	}
}

func BenchmarkParseStatFile(b *testing.B) {
	stat := "1 (systemd) S 0 1 1 0 -1 4194304 5000 100 0 0 0 0 0 0 20 0 1 0 1 180000000 50000"

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parseStatFile(stat, 1)
	}
}
