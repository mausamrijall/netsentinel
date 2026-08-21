package telemetry

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestAuthManagerInitialization verifies manager creation
func TestAuthManagerInitialization(t *testing.T) {
	am := NewAuthManager()

	if am == nil {
		t.Fatal("expected auth manager, got nil")
	}

	if len(am.tokens) != 0 {
		t.Errorf("expected 0 tokens, got %d", len(am.tokens))
	}
}

// TestRegisterAgent verifies agent registration
func TestRegisterAgent(t *testing.T) {
	am := NewAuthManager()

	err := am.RegisterAgent("agent-1", "secret-key")
	if err != nil {
		t.Errorf("expected success, got error: %v", err)
	}

	// Try to authenticate with correct key
	err = am.AuthenticateAgent("agent-1", "secret-key")
	if err != nil {
		t.Errorf("expected authentication success, got error: %v", err)
	}
}

// TestAuthenticationFailure verifies authentication with wrong key fails
func TestAuthenticationFailure(t *testing.T) {
	am := NewAuthManager()

	am.RegisterAgent("agent-1", "secret-key")

	err := am.AuthenticateAgent("agent-1", "wrong-key")
	if err == nil {
		t.Error("expected authentication to fail with wrong key")
	}
}

// TestCreateToken verifies token creation
func TestCreateToken(t *testing.T) {
	am := NewAuthManager()

	token, err := am.CreateToken("agent-1", 1*time.Hour)
	if err != nil {
		t.Errorf("expected token creation success, got error: %v", err)
	}

	if token == "" {
		t.Error("expected non-empty token")
	}

	// Verify token is in the store
	agentID, err := am.ValidateToken(token)
	if err != nil {
		t.Errorf("expected token validation success, got error: %v", err)
	}

	if agentID != "agent-1" {
		t.Errorf("expected agent-1, got %s", agentID)
	}
}

// TestEphemeralTokenExpiration verifies 1-hour maximum expiration
func TestEphemeralTokenExpiration(t *testing.T) {
	am := NewAuthManager()

	// Try to create token with 2-hour duration
	token, err := am.CreateToken("agent-1", 2*time.Hour)
	if err != nil {
		t.Errorf("expected token creation, got error: %v", err)
	}

	// Get token info
	am.tokenMu.RLock()
	tokenInfo := am.tokens[token]
	am.tokenMu.RUnlock()

	// Verify it's capped at 1 hour
	duration := tokenInfo.ExpiresAt.Sub(tokenInfo.LastUsed)
	if duration > 1*time.Hour {
		t.Errorf("expected duration <= 1 hour, got %v", duration)
	}
}

// TestRefreshToken verifies token refresh creates new token
func TestRefreshToken(t *testing.T) {
	am := NewAuthManager()

	// Create initial token
	token1, err := am.CreateToken("agent-1", 1*time.Hour)
	if err != nil {
		t.Fatalf("expected token creation, got error: %v", err)
	}

	// Refresh token
	token2, expiresAt, err := am.RefreshToken("agent-1", token1)
	if err != nil {
		t.Errorf("expected refresh success, got error: %v", err)
	}

	if token2 == "" {
		t.Error("expected non-empty refreshed token")
	}

	if token1 == token2 {
		t.Error("expected new token to differ from old token")
	}

	// Verify new token is valid
	agentID, err := am.ValidateToken(token2)
	if err != nil {
		t.Errorf("expected new token to be valid, got error: %v", err)
	}

	if agentID != "agent-1" {
		t.Errorf("expected agent-1, got %s", agentID)
	}

	// Verify expiration is correct
	if expiresAt.IsZero() {
		t.Error("expected non-zero expiration time")
	}
}

// TestRefreshTokenGracePeriod verifies 5-minute grace period
func TestRefreshTokenGracePeriod(t *testing.T) {
	am := NewAuthManager()

	// Create token that expires in 1 second
	token1, err := am.CreateToken("agent-1", 1*time.Second)
	if err != nil {
		t.Fatalf("expected token creation, got error: %v", err)
	}

	// Wait for token to expire
	time.Sleep(2 * time.Second)

	// Should still be refreshable within grace period
	token2, _, err := am.RefreshToken("agent-1", token1)
	if err != nil {
		t.Errorf("expected refresh within grace period, got error: %v", err)
	}

	if token2 == "" {
		t.Error("expected non-empty refreshed token")
	}
}

// TestRefreshTokenBeyondGracePeriod verifies failure beyond grace period
func TestRefreshTokenBeyondGracePeriod(t *testing.T) {
	am := NewAuthManager()

	// Create token that expires in 1 second
	token1, err := am.CreateToken("agent-1", 1*time.Second)
	if err != nil {
		t.Fatalf("expected token creation, got error: %v", err)
	}

	// Wait beyond grace period (5 minutes + expiration)
	// For testing, we'll manually set the expiration to be old
	am.tokenMu.Lock()
	tokenInfo := am.tokens[token1]
	tokenInfo.ExpiresAt = time.Now().Add(-10 * time.Minute)
	am.tokenMu.Unlock()

	// Should fail to refresh beyond grace period
	_, _, err = am.RefreshToken("agent-1", token1)
	if err == nil {
		t.Error("expected refresh to fail beyond grace period")
	}
}

// TestRefreshTokenRevoked verifies revoked tokens can't be refreshed
func TestRefreshTokenRevoked(t *testing.T) {
	am := NewAuthManager()

	token1, err := am.CreateToken("agent-1", 1*time.Hour)
	if err != nil {
		t.Fatalf("expected token creation, got error: %v", err)
	}

	// Revoke the token
	_ = am.RevokeToken(token1)

	// Should not be able to refresh revoked token
	_, _, err = am.RefreshToken("agent-1", token1)
	if err == nil {
		t.Error("expected refresh to fail for revoked token")
	}
}

// TestTokenValidation verifies token expiration check
func TestTokenValidation(t *testing.T) {
	am := NewAuthManager()

	// Create token that expires immediately
	token, err := am.CreateToken("agent-1", 1*time.Nanosecond)
	if err != nil {
		t.Fatalf("expected token creation, got error: %v", err)
	}

	// Wait for expiration
	time.Sleep(10 * time.Millisecond)

	// Token should be expired
	_, err = am.ValidateToken(token)
	if err == nil {
		t.Error("expected validation to fail for expired token")
	}
}

// TestCleanupExpiredTokens verifies expired token cleanup
func TestCleanupExpiredTokens(t *testing.T) {
	am := NewAuthManager()

	// Create multiple tokens with short expiration
	token1, _ := am.CreateToken("agent-1", 1*time.Millisecond)
	token2, _ := am.CreateToken("agent-2", 1*time.Hour)

	// Wait for first token to expire
	time.Sleep(10 * time.Millisecond)

	// Cleanup
	am.CleanupExpiredTokens()

	// token1 should be gone, token2 should remain
	am.tokenMu.RLock()
	_, token1Exists := am.tokens[token1]
	_, token2Exists := am.tokens[token2]
	am.tokenMu.RUnlock()

	if token1Exists {
		t.Error("expected expired token to be cleaned up")
	}

	if !token2Exists {
		t.Error("expected valid token to remain")
	}
}

// TestMultiAgentTokens verifies separate tokens per agent
func TestMultiAgentTokens(t *testing.T) {
	am := NewAuthManager()

	token1, _ := am.CreateToken("agent-1", 1*time.Hour)
	token2, _ := am.CreateToken("agent-2", 1*time.Hour)

	if token1 == token2 {
		t.Error("expected different tokens for different agents")
	}

	agentID1, _ := am.ValidateToken(token1)
	agentID2, _ := am.ValidateToken(token2)

	if agentID1 != "agent-1" {
		t.Errorf("expected agent-1, got %s", agentID1)
	}

	if agentID2 != "agent-2" {
		t.Errorf("expected agent-2, got %s", agentID2)
	}
}

// TestTokenRevocation verifies token revocation
func TestTokenRevocation(t *testing.T) {
	am := NewAuthManager()

	token, _ := am.CreateToken("agent-1", 1*time.Hour)

	// Token should be valid
	_, err := am.ValidateToken(token)
	if err != nil {
		t.Errorf("expected token to be valid, got error: %v", err)
	}

	// Revoke token
	_ = am.RevokeToken(token)

	// Token should now be invalid
	_, err = am.ValidateToken(token)
	if err == nil {
		t.Error("expected revoked token to be invalid")
	}
}

// BenchmarkCreateToken measures token creation performance
func BenchmarkCreateToken(b *testing.B) {
	am := NewAuthManager()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		am.CreateToken("agent-1", 1*time.Hour)
	}
}

// BenchmarkValidateToken measures token validation performance
func BenchmarkValidateToken(b *testing.B) {
	am := NewAuthManager()
	token, _ := am.CreateToken("agent-1", 1*time.Hour)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		am.ValidateToken(token)
	}
}

// BenchmarkRefreshToken measures token refresh performance
func BenchmarkRefreshToken(b *testing.B) {
	am := NewAuthManager()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		token, _ := am.CreateToken("agent-1", 1*time.Hour)
		am.RefreshToken("agent-1", token)
	}
}

// TestTokensAreUnpredictable pins the credential format. Tokens were previously
// "token_<unix-seconds>_<agentID>", so anyone who knew an agent ID could forge
// one by guessing a timestamp, and two calls in the same second collided.
func TestTokensAreUnpredictable(t *testing.T) {
	am := NewAuthManager()

	seen := make(map[string]bool)
	for i := 0; i < 100; i++ {
		token, err := am.CreateToken("agent-1", time.Hour)
		if err != nil {
			t.Fatalf("CreateToken: %v", err)
		}
		if seen[token] {
			t.Fatalf("duplicate token issued: %q", token)
		}
		seen[token] = true

		if strings.Contains(token, "agent-1") {
			t.Fatalf("token embeds the agent ID: %q", token)
		}
		if strings.Contains(token, fmt.Sprint(time.Now().Unix())) {
			t.Fatalf("token embeds the current timestamp: %q", token)
		}
	}
}

// TestRefreshTokenRotatesWithinSameSecond covers the collision directly: the old
// timestamp-based scheme returned an identical string on a fast refresh, so the
// "new" token silently overwrote the old entry instead of rotating it.
func TestRefreshTokenRotatesWithinSameSecond(t *testing.T) {
	am := NewAuthManager()

	old, err := am.CreateToken("agent-1", time.Hour)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	fresh, _, err := am.RefreshToken("agent-1", old)
	if err != nil {
		t.Fatalf("RefreshToken: %v", err)
	}
	if fresh == old {
		t.Fatal("refresh returned the same token string")
	}

	if _, err := am.ValidateToken(fresh); err != nil {
		t.Errorf("refreshed token should validate: %v", err)
	}
}

// TestValidateTokenIsRaceFree exercises the LastUsed write that previously
// happened under a read lock. Meaningful only under -race.
func TestValidateTokenIsRaceFree(t *testing.T) {
	am := NewAuthManager()
	token, err := am.CreateToken("agent-1", time.Hour)
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if _, err := am.ValidateToken(token); err != nil {
					t.Errorf("ValidateToken: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}

// TestAuthenticateKeyByRegisteredAgent verifies API-key lookup returns the
// owning agent.
func TestAuthenticateKeyByRegisteredAgent(t *testing.T) {
	am := NewAuthManager()
	if err := am.RegisterAgent("agent-1", "secret-key"); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}

	agentID, err := am.AuthenticateKey("secret-key")
	if err != nil {
		t.Fatalf("AuthenticateKey: %v", err)
	}
	if agentID != "agent-1" {
		t.Fatalf("agentID = %q, want agent-1", agentID)
	}

	if _, err := am.AuthenticateKey("wrong-key"); err == nil {
		t.Fatal("expected error for unknown key")
	}
	if _, err := am.AuthenticateKey(""); err == nil {
		t.Fatal("expected error for empty key")
	}
}

// TestAuthenticateKeyIsRaceFree exercises concurrent lookups of the shared
// keyCache. Meaningful only under -race.
func TestAuthenticateKeyIsRaceFree(t *testing.T) {
	am := NewAuthManager()
	if err := am.RegisterAgent("agent-1", "secret-key"); err != nil {
		t.Fatalf("RegisterAgent: %v", err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if _, err := am.AuthenticateKey("secret-key"); err != nil {
					t.Errorf("AuthenticateKey: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
