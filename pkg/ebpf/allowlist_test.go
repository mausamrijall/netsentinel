package ebpf

import (
	"os"
	"testing"
	"time"
)

func TestAllowlistAdd(t *testing.T) {
	a := NewAllowlist()

	entry := AllowlistEntry{
		Name:         "test_process",
		Paths:        []string{"/usr/bin/test"},
		PortsAllowed: []uint16{8080},
		Severity:     5,
		Verified:     true,
	}

	if err := a.Add(entry); err != nil {
		t.Fatalf("failed to add entry: %v", err)
	}

	if !a.IsAllowed("test_process") {
		t.Error("process should be allowed after adding")
	}

	// Test duplicate add fails
	if err := a.Add(entry); err == nil {
		t.Error("duplicate add should fail")
	}
}

func TestAllowlistRemove(t *testing.T) {
	a := NewAllowlist()

	entry := AllowlistEntry{Name: "test_process"}
	a.Add(entry)

	if !a.IsAllowed("test_process") {
		t.Error("process should be allowed")
	}

	if err := a.Remove("test_process"); err != nil {
		t.Fatalf("failed to remove entry: %v", err)
	}

	if a.IsAllowed("test_process") {
		t.Error("process should not be allowed after removal")
	}

	// Test remove non-existent fails
	if err := a.Remove("nonexistent"); err == nil {
		t.Error("remove non-existent should fail")
	}
}

func TestAllowlistLoadSave(t *testing.T) {
	// Create temporary file
	tmpfile, err := os.CreateTemp("", "allowlist-*.json")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}
	defer os.Remove(tmpfile.Name())
	tmpfile.Close()

	// Create allowlist and add entries
	a1 := NewAllowlist()
	entries := []AllowlistEntry{
		{Name: "sshd", PortsAllowed: []uint16{22}},
		{Name: "nginx", PortsAllowed: []uint16{80, 443}},
		{Name: "postgres", PortsAllowed: []uint16{5432}},
	}

	for _, entry := range entries {
		a1.Add(entry)
	}

	// Save to file
	if err := a1.SaveToFile(tmpfile.Name()); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	// Load into new allowlist
	a2 := NewAllowlist()
	if err := a2.LoadFromFile(tmpfile.Name()); err != nil {
		t.Fatalf("load failed: %v", err)
	}

	// Verify entries
	if a2.Count() != 3 {
		t.Errorf("expected 3 entries, got %d", a2.Count())
	}

	for _, entry := range entries {
		if !a2.IsAllowed(entry.Name) {
			t.Errorf("entry %s not found after load", entry.Name)
		}
	}
}

func TestAllowlistPortMap(t *testing.T) {
	a := NewAllowlist()

	a.Add(AllowlistEntry{
		Name:         "sshd",
		PortsAllowed: []uint16{22},
	})
	a.Add(AllowlistEntry{
		Name:         "nginx",
		PortsAllowed: []uint16{80, 443},
	})

	// Test expected port lookup
	if port := a.GetExpectedPort("sshd"); port != 22 {
		t.Errorf("expected port 22 for sshd, got %d", port)
	}

	if port := a.GetExpectedPort("nginx"); port != 80 {
		t.Errorf("expected port 80 for nginx, got %d", port)
	}

	if port := a.GetExpectedPort("nonexistent"); port != 0 {
		t.Errorf("expected port 0 for nonexistent, got %d", port)
	}
}

func TestDefaultAllowlist(t *testing.T) {
	a := DefaultAllowlist()

	expected := []string{
		"systemd", "sshd", "nginx", "postgres",
		"mysql", "docker", "kubelet", "cron",
	}

	for _, name := range expected {
		if !a.IsAllowed(name) {
			t.Errorf("default allowlist missing: %s", name)
		}
	}

	if a.Count() == 0 {
		t.Error("default allowlist is empty")
	}
}

func BenchmarkAllowlistIsAllowed(b *testing.B) {
	a := DefaultAllowlist()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.IsAllowed("sshd")
	}
}

func TestAllowlistConcurrency(t *testing.T) {
	a := NewAllowlist()

	done := make(chan struct{})
	errors := make(chan error, 100)

	// Concurrent writers
	for i := 0; i < 10; i++ {
		go func(id int) {
			for j := 0; j < 10; j++ {
				entry := AllowlistEntry{
					Name:     string(rune(id*10 + j)),
					Severity: id,
				}
				if err := a.Add(entry); err != nil {
					errors <- err
				}
			}
			done <- struct{}{}
		}(i)
	}

	// Concurrent readers
	for i := 0; i < 10; i++ {
		go func() {
			for j := 0; j < 10; j++ {
				_ = a.IsAllowed("test")
				_ = a.Count()
				_ = a.List()
			}
			done <- struct{}{}
		}()
	}

	// Wait for all to finish
	for i := 0; i < 20; i++ {
		<-done
	}

	// Check for errors
	select {
	case err := <-errors:
		t.Errorf("concurrent error: %v", err)
	default:
	}

	// Verify consistency
	if a.Count() == 0 {
		t.Error("no entries added during concurrent test")
	}
}

func TestAllowlistEntry(t *testing.T) {
	entry := AllowlistEntry{
		Name:         "sshd",
		Paths:        []string{"/usr/sbin/sshd"},
		PortsAllowed: []uint16{22},
		Severity:     2,
		Verified:     true,
	}

	if entry.Name != "sshd" {
		t.Error("entry name mismatch")
	}

	if len(entry.Paths) != 1 {
		t.Error("entry paths length mismatch")
	}

	if entry.PortsAllowed[0] != 22 {
		t.Error("entry port mismatch")
	}
}

func TestAllowlistGet(t *testing.T) {
	a := NewAllowlist()

	entry := AllowlistEntry{
		Name:         "test",
		Severity:     7,
	}
	a.Add(entry)

	retrieved := a.Get("test")
	if retrieved == nil {
		t.Error("get returned nil")
	}

	if retrieved.Name != "test" || retrieved.Severity != 7 {
		t.Error("get returned wrong entry")
	}

	notFound := a.Get("nonexistent")
	if notFound != nil {
		t.Error("get should return nil for nonexistent")
	}
}
