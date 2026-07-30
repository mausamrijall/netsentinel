package telemetry

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"netsentinel/internal/db"
)

// Mock database for testing
type MockDB struct {
	agents    []db.AgentNode
	snapshots []db.SnapshotRecord
	anomalies []db.AnomalyRecord
}

func TestAuthManager_RegisterAndAuthenticate(t *testing.T) {
	am := NewAuthManager()

	tests := []struct {
		name      string
		agentID   string
		apiKey    string
		testKey   string
		expectErr bool
	}{
		{
			name:      "valid registration and auth",
			agentID:   "agent-001",
			apiKey:    "secret-key-123",
			testKey:   "secret-key-123",
			expectErr: false,
		},
		{
			name:      "invalid key",
			agentID:   "agent-001",
			apiKey:    "secret-key-123",
			testKey:   "wrong-key",
			expectErr: true,
		},
		{
			name:      "unregistered agent",
			agentID:   "unknown",
			apiKey:    "any-key",
			testKey:   "any-key",
			expectErr: true,
		},
		{
			name:      "empty credentials",
			agentID:   "",
			apiKey:    "",
			testKey:   "",
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Register
			if tt.agentID != "" && tt.apiKey != "" {
				err := am.RegisterAgent(tt.agentID, tt.apiKey)
				if err != nil {
					t.Fatalf("register failed: %v", err)
				}
			}

			// Authenticate
			err := am.AuthenticateAgent(tt.agentID, tt.testKey)
			if (err != nil) != tt.expectErr {
				t.Errorf("auth error: got %v, expectErr %v", err, tt.expectErr)
			}
		})
	}
}

func TestAuthManager_TokenLifecycle(t *testing.T) {
	am := NewAuthManager()
	agentID := "test-agent"

	// Create token
	token, err := am.CreateToken(agentID, 1*time.Hour)
	if err != nil {
		t.Fatalf("create token failed: %v", err)
	}

	// Validate token
	retrievedID, err := am.ValidateToken(token)
	if err != nil {
		t.Fatalf("validate token failed: %v", err)
	}
	if retrievedID != agentID {
		t.Errorf("agent ID mismatch: got %s, want %s", retrievedID, agentID)
	}

	// Revoke token
	err = am.RevokeToken(token)
	if err != nil {
		t.Fatalf("revoke token failed: %v", err)
	}

	// Validate revoked token (should fail)
	_, err = am.ValidateToken(token)
	if err == nil {
		t.Error("expected error for revoked token")
	}

	// Test expired token
	expiredToken, _ := am.CreateToken("agent2", -1*time.Second)
	_, err = am.ValidateToken(expiredToken)
	if err == nil {
		t.Error("expected error for expired token")
	}
}

func TestParseSnapshotJSON(t *testing.T) {
	data := []byte(`{
		"host_id": "test-host",
		"sequence_no": 123,
		"hash": "abc123",
		"sockets": []
	}`)

	snapshot, err := ParseSnapshotJSON(data)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if snapshot.HostID != "test-host" {
		t.Errorf("host_id: got %s, want test-host", snapshot.HostID)
	}
	if snapshot.SequenceNo != 123 {
		t.Errorf("sequence_no: got %d, want 123", snapshot.SequenceNo)
	}
	if snapshot.SnapshotHash != "abc123" {
		t.Errorf("hash: got %s, want abc123", snapshot.SnapshotHash)
	}
}

func TestParseAnomalyJSON(t *testing.T) {
	data := []byte(`{
		"id": "anom-001",
		"severity": "high",
		"confidence": 0.95,
		"port": 8080
	}`)

	anomaly, err := ParseAnomalyJSON(data)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if anomaly.Severity != "high" {
		t.Errorf("severity: got %s, want high", anomaly.Severity)
	}
	if anomaly.Confidence != 0.95 {
		t.Errorf("confidence: got %f, want 0.95", anomaly.Confidence)
	}
	if anomaly.Port != 8080 {
		t.Errorf("port: got %d, want 8080", anomaly.Port)
	}
}

func TestPolicyManager(t *testing.T) {
	pm := NewPolicyManager()

	// Initial version
	version := pm.GetVersion()
	if version != 1 {
		t.Errorf("initial version: got %d, want 1", version)
	}

	// Update policy
	policy := []byte(`{"allowlist": []}`)
	pm.UpdatePolicy("allowlist", policy)

	// Check version incremented
	newVersion := pm.GetVersion()
	if newVersion != 2 {
		t.Errorf("version after update: got %d, want 2", newVersion)
	}

	// Retrieve policy
	retrieved, v := pm.GetPolicy("allowlist")
	if string(retrieved) != string(policy) {
		t.Errorf("policy mismatch: got %s, want %s", retrieved, policy)
	}
	if v != 2 {
		t.Errorf("retrieved version: got %d, want 2", v)
	}

	// Non-existent policy
	missing, _ := pm.GetPolicy("nonexistent")
	if len(missing) != 0 {
		t.Errorf("non-existent policy should be empty")
	}
}

func TestWorkerPool_JobProcessing(t *testing.T) {
	// This test verifies the worker pool structure
	// Full integration test would require database setup
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	pool := &WorkerPool{
		workers: 2,
		jobChan: make(chan WorkerJob, 10),
		ctx:     ctx,
		cancel:  cancel,
	}

	if pool.GetStatus()["workers"] != 2 {
		t.Errorf("worker count: got %d, want 2", pool.GetStatus()["workers"])
	}
	if pool.GetStatus()["queueLen"] != 0 {
		t.Errorf("queue length: got %d, want 0", pool.GetStatus()["queueLen"])
	}
}

func TestMTLSConfig(t *testing.T) {
	tests := []struct {
		name       string
		certPath   string
		keyPath    string
		caPath     string
		expectEnabled bool
	}{
		{
			name:       "mTLS enabled",
			certPath:   "/path/to/cert.pem",
			keyPath:    "/path/to/key.pem",
			caPath:     "/path/to/ca.pem",
			expectEnabled: true,
		},
		{
			name:       "mTLS disabled (no cert)",
			certPath:   "",
			keyPath:    "",
			caPath:     "",
			expectEnabled: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := NewMTLSConfig(tt.certPath, tt.keyPath, tt.caPath)
			if cfg.Enabled != tt.expectEnabled {
				t.Errorf("mTLS enabled: got %v, want %v", cfg.Enabled, tt.expectEnabled)
			}
		})
	}
}

func BenchmarkAuthenticateAgent(b *testing.B) {
	am := NewAuthManager()
	agentID := "bench-agent"
	apiKey := "secret-key"
	am.RegisterAgent(agentID, apiKey)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = am.AuthenticateAgent(agentID, apiKey)
	}
}

func BenchmarkParseSnapshot(b *testing.B) {
	data := []byte(`{
		"host_id": "test-host",
		"sequence_no": 123,
		"hash": "abc123"
	}`)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ParseSnapshotJSON(data)
	}
}

func TestSnapshotParsing_ComplexJSON(t *testing.T) {
	complexData := map[string]interface{}{
		"host_id":     "production-host-01",
		"sequence_no": 42,
		"hash":        "sha256hash",
		"sockets": []map[string]interface{}{
			{
				"protocol":   "tcp",
				"local_addr": "0.0.0.0",
				"local_port": 8080,
			},
		},
	}

	data, _ := json.Marshal(complexData)
	snapshot, err := ParseSnapshotJSON(data)

	if err != nil {
		t.Fatalf("parse complex json failed: %v", err)
	}
	if snapshot.HostID != "production-host-01" {
		t.Errorf("host_id mismatch")
	}
}

func TestTokenExpiration(t *testing.T) {
	am := NewAuthManager()

	// Create immediately expiring token
	token, _ := am.CreateToken("agent", -100*time.Millisecond)
	time.Sleep(10 * time.Millisecond)

	_, err := am.ValidateToken(token)
	if err == nil {
		t.Error("expected error for expired token")
	}
}

func TestCleanupExpiredTokens(t *testing.T) {
	am := NewAuthManager()

	// Create multiple tokens
	token1, _ := am.CreateToken("agent1", -100*time.Millisecond)
	token2, _ := am.CreateToken("agent2", 1*time.Hour)

	// Verify both exist
	if len(am.tokens) != 2 {
		t.Errorf("expected 2 tokens, got %d", len(am.tokens))
	}

	// Cleanup
	time.Sleep(10 * time.Millisecond)
	am.CleanupExpiredTokens()

	// Verify expired token removed
	if len(am.tokens) != 1 {
		t.Errorf("after cleanup: expected 1 token, got %d", len(am.tokens))
	}

	// Verify remaining token still valid
	_, err := am.ValidateToken(token2)
	if err != nil {
		t.Errorf("valid token validation failed: %v", err)
	}

	// Verify expired token gone
	_, err = am.ValidateToken(token1)
	if err == nil {
		t.Error("expired token should not validate")
	}
}
