package inspector

import (
	"testing"
	"time"

	"netsentinel/internal/collector"
)

// Helper: Create test socket
func testSocket(protocol string, addr string, port uint16, inode uint64, uid uint32) collector.SocketBinding {
	return collector.SocketBinding{
		Protocol:  protocol,
		LocalAddr: addr,
		LocalPort: port,
		Inode:     inode,
		UID:       uid,
		State:     "LISTEN",
		Timestamp: time.Now().UnixNano(),
	}
}

// Helper: Create test process
func testProcess(pid uint32, uid uint32, comm string, binary string) collector.ProcessInfo {
	return collector.ProcessInfo{
		PID:        pid,
		Comm:       comm,
		BinaryPath: binary,
		UID:        uid,
		User:       "testuser",
		Timestamp:  time.Now().UnixNano(),
	}
}

// Helper: Create test snapshot
func testSnapshot(hostID string, sockets []collector.SocketBinding, processes map[uint32]collector.ProcessInfo) *collector.SocketSnapshot {
	return &collector.SocketSnapshot{
		HostID:     hostID,
		SequenceNo: 1,
		Timestamp:  time.Now().UnixNano(),
		Sockets:    sockets,
		Processes:  processes,
	}
}

// Helper: Create test Nginx model
func testNginxModel(listenPorts []uint16) *NginxModel {
	portMap := make(map[uint16]bool)
	for _, port := range listenPorts {
		portMap[port] = true
	}
	return &NginxModel{
		ListenPorts: portMap,
		Routes:      make([]NginxRoute, 0),
		UpstreamMap: make(map[string][]UpstreamServer),
		ReloadTime:  time.Now(),
	}
}

func TestEvaluatorUnmappedPort(t *testing.T) {
	tests := []struct {
		name           string
		socket         collector.SocketBinding
		process        collector.ProcessInfo
		nginxPorts     []uint16
		allowlist      []AllowlistEntry
		expectAnomaly  bool
		expectSeverity string
	}{
		{
			name:          "unmapped port 8888 (high confidence)",
			socket:        testSocket("tcp", "0.0.0.0", 8888, 12345, 1000),
			process:       testProcess(100, 1000, "app", "/app/server"),
			nginxPorts:    []uint16{80, 443},
			allowlist:     []AllowlistEntry{},
			expectAnomaly: true,
			expectSeverity: "high",
		},
		{
			name:          "mapped port 80 (no anomaly)",
			socket:        testSocket("tcp", "0.0.0.0", 80, 12345, 33),
			process:       testProcess(100, 33, "nginx", "/usr/sbin/nginx"),
			nginxPorts:    []uint16{80, 443},
			allowlist:     []AllowlistEntry{},
			expectAnomaly: false,
		},
		{
			name:          "unmapped but allowlisted port 8080",
			socket:        testSocket("tcp", "127.0.0.1", 8080, 12345, 1000),
			process:       testProcess(100, 1000, "app", "/app/myapp"),
			nginxPorts:    []uint16{80, 443},
			allowlist: []AllowlistEntry{
				{BinaryPath: "/app/myapp", User: "testuser", Ports: []uint16{8080}},
			},
			expectAnomaly: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewEvaluator(tt.allowlist)
			evaluator.ClearSeenSockets()

			processes := map[uint32]collector.ProcessInfo{
				tt.process.UID: tt.process,
			}
			snapshot := testSnapshot("test-host", []collector.SocketBinding{tt.socket}, processes)
			model := testNginxModel(tt.nginxPorts)

			anomalies := evaluator.EvaluateSnapshot(snapshot, model)

			if tt.expectAnomaly {
				if len(anomalies) == 0 {
					t.Errorf("expected anomaly but got none")
				} else {
					if anomalies[0].Severity != tt.expectSeverity {
						t.Errorf("severity: got %s, want %s", anomalies[0].Severity, tt.expectSeverity)
					}
				}
			} else {
				if len(anomalies) > 0 {
					t.Errorf("expected no anomaly but got %d: %v", len(anomalies), anomalies[0].Type)
				}
			}
		})
	}
}

func TestEvaluatorWildcardBinding(t *testing.T) {
	tests := []struct {
		name          string
		addr          string
		expectAnomaly bool
	}{
		{
			name:          "wildcard IPv4 0.0.0.0",
			addr:          "0.0.0.0",
			expectAnomaly: true,
		},
		{
			name:          "wildcard IPv6 ::",
			addr:          "::",
			expectAnomaly: true,
		},
		{
			name:          "localhost 127.0.0.1 (should skip)",
			addr:          "127.0.0.1",
			expectAnomaly: false,
		},
		{
			name:          "specific IP 192.168.1.1 (unmapped port)",
			addr:          "192.168.1.1",
			expectAnomaly: true, // Still unmapped port, just not wildcard binding
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewEvaluator([]AllowlistEntry{})
			evaluator.ClearSeenSockets()

			socket := testSocket("tcp", tt.addr, 9999, 12345, 1000)
			process := testProcess(100, 1000, "unknown", "/unknown/app")
			processes := map[uint32]collector.ProcessInfo{process.UID: process}
			snapshot := testSnapshot("test-host", []collector.SocketBinding{socket}, processes)
			model := testNginxModel([]uint16{80, 443})

			anomalies := evaluator.EvaluateSnapshot(snapshot, model)

			if tt.expectAnomaly {
				if len(anomalies) == 0 {
					t.Errorf("expected anomaly but got none")
				} else if tt.addr == "0.0.0.0" || tt.addr == "::" {
					// Wildcard addresses should be flagged as wildcard binding
					if anomalies[0].Type != AnomalyWildcardBinding {
						t.Errorf("wrong anomaly type: got %s, want %s", anomalies[0].Type, AnomalyWildcardBinding)
					}
				} else {
					// Specific IPs may be unmapped port or high-risk
					if anomalies[0].Type != AnomalyUnmappedPort && anomalies[0].Type != AnomalyHighRiskPort {
						t.Errorf("wrong anomaly type: got %s", anomalies[0].Type)
					}
				}
			} else {
				if len(anomalies) > 0 {
					t.Errorf("expected no anomaly for %s but got: %v", tt.addr, anomalies[0].Type)
				}
			}
		})
	}
}

func TestEvaluatorHighRiskPorts(t *testing.T) {
	tests := []struct {
		name            string
		port            uint16
		expectAnomaly   bool
		expectType      AnomalyType
		allowlisted     bool
	}{
		{
			name:          "MySQL port 3306 (high risk)",
			port:          3306,
			expectAnomaly: true,
			expectType:    AnomalyHighRiskPort,
		},
		{
			name:          "PostgreSQL port 5432 (high risk)",
			port:          5432,
			expectAnomaly: true,
			expectType:    AnomalyHighRiskPort,
		},
		{
			name:          "Redis port 6379 (high risk)",
			port:          6379,
			expectAnomaly: true,
			expectType:    AnomalyHighRiskPort,
		},
		{
			name:          "Port 5000 (not high risk)",
			port:          5000,
			expectAnomaly: true,
			expectType:    AnomalyUnmappedPort,
		},
		{
			name:          "Allowlisted high-risk port",
			port:          3306,
			expectAnomaly: false,
			allowlisted:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var allowlist []AllowlistEntry
			if tt.allowlisted {
				allowlist = []AllowlistEntry{
					{
						BinaryPath: "/app/db",
						User:       "testuser",
						Ports:      []uint16{tt.port},
					},
				}
			}

			evaluator := NewEvaluator(allowlist)
			evaluator.ClearSeenSockets()

			socket := testSocket("tcp", "192.168.1.1", tt.port, 12345, 1000)
			process := testProcess(100, 1000, "app", "/app/db")
			processes := map[uint32]collector.ProcessInfo{process.UID: process}
			snapshot := testSnapshot("test-host", []collector.SocketBinding{socket}, processes)
			model := testNginxModel([]uint16{80, 443})

			anomalies := evaluator.EvaluateSnapshot(snapshot, model)

			if tt.expectAnomaly {
				if len(anomalies) == 0 {
					t.Errorf("expected anomaly but got none")
				} else if anomalies[0].Type != tt.expectType {
					t.Errorf("wrong type: got %s, want %s", anomalies[0].Type, tt.expectType)
				}
			} else {
				if len(anomalies) > 0 {
					t.Errorf("expected no anomaly but got: %v", anomalies[0].Type)
				}
			}
		})
	}
}

func TestEvaluatorAllowlist(t *testing.T) {
	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/sbin/nginx",
			User:       "*",
			Ports:      []uint16{80, 443},
			Notes:      "Nginx",
		},
		{
			BinaryPath: "/app/service",
			User:       "appuser",
			AllowAll:   true,
			Notes:      "All ports allowed",
		},
	}

	tests := []struct {
		name           string
		binary         string
		user           string
		port           uint16
		expectAllowed  bool
	}{
		{
			name:          "nginx on port 80",
			binary:        "/usr/sbin/nginx",
			user:          "www-data",
			port:          80,
			expectAllowed: true,
		},
		{
			name:          "nginx on port 8080 (not in allowlist)",
			binary:        "/usr/sbin/nginx",
			user:          "www-data",
			port:          8080,
			expectAllowed: false,
		},
		{
			name:          "appuser on any port",
			binary:        "/app/service",
			user:          "appuser",
			port:          9999,
			expectAllowed: true,
		},
		{
			name:          "unknown process on port 80",
			binary:        "/unknown/app",
			user:          "unknown",
			port:          80,
			expectAllowed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evaluator := NewEvaluator(allowlist)
			evaluator.ClearSeenSockets()

			socket := testSocket("tcp", "0.0.0.0", tt.port, 12345, 1000)
			process := testProcess(100, 1000, "test", tt.binary)
			process.User = tt.user

			processes := map[uint32]collector.ProcessInfo{process.UID: process}
			snapshot := testSnapshot("test-host", []collector.SocketBinding{socket}, processes)
			model := testNginxModel([]uint16{80, 443})

			anomalies := evaluator.EvaluateSnapshot(snapshot, model)

			hasAnomaly := len(anomalies) > 0
			if tt.expectAllowed && hasAnomaly {
				t.Errorf("expected allowlist pass but got anomaly: %v", anomalies[0].Type)
			} else if !tt.expectAllowed && !hasAnomaly {
				t.Errorf("expected anomaly for unallowlisted process")
			}
		})
	}
}

func TestEvaluatorTrackingAndResolution(t *testing.T) {
	evaluator := NewEvaluator([]AllowlistEntry{})

	anomaly := Anomaly{
		ID:        "test-1",
		Type:      AnomalyUnmappedPort,
		Severity:  "high",
		Confidence: 0.85,
		FirstSeen: time.Now(),
		LastSeen:  time.Now(),
		Count:     1,
	}

	// Track anomaly
	evaluator.TrackAnomaly(anomaly)
	tracked := evaluator.GetAnomalies()
	if len(tracked) != 1 {
		t.Errorf("expected 1 tracked anomaly, got %d", len(tracked))
	}

	// Track same anomaly again (should increment count)
	evaluator.TrackAnomaly(anomaly)
	tracked = evaluator.GetAnomalies()
	if len(tracked) != 1 {
		t.Errorf("expected 1 tracked anomaly after duplicate, got %d", len(tracked))
	}
	if tracked[0].Count != 2 {
		t.Errorf("expected count=2, got %d", tracked[0].Count)
	}

	// Resolve anomaly
	evaluator.ResolveAnomaly("test-1")
	resolved := evaluator.GetAnomalies()
	if len(resolved) != 0 {
		t.Errorf("expected no unresolved anomalies after resolution, got %d", len(resolved))
	}
}

func TestEvaluatorMultipleSockets(t *testing.T) {
	evaluator := NewEvaluator([]AllowlistEntry{})
	evaluator.ClearSeenSockets()

	// Create multiple sockets
	sockets := []collector.SocketBinding{
		testSocket("tcp", "0.0.0.0", 80, 100, 33),    // Nginx on 80 - OK
		testSocket("tcp", "0.0.0.0", 443, 101, 33),   // Nginx on 443 - OK
		testSocket("tcp", "0.0.0.0", 3306, 102, 999), // MySQL port - HIGH RISK
		testSocket("tcp", "0.0.0.0", 5000, 103, 1000), // Unknown port - UNMAPPED
	}

	processes := map[uint32]collector.ProcessInfo{
		33:   testProcess(10, 33, "nginx", "/usr/sbin/nginx"),
		999:  testProcess(20, 999, "mysql", "/usr/sbin/mysqld"),
		1000: testProcess(30, 1000, "app", "/app/service"),
	}

	snapshot := testSnapshot("test-host", sockets, processes)
	model := testNginxModel([]uint16{80, 443})

	anomalies := evaluator.EvaluateSnapshot(snapshot, model)

	if len(anomalies) != 2 {
		t.Errorf("expected 2 anomalies, got %d", len(anomalies))
		for _, a := range anomalies {
			t.Logf("  - %s: port %d", a.Type, a.Port)
		}
	}

	// Check anomaly types
	types := make(map[AnomalyType]int)
	for _, a := range anomalies {
		types[a.Type]++
	}

	if types[AnomalyHighRiskPort] != 1 {
		t.Errorf("expected 1 high-risk port anomaly, got %d", types[AnomalyHighRiskPort])
	}
	if types[AnomalyWildcardBinding] != 1 {
		t.Errorf("expected 1 wildcard binding anomaly, got %d", types[AnomalyWildcardBinding])
	}
}

func TestDefaultAllowlist(t *testing.T) {
	allowlist := DefaultAllowlist()

	if len(allowlist) == 0 {
		t.Error("default allowlist is empty")
	}

	// Verify it has common services
	found := make(map[string]bool)
	for _, entry := range allowlist {
		if entry.BinaryPath == "/usr/sbin/nginx" {
			found["nginx"] = true
		}
		if entry.BinaryPath == "/usr/sbin/sshd" {
			found["sshd"] = true
		}
	}

	if !found["nginx"] {
		t.Error("default allowlist missing nginx")
	}
	if !found["sshd"] {
		t.Error("default allowlist missing sshd")
	}
}

func BenchmarkEvaluateSnapshot(b *testing.B) {
	evaluator := NewEvaluator(DefaultAllowlist())

	// Create test data
	sockets := make([]collector.SocketBinding, 50)
	processes := make(map[uint32]collector.ProcessInfo)

	for i := 0; i < 50; i++ {
		port := uint16(8000 + i)
		sockets[i] = testSocket("tcp", "0.0.0.0", port, uint64(100+i), uint32(1000+i))
		processes[uint32(1000+i)] = testProcess(uint32(100+i), uint32(1000+i), "app", "/app/server")
	}

	snapshot := testSnapshot("test-host", sockets, processes)
	model := testNginxModel([]uint16{80, 443})

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = evaluator.EvaluateSnapshot(snapshot, model)
	}
}
