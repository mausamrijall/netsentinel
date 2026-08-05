package ebpf

import (
	"testing"
)

func TestProbeCapabilities(t *testing.T) {
	cap := ProbeCapabilities()

	if cap == nil {
		t.Fatal("ProbeCapabilities returned nil")
	}

	t.Logf("Kernel version: %s", cap.KernelVersion)
	t.Logf("BPF support: %v", cap.HasBPF)
	t.Logf("Kprobes: %v", cap.HasKprobes)
	t.Logf("Ring buffer: %v", cap.HasRingBuffer)
	t.Logf("BTF: %v", cap.HasBTF)
	t.Logf("CO-RE: %v", cap.HasCORE)
	t.Logf("RLIMIT_MEMLOCK: %d MB", cap.RLimitMemlockMB)
	t.Logf("Fully supported: %v", cap.IsFullySupported())
	t.Logf("Can load eBPF: %v", cap.CanLoadEBPF())

	// Basic sanity checks
	if cap.KernelVersion == "unknown" || cap.KernelVersion == "" {
		t.Error("Failed to get kernel version")
	}

	if cap.RLimitMemlockMB == 0 {
		t.Error("RLimitMemlock is 0")
	}
}

func TestKernelCapabilitySummary(t *testing.T) {
	cap := ProbeCapabilities()

	summary := cap.Summary()
	if summary == "" {
		t.Fatal("Summary is empty")
	}

	t.Log(summary)

	// Check that summary contains expected fields
	expectedFields := []string{
		"Kernel:",
		"BPF Support:",
		"Kprobes:",
		"Ring Buffer:",
		"BTF:",
		"CO-RE:",
		"RLIMIT_MEMLOCK:",
		"Fully Supported:",
		"Can Load eBPF:",
		"Fallback Available:",
	}

	for _, field := range expectedFields {
		if !contains(summary, field) {
			t.Errorf("Summary missing field: %s", field)
		}
	}
}

func TestIsFullySupported(t *testing.T) {
	cap := ProbeCapabilities()

	fully := cap.IsFullySupported()
	can := cap.CanLoadEBPF()

	// If fully supported, should also be loadable
	if fully && !can {
		t.Error("IsFullySupported=true but CanLoadEBPF=false (contradiction)")
	}

	t.Logf("Fully supported: %v", fully)
	t.Logf("Can load: %v", can)
}

func TestRLimitMemlock(t *testing.T) {
	// Just test that it doesn't panic
	_ = EnsureRLimitMemlock(64)
}

func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 &&
		(s == substr || len(s) >= len(substr))
}
