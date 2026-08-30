package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"netsentinel/internal/webhook"
)

func main() {
	addr := flag.String("addr", ":8090", "listen address")
	alg := flag.String("alg", webhook.AlgHS256, "JWT algorithm (HS256 or EdDSA)")
	secret := flag.String("jwt-secret", "", "JWT shared secret (HS256)")
	verifyKeyFile := flag.String("verify-key", "", "Ed25519 verify key file (EdDSA, base64)")
	licenseKeyFile := flag.String("license-key", "keys/private.key", "base64 Ed25519 private key for issuing licenses")
	outputDir := flag.String("output-dir", "licenses", "directory to write issued licenses")
	prefix := flag.String("license-prefix", "LICENSE", "license key prefix")
	flag.Parse()

	var verifier *webhook.JWTSigner
	switch *alg {
	case webhook.AlgHS256:
		if *secret == "" {
			log.Fatal("--jwt-secret is required for HS256")
		}
		verifier = webhook.NewHS256Signer([]byte(*secret))
	case webhook.AlgEdDSA:
		keyBytes, err := os.ReadFile(*verifyKeyFile)
		if err != nil {
			log.Fatalf("read verify key: %v", err)
		}
		key, err := base64.StdEncoding.DecodeString(string(keyBytes))
		if err != nil {
			log.Fatalf("decode verify key: %v", err)
		}
		verifier, err = webhook.NewEdDSASigner(key)
		if err != nil {
			log.Fatalf("init EdDSA verifier: %v", err)
		}
	default:
		log.Fatalf("unsupported algorithm %q", *alg)
	}

	privKey, err := os.ReadFile(*licenseKeyFile)
	if err != nil {
		log.Fatalf("read license private key: %v", err)
	}

	srv, err := webhook.NewServer(webhook.Config{
		Verifier:          verifier,
		LicensePrivateKey: string(privKey),
		OutputDir:         *outputDir,
		LicensePrefix:     *prefix,
	})
	if err != nil {
		log.Fatalf("init webhook server: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/webhook/paypal", srv.HandleHTTP)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("NetSentinel license webhook listening on %s (alg=%s, output=%s)", *addr, *alg, *outputDir)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
