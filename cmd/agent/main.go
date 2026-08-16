package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"netsentinel/internal/collector"
	"netsentinel/internal/config"
	"netsentinel/internal/inspector"
	"netsentinel/internal/license"
	"netsentinel/internal/telemetry"
	"netsentinel/pkg/ebpf"
	"netsentinel/pkg/formal"
	"netsentinel/pkg/tpm"
)

var (
	// Build-time injected variables
	Version   = "dev"
	BuildTime = "unknown"
)

func main() {
	// Subcommand dispatch (export, audit, scan, status, version, help) runs
	// before flag parsing so the delivered binary can generate reports without
	// a server or database.
	if dispatchSubcommand() {
		return
	}

	// Flag definitions
	licensePath := flag.String("license", "/etc/netsentinel/license.json",
		"Path to license file for agent verification")
	configPath := flag.String("config", "/etc/netsentinel/agent.yaml",
		"Path to agent configuration file")
	verbose := flag.Bool("v", false, "Enable verbose logging")
	version := flag.Bool("version", false, "Show version information")
	flag.Parse()

	// Setup logging
	logger := log.New(os.Stdout, "[netsentinel-agent] ", log.LstdFlags)
	if !*verbose {
		log.SetFlags(log.LstdFlags)
	}

	// Display version if requested
	if *version {
		logger.Printf("NetSentinel Agent %s (built %s)", Version, BuildTime)
		os.Exit(0)
	}

	logger.Printf("Starting NetSentinel Agent %s", Version)
	logger.Printf("Build Time: %s", BuildTime)

	// ============================================================================
	// STEP 1: LICENSE VERIFICATION (CRITICAL - Before any monitoring)
	// ============================================================================
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logger.Println("PHASE 1: License Verification")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Verify license before initializing any collectors or monitors
	logger.Printf("Verifying license from: %s", *licensePath)

	lic, err := license.VerifyLicense(*licensePath)
	if err != nil {
		logger.Printf("FATAL: License verification failed: %v", err)
		logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		logger.Println("TERMINATING: Agent cannot start without valid license")
		logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
		os.Exit(1)
	}

	// License is valid - display information
	logger.Println("✅ License Verification PASSED")
	logger.Printf("   Company ID:  %s", lic.CompanyID)
	logger.Printf("   License Key: %s", lic.LicenseKey)
	logger.Printf("   Max Nodes:   %d", lic.MaxNodes)

	// Calculate days remaining
	daysRemaining := (lic.ExpiresAt - time.Now().Unix()) / 86400
	expiresAt := time.Unix(lic.ExpiresAt, 0).Format("2006-01-02 15:04:05 MST")
	logger.Printf("   Expires:     %s (%d days remaining)", expiresAt, daysRemaining)

	// Warn if license expiring soon
	if daysRemaining < 30 {
		logger.Printf("⚠️  WARNING: License expires in %d days - renewal recommended", daysRemaining)
	}

	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 2: CONFIGURATION LOADING
	// ============================================================================
	logger.Println("PHASE 2: Configuration Loading")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logger.Printf("Loading configuration from: %s", *configPath)
	cfg, err := config.Load(*configPath)
	if err != nil {
		logger.Printf("FATAL: Configuration error: %v", err)
		os.Exit(1)
	}
	logger.Printf("  ✅ interval:          %v", cfg.Agent.Interval)
	logger.Printf("  ✅ remediation mode:  %s", cfg.Remediation.Mode)
	logger.Printf("  ✅ log level:         %s", cfg.Logging.Level)
	logger.Printf("  ✅ dashboard port:    %d", cfg.Dashboard.Port)
	logger.Printf("  ✅ ebpf probes:       %s", cfg.EBPF().ProbesPath)
	logger.Printf("  ✅ tpm device:        %s", cfg.TPM.Device)
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 3: FORMAL INVARIANT CHECKS
	// ============================================================================
	logger.Println("PHASE 3: Formal Safety Verification")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	formalResults := formal.CheckAll()
	allHold := true
	for _, r := range formalResults {
		status := "✅"
		if !r.Holds {
			status = "❌"
			allHold = false
		}
		logger.Printf("  %s %s", status, r.String())
	}
	if !allHold {
		logger.Println("FATAL: Safety invariants violated — aborting startup")
		os.Exit(1)
	}
	logger.Println("✅ All safety invariants hold")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 4: TPM AUDIT LOGGER
	// ============================================================================
	logger.Println("PHASE 4: TPM Audit Logger")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	auditLog, err := tpm.NewAuditLogger(cfg.TPM.Device, cfg.TPM.AuditLog, cfg.TPM.SoftwareFallback)
	if err != nil {
		logger.Printf("FATAL: Audit logger init failed: %v", err)
		os.Exit(1)
	}
	defer auditLog.Close()
	_ = auditLog.LogEvent("agent_start", 1, "NetSentinel agent started", "startup",
		"control_plane", "local")
	logger.Println("✅ TPM audit logger ready (hardware or software fallback)")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 5: EBPF EVENT DETECTION
	// ============================================================================
	logger.Println("PHASE 5: eBPF Event Detection")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	allowlist := ebpf.NewAllowlist()
	allowlistPath := cfg.EBPF().AllowlistPath
	if err := allowlist.LoadFromFile(allowlistPath); err != nil {
		if os.IsNotExist(err) {
			logger.Printf("  ⚠️  No allowlist at %s — writing default", allowlistPath)
			if werr := writeDefaultAllowlist(allowlistPath); werr != nil {
				logger.Printf("  ⚠️  Could not write default allowlist: %v (all processes allowed)", werr)
			} else {
				_ = allowlist.LoadFromFile(allowlistPath)
			}
		} else {
			logger.Printf("  ⚠️  Allowlist load error: %v (all processes allowed)", err)
		}
	} else {
		logger.Printf("  ✅ Allowlist loaded from %s", allowlistPath)
	}
	ebpfConsumer, ebpfErr := ebpf.NewEventConsumerV2(cfg.EBPF().ProbesPath, cfg.EBPF().FallbackEnabled)
	var detector *ebpf.EventDetector
	if ebpfErr != nil {
		logger.Printf("  ⚠️  eBPF consumer unavailable: %v (kernel probes disabled)", ebpfErr)
	} else {
		logger.Printf("  ✅ eBPF consumer ready (mode: %s)", ebpfConsumer.GetModeString())
		detector = ebpf.NewEventDetector(ebpfConsumer, allowlist)
		if err := detector.Start(); err != nil {
			logger.Printf("  ⚠️  Detector start failed: %v", err)
			detector = nil
		}
		defer ebpfConsumer.Close()
	}
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 6: AGENT READY
	// ============================================================================
	logger.Println("PHASE 6: Agent Ready")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logger.Printf("✅ NetSentinel Agent Ready (Licensed for %d nodes)", lic.MaxNodes)
	logger.Println("   Starting monitoring cycle...")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 7: COLLECTOR + REPORTER SETUP
	// ============================================================================
	hostname, _ := os.Hostname()
	if cfg.Agent.Hostname != "" && cfg.Agent.Hostname != "auto" {
		hostname = cfg.Agent.Hostname
	}

	socketCollector := collector.NewSocketCollector()
	processCollector := collector.NewProcessCollector()
	deltaTracker := collector.NewDeltaTracker()

	// Inspector evaluator + remediation engine. The Nginx route model is loaded
	// best-effort; when no Nginx config exists the evaluator still runs its
	// allowlist and high-risk-port checks against an empty model.
	inspectorSvc := inspector.NewNginxInspector(
		[]string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"},
		"/var/log/nginx/access.log",
	)
	if err := inspectorSvc.LoadConfig(context.Background()); err != nil {
		logger.Printf("  ⚠️  Nginx config not available: %v (allowlist checks still active)", err)
	}
	evaluator := inspector.NewEvaluator(inspector.DefaultAllowlist())
	remediationEngine := inspector.NewRemediationEngine(inspector.DefaultAllowlist())

	executionMode := inspector.DRY_RUN
	if cfg.Agent.Mode == "active" {
		executionMode = inspector.ENFORCE
	}
	remediationEngine.SetExecutionMode(executionMode)
	logger.Printf("  ✅ mode:            %s", cfg.Agent.Mode)
	logger.Printf("  ✅ remediation:     %s (actions are %s)", cfg.Remediation.Mode, executionMode)

	var reporter *collector.Reporter
	if cfg.Telemetry.Enabled {
		agentClient := telemetry.NewAgentClient(cfg.Telemetry.ServerURL, cfg.Telemetry.APIKey, cfg.Telemetry.Timeout)
		reporter = collector.NewReporter(agentClient, cfg.Agent.Interval)
		logger.Printf("  ✅ Telemetry reporter → %s", cfg.Telemetry.ServerURL)
	} else {
		logger.Println("  ℹ️  Telemetry disabled (set telemetry.enabled: true in agent.yaml to send to server)")
	}

	// ============================================================================
	// STEP 7: SIGNAL HANDLING & MONITORING LOOP
	// ============================================================================
	// Setup signal channel for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	logger.Println("Agent monitoring active. Press Ctrl+C to exit.")

	// Monitoring ticker driven by config interval
	ticker := time.NewTicker(cfg.Agent.Interval)
	defer ticker.Stop()

	// Main monitoring loop
	var anomalies <-chan ebpf.Anomaly
	if detector != nil {
		anomalies = detector.AnomalyStream()
	}

	for {
		select {
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), cfg.Agent.Interval/2)

			tcpSockets, _ := socketCollector.CollectTCP(ctx)
			udpSockets, _ := socketCollector.CollectUDP(ctx)
			tcp6Sockets, _ := socketCollector.CollectTCP6(ctx)
			udp6Sockets, _ := socketCollector.CollectUDP6(ctx)
			allSockets := append(append(append(tcpSockets, udpSockets...), tcp6Sockets...), udp6Sockets...)

			procs, _, _ := processCollector.CollectAllProcesses(ctx)
			procMap := make(map[uint32]collector.ProcessInfo, len(procs))
			for i := range procs {
				procMap[procs[i].PID] = procs[i]
			}

			snap := &collector.SocketSnapshot{
				HostID:    hostname,
				Timestamp: time.Now().UnixNano(),
				Sockets:   allSockets,
				Processes: procMap,
			}
			deltaTracker.TrackSnapshot(snap)
			snap.Hash = deltaTracker.GetLastHash()

			logger.Printf("[CYCLE] sockets=%d processes=%d hash=%s", len(allSockets), len(procMap), snap.Hash[:12])

			// Inspector evaluation: detect anomalies against the Nginx model and
			// allowlist, then (in active mode) execute remediation actions.
			anomalies := evaluator.EvaluateSnapshot(snap, inspectorSvc.GetModel())
			if len(anomalies) > 0 {
				for i := range anomalies {
					a := &anomalies[i]
					logger.Printf("[ANOMALY] %s severity=%s port=%d process=%q evidence=%q",
						a.Type, a.Severity, a.Port, a.Process.Comm, a.Socket.State)
					result := remediationEngine.ExecuteAction(ctx, a)
					if result != nil && !result.Success {
						logger.Printf("[REMEDIATE] failed action=%s message=%q", result.Action, result.Message)
					}
				}
			}

			if reporter != nil {
				if err := reporter.ReportSnapshot(ctx, lic.CompanyID, snap); err != nil {
					logger.Printf("[CYCLE] telemetry error: %v", err)
				}
			}
			cancel()

		case a, ok := <-anomalies:
			if !ok {
				anomalies = nil
				continue
			}
			logger.Printf("[ALERT] %s severity=%d pid=%d evidence=%q", a.Type, a.Severity, a.PID, a.Evidence)
			_ = auditLog.LogEvent(a.Type, a.Severity, a.Evidence, "ebpf-detection",
				"pid", a.PID)

		case sig := <-sigChan:
			logger.Printf("Received signal: %v", sig)
			logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			logger.Println("Agent shutting down gracefully...")
			if detector != nil {
				detector.Stop()
			}
			logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			os.Exit(0)
		}
	}
}

// writeDefaultAllowlist seeds a JSON allowlist with common system processes
// so the detector has a working baseline on first install.
func writeDefaultAllowlist(path string) error {
	entries := []map[string]interface{}{
		{"name": "systemd", "paths": []string{"/usr/lib/systemd/systemd"}, "ports_allowed": []int{}, "severity": 9, "verified": true},
		{"name": "sshd", "paths": []string{"/usr/sbin/sshd"}, "ports_allowed": []int{22}, "severity": 8, "verified": true},
		{"name": "nginx", "paths": []string{"/usr/sbin/nginx"}, "ports_allowed": []int{80, 443}, "severity": 7, "verified": true},
		{"name": "netsentinel-agent", "paths": []string{"/usr/local/bin/netsentinel-agent"}, "ports_allowed": []int{}, "severity": 1, "verified": true},
		{"name": "node", "paths": []string{"/usr/bin/node"}, "ports_allowed": []int{3000}, "severity": 5, "verified": true},
		{"name": "postgres", "paths": []string{"/usr/lib/postgresql/bin/postgres"}, "ports_allowed": []int{5432}, "severity": 6, "verified": true},
	}

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
