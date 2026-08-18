package tpm

import (
	"crypto/rand"
	"io"
	"log"
	"testing"
)

func BenchmarkSealAllowlistSoftware(b *testing.B) {
	sf, err := NewSoftwareFallback("bench-host")
	if err != nil {
		b.Fatal(err)
	}

	data := make([]byte, 4096)
	if _, err := rand.Read(data); err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sf.SealAllowlistSoftware(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSignWithSoftware(b *testing.B) {
	sf, err := NewSoftwareFallback("bench-host")
	if err != nil {
		b.Fatal(err)
	}

	data := []byte("benchmark-attestation-payload")

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sf.SignWithSoftware(data); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkVerifySignatureSoftware(b *testing.B) {
	sf, err := NewSoftwareFallback("bench-host")
	if err != nil {
		b.Fatal(err)
	}

	data := []byte("benchmark-attestation-payload")
	sig, err := sf.SignWithSoftware(data)
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !sf.VerifySignatureSoftware(data, sig) {
			b.Fatal("signature verification failed")
		}
	}
}

func BenchmarkComputeStateHashSoftware(b *testing.B) {
	sf, err := NewSoftwareFallback("bench-host")
	if err != nil {
		b.Fatal(err)
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sf.ComputeStateHashSoftware()
	}
}

func BenchmarkAuditLogEventSoftware(b *testing.B) {
	silenceLogging := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(silenceLogging)

	logger, err := NewAuditLogger("/dev/null", "/tmp/netsentinel-bench-audit.json", true)
	if err != nil {
		b.Fatal(err)
	}
	defer logger.Close()

	// Rotate entries periodically to bound the on-disk log, matching how the
	// counter is meant to advance; without rotation the flush is O(n^2).
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := logger.LogEvent(
			"anomaly_detected",
			9,
			"unauthorized process",
			"process not in allowlist",
			"pid", uint32(4242),
			"binary", "/tmp/.x/evil",
		); err != nil {
			b.Fatal(err)
		}
		if i%1000 == 0 {
			logger.entries = logger.entries[:0]
		}
	}
}
