package telemetry

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"time"
)

// AuthManager handles authentication for agents
type AuthManager struct {
	tokens   map[string]*TokenInfo
	tokenMu  sync.RWMutex
	keyCache map[string]string // agentID -> key hash
	keyMu    sync.RWMutex
}

// TokenInfo stores JWT/API token information
type TokenInfo struct {
	AgentID   string
	Token     string
	ExpiresAt time.Time
	LastUsed  time.Time
	Revoked   bool
}

// NewAuthManager creates a new auth manager
func NewAuthManager() *AuthManager {
	return &AuthManager{
		tokens:   make(map[string]*TokenInfo),
		keyCache: make(map[string]string),
	}
}

// RegisterAgent registers a new agent with an API key
func (am *AuthManager) RegisterAgent(agentID, apiKey string) error {
	if agentID == "" || apiKey == "" {
		return fmt.Errorf("agent_id and api_key required")
	}

	am.keyMu.Lock()
	defer am.keyMu.Unlock()

	// Store key hash (never store plaintext)
	keyHash := hashKey(apiKey)
	am.keyCache[agentID] = keyHash

	return nil
}

// AuthenticateAgent verifies an agent's API key
func (am *AuthManager) AuthenticateAgent(agentID, providedKey string) error {
	if agentID == "" || providedKey == "" {
		return fmt.Errorf("authentication required")
	}

	am.keyMu.RLock()
	expectedHash, ok := am.keyCache[agentID]
	am.keyMu.RUnlock()

	if !ok {
		return fmt.Errorf("agent not registered")
	}

	providedHash := hashKey(providedKey)
	if providedHash != expectedHash {
		return fmt.Errorf("invalid authentication")
	}

	return nil
}

// CreateToken creates a new JWT token for an agent
func (am *AuthManager) CreateToken(agentID string, duration time.Duration) (string, error) {
	if agentID == "" {
		return "", fmt.Errorf("agent_id required")
	}

	// Generate token (simplified - in production use actual JWT library)
	token := fmt.Sprintf("token_%d_%s", time.Now().Unix(), agentID)
	expiresAt := time.Now().Add(duration)

	am.tokenMu.Lock()
	defer am.tokenMu.Unlock()

	am.tokens[token] = &TokenInfo{
		AgentID:   agentID,
		Token:     token,
		ExpiresAt: expiresAt,
		LastUsed:  time.Now(),
		Revoked:   false,
	}

	return token, nil
}

// ValidateToken verifies a token is valid and not expired
func (am *AuthManager) ValidateToken(token string) (string, error) {
	if token == "" {
		return "", fmt.Errorf("token required")
	}

	am.tokenMu.RLock()
	defer am.tokenMu.RUnlock()

	info, ok := am.tokens[token]
	if !ok {
		return "", fmt.Errorf("token not found")
	}

	if info.Revoked {
		return "", fmt.Errorf("token revoked")
	}

	if time.Now().After(info.ExpiresAt) {
		return "", fmt.Errorf("token expired")
	}

	// Update last used time
	info.LastUsed = time.Now()

	return info.AgentID, nil
}

// RevokeToken revokes a token
func (am *AuthManager) RevokeToken(token string) error {
	am.tokenMu.Lock()
	defer am.tokenMu.Unlock()

	info, ok := am.tokens[token]
	if !ok {
		return fmt.Errorf("token not found")
	}

	info.Revoked = true
	return nil
}

// CleanupExpiredTokens removes expired tokens
func (am *AuthManager) CleanupExpiredTokens() {
	am.tokenMu.Lock()
	defer am.tokenMu.Unlock()

	now := time.Now()
	for token, info := range am.tokens {
		if now.After(info.ExpiresAt) {
			delete(am.tokens, token)
		}
	}
}

// hashKey computes SHA256 hash of an API key
func hashKey(key string) string {
	hash := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%x", hash)
}

// MTLSConfig holds mTLS configuration
type MTLSConfig struct {
	CertPath string
	KeyPath  string
	CAPath   string
	Enabled  bool
}

// NewMTLSConfig creates a new mTLS configuration
func NewMTLSConfig(certPath, keyPath, caPath string) *MTLSConfig {
	return &MTLSConfig{
		CertPath: certPath,
		KeyPath:  keyPath,
		CAPath:   caPath,
		Enabled:  certPath != "" && keyPath != "",
	}
}

// MiddlewareConfig holds authentication middleware options
type MiddlewareConfig struct {
	JWTSecret string
	MTLSEnabled bool
	RequireAuth bool
}

// NewMiddlewareConfig creates middleware configuration
func NewMiddlewareConfig(jwtSecret string, mtlsEnabled, requireAuth bool) *MiddlewareConfig {
	return &MiddlewareConfig{
		JWTSecret:   jwtSecret,
		MTLSEnabled: mtlsEnabled,
		RequireAuth: requireAuth,
	}
}

// PolicyManager manages dynamic policy updates
type PolicyManager struct {
	policies map[string][]byte
	policyMu sync.RWMutex
	version  int64
}

// NewPolicyManager creates a new policy manager
func NewPolicyManager() *PolicyManager {
	return &PolicyManager{
		policies: make(map[string][]byte),
		version:  1,
	}
}

// UpdatePolicy updates a policy and increments version
func (pm *PolicyManager) UpdatePolicy(policyType string, content []byte) {
	pm.policyMu.Lock()
	defer pm.policyMu.Unlock()

	pm.policies[policyType] = content
	pm.version++
}

// GetPolicy retrieves the current policy
func (pm *PolicyManager) GetPolicy(policyType string) ([]byte, int64) {
	pm.policyMu.RLock()
	defer pm.policyMu.RUnlock()

	return pm.policies[policyType], pm.version
}

// GetVersion returns the current policy version
func (pm *PolicyManager) GetVersion() int64 {
	pm.policyMu.RLock()
	defer pm.policyMu.RUnlock()

	return pm.version
}
