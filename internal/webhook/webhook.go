package webhook

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"netsentinel/internal/license"
)

// OrderPayload is the JSON body a payment provider (PayPal) sends to the
// webhook. The License field carries a JWT whose claims are the order
// details; the surrounding fields are echoed for convenience and cross-
// checked against the verified claims.
type OrderPayload struct {
	Company   string `json:"company"`
	Plan      string `json:"plan"`
	Nodes     int    `json:"nodes"`
	ExpiresAt int64  `json:"expires_at"`
	License   string `json:"license"`
}

// OrderClaims are the JWT claims embedded in the order's license token.
type OrderClaims struct {
	Company   string `json:"company"`
	Plan      string `json:"plan"`
	Nodes     int    `json:"nodes"`
	ExpiresAt int64  `json:"expires_at"`
}

// Config configures the license-issuing webhook.
type Config struct {
	// Verifier verifies the JWT signature on incoming orders.
	Verifier *JWTSigner
	// LicensePrivateKey is the base64 Ed25519 private key used to sign the
	// NetSentinel license issued after a verified payment.
	LicensePrivateKey string
	// OutputDir is where issued licenses are written as JSON files.
	OutputDir string
	// LicensePrefix prefixes the generated license key (default "LICENSE").
	LicensePrefix string
}

// Server issues NetSentinel licenses from verified payment webhooks.
type Server struct {
	cfg Config
}

// NewServer validates the config and returns a webhook server.
func NewServer(cfg Config) (*Server, error) {
	if cfg.Verifier == nil {
		return nil, errors.New("verifier is required")
	}
	if cfg.LicensePrivateKey == "" {
		return nil, errors.New("license private key is required")
	}
	if _, err := base64.StdEncoding.DecodeString(cfg.LicensePrivateKey); err != nil {
		return nil, fmt.Errorf("invalid license private key: %w", err)
	}
	if cfg.OutputDir == "" {
		cfg.OutputDir = "licenses"
	}
	if cfg.LicensePrefix == "" {
		cfg.LicensePrefix = "LICENSE"
	}
	return &Server{cfg: cfg}, nil
}

// HandleOrder verifies the payment JWT and, when valid, issues a signed
// NetSentinel license for the order.
func (s *Server) HandleOrder(p *OrderPayload) (*license.License, error) {
	if p.License == "" {
		return nil, errors.New("missing license token")
	}

	claims, err := s.cfg.Verifier.Verify(p.License)
	if err != nil {
		return nil, fmt.Errorf("invalid order signature: %w", err)
	}

	order, err := claimsToOrder(claims)
	if err != nil {
		return nil, err
	}

	// Cross-check echoed fields against the verified claims.
	if p.Company != "" && p.Company != order.Company {
		return nil, fmt.Errorf("company mismatch: body %q vs claims %q", p.Company, order.Company)
	}
	if p.Nodes > 0 && p.Nodes != order.Nodes {
		return nil, fmt.Errorf("nodes mismatch: body %d vs claims %d", p.Nodes, order.Nodes)
	}
	if p.ExpiresAt > 0 && p.ExpiresAt != order.ExpiresAt {
		return nil, fmt.Errorf("expiry mismatch: body %d vs claims %d", p.ExpiresAt, order.ExpiresAt)
	}

	if order.Company == "" {
		return nil, errors.New("missing company")
	}
	if order.Nodes <= 0 {
		return nil, errors.New("nodes must be positive")
	}
	if order.ExpiresAt <= time.Now().Unix() {
		return nil, fmt.Errorf("order already expired at %d", order.ExpiresAt)
	}

	licenseKey := fmt.Sprintf("%s-%d", s.cfg.LicensePrefix, time.Now().Unix())
	lic, err := license.CreateLicense(order.Company, licenseKey, order.Nodes, order.ExpiresAt, s.cfg.LicensePrivateKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create license: %w", err)
	}

	if err := s.writeLicense(lic); err != nil {
		return nil, err
	}
	return lic, nil
}

// HandleHTTP is the HTTP entry point for POST /webhook/paypal.
func (s *Server) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var payload OrderPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "invalid JSON body", http.StatusBadRequest)
		return
	}

	lic, err := s.HandleOrder(&payload)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(lic)
}

// writeLicense persists the issued license JSON under the output directory.
func (s *Server) writeLicense(lic *license.License) error {
	if err := os.MkdirAll(s.cfg.OutputDir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	data, err := json.MarshalIndent(lic, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal license: %w", err)
	}

	fname := filepath.Join(s.cfg.OutputDir, fmt.Sprintf("%s-%d.json", lic.CompanyID, lic.ExpiresAt))
	if err := os.WriteFile(fname, data, 0o644); err != nil {
		return fmt.Errorf("write license file: %w", err)
	}
	return nil
}

// claimsToOrder converts verified JWT claims into an order, requiring the
// claims to carry company/nodes/expiry.
func claimsToOrder(claims map[string]any) (OrderClaims, error) {
	company, _ := claims["company"].(string)
	plan, _ := claims["plan"].(string)
	nodes, _ := toInt64(claims["nodes"])
	expiresAt, _ := toInt64(claims["expires_at"])
	return OrderClaims{Company: company, Plan: plan, Nodes: int(nodes), ExpiresAt: expiresAt}, nil
}

// toInt64 coerces float64 (from JSON) and int values to int64.
func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int:
		return int64(n), true
	case int64:
		return n, true
	default:
		return 0, false
	}
}
