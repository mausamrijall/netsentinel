package ebpf

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
)

// AllowlistEntry represents a whitelisted process
type AllowlistEntry struct {
	Name         string   `json:"name"`
	Paths        []string `json:"paths"`        // Allowed executable paths
	PortsAllowed []uint16 `json:"ports_allowed"` // Expected ports for listening
	Severity     int      `json:"severity"`      // Alert severity if violated
	Verified     bool     `json:"verified"`      // Must match on whitelist
}

// Allowlist manages approved processes and ports
type Allowlist struct {
	mu      sync.RWMutex
	entries map[string]*AllowlistEntry

	// For port correlation
	portMap map[uint16]string  // port -> process name
}

// NewAllowlist creates empty allowlist
func NewAllowlist() *Allowlist {
	return &Allowlist{
		entries: make(map[string]*AllowlistEntry),
		portMap: make(map[uint16]string),
	}
}

// LoadFromFile loads allowlist from JSON file
func (a *Allowlist) LoadFromFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read allowlist file: %w", err)
	}

	var entries []AllowlistEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return fmt.Errorf("unmarshal allowlist: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	for i := range entries {
		a.entries[entries[i].Name] = &entries[i]

		// Build port map
		for _, port := range entries[i].PortsAllowed {
			a.portMap[port] = entries[i].Name
		}
	}

	log.Printf("[Allowlist] Loaded %d entries from %s", len(entries), path)
	return nil
}

// SaveToFile saves allowlist to JSON file
func (a *Allowlist) SaveToFile(path string) error {
	a.mu.RLock()
	entries := make([]*AllowlistEntry, 0, len(a.entries))
	for _, entry := range a.entries {
		entries = append(entries, entry)
	}
	a.mu.RUnlock()

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal allowlist: %w", err)
	}

	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("write allowlist file: %w", err)
	}

	log.Printf("[Allowlist] Saved %d entries to %s", len(entries), path)
	return nil
}

// Add adds process to allowlist
func (a *Allowlist) Add(entry AllowlistEntry) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, exists := a.entries[entry.Name]; exists {
		return fmt.Errorf("entry already exists: %s", entry.Name)
	}

	a.entries[entry.Name] = &entry

	// Update port map
	for _, port := range entry.PortsAllowed {
		a.portMap[port] = entry.Name
	}

	log.Printf("[Allowlist] Added: %s", entry.Name)
	return nil
}

// Remove removes process from allowlist
func (a *Allowlist) Remove(name string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	entry, exists := a.entries[name]
	if !exists {
		return fmt.Errorf("entry not found: %s", name)
	}

	// Remove from port map
	for _, port := range entry.PortsAllowed {
		delete(a.portMap, port)
	}

	delete(a.entries, name)
	log.Printf("[Allowlist] Removed: %s", name)
	return nil
}

// IsAllowed checks if process is in allowlist
func (a *Allowlist) IsAllowed(name string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()

	_, exists := a.entries[name]
	return exists
}

// Contains is alias for IsAllowed
func (a *Allowlist) Contains(name string) bool {
	return a.IsAllowed(name)
}

// Get returns allowlist entry for process
func (a *Allowlist) Get(name string) *AllowlistEntry {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return a.entries[name]
}

// GetExpectedPort returns expected listening port for process
func (a *Allowlist) GetExpectedPort(name string) uint16 {
	a.mu.RLock()
	defer a.mu.RUnlock()

	entry, exists := a.entries[name]
	if !exists || len(entry.PortsAllowed) == 0 {
		return 0
	}

	// Return first expected port
	return entry.PortsAllowed[0]
}

// List returns all allowlist entries
func (a *Allowlist) List() map[string]*AllowlistEntry {
	a.mu.RLock()
	defer a.mu.RUnlock()

	// Return copy
	result := make(map[string]*AllowlistEntry, len(a.entries))
	for k, v := range a.entries {
		result[k] = v
	}

	return result
}

// Count returns number of entries
func (a *Allowlist) Count() int {
	a.mu.RLock()
	defer a.mu.RUnlock()

	return len(a.entries)
}

// DefaultAllowlist returns system-safe processes
func DefaultAllowlist() *Allowlist {
	a := NewAllowlist()

	defaults := []AllowlistEntry{
		{
			Name:         "systemd",
			Severity:     1,
			Verified:     true,
		},
		{
			Name:         "sshd",
			PortsAllowed: []uint16{22},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "nginx",
			PortsAllowed: []uint16{80, 443},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "apache2",
			PortsAllowed: []uint16{80, 443},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "postgres",
			PortsAllowed: []uint16{5432},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "mysql",
			PortsAllowed: []uint16{3306},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "redis-server",
			PortsAllowed: []uint16{6379},
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "docker",
			Severity:     3,
			Verified:     true,
		},
		{
			Name:         "containerd",
			Severity:     3,
			Verified:     true,
		},
		{
			Name:         "kubelet",
			Severity:     3,
			Verified:     true,
		},
		{
			Name:         "etcd",
			PortsAllowed: []uint16{2379},
			Severity:     3,
			Verified:     true,
		},
		{
			Name:         "cron",
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "syslogd",
			Severity:     2,
			Verified:     true,
		},
		{
			Name:         "cupsd",
			Severity:     2,
			Verified:     true,
		},
	}

	for _, entry := range defaults {
		_ = a.Add(entry)
	}

	return a
}
