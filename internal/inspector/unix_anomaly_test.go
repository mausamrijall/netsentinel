package inspector

import (
	"testing"

	"netsentinel/internal/collector"
)

// TestDetectRogueUnixSocket verifies rogue socket detection
func TestDetectRogueUnixSocket(t *testing.T) {
	evaluator := &Evaluator{}

	// Create test Unix socket not in allowlist
	unixSockets := []collector.UnixSocketBinding{
		{
			Path:      "/tmp/rogue.sock",
			Type:      collector.UnixStream,
			State:     "LISTEN",
			Inode:     12345,
			UID:       1000,
			Timestamp: 0,
		},
	}

	// Process trying to access socket
	pidMap := map[uint32]collector.ProcessInfo{
		0: { // PID 0 is placeholder since findProcessByUnixSocketPath returns 0
			PID:        0,
			Comm:       "rogue_app",
			BinaryPath: "/usr/bin/rogue",
			UID:        1000,
			User:       "testuser",
		},
	}

	// Empty allowlist (nothing is allowed)
	allowlist := []AllowlistEntry{}

	anomalies := evaluator.DetectUnixSocketAnomalies(unixSockets, pidMap, allowlist)

	// Should detect rogue socket anomaly
	found := false
	for _, a := range anomalies {
		if a.Type == AnomalyRogueUnixSocket {
			found = true
			if a.Severity != "high" {
				t.Errorf("expected high severity, got %s", a.Severity)
			}
			if a.Socket.LocalAddr != "/tmp/rogue.sock" {
				t.Errorf("expected /tmp/rogue.sock, got %s", a.Socket.LocalAddr)
			}
		}
	}

	if !found {
		t.Error("rogue socket anomaly not detected")
	}
}

// TestAllowlistedUnixSocket verifies allowlisted sockets are not flagged
func TestAllowlistedUnixSocket(t *testing.T) {
	evaluator := &Evaluator{}

	unixSockets := []collector.UnixSocketBinding{
		{
			Path:      "/var/run/app.sock",
			Type:      collector.UnixStream,
			State:     "LISTEN",
			Inode:     12345,
			UID:       1000,
		},
	}

	pidMap := map[uint32]collector.ProcessInfo{
		0: {
			PID:        0,
			Comm:       "myapp",
			BinaryPath: "/usr/bin/myapp",
			UID:        1000,
			User:       "appuser",
		},
	}

	// Allowlist the process
	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/bin/myapp",
			User:       "appuser",
			AllowAll:   true,
		},
	}

	anomalies := evaluator.DetectUnixSocketAnomalies(unixSockets, pidMap, allowlist)

	// Should NOT detect anomaly for allowlisted socket
	for _, a := range anomalies {
		if a.Socket.LocalAddr == "/var/run/app.sock" {
			t.Errorf("allowlisted socket incorrectly flagged as %s", a.Type)
		}
	}
}

// TestDockerSocketDetection verifies Docker socket hijacking detection
func TestDockerSocketDetection(t *testing.T) {
	evaluator := &Evaluator{}

	unixSockets := []collector.UnixSocketBinding{
		{
			Path:      "/var/run/docker.sock",
			Type:      collector.UnixStream,
			State:     "LISTEN",
			Inode:     54321,
			UID:       0, // Root owned
		},
	}

	// Rogue process accessing Docker socket
	pidMap := map[uint32]collector.ProcessInfo{
		0: {
			PID:        0,
			Comm:       "malware",
			BinaryPath: "/tmp/malware",
			UID:        1000,
			User:       "attacker",
		},
	}

	allowlist := []AllowlistEntry{} // Empty - no Docker access allowed

	anomalies := evaluator.DetectUnixSocketAnomalies(unixSockets, pidMap, allowlist)

	// Should detect Docker socket hijacking
	found := false
	for _, a := range anomalies {
		if a.Type == AnomalyDockerSocketHijack {
			found = true
			if a.Severity != "critical" {
				t.Errorf("expected critical severity, got %s", a.Severity)
			}
		}
	}

	if !found {
		t.Error("Docker socket hijacking not detected")
	}
}

// TestUnixSocketPermissionEscalation verifies permission escalation detection
func TestUnixSocketPermissionEscalation(t *testing.T) {
	evaluator := &Evaluator{}

	// Root-owned socket
	unixSockets := []collector.UnixSocketBinding{
		{
			Path:      "/var/run/privileged.sock",
			Type:      collector.UnixStream,
			State:     "LISTEN",
			Inode:     99999,
			UID:       0, // Root
		},
	}

	// Non-root process accessing it
	pidMap := map[uint32]collector.ProcessInfo{
		0: {
			PID:        0,
			Comm:       "userapp",
			BinaryPath: "/usr/bin/userapp",
			UID:        1000, // Non-root
			User:       "user",
		},
	}

	allowlist := []AllowlistEntry{}

	anomalies := evaluator.DetectUnixSocketAnomalies(unixSockets, pidMap, allowlist)

	// Should detect permission escalation attempt
	found := false
	for _, a := range anomalies {
		if a.Type == AnomalyUnixSocketPermissionEsc {
			found = true
			if a.Severity != "high" {
				t.Errorf("expected high severity, got %s", a.Severity)
			}
		}
	}

	if !found {
		t.Error("permission escalation anomaly not detected")
	}
}

// TestIsUnixSocketAllowlisted verifies allowlist membership check
func TestIsUnixSocketAllowlisted(t *testing.T) {
	proc := collector.ProcessInfo{
		BinaryPath: "/usr/bin/nginx",
		User:       "www-data",
		UID:        33,
	}

	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/bin/nginx",
			User:       "www-data",
			AllowAll:   true,
		},
	}

	result := isUnixSocketAllowlisted("/var/run/nginx.sock", proc, allowlist)
	if !result {
		t.Error("allowlisted socket not recognized")
	}

	// Test wildcard matching
	proc2 := collector.ProcessInfo{
		BinaryPath: "/usr/bin/nginx",
		User:       "www-data",
	}
	allowlist2 := []AllowlistEntry{
		{
			BinaryPath: "*",
			User:       "www-data",
			AllowAll:   true,
		},
	}
	result2 := isUnixSocketAllowlisted("/var/run/nginx.sock", proc2, allowlist2)
	if !result2 {
		t.Error("wildcard allowlist not working")
	}
}

// TestIsDockerSocket verifies Docker socket path detection
func TestIsDockerSocket(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		expected bool
	}{
		{"standard docker", "/var/run/docker.sock", true},
		{"run docker", "/run/docker.sock", true},
		{"nested docker", "/var/run/docker/docker.sock", true},
		{"not docker", "/var/run/myapp.sock", false},
		{"empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isDockerSocket(tt.path)
			if result != tt.expected {
				t.Errorf("expected %v, got %v", tt.expected, result)
			}
		})
	}
}

// TestIsDockerAllowlisted verifies Docker access allowlist
func TestIsDockerAllowlisted(t *testing.T) {
	// Docker daemon is allowed
	dockerProc := collector.ProcessInfo{
		BinaryPath: "/usr/bin/dockerd",
		User:       "root",
	}

	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/bin/dockerd",
			User:       "*",
			AllowAll:   true,
		},
	}

	result := isDockerAllowlisted(dockerProc, allowlist)
	if !result {
		t.Error("Docker daemon not allowlisted")
	}

	// Arbitrary process is not allowed
	otherProc := collector.ProcessInfo{
		BinaryPath: "/usr/bin/myapp",
		User:       "appuser",
	}

	result2 := isDockerAllowlisted(otherProc, allowlist)
	if result2 {
		t.Error("arbitrary process should not be allowed Docker access")
	}
}

// BenchmarkDetectUnixSocketAnomalies measures anomaly detection performance
func BenchmarkDetectUnixSocketAnomalies(b *testing.B) {
	evaluator := &Evaluator{}

	// Create sample Unix sockets
	unixSockets := make([]collector.UnixSocketBinding, 50)
	for i := range unixSockets {
		unixSockets[i] = collector.UnixSocketBinding{
			Path:  "/var/run/socket_" + string(rune(i)),
			Type:  collector.UnixStream,
			State: "LISTEN",
			Inode: uint64(i),
		}
	}

	pidMap := map[uint32]collector.ProcessInfo{
		0: {
			PID:        0,
			BinaryPath: "/usr/bin/app",
			User:       "appuser",
		},
	}

	allowlist := []AllowlistEntry{}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = evaluator.DetectUnixSocketAnomalies(unixSockets, pidMap, allowlist)
	}
}
