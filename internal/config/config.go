package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the top-level agent configuration loaded from agent.yaml.
type Config struct {
	Agent       AgentConfig       `yaml:"agent"`
	Detection   DetectionConfig   `yaml:"detection"`
	Remediation RemediationConfig `yaml:"remediation"`
	Export      ExportConfig      `yaml:"export"`
	Logging     LoggingConfig     `yaml:"logging"`
	Dashboard   DashboardConfig   `yaml:"dashboard"`
	TPM         TPMConfig         `yaml:"tpm"`
	eBPF        EBPFConfig        `yaml:"ebpf"`
	Telemetry   TelemetryConfig   `yaml:"telemetry"`
}

type AgentConfig struct {
	Verbose        bool          `yaml:"verbose"`
	Hostname       string        `yaml:"hostname"`
	Interval       time.Duration `yaml:"interval"`
	SnapshotBuffer int           `yaml:"snapshot_buffer"`
	// Mode is "passive" (monitor + report only, remediation DRY_RUN) or
	// "active" (monitor + remediate, remediation ENFORCE). Defaults to passive.
	Mode string `yaml:"mode"`
}

type DetectionConfig struct {
	AnomalyEngine    string `yaml:"anomaly_engine"`
	DockerProtection string `yaml:"docker_protection"`
	PrivilegeWatch   string `yaml:"privilege_watch"`
}

type RemediationConfig struct {
	Mode string `yaml:"mode"`
}

type ExportConfig struct {
	JSON string `yaml:"json"`
	CSV  string `yaml:"csv"`
}

type LoggingConfig struct {
	Level string `yaml:"level"`
	File  string `yaml:"file"`
}

type DashboardConfig struct {
	Port        int  `yaml:"port"`
	AuthEnabled bool `yaml:"auth_enabled"`
}

type TPMConfig struct {
	Device           string `yaml:"device"`
	AuditLog         string `yaml:"audit_log"`
	SoftwareFallback bool   `yaml:"software_fallback"`
}

type EBPFConfig struct {
	ProbesPath      string `yaml:"probes_path"`
	AllowlistPath   string `yaml:"allowlist_path"`
	FallbackEnabled bool   `yaml:"fallback_enabled"`
}

type TelemetryConfig struct {
	ServerURL string        `yaml:"server_url"`
	APIKey    string        `yaml:"api_key"`
	Timeout   time.Duration `yaml:"timeout"`
	Enabled   bool          `yaml:"enabled"`
}

// Defaults returns a Config populated with the same values start.sh writes.
func Defaults() *Config {
	return &Config{
		Agent: AgentConfig{
			Verbose:        false,
			Hostname:       "auto",
			Interval:       30 * time.Second,
			SnapshotBuffer: 100,
			Mode:           "passive",
		},
		Detection: DetectionConfig{
			AnomalyEngine:    "enabled",
			DockerProtection: "enabled",
			PrivilegeWatch:   "enabled",
		},
		Remediation: RemediationConfig{Mode: "dry_run"},
		Export:      ExportConfig{JSON: "enabled", CSV: "enabled"},
		Logging:     LoggingConfig{Level: "info", File: "/var/log/netsentinel/agent.log"},
		Dashboard:   DashboardConfig{Port: 3000, AuthEnabled: false},
		TPM: TPMConfig{
			Device:           "/dev/tpm0",
			AuditLog:         "/var/log/netsentinel/audit.json",
			SoftwareFallback: true,
		},
		eBPF: EBPFConfig{
			ProbesPath:      "/etc/netsentinel/probes/",
			AllowlistPath:   "/etc/netsentinel/allowlist.json",
			FallbackEnabled: true,
		},
		Telemetry: TelemetryConfig{
			ServerURL: "http://localhost:8080",
			APIKey:    "",
			Timeout:   10 * time.Second,
			Enabled:   false,
		},
	}
}

// Load reads path and merges it over Defaults(). Missing keys keep their
// default value so a minimal agent.yaml still works.
func Load(path string) (*Config, error) {
	cfg := Defaults()

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil // no file → pure defaults, not an error
		}
		return nil, fmt.Errorf("read config: %w", err)
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return cfg, nil
}

func (c *Config) validate() error {
	if c.Agent.Interval < time.Second {
		return fmt.Errorf("agent.interval must be >= 1s (got %v)", c.Agent.Interval)
	}
	if c.Dashboard.Port < 1 || c.Dashboard.Port > 65535 {
		return fmt.Errorf("dashboard.port %d out of range", c.Dashboard.Port)
	}
	switch c.Remediation.Mode {
	case "dry_run", "enforce", "alert_only":
	default:
		return fmt.Errorf("remediation.mode must be dry_run|enforce|alert_only (got %q)", c.Remediation.Mode)
	}
	switch c.Agent.Mode {
	case "passive", "active":
	default:
		return fmt.Errorf("agent.mode must be passive|active (got %q)", c.Agent.Mode)
	}
	return nil
}

// EBPFConfig exported accessor (field name is unexported yaml tag).
func (c *Config) EBPF() EBPFConfig { return c.eBPF }
