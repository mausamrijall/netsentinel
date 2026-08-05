package ebpf

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

// NamespaceInfo contains namespace information for a process
type NamespaceInfo struct {
	HostPID       uint32   // PID in host namespace
	ContainerPID  uint32   // PID in container namespace (if containerized)
	Namespace     string   // Namespace ID (inode of /proc/[pid]/ns/pid)
	IsContainerized bool   // Whether process is in container
	ContainerID   string   // Container ID (if available)
	ContainerName string   // Container name (if available)
	BinaryPath    string   // Resolved binary path
	Allowlisted   bool     // Whether binary is in allowlist
}

// NamespaceResolver handles container namespace translation
type NamespaceResolver struct {
	mu                 sync.RWMutex
	pidToNamespace    map[uint32]*NamespaceInfo // host PID -> namespace info
	namespaceToContainers map[string][]uint32  // namespace -> container PIDs

	// Container detection
	containerRuntimes []string // Paths to check (docker, containerd, etc.)
	cacheMaxSize      int
}

// NewNamespaceResolver creates namespace resolver
func NewNamespaceResolver() *NamespaceResolver {
	return &NamespaceResolver{
		pidToNamespace:       make(map[uint32]*NamespaceInfo),
		namespaceToContainers: make(map[string][]uint32),
		cacheMaxSize:         10000,
		containerRuntimes: []string{
			"docker",
			"containerd",
			"cri-o",
			"rkt",
		},
	}
}

// ResolveNamespace determines container namespace info for a PID
func (nr *NamespaceResolver) ResolveNamespace(hostPID uint32) (*NamespaceInfo, error) {
	nr.mu.RLock()
	if cached, ok := nr.pidToNamespace[hostPID]; ok {
		nr.mu.RUnlock()
		return cached, nil
	}
	nr.mu.RUnlock()

	info := &NamespaceInfo{
		HostPID: hostPID,
	}

	// Get namespace ID
	nsPath := filepath.Join("/proc", strconv.Itoa(int(hostPID)), "ns", "pid")
	ns, err := os.Stat(nsPath)
	if err != nil {
		// PID might not exist yet, return host-only info
		info.IsContainerized = false
		return info, nil
	}

	// Get inode of namespace file (this uniquely identifies namespace)
	if stat, ok := ns.Sys().(*syscall.Stat_t); ok {
		info.Namespace = fmt.Sprintf("%d", stat.Ino)
	}

	// Check if containerized
	if nr.isContainerized(hostPID) {
		info.IsContainerized = true

		// Try to detect container ID
		info.ContainerID, info.ContainerName = nr.detectContainer(hostPID)
	}

	// Resolve binary path from /proc/[pid]/exe
	exePath := filepath.Join("/proc", strconv.Itoa(int(hostPID)), "exe")
	if resolvedPath, err := os.Readlink(exePath); err == nil {
		info.BinaryPath = resolvedPath
	}

	// Cache result
	nr.mu.Lock()
	nr.pidToNamespace[hostPID] = info
	if len(nr.pidToNamespace) > nr.cacheMaxSize {
		nr.evictOldest()
	}
	if info.Namespace != "" {
		nr.namespaceToContainers[info.Namespace] = append(
			nr.namespaceToContainers[info.Namespace],
			hostPID,
		)
	}
	nr.mu.Unlock()

	return info, nil
}

// isContainerized checks if PID is inside a container
func (nr *NamespaceResolver) isContainerized(pid uint32) bool {
	// Check for container indicators
	cmdlinePath := filepath.Join("/proc", strconv.Itoa(int(pid)), "cmdline")

	data, err := os.ReadFile(cmdlinePath)
	if err != nil {
		return false
	}

	cmdline := string(data)

	// Check for common container indicators
	indicators := []string{
		"/.dockerenv",
		"/docker/",
		"containerd",
		"cri-o",
		"--systemd-cgroup",
	}

	for _, indicator := range indicators {
		if strings.Contains(cmdline, indicator) {
			return true
		}
	}

	// Check if PID namespace differs from init (PID 1)
	hostNsPath := "/proc/1/ns/pid"
	procNsPath := filepath.Join("/proc", strconv.Itoa(int(pid)), "ns", "pid")

	hostNs, _ := os.Readlink(hostNsPath)
	procNs, _ := os.Readlink(procNsPath)

	return hostNs != "" && procNs != "" && hostNs != procNs
}

// detectContainer tries to determine container ID and name
func (nr *NamespaceResolver) detectContainer(pid uint32) (string, string) {
	// Check cgroup v2 for container ID (Kubernetes pattern)
	cgroupPath := filepath.Join("/proc", strconv.Itoa(int(pid)), "cgroup")
	cgroupData, err := os.ReadFile(cgroupPath)
	if err == nil {
		// Parse cgroup to extract container ID
		// Example: /kubepods.slice/kubepods-pod123.slice/cri-containerd-abc123.scope
		cgroup := string(cgroupData)

		// Extract from containerd path
		if strings.Contains(cgroup, "cri-containerd-") {
			parts := strings.Split(cgroup, "cri-containerd-")
			if len(parts) > 1 {
				containerID := strings.TrimRight(parts[1], ".scope\n")
				return containerID[:12], "" // Return short container ID
			}
		}

		// Extract from docker path
		if strings.Contains(cgroup, "docker-") {
			parts := strings.Split(cgroup, "docker-")
			if len(parts) > 1 {
				containerID := strings.TrimRight(parts[1], ".scope\n")
				return containerID[:12], ""
			}
		}
	}

	// Check environment for container indicators
	environPath := filepath.Join("/proc", strconv.Itoa(int(pid)), "environ")
	environData, _ := os.ReadFile(environPath)
	if environData != nil {
		envStr := string(environData)
		if strings.Contains(envStr, "KUBERNETES_SERVICE_HOST") {
			return "", "kubernetes"
		}
		if strings.Contains(envStr, "DOCKER_HOST") {
			return "", "docker"
		}
	}

	return "", ""
}

// ResolveAllowlistPath translates container path to host allowlist path
// Example: /usr/bin/nginx (in container) -> /var/lib/docker/.../usr/bin/nginx (on host)
func (nr *NamespaceResolver) ResolveAllowlistPath(info *NamespaceInfo, binaryPath string) string {
	if !info.IsContainerized || info.BinaryPath == "" {
		return binaryPath
	}

	// Return the resolved binary path from /proc/[pid]/exe
	// This is the actual host path to the binary
	return info.BinaryPath
}

// GetPIDsByNamespace returns all PIDs in a given namespace
func (nr *NamespaceResolver) GetPIDsByNamespace(namespace string) []uint32 {
	nr.mu.RLock()
	defer nr.mu.RUnlock()

	return nr.namespaceToContainers[namespace]
}

// IsInSameContainer checks if two PIDs are in the same container
func (nr *NamespaceResolver) IsInSameContainer(pid1, pid2 uint32) bool {
	nr.mu.RLock()
	defer nr.mu.RUnlock()

	info1, ok1 := nr.pidToNamespace[pid1]
	info2, ok2 := nr.pidToNamespace[pid2]

	if !ok1 || !ok2 {
		return false
	}

	return info1.Namespace == info2.Namespace && info1.Namespace != ""
}

// TranslateProcessEvent translates eBPF process event to container-aware event
func (nr *NamespaceResolver) TranslateProcessEvent(e *ProcessEvent) *ProcessEvent {
	// Get namespace info
	info, err := nr.ResolveNamespace(e.PID)
	if err != nil || info == nil {
		return e
	}

	// If containerized, annotate event with container info
	// (In real implementation, might update event with container metadata)

	return e
}

// GetStats returns resolver statistics
func (nr *NamespaceResolver) GetStats() map[string]interface{} {
	nr.mu.RLock()
	defer nr.mu.RUnlock()

	containerized := 0
	for _, info := range nr.pidToNamespace {
		if info.IsContainerized {
			containerized++
		}
	}

	return map[string]interface{}{
		"pids_cached":    len(nr.pidToNamespace),
		"containerized":  containerized,
		"namespaces":     len(nr.namespaceToContainers),
	}
}

// Count returns the number of cached PID-to-namespace entries.
func (nr *NamespaceResolver) Count() int {
	nr.mu.RLock()
	defer nr.mu.RUnlock()

	return len(nr.pidToNamespace)
}

// Clear removes all cached namespace info
func (nr *NamespaceResolver) Clear() {
	nr.mu.Lock()
	defer nr.mu.Unlock()

	nr.pidToNamespace = make(map[uint32]*NamespaceInfo)
	nr.namespaceToContainers = make(map[string][]uint32)
}

// evictOldest removes oldest cached entry (must hold lock)
func (nr *NamespaceResolver) evictOldest() {
	// Simple eviction: remove first entry
	for pid := range nr.pidToNamespace {
		delete(nr.pidToNamespace, pid)
		break
	}
}
