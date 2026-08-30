package webhook

import (
	"crypto/ed25519"
	"testing"
)

func TestHS256RoundTrip(t *testing.T) {
	signer := NewHS256Signer([]byte("test-secret"))
	claims := map[string]any{
		"company":    "acme-corp",
		"plan":       "annual",
		"nodes":      50,
		"expires_at": int64(1817185780),
	}

	token, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	got, err := signer.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got["company"] != "acme-corp" {
		t.Errorf("company = %v, want acme-corp", got["company"])
	}
	if got["nodes"].(float64) != 50 {
		t.Errorf("nodes = %v, want 50", got["nodes"])
	}
}

func TestHS256WrongSecret(t *testing.T) {
	signer := NewHS256Signer([]byte("correct-secret"))
	attacker := NewHS256Signer([]byte("wrong-secret"))

	token, err := attacker.Sign(map[string]any{"company": "evil-corp"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	if _, err := signer.Verify(token); err == nil {
		t.Fatal("expected verification to fail with wrong secret")
	}
}

func TestHS256TamperedToken(t *testing.T) {
	signer := NewHS256Signer([]byte("test-secret"))
	token, err := signer.Sign(map[string]any{"company": "acme-corp", "nodes": 10})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	// Flip a character in the payload segment.
	tampered := token[:len(token)-1] + map[bool]string{true: "A", false: "B"}[token[len(token)-1] == 'A']
	if _, err := signer.Verify(tampered); err == nil {
		t.Fatal("expected verification to fail on tampered token")
	}
}

func TestHS256AlgorithmMismatch(t *testing.T) {
	signer := NewHS256Signer([]byte("test-secret"))
	edDsa := signer // reuse to build an EdDSA-signed token against the same verifier
	_ = edDsa

	// Sign with EdDSA, verify with HS256 verifier -> must fail.
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	token, err := SignEdDSA(priv, map[string]any{"company": "acme-corp"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := signer.Verify(token); err == nil {
		t.Fatal("expected algorithm mismatch to fail verification")
	}
}

func TestEdDSARoundTrip(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}

	verifier, err := NewEdDSASigner(priv) // private key accepted, derives public
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	claims := map[string]any{"company": "acme-corp", "plan": "monthly", "nodes": 5}
	token, err := SignEdDSA(priv, claims)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	got, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if got["plan"] != "monthly" {
		t.Errorf("plan = %v, want monthly", got["plan"])
	}
}

func TestEdDSAWrongKey(t *testing.T) {
	_, privA, _ := ed25519.GenerateKey(nil)
	_, pubB, _ := ed25519.GenerateKey(nil)

	verifier, err := NewEdDSASigner([]byte(pubB))
	if err != nil {
		t.Fatalf("new verifier: %v", err)
	}

	token, err := SignEdDSA(privA, map[string]any{"company": "acme-corp"})
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if _, err := verifier.Verify(token); err == nil {
		t.Fatal("expected verification to fail with wrong public key")
	}
}

func TestMalformedToken(t *testing.T) {
	signer := NewHS256Signer([]byte("test-secret"))
	if _, err := signer.Verify("not-a-jwt"); err == nil {
		t.Fatal("expected malformed token to fail")
	}
	if _, err := signer.Verify("a.b"); err == nil {
		t.Fatal("expected two-part token to fail")
	}
}
