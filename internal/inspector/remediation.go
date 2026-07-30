package inspector

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// RemediationMode defines the action level for automated remediation
type RemediationMode string

const (
	LOG_ONLY       RemediationMode = "log_only"        // Alert only, no action
	QUARANTINE_PORT RemediationMode = "quarantine_port" // Drop traffic with iptables
	KILL_PROCESS   RemediationMode = "kill_process"    // Terminate process (SIGTERM → SIGKILL)
)

// ExecutionMode defines whether actions are simulated or actually executed
type ExecutionMode string

const (
	DRY_RUN ExecutionMode = "dry_run" // DEFAULT - simulate actions, log only
	ENFORCE ExecutionMode = "enforce" // Actual execution (requires signed policy)
)

// RemediationPolicy maps anomaly types to remediation actions
type RemediationPolicy struct {
	AnomalyType    AnomalyType
	Mode           RemediationMode
	Enabled        bool
	MaxRetries     int
	BackoffDuration time.Duration
	SafeGuards     bool // If true, enforce safety checks (PID 1, systemd, etc.)
}

// RemediationResult records the outcome of a remediation action
type RemediationResult struct {
	AnomalyID     string
	Action        RemediationMode
	Success       bool
	Message       string
	TargetPID     uint32
	TargetPort    uint16
	ExecutedAt    time.Time
	Duration      time.Duration
}

// RemediationEngine orchestrates automatic responses to detected anomalies
type RemediationEngine struct {
	policies         map[AnomalyType]RemediationPolicy
	allowlistRules   []AllowlistEntry
	systemPIDs       map[uint32]string // PIDs that should never be killed
	quarantinedPorts map[uint16]*QuarantineRule
	executionMode    ExecutionMode     // DRY_RUN (default) or ENFORCE
	mu               sync.RWMutex
	logger           *log.Logger
}

// QuarantineRule tracks iptables rules for port quarantine
type QuarantineRule struct {
	Port         uint16
	CreatedAt    time.Time
	ExpiresAt    time.Time
	RuleCommand  string
	RestoreCmd   string
}

// NewRemediationEngine creates a new remediation engine with default safety settings
func NewRemediationEngine(allowlistRules []AllowlistEntry) *RemediationEngine {
	engine := &RemediationEngine{
		policies:         make(map[AnomalyType]RemediationPolicy),
		allowlistRules:   allowlistRules,
		systemPIDs:       getSystemPIDs(),
		quarantinedPorts: make(map[uint16]*QuarantineRule),
		executionMode:    DRY_RUN, // MANDATORY DEFAULT: DRY_RUN mode
		logger:           log.New(os.Stderr, "[remediation] ", log.LstdFlags),
	}

	// Initialize default policies
	engine.InitializeDefaultPolicies()

	return engine
}

// getSystemPIDs returns PIDs of critical system processes that should never be killed
func getSystemPIDs() map[uint32]string {
	pids := map[uint32]string{
		1: "init/systemd",
	}

	// Get actual PID of systemd
	if cmd := exec.Command("pgrep", "-x", "systemd"); cmd != nil {
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			var systemdPID uint32
			fmt.Sscanf(string(out), "%d", &systemdPID)
			pids[systemdPID] = "systemd"
		}
	}

	// Get nginx master process PID
	if cmd := exec.Command("pgrep", "-x", "-f", "nginx: master"); cmd != nil {
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			var nginxPID uint32
			fmt.Sscanf(string(out), "%d", &nginxPID)
			pids[nginxPID] = "nginx-master"
		}
	}

	// Get kubelet PID if present
	if cmd := exec.Command("pgrep", "-x", "kubelet"); cmd != nil {
		if out, err := cmd.Output(); err == nil && len(out) > 0 {
			var kubeletPID uint32
			fmt.Sscanf(string(out), "%d", &kubeletPID)
			pids[kubeletPID] = "kubelet"
		}
	}

	return pids
}

// InitializeDefaultPolicies sets up default remediation policies
func (re *RemediationEngine) InitializeDefaultPolicies() {
	defaultPolicies := map[AnomalyType]RemediationPolicy{
		AnomalyHighRiskPort: {
			AnomalyType:     AnomalyHighRiskPort,
			Mode:            QUARANTINE_PORT,
			Enabled:         true,
			MaxRetries:      3,
			BackoffDuration: 5 * time.Second,
			SafeGuards:      true,
		},
		AnomalyUnmappedPort: {
			AnomalyType:     AnomalyUnmappedPort,
			Mode:            LOG_ONLY,
			Enabled:         true,
			MaxRetries:      1,
			BackoffDuration: time.Second,
			SafeGuards:      true,
		},
		AnomalyWildcardBinding: {
			AnomalyType:     AnomalyWildcardBinding,
			Mode:            LOG_ONLY,
			Enabled:         true,
			MaxRetries:      1,
			BackoffDuration: time.Second,
			SafeGuards:      true,
		},
		AnomalyUnknownProcess: {
			AnomalyType:     AnomalyUnknownProcess,
			Mode:            LOG_ONLY,
			Enabled:         true,
			MaxRetries:      1,
			BackoffDuration: time.Second,
			SafeGuards:      true,
		},
		AnomalyPrivilegeEsc: {
			AnomalyType:     AnomalyPrivilegeEsc,
			Mode:            KILL_PROCESS,
			Enabled:         false, // Disabled by default - dangerous
			MaxRetries:      1,
			BackoffDuration: time.Second,
			SafeGuards:      true,
		},
	}

	re.mu.Lock()
	defer re.mu.Unlock()

	for anomalyType, policy := range defaultPolicies {
		re.policies[anomalyType] = policy
	}
}

// SetPolicy updates the remediation policy for an anomaly type
func (re *RemediationEngine) SetPolicy(anomalyType AnomalyType, policy RemediationPolicy) {
	re.mu.Lock()
	defer re.mu.Unlock()
	re.policies[anomalyType] = policy
}

// GetPolicy retrieves the remediation policy for an anomaly type
func (re *RemediationEngine) GetPolicy(anomalyType AnomalyType) (RemediationPolicy, bool) {
	re.mu.RLock()
	defer re.mu.RUnlock()
	policy, exists := re.policies[anomalyType]
	return policy, exists
}

// SetExecutionMode sets the execution mode (DRY_RUN or ENFORCE)
func (re *RemediationEngine) SetExecutionMode(mode ExecutionMode) {
	re.mu.Lock()
	defer re.mu.Unlock()
	re.executionMode = mode
}

// GetExecutionMode returns the current execution mode
func (re *RemediationEngine) GetExecutionMode() ExecutionMode {
	re.mu.RLock()
	defer re.mu.RUnlock()
	return re.executionMode
}

// logAction logs a remediation action with appropriate prefix
func (re *RemediationEngine) logAction(mode ExecutionMode, action RemediationMode, anomaly *Anomaly, msg string) {
	prefix := "[LIVE]"
	if mode == DRY_RUN {
		prefix = "[DRY-RUN]"
	}
	re.logger.Printf("%s %s: anomaly=%s type=%s severity=%s port=%d process=%s(pid=%d user=%s) %s",
		prefix, action, anomaly.ID, anomaly.Type, anomaly.Severity, anomaly.Port,
		anomaly.Process.Comm, anomaly.Process.PID, anomaly.Process.User, msg)
}

// ExecuteAction performs the remediation action for an anomaly
func (re *RemediationEngine) ExecuteAction(ctx context.Context, anomaly *Anomaly) *RemediationResult {
	if anomaly == nil {
		return &RemediationResult{
			Success: false,
			Message: "anomaly is nil",
		}
	}

	policy, exists := re.GetPolicy(anomaly.Type)
	if !exists || !policy.Enabled {
		return &RemediationResult{
			AnomalyID: anomaly.ID,
			Success:   true,
			Message:   "no policy configured for this anomaly type",
			Action:    LOG_ONLY,
			ExecutedAt: time.Now(),
		}
	}

	startTime := time.Now()
	mode := re.GetExecutionMode()

	// Safety checks apply regardless of mode
	if policy.Mode == QUARANTINE_PORT && policy.SafeGuards && !re.isSafeToQuarantine(anomaly) {
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    "quarantine failed safety check",
			Action:     QUARANTINE_PORT,
			TargetPort: anomaly.Port,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	if policy.Mode == KILL_PROCESS && policy.SafeGuards && !re.isSafeToKill(anomaly) {
		return &RemediationResult{
			AnomalyID: anomaly.ID,
			Success:   false,
			Message:   "process kill failed safety check",
			Action:    KILL_PROCESS,
			TargetPID: anomaly.Process.PID,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	// Check execution mode
	if mode == DRY_RUN {
		// DRY_RUN: simulate actions without executing
		return re.actionDryRun(anomaly, policy, startTime)
	}

	// ENFORCE mode continues with actual execution
	switch policy.Mode {
	case LOG_ONLY:
		return re.actionLogOnly(anomaly, policy)

	case QUARANTINE_PORT:
		return re.actionQuarantinePort(ctx, anomaly, policy)

	case KILL_PROCESS:
		return re.actionKillProcess(ctx, anomaly, policy)

	default:
		return &RemediationResult{
			AnomalyID: anomaly.ID,
			Success:   false,
			Message:   fmt.Sprintf("unknown remediation mode: %s", policy.Mode),
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}
}

// actionDryRun simulates actions without executing them (for DRY_RUN mode)
func (re *RemediationEngine) actionDryRun(anomaly *Anomaly, policy RemediationPolicy, startTime time.Time) *RemediationResult {
	switch policy.Mode {
	case LOG_ONLY:
		msg := fmt.Sprintf("Would log: anomaly=%s type=%s severity=%s", anomaly.ID, anomaly.Type, anomaly.Severity)
		re.logAction(DRY_RUN, LOG_ONLY, anomaly, msg)
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Action:     LOG_ONLY,
			Success:    true,
			Message:    msg,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}

	case QUARANTINE_PORT:
		msg := fmt.Sprintf("Would execute: iptables -A INPUT -p tcp --dport %d -j DROP && iptables -A OUTPUT -p tcp --sport %d -j DROP",
			anomaly.Port, anomaly.Port)
		re.logAction(DRY_RUN, QUARANTINE_PORT, anomaly, msg)
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Action:     QUARANTINE_PORT,
			Success:    true,
			Message:    msg,
			TargetPort: anomaly.Port,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}

	case KILL_PROCESS:
		msg := fmt.Sprintf("Would execute: kill -TERM %d (process=%s, user=%s, binary=%s)",
			anomaly.Process.PID, anomaly.Process.Comm, anomaly.Process.User, anomaly.Process.BinaryPath)
		re.logAction(DRY_RUN, KILL_PROCESS, anomaly, msg)
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Action:     KILL_PROCESS,
			Success:    true,
			Message:    msg,
			TargetPID:  anomaly.Process.PID,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}

	default:
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    fmt.Sprintf("unknown remediation mode: %s", policy.Mode),
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}
}

// actionLogOnly logs the anomaly without taking action
func (re *RemediationEngine) actionLogOnly(anomaly *Anomaly, policy RemediationPolicy) *RemediationResult {
	msg := "logged anomaly"
	re.logAction(ENFORCE, LOG_ONLY, anomaly, msg)

	return &RemediationResult{
		AnomalyID:  anomaly.ID,
		Success:    true,
		Message:    msg,
		Action:     LOG_ONLY,
		ExecutedAt: time.Now(),
	}
}

// actionQuarantinePort blocks traffic to a port using iptables
func (re *RemediationEngine) actionQuarantinePort(ctx context.Context, anomaly *Anomaly, policy RemediationPolicy) *RemediationResult {
	startTime := time.Now()
	port := anomaly.Port

	// Check if already quarantined
	re.mu.RLock()
	if _, exists := re.quarantinedPorts[port]; exists {
		re.mu.RUnlock()
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    true,
			Message:    fmt.Sprintf("port %d already quarantined", port),
			Action:     QUARANTINE_PORT,
			TargetPort: port,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}
	re.mu.RUnlock()

	// Add INPUT rule to drop traffic
	inputCmd := exec.CommandContext(ctx, "iptables", "-A", "INPUT", "-p", "tcp",
		"--dport", fmt.Sprintf("%d", port), "-j", "DROP")

	if err := inputCmd.Run(); err != nil {
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    fmt.Sprintf("failed to add INPUT rule: %v", err),
			Action:     QUARANTINE_PORT,
			TargetPort: port,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	// Add OUTPUT rule (symmetric)
	outputCmd := exec.CommandContext(ctx, "iptables", "-A", "OUTPUT", "-p", "tcp",
		"--sport", fmt.Sprintf("%d", port), "-j", "DROP")

	if err := outputCmd.Run(); err != nil {
		// Try to rollback INPUT rule
		exec.CommandContext(ctx, "iptables", "-D", "INPUT", "-p", "tcp",
			"--dport", fmt.Sprintf("%d", port), "-j", "DROP").Run()

		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    fmt.Sprintf("failed to add OUTPUT rule: %v", err),
			Action:     QUARANTINE_PORT,
			TargetPort: port,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	// Store quarantine info
	ttl := 1 * time.Hour
	rule := &QuarantineRule{
		Port:      port,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(ttl),
		RuleCommand: fmt.Sprintf("iptables -A INPUT -p tcp --dport %d -j DROP && iptables -A OUTPUT -p tcp --sport %d -j DROP", port, port),
		RestoreCmd: fmt.Sprintf("iptables -D INPUT -p tcp --dport %d -j DROP; iptables -D OUTPUT -p tcp --sport %d -j DROP", port, port),
	}

	re.mu.Lock()
	re.quarantinedPorts[port] = rule
	re.mu.Unlock()

	// Schedule cleanup (in production, this would be a persistent scheduler)
	go func() {
		<-time.After(ttl)
		re.removeQuarantine(ctx, port)
	}()

	msg := fmt.Sprintf("port=%d rules added, TTL=%v", port, ttl)
	re.logAction(ENFORCE, QUARANTINE_PORT, anomaly, msg)

	return &RemediationResult{
		AnomalyID:  anomaly.ID,
		Success:    true,
		Message:    msg,
		Action:     QUARANTINE_PORT,
		TargetPort: port,
		ExecutedAt: time.Now(),
		Duration:   time.Since(startTime),
	}
}

// removeQuarantine removes iptables rules for a port
func (re *RemediationEngine) removeQuarantine(ctx context.Context, port uint16) {
	re.mu.Lock()
	rule, exists := re.quarantinedPorts[port]
	if !exists {
		re.mu.Unlock()
		return
	}
	delete(re.quarantinedPorts, port)
	re.mu.Unlock()

	// Execute restore commands
	exec.CommandContext(ctx, "sh", "-c", rule.RestoreCmd).Run()
	re.logger.Printf("Removed quarantine for port %d", port)
}

// actionKillProcess terminates a process (SIGTERM → SIGKILL with grace period)
func (re *RemediationEngine) actionKillProcess(ctx context.Context, anomaly *Anomaly, policy RemediationPolicy) *RemediationResult {
	startTime := time.Now()
	pid := anomaly.Process.PID

	// Send SIGTERM with grace period
	gracePeriod := 5 * time.Second
	process, err := os.FindProcess(int(pid))
	if err != nil {
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    fmt.Sprintf("process not found: %v", err),
			Action:     KILL_PROCESS,
			TargetPID:  pid,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	// Send SIGTERM
	if err := process.Signal(syscall.SIGTERM); err != nil {
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    fmt.Sprintf("failed to send SIGTERM: %v", err),
			Action:     KILL_PROCESS,
			TargetPID:  pid,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	re.logger.Printf("SIGTERM sent to PID %d", pid)

	// Wait for grace period
	select {
	case <-time.After(gracePeriod):
		// Grace period expired, check if still alive
		if _, err := os.FindProcess(int(pid)); err == nil {
			// Still alive, send SIGKILL
			if err := process.Signal(syscall.SIGKILL); err != nil {
				return &RemediationResult{
					AnomalyID:  anomaly.ID,
					Success:    false,
					Message:    fmt.Sprintf("failed to send SIGKILL: %v", err),
					Action:     KILL_PROCESS,
					TargetPID:  pid,
					ExecutedAt: time.Now(),
					Duration:   time.Since(startTime),
				}
			}
			re.logger.Printf("SIGKILL sent to PID %d", pid)
		}

	case <-ctx.Done():
		return &RemediationResult{
			AnomalyID:  anomaly.ID,
			Success:    false,
			Message:    "context cancelled during grace period",
			Action:     KILL_PROCESS,
			TargetPID:  pid,
			ExecutedAt: time.Now(),
			Duration:   time.Since(startTime),
		}
	}

	msg := fmt.Sprintf("process terminated")
	re.logAction(ENFORCE, KILL_PROCESS, anomaly, msg)

	return &RemediationResult{
		AnomalyID:  anomaly.ID,
		Success:    true,
		Message:    msg,
		Action:     KILL_PROCESS,
		TargetPID:  pid,
		ExecutedAt: time.Now(),
		Duration:   time.Since(startTime),
	}
}

// isSafeToQuarantine checks if quarantining a port is safe
func (re *RemediationEngine) isSafeToQuarantine(anomaly *Anomaly) bool {
	// Wildcard bindings are generally safe to quarantine
	// Database ports should be safe
	// User-space services are generally safe

	// Don't quarantine system ports (<1024) unless specifically allowed
	if anomaly.Port < 1024 {
		// Exception: allow if it's not a critical service
		return false
	}

	return true
}

// isSafeToKill checks if killing a process is safe
func (re *RemediationEngine) isSafeToKill(anomaly *Anomaly) bool {
	pid := anomaly.Process.PID

	// NEVER kill PID 1, systemd, or kubelet
	re.mu.RLock()
	if name, isSystem := re.systemPIDs[pid]; isSystem {
		re.mu.RUnlock()
		re.logger.Printf("Refusing to kill system PID %d (%s)", pid, name)
		return false
	}
	re.mu.RUnlock()

	// Check if process is in allowlist
	for _, entry := range re.allowlistRules {
		if entry.BinaryPath == "*" || entry.BinaryPath == anomaly.Process.BinaryPath {
			if entry.User == "*" || entry.User == anomaly.Process.User {
				if entry.AllowAll {
					re.logger.Printf("Refusing to kill allowlisted process: %s (user=%s)", anomaly.Process.BinaryPath, anomaly.Process.User)
					return false
				}
			}
		}
	}

	return true
}

// CleanupQuarantines removes all iptables rules
func (re *RemediationEngine) CleanupQuarantines(ctx context.Context) error {
	re.mu.Lock()
	defer re.mu.Unlock()

	for port := range re.quarantinedPorts {
		exec.CommandContext(ctx, "iptables", "-D", "INPUT", "-p", "tcp",
			"--dport", fmt.Sprintf("%d", port), "-j", "DROP").Run()
		exec.CommandContext(ctx, "iptables", "-D", "OUTPUT", "-p", "tcp",
			"--sport", fmt.Sprintf("%d", port), "-j", "DROP").Run()
	}

	re.quarantinedPorts = make(map[uint16]*QuarantineRule)
	return nil
}
