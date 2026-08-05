package ebpf

import (
	"fmt"
	"log"
	"os"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/features"
	"golang.org/x/sys/unix"
)

// KernelCapability represents kernel feature availability
type KernelCapability struct {
	HasBPF            bool   // Kernel supports eBPF
	HasKprobes        bool   // Kernel supports kprobes (sys_enter)
	HasRingBuffer     bool   // Kernel supports BPF_MAP_TYPE_RINGBUF (5.8+)
	HasBTF            bool   // Kernel has BTF debug info
	HasCORE           bool   // Kernel supports CO-RE (5.8+)
	KernelVersion     string // Parsed kernel version
	RLimitMemlockMB   uint64 // RLIMIT_MEMLOCK in MB
	FallbackAvailable bool   // Can fallback to /proc scanner
}

// ProbeCapabilities checks kernel for eBPF feature support
func ProbeCapabilities() *KernelCapability {
	cap := &KernelCapability{
		FallbackAvailable: true, // Always fallback available
	}

	// Check kernel version
	cap.KernelVersion = getKernelVersion()
	log.Printf("[eBPF] Kernel version: %s", cap.KernelVersion)

	// Check BPF support
	if err := features.HaveProgramType(ebpf.Kprobe); err == nil {
		cap.HasBPF = true
		log.Printf("[eBPF] ✓ BPF support detected")
	} else {
		log.Printf("[eBPF] ✗ BPF not available: %v", err)
	}

	// Check kprobe support
	if err := features.HaveProgramType(ebpf.Kprobe); err == nil {
		cap.HasKprobes = true
		log.Printf("[eBPF] ✓ Kprobe support detected")
	}

	// Check ring buffer support (5.8+)
	if err := features.HaveMapType(ebpf.RingBuf); err == nil {
		cap.HasRingBuffer = true
		log.Printf("[eBPF] ✓ Ring buffer support detected (5.8+)")
	} else {
		log.Printf("[eBPF] ✗ Ring buffer not available: %v", err)
	}

	// Check BTF support
	if hasBTF() {
		cap.HasBTF = true
		log.Printf("[eBPF] ✓ BTF support detected")
	} else {
		log.Printf("[eBPF] ✗ BTF not available")
	}

	// Check CO-RE support (5.8+)
	if cap.HasBTF && cap.HasRingBuffer {
		cap.HasCORE = true
		log.Printf("[eBPF] ✓ CO-RE support detected (5.8+)")
	}

	// Get memory lock limit
	var rlim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &rlim); err == nil {
		cap.RLimitMemlockMB = rlim.Cur / (1024 * 1024)
		log.Printf("[eBPF] RLIMIT_MEMLOCK: %d MB", cap.RLimitMemlockMB)

		// eBPF needs at least 64MB for ring buffer + maps
		if cap.RLimitMemlockMB < 64 {
			log.Printf("[eBPF] ⚠ Warning: RLIMIT_MEMLOCK < 64MB, may fail to load eBPF")
		}
	}

	return cap
}

// IsFullySupported checks if all eBPF features are available
func (kc *KernelCapability) IsFullySupported() bool {
	return kc.HasBPF && kc.HasKprobes && kc.HasRingBuffer && kc.HasBTF && kc.HasCORE
}

// CanLoadEBPF checks if eBPF can be loaded (minimum requirements)
func (kc *KernelCapability) CanLoadEBPF() bool {
	// Minimum: BPF + Kprobes + Ring Buffer
	return kc.HasBPF && kc.HasKprobes && kc.HasRingBuffer
}

// Summary returns human-readable capability summary
func (kc *KernelCapability) Summary() string {
	status := "eBPF Capability Report\n"
	status += fmt.Sprintf("  Kernel: %s\n", kc.KernelVersion)
	status += fmt.Sprintf("  BPF Support: %s\n", boolStr(kc.HasBPF))
	status += fmt.Sprintf("  Kprobes: %s\n", boolStr(kc.HasKprobes))
	status += fmt.Sprintf("  Ring Buffer (5.8+): %s\n", boolStr(kc.HasRingBuffer))
	status += fmt.Sprintf("  BTF: %s\n", boolStr(kc.HasBTF))
	status += fmt.Sprintf("  CO-RE (5.8+): %s\n", boolStr(kc.HasCORE))
	status += fmt.Sprintf("  RLIMIT_MEMLOCK: %d MB\n", kc.RLimitMemlockMB)
	status += fmt.Sprintf("  Fully Supported: %s\n", boolStr(kc.IsFullySupported()))
	status += fmt.Sprintf("  Can Load eBPF: %s\n", boolStr(kc.CanLoadEBPF()))
	status += fmt.Sprintf("  Fallback Available: %s\n", boolStr(kc.FallbackAvailable))
	return status
}

// hasBTF checks if kernel has BTF support (/sys/kernel/btf/vmlinux)
func hasBTF() bool {
	_, err := os.Stat("/sys/kernel/btf/vmlinux")
	return err == nil
}

// getKernelVersion parses kernel version from uname
func getKernelVersion() string {
	var uname unix.Utsname
	if err := unix.Uname(&uname); err != nil {
		return "unknown"
	}

	release := make([]byte, 0, len(uname.Release))
	for _, b := range uname.Release {
		if b == 0 {
			break
		}
		release = append(release, byte(b))
	}

	return string(release)
}

// boolStr converts bool to ✓/✗
func boolStr(b bool) string {
	if b {
		return "✓"
	}
	return "✗"
}

// EnsureRLimitMemlock ensures RLIMIT_MEMLOCK is set high enough
func EnsureRLimitMemlock(minMB uint64) error {
	var rlim unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_MEMLOCK, &rlim); err != nil {
		return fmt.Errorf("get RLIMIT_MEMLOCK: %w", err)
	}

	currentMB := rlim.Cur / (1024 * 1024)
	if currentMB >= minMB {
		return nil // Already high enough
	}

	// Try to increase limit
	newLimit := minMB * 1024 * 1024
	rlim.Cur = newLimit
	rlim.Max = newLimit

	if err := unix.Setrlimit(unix.RLIMIT_MEMLOCK, &rlim); err != nil {
		// Not fatal - log warning and continue
		log.Printf("[eBPF] Warning: Could not increase RLIMIT_MEMLOCK: %v", err)
		log.Printf("[eBPF] Try: ulimit -l unlimited  (or run as root)")
		return nil
	}

	log.Printf("[eBPF] Increased RLIMIT_MEMLOCK to %d MB", minMB)
	return nil
}
