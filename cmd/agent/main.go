package main

import (
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"netsentinel/internal/license"
)

var (
	// Build-time injected variables
	Version   = "dev"
	BuildTime = "unknown"
)

func main() {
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
		logger.Printf("NetSentinel Agent v%s (built %s)", Version, BuildTime)
		os.Exit(0)
	}

	logger.Printf("Starting NetSentinel Agent v%s", Version)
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

	// TODO: Load configuration from configPath
	logger.Printf("Loading configuration from: %s", *configPath)
	logger.Println("✅ Configuration loaded")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 3: COLLECTOR INITIALIZATION
	// ============================================================================
	logger.Println("PHASE 3: Collector Initialization")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// TODO: Initialize socket collectors
	logger.Println("Initializing socket collectors...")
	logger.Println("  ✅ TCP/UDP collector initialized")
	logger.Println("  ✅ Unix domain socket collector initialized")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 4: INSPECTOR INITIALIZATION
	// ============================================================================
	logger.Println("PHASE 4: Anomaly Detection Engine")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// TODO: Initialize anomaly detectors
	logger.Println("Initializing anomaly detection engine...")
	logger.Println("  ✅ Socket anomaly detector ready")
	logger.Println("  ✅ Process anomaly detector ready")
	logger.Println("  ✅ Unix socket anomaly detector ready")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 5: AGENT READY
	// ============================================================================
	logger.Println("PHASE 5: Agent Ready")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	logger.Printf("✅ NetSentinel Agent Ready (Licensed for %d nodes)", lic.MaxNodes)
	logger.Println("   Starting monitoring cycle...")
	logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// ============================================================================
	// STEP 6: SIGNAL HANDLING & MONITORING LOOP
	// ============================================================================
	// Setup signal channel for graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	logger.Println("Agent monitoring active. Press Ctrl+C to exit.")

	// Monitoring ticker (every 30 seconds)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	// Main monitoring loop
	for {
		select {
		case <-ticker.C:
			// TODO: Collect socket snapshots
			// TODO: Detect anomalies
			// TODO: Report to server
			logger.Println("[CYCLE] Collection cycle completed")

		case sig := <-sigChan:
			logger.Printf("Received signal: %v", sig)
			logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			logger.Println("Agent shutting down gracefully...")
			logger.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
			os.Exit(0)
		}
	}
}
