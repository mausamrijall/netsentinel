package webhook

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"netsentinel/internal/license"
)

func newTestServer(t *testing.T, outputDir string) (*Server, *JWTSigner) {
	t.Helper()

	pub, priv, err := license.GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate keys: %v", err)
	}
	_ = pub

	signer := NewHS256Signer([]byte("test-secret"))
	srv, err := NewServer(Config{
		Verifier:          signer,
		LicensePrivateKey: priv,
		OutputDir:         outputDir,
	})
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	return srv, signer
}

func TestHandleOrderValid(t *testing.T) {
	dir := t.TempDir()
	srv, signer := newTestServer(t, dir)

	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	token, err := signer.Sign(map[string]any{
		"company":    "acme-corp",
		"plan":       "annual",
		"nodes":      50,
		"expires_at": expiresAt,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	lic, err := srv.HandleOrder(&OrderPayload{
		Company:   "acme-corp",
		Plan:      "annual",
		Nodes:     50,
		ExpiresAt: expiresAt,
		License:   token,
	})
	if err != nil {
		t.Fatalf("handle order: %v", err)
	}

	if lic.CompanyID != "acme-corp" {
		t.Errorf("company = %q, want acme-corp", lic.CompanyID)
	}
	if lic.MaxNodes != 50 {
		t.Errorf("max nodes = %d, want 50", lic.MaxNodes)
	}
	if lic.Signature == "" {
		t.Error("expected license signature")
	}

	// Ensure file was written.
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if len(files) != 1 {
		t.Fatalf("expected 1 license file, got %d", len(files))
	}
}

func TestHandleOrderBadSignature(t *testing.T) {
	dir := t.TempDir()
	srv, _ := newTestServer(t, dir)

	// Tamper with the token by signing with a different secret.
	evil := NewHS256Signer([]byte("evil-secret"))
	token, err := evil.Sign(map[string]any{
		"company": "evil-corp",
		"nodes":   100,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if _, err := srv.HandleOrder(&OrderPayload{License: token}); err == nil {
		t.Fatal("expected invalid signature to fail")
	}
}

func TestHandleOrderExpired(t *testing.T) {
	dir := t.TempDir()
	srv, signer := newTestServer(t, dir)

	expiresAt := time.Now().Add(-1 * time.Hour).Unix()
	token, err := signer.Sign(map[string]any{
		"company":    "acme-corp",
		"nodes":      10,
		"expires_at": expiresAt,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if _, err := srv.HandleOrder(&OrderPayload{License: token}); err == nil {
		t.Fatal("expected expired order to fail")
	}
}

func TestHandleOrderFieldMismatch(t *testing.T) {
	dir := t.TempDir()
	srv, signer := newTestServer(t, dir)

	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	token, err := signer.Sign(map[string]any{
		"company":    "acme-corp",
		"nodes":      10,
		"expires_at": expiresAt,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	// Body claims company X, JWT claims acme-corp -> mismatch.
	if _, err := srv.HandleOrder(&OrderPayload{Company: "other-corp", License: token}); err == nil {
		t.Fatal("expected company mismatch to fail")
	}
}

func TestHandleHTTP(t *testing.T) {
	dir := t.TempDir()
	srv, signer := newTestServer(t, dir)

	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	token, err := signer.Sign(map[string]any{
		"company":    "acme-corp",
		"plan":       "monthly",
		"nodes":      5,
		"expires_at": expiresAt,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	body, _ := json.Marshal(OrderPayload{
		Company:   "acme-corp",
		Plan:      "monthly",
		Nodes:     5,
		ExpiresAt: expiresAt,
		License:   token,
	})

	req := httptest.NewRequest(http.MethodPost, "/webhook/paypal", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.HandleHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var lic struct {
		CompanyID string `json:"company_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &lic); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if lic.CompanyID != "acme-corp" {
		t.Errorf("company = %q, want acme-corp", lic.CompanyID)
	}
}

func TestHandleHTTPRejectsBadToken(t *testing.T) {
	dir := t.TempDir()
	srv, _ := newTestServer(t, dir)

	body, _ := json.Marshal(OrderPayload{License: "garbage-token"})
	req := httptest.NewRequest(http.MethodPost, "/webhook/paypal", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.HandleHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestNewServerValidation(t *testing.T) {
	if _, err := NewServer(Config{}); err == nil {
		t.Fatal("expected missing verifier to fail")
	}
	if _, err := NewServer(Config{Verifier: NewHS256Signer([]byte("x"))}); err == nil {
		t.Fatal("expected missing license key to fail")
	}
}

func TestWriteLicenseCreatesOutputDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "licenses")
	srv, signer := newTestServer(t, dir)

	expiresAt := time.Now().Add(24 * time.Hour).Unix()
	token, err := signer.Sign(map[string]any{
		"company":    "acme-corp",
		"nodes":      1,
		"expires_at": expiresAt,
	})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if _, err := srv.HandleOrder(&OrderPayload{License: token}); err != nil {
		t.Fatalf("handle order: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "acme-corp-"+strconv.FormatInt(expiresAt, 10)+".json")); err != nil {
		t.Fatalf("license file not written: %v", err)
	}
}
