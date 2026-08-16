package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsModePassive(t *testing.T) {
	if got := Defaults().Agent.Mode; got != "passive" {
		t.Errorf("default agent.mode = %q, want passive", got)
	}
}

func TestLoadModeValidation(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr bool
	}{
		{name: "passive_valid", yaml: "agent:\n  mode: passive\n", wantErr: false},
		{name: "active_valid", yaml: "agent:\n  mode: active\n", wantErr: false},
		{name: "missing_uses_default", yaml: "agent:\n  hostname: auto\n", wantErr: false},
		{name: "invalid_mode", yaml: "agent:\n  mode: aggressive\n", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "agent.yaml")
			if err := os.WriteFile(path, []byte(tt.yaml), 0600); err != nil {
				t.Fatalf("write config: %v", err)
			}
			cfg, err := Load(path)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg == nil {
				t.Fatal("nil config returned")
			}
		})
	}
}

func TestLoadParsesMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.yaml")
	content := "agent:\n  mode: active\n\nremediation:\n  mode: enforce\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Agent.Mode != "active" {
		t.Errorf("agent.mode = %q, want active", cfg.Agent.Mode)
	}
	if cfg.Remediation.Mode != "enforce" {
		t.Errorf("remediation.mode = %q, want enforce", cfg.Remediation.Mode)
	}
}
