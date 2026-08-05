package ebpf

import (
	"os"
	"testing"
)

func TestNamespaceResolverCreation(t *testing.T) {
	resolver := NewNamespaceResolver()

	if resolver == nil {
		t.Fatal("NewNamespaceResolver returned nil")
	}

	if len(resolver.pidToNamespace) != 0 {
		t.Error("Initial pidToNamespace should be empty")
	}

	if len(resolver.namespaceToContainers) != 0 {
		t.Error("Initial namespaceToContainers should be empty")
	}
}

func TestResolveNamespaceCurrentProcess(t *testing.T) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	// Resolve current process (this test process)
	info, err := resolver.ResolveNamespace(uint32(os.Getpid()))
	if err != nil {
		t.Fatalf("Failed to resolve namespace: %v", err)
	}

	if info == nil {
		t.Fatal("ResolveNamespace returned nil info")
	}

	if info.HostPID != uint32(os.Getpid()) {
		t.Errorf("HostPID mismatch: expected %d, got %d", os.Getpid(), info.HostPID)
	}

	// Test process should not be containerized (usually)
	t.Logf("Process is containerized: %v", info.IsContainerized)
}

func TestResolveNamespaceCaching(t *testing.T) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	pid := uint32(os.Getpid())

	// First resolve
	info1, err := resolver.ResolveNamespace(pid)
	if err != nil {
		t.Fatalf("First resolve failed: %v", err)
	}

	// Second resolve (should come from cache)
	info2, err := resolver.ResolveNamespace(pid)
	if err != nil {
		t.Fatalf("Second resolve failed: %v", err)
	}

	// Should be same object (cached)
	if info1 != info2 {
		t.Error("Cached result should be same object")
	}
}

func TestIsInSameContainer(t *testing.T) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	pid := uint32(os.Getpid())

	// Resolve same PID twice
	resolver.ResolveNamespace(pid)
	resolver.ResolveNamespace(pid)

	// Same PID should be in same container (trivially true for host process)
	same := resolver.IsInSameContainer(pid, pid)
	if !same {
		t.Error("Same PID should be in same container")
	}

	// PID 0 should not exist and should be different
	notSame := resolver.IsInSameContainer(pid, 0)
	if notSame {
		t.Error("Different PIDs should not be in same container")
	}
}

func TestResolveAllowlistPath(t *testing.T) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	// Host process (not containerized)
	hostInfo := &NamespaceInfo{
		IsContainerized: false,
		BinaryPath:     "/usr/bin/bash",
	}

	path := resolver.ResolveAllowlistPath(hostInfo, "/usr/bin/bash")
	if path != "/usr/bin/bash" {
		t.Errorf("Host process path should be unchanged, got %s", path)
	}

	// Container process
	containerInfo := &NamespaceInfo{
		IsContainerized: true,
		BinaryPath:     "/var/lib/docker/overlay2/xxx/merged/usr/bin/bash",
	}

	path = resolver.ResolveAllowlistPath(containerInfo, "/usr/bin/bash")
	if path != "/var/lib/docker/overlay2/xxx/merged/usr/bin/bash" {
		t.Errorf("Container path should be resolved binary path, got %s", path)
	}
}

func TestGetStats(t *testing.T) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	// Own and parent PID: /proc/<pid>/ns/pid is only statable by the owner or
	// root, so PID 1 silently takes the uncached early-return path when the
	// suite runs unprivileged.
	resolver.ResolveNamespace(uint32(os.Getpid()))
	resolver.ResolveNamespace(uint32(os.Getppid()))

	stats := resolver.GetStats()

	if pids, ok := stats["pids_cached"]; ok {
		if pids.(int) < 2 {
			t.Errorf("Expected at least 2 cached PIDs, got %d", pids)
		}
	} else {
		t.Error("Stats missing pids_cached")
	}
}

func TestClear(t *testing.T) {
	resolver := NewNamespaceResolver()

	// Add some data
	resolver.ResolveNamespace(uint32(os.Getpid()))
	resolver.ResolveNamespace(uint32(os.Getppid()))

	if resolver.Count() == 0 {
		t.Error("Should have cached entries")
	}

	// Clear
	resolver.Clear()

	if resolver.Count() != 0 {
		t.Errorf("After clear, count should be 0, got %d", resolver.Count())
	}
}

func BenchmarkResolveNamespace(b *testing.B) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	pid := uint32(os.Getpid())

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resolver.ResolveNamespace(pid)
	}
}

func BenchmarkIsInSameContainer(b *testing.B) {
	resolver := NewNamespaceResolver()
	defer resolver.Clear()

	pid := uint32(os.Getpid())
	resolver.ResolveNamespace(pid)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		resolver.IsInSameContainer(pid, pid)
	}
}
