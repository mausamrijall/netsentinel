package webhook

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Algorithm identifiers supported by the webhook JWT verification.
const (
	AlgHS256 = "HS256"
	AlgEdDSA = "EdDSA"
)

// JWTSigner signs and verifies compact JWTs. It supports HS256 (shared
// secret) and EdDSA (Ed25519). Both are used only for the test webhook
// flow, never for issuing NetSentinel licenses.
type JWTSigner struct {
	alg    string
	secret []byte
	pubKey ed25519.PublicKey
}

// NewHS256Signer creates a JWTSigner that signs and verifies with a shared secret.
func NewHS256Signer(secret []byte) *JWTSigner {
	return &JWTSigner{alg: AlgHS256, secret: secret}
}

// NewEdDSASigner creates a JWTSigner that verifies with the given Ed25519
// public key. Passing a private key is also accepted: the public half is
// derived for verification, which keeps the test service easy to set up.
func NewEdDSASigner(key []byte) (*JWTSigner, error) {
	switch len(key) {
	case ed25519.PublicKeySize:
		return &JWTSigner{alg: AlgEdDSA, pubKey: ed25519.PublicKey(key)}, nil
	case ed25519.PrivateKeySize:
		priv := ed25519.PrivateKey(key)
		pub := priv.Public().(ed25519.PublicKey)
		return &JWTSigner{alg: AlgEdDSA, pubKey: pub}, nil
	default:
		return nil, fmt.Errorf("unsupported Ed25519 key length %d", len(key))
	}
}

// Sign produces a compact JWT for the given claims.
func (s *JWTSigner) Sign(claims map[string]any) (string, error) {
	header := map[string]any{"alg": s.alg, "typ": "JWT"}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("marshal header: %w", err)
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal claims: %w", err)
	}

	signingInput := b64url(headerJSON) + "." + b64url(payloadJSON)

	var sig []byte
	switch s.alg {
	case AlgHS256:
		mac := hmac.New(sha256.New, s.secret)
		mac.Write([]byte(signingInput))
		sig = mac.Sum(nil)
	case AlgEdDSA:
		return "", fmt.Errorf("EdDSA signing requires a private key")
	default:
		return "", fmt.Errorf("unsupported algorithm %q", s.alg)
	}

	return signingInput + "." + b64url(sig), nil
}

// SignEdDSA produces a compact JWT signed with an Ed25519 private key.
func SignEdDSA(priv ed25519.PrivateKey, claims map[string]any) (string, error) {
	header := map[string]any{"alg": AlgEdDSA, "typ": "JWT"}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		return "", fmt.Errorf("marshal header: %w", err)
	}
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal claims: %w", err)
	}

	signingInput := b64url(headerJSON) + "." + b64url(payloadJSON)
	sig := ed25519.Sign(priv, []byte(signingInput))
	return signingInput + "." + b64url(sig), nil
}

// Verify checks a compact JWT signature and returns the decoded claims.
func (s *JWTSigner) Verify(token string) (map[string]any, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("malformed token")
	}

	var header map[string]any
	headerJSON, err := b64urlDecode(parts[0])
	if err != nil {
		return nil, fmt.Errorf("bad header encoding: %w", err)
	}
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		return nil, fmt.Errorf("bad header: %w", err)
	}
	alg, _ := header["alg"].(string)
	if alg != s.alg {
		return nil, fmt.Errorf("algorithm mismatch: token uses %q, expected %q", alg, s.alg)
	}

	signingInput := parts[0] + "." + parts[1]
	sig, err := b64urlDecode(parts[2])
	if err != nil {
		return nil, fmt.Errorf("bad signature encoding: %w", err)
	}

	switch s.alg {
	case AlgHS256:
		mac := hmac.New(sha256.New, s.secret)
		mac.Write([]byte(signingInput))
		if !hmac.Equal(sig, mac.Sum(nil)) {
			return nil, fmt.Errorf("signature verification failed")
		}
	case AlgEdDSA:
		if !ed25519.Verify(s.pubKey, []byte(signingInput), sig) {
			return nil, fmt.Errorf("signature verification failed")
		}
	default:
		return nil, fmt.Errorf("unsupported algorithm %q", s.alg)
	}

	payloadJSON, err := b64urlDecode(parts[1])
	if err != nil {
		return nil, fmt.Errorf("bad payload encoding: %w", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return nil, fmt.Errorf("bad claims: %w", err)
	}
	return claims, nil
}

func b64url(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func b64urlDecode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}
