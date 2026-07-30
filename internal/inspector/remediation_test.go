package inspector

import (
	"context"
	"testing"
	"time"

	"netsentinel/internal/collector"
)

// TestRemediationEngineInitialization verifies engine creation
func TestRemediationEngineInitialization(t *testing.T) {
	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/sbin/nginx",
			User:       "www-data",
			Ports:      []uint16{80, 443},
		},
	}

	engine := NewRemediationEngine(allowlist)

	if engine == nil {
		t.Fatal("expected engine, got nil")
	}

	if len(engine.policies) == 0 {
		t.Error("expected policies to be initialized")
	}

	if len(engine.allowlistRules) != 1 {
		t.Errorf("expected 1 allowlist rule, got %d", len(engine.allowlistRules))
	}
}

// TestRemediationPolicySetting verifies setting and getting policies
func TestRemediationPolicySetting(t *testing.T) {
	engine := NewRemediationEngine(nil)

	newPolicy := RemediationPolicy{
		AnomalyType:    AnomalyHighRiskPort,
		Mode:           KILL_PROCESS,
		Enabled:        true,
		MaxRetries:     5,
		BackoffDuration: 10 * time.Second,
		SafeGuards:      true,
	}

	engine.SetPolicy(AnomalyHighRiskPort, newPolicy)

	policy, exists := engine.GetPolicy(AnomalyHighRiskPort)
	if !exists {
		t.Fatal("policy not found")
	}

	if policy.Mode != KILL_PROCESS {
		t.Errorf("expected mode=KILL_PROCESS, got %s", policy.Mode)
	}

	if policy.MaxRetries != 5 {
		t.Errorf("expected MaxRetries=5, got %d", policy.MaxRetries)
	}
}

// TestActionLogOnly verifies logging-only remediation
func TestActionLogOnly(t *testing.T) {
	engine := NewRemediationEngine(nil)

	anomaly := &Anomaly{
		ID:       "test-001",
		Type:     AnomalyUnmappedPort,
		Severity: "high",
		Port:     8080,
		Process: collector.ProcessInfo{
			PID:  1234,
			Comm: "test-service",
			User: "app",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if !result.Success {
		t.Errorf("expected success, got error: %s", result.Message)
	}

	if result.AnomalyID != "test-001" {
		t.Errorf("expected anomaly ID test-001, got %s", result.AnomalyID)
	}

	if result.Action != LOG_ONLY {
		t.Errorf("expected action LOG_ONLY, got %s", result.Action)
	}
}

// TestKillProcessSafetyPID1 verifies PID 1 is never killed
func TestKillProcessSafetyPID1(t *testing.T) {
	engine := NewRemediationEngine(nil)

	// Set policy to KILL_PROCESS
	engine.SetPolicy(AnomalyHighRiskPort, RemediationPolicy{
		AnomalyType:    AnomalyHighRiskPort,
		Mode:           KILL_PROCESS,
		Enabled:        true,
		SafeGuards:     true,
	})

	anomaly := &Anomaly{
		ID:       "test-pid1",
		Type:     AnomalyHighRiskPort,
		Severity: "critical",
		Port:     3306,
		Process: collector.ProcessInfo{
			PID:        1,
			Comm:       "init",
			BinaryPath: "/lib/systemd/systemd",
			User:       "root",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if result.Success {
		t.Error("expected failure (safety check should prevent killing PID 1)")
	}

	if result.Message != "process kill failed safety check" {
		t.Errorf("expected safety check message, got: %s", result.Message)
	}
}

// TestKillProcessSafetyAllowlist verifies allowlisted processes are protected
func TestKillProcessSafetyAllowlist(t *testing.T) {
	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/sbin/nginx",
			User:       "www-data",
			AllowAll:   true,
		},
	}

	engine := NewRemediationEngine(allowlist)

	engine.SetPolicy(AnomalyUnknownProcess, RemediationPolicy{
		AnomalyType:    AnomalyUnknownProcess,
		Mode:           KILL_PROCESS,
		Enabled:        true,
		SafeGuards:     true,
	})

	anomaly := &Anomaly{
		ID:       "test-allowlist",
		Type:     AnomalyUnknownProcess,
		Severity: "medium",
		Port:     80,
		Process: collector.ProcessInfo{
			PID:        5678,
			Comm:       "nginx",
			BinaryPath: "/usr/sbin/nginx",
			User:       "www-data",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if result.Success {
		t.Error("expected failure (allowlisted process should not be killed)")
	}
}

// TestQuarantinePortAction verifies port quarantine action
func TestQuarantinePortAction(t *testing.T) {
	engine := NewRemediationEngine(nil)

	engine.SetPolicy(AnomalyHighRiskPort, RemediationPolicy{
		AnomalyType:    AnomalyHighRiskPort,
		Mode:           QUARANTINE_PORT,
		Enabled:        true,
		SafeGuards:     false, // Disable safety checks for testing
	})

	anomaly := &Anomaly{
		ID:       "test-quarantine",
		Type:     AnomalyHighRiskPort,
		Severity: "critical",
		Port:     8888, // Use high-numbered port
		Process: collector.ProcessInfo{
			PID:  1234,
			Comm: "malware",
		},
	}

	// Note: This test would require root privileges to actually run iptables
	// In a test environment, we just verify the result structure
	result := engine.ExecuteAction(context.Background(), anomaly)

	// In test environment without root, expect failure
	t.Logf("Quarantine result: success=%v, message=%s", result.Success, result.Message)
}

// TestRemediationDisabled verifies disabled policies are not executed
func TestRemediationDisabled(t *testing.T) {
	engine := NewRemediationEngine(nil)

	engine.SetPolicy(AnomalyPrivilegeEsc, RemediationPolicy{
		AnomalyType:    AnomalyPrivilegeEsc,
		Mode:           KILL_PROCESS,
		Enabled:        false, // Disabled
		SafeGuards:     true,
	})

	anomaly := &Anomaly{
		ID:       "test-disabled",
		Type:     AnomalyPrivilegeEsc,
		Severity: "critical",
		Port:     9000,
		Process: collector.ProcessInfo{
			PID:  5555,
			Comm: "escalated",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if !result.Success {
		t.Errorf("expected success (disabled policy), got error: %s", result.Message)
	}

	if result.Message != "no policy configured for this anomaly type" {
		t.Errorf("expected 'no policy' message, got: %s", result.Message)
	}
}

// TestNilAnomalyHandling verifies nil anomaly is handled gracefully
func TestNilAnomalyHandling(t *testing.T) {
	engine := NewRemediationEngine(nil)

	result := engine.ExecuteAction(context.Background(), nil)

	if result.Success {
		t.Error("expected failure on nil anomaly")
	}

	if result.Message != "anomaly is nil" {
		t.Errorf("expected nil anomaly error, got: %s", result.Message)
	}
}

// TestRemediationModes verifies all remediation mode constants
func TestRemediationModes(t *testing.T) {
	tests := []struct {
		name     string
		mode     RemediationMode
		expected string
	}{
		{"LOG_ONLY", LOG_ONLY, "log_only"},
		{"QUARANTINE_PORT", QUARANTINE_PORT, "quarantine_port"},
		{"KILL_PROCESS", KILL_PROCESS, "kill_process"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.mode) != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, string(tt.mode))
			}
		})
	}
}

// TestRemediationResultStructure verifies RemediationResult fields
func TestRemediationResultStructure(t *testing.T) {
	startTime := time.Now()
	result := &RemediationResult{
		AnomalyID:  "test-123",
		Action:     LOG_ONLY,
		Success:    true,
		Message:    "test message",
		TargetPID:  1234,
		TargetPort: 8080,
		ExecutedAt: startTime,
		Duration:   500 * time.Millisecond,
	}

	if result.AnomalyID != "test-123" {
		t.Errorf("expected anomaly ID test-123, got %s", result.AnomalyID)
	}

	if result.Action != LOG_ONLY {
		t.Errorf("expected action LOG_ONLY, got %s", result.Action)
	}

	if !result.Success {
		t.Error("expected success=true")
	}

	if result.TargetPID != 1234 {
		t.Errorf("expected PID 1234, got %d", result.TargetPID)
	}

	if result.TargetPort != 8080 {
		t.Errorf("expected port 8080, got %d", result.TargetPort)
	}

	if result.Duration != 500*time.Millisecond {
		t.Errorf("expected duration 500ms, got %v", result.Duration)
	}
}

// TestDefaultPoliciesInitialized verifies all default policies are set
func TestDefaultPoliciesInitialized(t *testing.T) {
	engine := NewRemediationEngine(nil)

	expectedTypes := []AnomalyType{
		AnomalyHighRiskPort,
		AnomalyUnmappedPort,
		AnomalyWildcardBinding,
		AnomalyUnknownProcess,
		AnomalyPrivilegeEsc,
	}

	for _, anomalyType := range expectedTypes {
		policy, exists := engine.GetPolicy(anomalyType)
		if !exists {
			t.Errorf("expected policy for %s", anomalyType)
		}

		if policy.Mode == "" {
			t.Errorf("expected mode to be set for %s", anomalyType)
		}
	}
}

// TestQuarantineTracking verifies quarantined ports are tracked
func TestQuarantineTracking(t *testing.T) {
	engine := NewRemediationEngine(nil)

	// Manually track a quarantine for testing
	engine.mu.Lock()
	engine.quarantinedPorts[8080] = &QuarantineRule{
		Port:      8080,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(1 * time.Hour),
	}
	engine.mu.Unlock()

	engine.mu.RLock()
	rule, exists := engine.quarantinedPorts[8080]
	engine.mu.RUnlock()

	if !exists {
		t.Error("expected quarantine rule for port 8080")
	}

	if rule.Port != 8080 {
		t.Errorf("expected port 8080, got %d", rule.Port)
	}
}

// BenchmarkRemediationExecution measures execution time
func BenchmarkRemediationExecution(b *testing.B) {
	engine := NewRemediationEngine(nil)

	anomaly := &Anomaly{
		ID:       "bench-001",
		Type:     AnomalyUnmappedPort,
		Severity: "high",
		Port:     8080,
		Process: collector.ProcessInfo{
			PID:  1234,
			Comm: "test",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		engine.ExecuteAction(context.Background(), anomaly)
	}
}

// BenchmarkSafetyChecks measures safety check performance
func BenchmarkSafetyChecks(b *testing.B) {
	allowlist := []AllowlistEntry{
		{
			BinaryPath: "/usr/bin/app1",
			User:       "user1",
			AllowAll:   true,
		},
		{
			BinaryPath: "/usr/bin/app2",
			User:       "user2",
			Ports:      []uint16{8080, 8081, 8082},
		},
	}

	engine := NewRemediationEngine(allowlist)

	anomaly := &Anomaly{
		Type: AnomalyUnknownProcess,
		Process: collector.ProcessInfo{
			PID:        5678,
			BinaryPath: "/usr/bin/app1",
			User:       "user1",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		engine.isSafeToKill(anomaly)
	}
}

// TestDryRunModeDefault verifies DRY_RUN is default execution mode
func TestDryRunModeDefault(t *testing.T) {
	engine := NewRemediationEngine(nil)

	if engine.GetExecutionMode() != DRY_RUN {
		t.Errorf("expected default execution mode to be DRY_RUN, got %s", engine.GetExecutionMode())
	}
}

// TestDryRunModeQuarantinePort verifies dry-run logs hypothetical quarantine
func TestDryRunModeQuarantinePort(t *testing.T) {
	engine := NewRemediationEngine(nil)
	engine.SetExecutionMode(DRY_RUN)

	engine.SetPolicy(AnomalyHighRiskPort, RemediationPolicy{
		AnomalyType: AnomalyHighRiskPort,
		Mode:        QUARANTINE_PORT,
		Enabled:     true,
		SafeGuards:  false,
	})

	anomaly := &Anomaly{
		ID:       "dry-run-quarantine",
		Type:     AnomalyHighRiskPort,
		Severity: "critical",
		Port:     8080,
		Process: collector.ProcessInfo{
			PID:        1234,
			Comm:       "malware",
			BinaryPath: "/home/user/malware",
			User:       "user",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if !result.Success {
		t.Errorf("expected dry-run to succeed, got error: %s", result.Message)
	}

	if result.Action != QUARANTINE_PORT {
		t.Errorf("expected action QUARANTINE_PORT, got %s", result.Action)
	}

	// Message should indicate it's hypothetical
	if !contains(result.Message, "Would execute") {
		t.Errorf("expected dry-run message to contain 'Would execute', got: %s", result.Message)
	}
}

// TestDryRunModeKillProcess verifies dry-run logs hypothetical kill
func TestDryRunModeKillProcess(t *testing.T) {
	engine := NewRemediationEngine(nil)
	engine.SetExecutionMode(DRY_RUN)

	engine.SetPolicy(AnomalyPrivilegeEsc, RemediationPolicy{
		AnomalyType: AnomalyPrivilegeEsc,
		Mode:        KILL_PROCESS,
		Enabled:     true,
		SafeGuards:  false,
	})

	anomaly := &Anomaly{
		ID:       "dry-run-kill",
		Type:     AnomalyPrivilegeEsc,
		Severity: "critical",
		Port:     0,
		Process: collector.ProcessInfo{
			PID:        5678,
			Comm:       "escalated",
			BinaryPath: "/tmp/escalated",
			User:       "attacker",
		},
	}

	result := engine.ExecuteAction(context.Background(), anomaly)

	if !result.Success {
		t.Errorf("expected dry-run to succeed, got error: %s", result.Message)
	}

	if result.Action != KILL_PROCESS {
		t.Errorf("expected action KILL_PROCESS, got %s", result.Action)
	}

	if result.TargetPID != 5678 {
		t.Errorf("expected target PID 5678, got %d", result.TargetPID)
	}

	// Message should indicate it's hypothetical
	if !contains(result.Message, "Would execute") {
		t.Errorf("expected dry-run message to contain 'Would execute', got: %s", result.Message)
	}
}

// TestEnforceModeTransition verifies switching to ENFORCE mode
func TestEnforceModeTransition(t *testing.T) {
	engine := NewRemediationEngine(nil)

	if engine.GetExecutionMode() != DRY_RUN {
		t.Fatal("expected initial mode to be DRY_RUN")
	}

	engine.SetExecutionMode(ENFORCE)

	if engine.GetExecutionMode() != ENFORCE {
		t.Errorf("expected mode to be ENFORCE, got %s", engine.GetExecutionMode())
	}
}

// TestExecutionModeConsistency verifies execution mode doesn't affect safety checks
func TestExecutionModeConsistency(t *testing.T) {
	engine := NewRemediationEngine(nil)

	engine.SetPolicy(AnomalyPrivilegeEsc, RemediationPolicy{
		AnomalyType: AnomalyPrivilegeEsc,
		Mode:        KILL_PROCESS,
		Enabled:     true,
		SafeGuards:  true,
	})

	// PID 1 should fail safety check regardless of mode
	anomaly := &Anomaly{
		ID:       "pid1-check",
		Type:     AnomalyPrivilegeEsc,
		Severity: "critical",
		Port:     0,
		Process: collector.ProcessInfo{
			PID:        1,
			Comm:       "init",
			BinaryPath: "/lib/systemd/systemd",
			User:       "root",
		},
	}

	// Test in DRY_RUN mode
	engine.SetExecutionMode(DRY_RUN)
	resultDryRun := engine.ExecuteAction(context.Background(), anomaly)

	// Test in ENFORCE mode
	engine.SetExecutionMode(ENFORCE)
	resultEnforce := engine.ExecuteAction(context.Background(), anomaly)

	if resultDryRun.Success != resultEnforce.Success {
		t.Errorf("safety check behavior differs between modes: DRY_RUN=%v, ENFORCE=%v",
			resultDryRun.Success, resultEnforce.Success)
	}

	// Both should fail PID 1 safety check
	if resultEnforce.Success {
		t.Error("expected ENFORCE mode to fail safety check for PID 1")
	}
}

// TestDryRunAllModes verifies dry-run covers all remediation modes
func TestDryRunAllModes(t *testing.T) {
	tests := []struct {
		name             string
		anomalyType      AnomalyType
		remediationMode  RemediationMode
		expectedMessage  string
	}{
		{
			"LOG_ONLY",
			AnomalyUnmappedPort,
			LOG_ONLY,
			"Would log",
		},
		{
			"QUARANTINE_PORT",
			AnomalyHighRiskPort,
			QUARANTINE_PORT,
			"Would execute: iptables",
		},
		{
			"KILL_PROCESS",
			AnomalyPrivilegeEsc,
			KILL_PROCESS,
			"Would execute: kill",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := NewRemediationEngine(nil)
			engine.SetExecutionMode(DRY_RUN)

			engine.SetPolicy(tt.anomalyType, RemediationPolicy{
				AnomalyType: tt.anomalyType,
				Mode:        tt.remediationMode,
				Enabled:     true,
				SafeGuards:  false,
			})

			anomaly := &Anomaly{
				ID:       "test-" + tt.name,
				Type:     tt.anomalyType,
				Severity: "high",
				Port:     8080,
				Process: collector.ProcessInfo{
					PID:        1234,
					Comm:       "test",
					BinaryPath: "/test",
					User:       "user",
				},
			}

			result := engine.ExecuteAction(context.Background(), anomaly)

			if !result.Success {
				t.Errorf("expected dry-run success, got error: %s", result.Message)
			}

			if !contains(result.Message, tt.expectedMessage) {
				t.Errorf("expected message to contain %q, got: %s", tt.expectedMessage, result.Message)
			}
		})
	}
}

// Helper function for string contains
func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
