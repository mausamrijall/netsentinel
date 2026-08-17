package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"netsentinel/internal/collector"
	"netsentinel/internal/inspector"
	"netsentinel/internal/report"
)

const (
	Version = "2.0.2-beta"
	AppName = "netsentinel"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(0)
	}

	command := os.Args[1]

	switch command {
	case "scan":
		cmdScan()
	case "audit":
		cmdAudit()
	case "export":
		cmdExport()
	case "status":
		cmdStatus()
	case "version":
		fmt.Printf("%s version %s\n", AppName, Version)
	case "help":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	usage := `NetSentinel CLI - Security Monitoring Tool

Usage: netsentinel <command> [options]

Commands:
  scan       Scan for listening ports and unmapped services
    --ports           Show listening ports with service mapping
    --process         Map processes to ports
    --unmap           Show only unmapped ports
    --json            Output in JSON format

  audit      Generate security audit reports
    --pdf             Generate PDF audit report
    --json            Generate JSON report
    --csv             Generate CSV snapshot export
    --output FILE     Save report to file
    --host-id ID      Audit specific host (default: localhost)

  export     Export data in various formats
    --csv             Export as CSV
    --json            Export as JSON
    --format TYPE     Specify format (csv, json, pdf)
    --output FILE     Output file path
    --host-id ID      Export specific host

  status     Check agent and API server status
    --api             Check API server health
    --agent           Check agent status
    --json            Output in JSON format
    --verbose         Show detailed info

  version    Show version information

  help       Show this help message

Examples:
  netsentinel scan --ports
  netsentinel scan --ports --unmap
  netsentinel audit --pdf --output report.pdf
  netsentinel export --csv --output snapshot.csv
  netsentinel status --api --verbose

API Server: http://localhost:8080 (default)
Agent: /opt/netsentinel/agent or /var/log/netsentinel/agent.log
`
	fmt.Println(usage)
}

// ============================================================
// SCAN Command
// ============================================================

type PortInfo struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Service  string `json:"service"`
	Process  string `json:"process"`
	PID      int    `json:"pid,omitempty"`
	Mapped   bool   `json:"mapped"`
	Status   string `json:"status"`
}

func cmdScan() {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	showPorts := fs.Bool("ports", false, "Show listening ports")
	showProcess := fs.Bool("process", false, "Map processes to ports")
	showUnmapped := fs.Bool("unmap", false, "Show only unmapped ports")
	jsonOutput := fs.Bool("json", false, "Output in JSON format")

	fs.Parse(os.Args[2:])

	if !*showPorts && !*showProcess && !*showUnmapped {
		*showPorts = true // Default to showing ports
	}

	ports := scanListeningPorts()

	if *showUnmapped {
		ports = filterUnmapped(ports)
	}

	if *jsonOutput {
		data, _ := json.MarshalIndent(ports, "", "  ")
		fmt.Println(string(data))
	} else {
		displayPorts(ports)
	}
}

func scanListeningPorts() []PortInfo {
	var ports []PortInfo

	// Common ports and their services
	knownPorts := map[int]string{
		22:    "sshd",
		80:    "nginx",
		443:   "nginx",
		3000:  "nodejs",
		3306:  "mysql",
		5432:  "postgres",
		6379:  "redis",
		8080:  "netsentinel",
		8443:  "https",
		9200:  "elasticsearch",
		27017: "mongodb",
	}

	// Get listening ports from netstat/ss
	listeningPorts := getListeningPorts()

	// Report every listening port, not just well-known ones. Known ports get a
	// service name; unknown ones are marked with their numeric port.
	for port := range listeningPorts {
		serviceName := knownPorts[port]
		if serviceName == "" {
			serviceName = fmt.Sprintf("port-%d", port)
		}
		process := guessProcess(port, serviceName)
		ports = append(ports, PortInfo{
			Port:     port,
			Protocol: "tcp",
			Service:  serviceName,
			Process:  process,
			Mapped:   process != "???",
			Status:   "listening",
		})
	}

	sort.Slice(ports, func(i, j int) bool {
		return ports[i].Port < ports[j].Port
	})

	return ports
}

func getListeningPorts() map[int]bool {
	listeningPorts := make(map[int]bool)

	// Try ss first (faster)
	cmd := exec.Command("ss", "-tlnp")
	output, err := cmd.Output()
	if err == nil {
		parseSSOutput(string(output), listeningPorts)
		return listeningPorts
	}

	// Fallback to netstat
	cmd = exec.Command("netstat", "-tlnp")
	output, err = cmd.Output()
	if err == nil {
		parseNetstatOutput(string(output), listeningPorts)
		return listeningPorts
	}

	// Fallback: manually check common ports
	for port := 1; port <= 65535; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err == nil {
			ln.Close()
		} else if strings.Contains(err.Error(), "address already in use") {
			listeningPorts[port] = true
		}
	}

	return listeningPorts
}

func parseSSOutput(output string, ports map[int]bool) {
	lines := strings.Split(output, "\n")
	portRegex := regexp.MustCompile(`:(\d+)\s`)

	for _, line := range lines {
		if strings.Contains(line, "LISTEN") {
			matches := portRegex.FindStringSubmatch(line)
			if len(matches) > 1 {
				port, _ := strconv.Atoi(matches[1])
				ports[port] = true
			}
		}
	}
}

func parseNetstatOutput(output string, ports map[int]bool) {
	lines := strings.Split(output, "\n")
	portRegex := regexp.MustCompile(`:(\d+)\s`)

	for _, line := range lines {
		if strings.Contains(line, "LISTEN") {
			matches := portRegex.FindStringSubmatch(line)
			if len(matches) > 1 {
				port, _ := strconv.Atoi(matches[1])
				ports[port] = true
			}
		}
	}
}

func guessProcess(port int, serviceName string) string {
	cmd := exec.Command("lsof", "-i", fmt.Sprintf(":%d", port))
	output, err := cmd.Output()
	if err == nil {
		lines := strings.Split(string(output), "\n")
		if len(lines) > 1 {
			fields := strings.Fields(lines[1])
			if len(fields) > 0 {
				return fields[0]
			}
		}
	}

	// Return known process or ???
	if serviceName != "" {
		return serviceName
	}
	return "???"
}

func filterUnmapped(ports []PortInfo) []PortInfo {
	var unmapped []PortInfo
	for _, p := range ports {
		if !p.Mapped {
			unmapped = append(unmapped, p)
		}
	}
	return unmapped
}

func displayPorts(ports []PortInfo) {
	if len(ports) == 0 {
		fmt.Println("No listening ports found")
		return
	}

	fmt.Println("Mapping listening sockets to owning processes...")
	fmt.Println()

	unmappedCount := 0
	for _, p := range ports {
		status := "matched"
		if !p.Mapped {
			status = "UNMAPPED — no service record"
			unmappedCount++
		}

		fmt.Printf("  :%d    %-15s %s\n", p.Port, p.Process, status)

		if !p.Mapped {
			fmt.Printf("⚠ unmapped port detected: %d/%s (%s-like fingerprint)\n", p.Port, p.Protocol, guessServiceByPort(p.Port))
		}
	}

	fmt.Println()
	fmt.Printf("Summary: %d listening ports, %d unmapped\n", len(ports), unmappedCount)
}

func guessServiceByPort(port int) string {
	switch {
	case port == 5432:
		return "postgres"
	case port == 3306:
		return "mysql"
	case port == 6379:
		return "redis"
	case port == 27017:
		return "mongodb"
	case port == 9200:
		return "elasticsearch"
	case port >= 8000 && port <= 8999:
		return "custom-service"
	default:
		return "unknown-service"
	}
}

// ============================================================
// AUDIT Command
// ============================================================

func cmdAudit() {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	genPDF := fs.Bool("pdf", false, "Generate PDF report")
	genJSON := fs.Bool("json", false, "Generate JSON report")
	genCSV := fs.Bool("csv", false, "Generate CSV report")
	output := fs.String("output", "", "Output file path")
	hostID := fs.String("host-id", "localhost", "Host ID to audit")

	fs.Parse(os.Args[2:])

	if !*genPDF && !*genJSON && !*genCSV {
		*genPDF = true // Default to PDF
	}

	// Fetch audit data from API
	auditData := fetchAuditData(*hostID)

	if *genPDF {
		fail(generatePDFReport(auditData, *output))
	}
	if *genJSON {
		fail(generateJSONReport(auditData, *output))
	}
	if *genCSV {
		fail(generateCSVReport(auditData, *output))
	}
}

// fail reports a failed report write. Without it these errors were discarded
// and the CLI printed a success line for a file it never wrote.
func fail(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

type AuditData struct {
	HostID         string    `json:"host_id"`
	Hostname       string    `json:"hostname"`
	Timestamp      time.Time `json:"timestamp"`
	TotalSockets   int       `json:"total_sockets"`
	TotalProcesses int       `json:"total_processes"`
	AnomaliesCount int       `json:"anomalies_count"`
	RiskScore      float64   `json:"risk_score"`
}

func fetchAuditData(hostID string) AuditData {
	hostname := getHostname()

	// Collect live socket + process data instead of hardcoded placeholders.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	socketCollector := collector.NewSocketCollector()
	processCollector := collector.NewProcessCollector()

	tcpSockets, _ := socketCollector.CollectTCP(ctx)
	udpSockets, _ := socketCollector.CollectUDP(ctx)
	tcp6Sockets, _ := socketCollector.CollectTCP6(ctx)
	udp6Sockets, _ := socketCollector.CollectUDP6(ctx)
	allSockets := append(append(append(tcpSockets, udpSockets...), tcp6Sockets...), udp6Sockets...)

	procs, _, _ := processCollector.CollectAllProcesses(ctx)

	// Evaluate anomalies against the default allowlist and Nginx model.
	anomalies := evaluateLiveAnomalies(allSockets, procs)
	riskScore := 0.0
	for _, a := range anomalies {
		switch a.Severity {
		case "critical":
			riskScore += 3.0
		case "high":
			riskScore += 2.0
		case "medium":
			riskScore += 1.0
		case "low":
			riskScore += 0.5
		}
	}
	if riskScore > 10 {
		riskScore = 10
	}

	return AuditData{
		HostID:         hostID,
		Hostname:       hostname,
		Timestamp:      time.Now(),
		TotalSockets:   len(allSockets),
		TotalProcesses: len(procs),
		AnomaliesCount: len(anomalies),
		RiskScore:      riskScore,
	}
}

// evaluateLiveAnomalies runs the inspector evaluator against the live snapshot.
func evaluateLiveAnomalies(sockets []collector.SocketBinding, procs map[uint32]collector.ProcessInfo) []inspector.Anomaly {
	snap := &collector.SocketSnapshot{
		HostID:    getHostname(),
		Timestamp: time.Now().UnixNano(),
		Sockets:   sockets,
		Processes: procs,
	}

	inspectorSvc := inspector.NewNginxInspector(
		[]string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"},
		"/var/log/nginx/access.log",
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := inspectorSvc.LoadConfig(ctx); err != nil {
		return nil
	}

	evaluator := inspector.NewEvaluator(inspector.DefaultAllowlist())
	return evaluator.EvaluateSnapshot(snap, inspectorSvc.GetModel())
}

func generatePDFReport(data AuditData, output string) error {
	if output == "" {
		output = fmt.Sprintf("netsentinel-audit-%s-%d.pdf", data.HostID, time.Now().Unix())
	}

	r := &report.AuditReport{
		HostID:     data.HostID,
		Hostname:   data.Hostname,
		ReportDate: data.Timestamp,
		ExecSummary: fmt.Sprintf(
			"%d sockets and %d processes observed on %s, with %d anomalies outstanding.",
			data.TotalSockets, data.TotalProcesses, data.Hostname, data.AnomaliesCount),
		RiskScore:      data.RiskScore,
		TotalSockets:   data.TotalSockets,
		TotalProcesses: data.TotalProcesses,
		FindingsCount:  data.AnomaliesCount,
	}

	if err := r.GeneratePDF(output); err != nil {
		return fmt.Errorf("generate pdf: %w", err)
	}

	fmt.Printf("✓ PDF report saved: %s\n", output)
	return nil
}

func generateJSONReport(data AuditData, output string) error {
	if output == "" {
		output = fmt.Sprintf("netsentinel-audit-%s-%d.json", data.HostID, time.Now().Unix())
	}

	jsonData, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal json: %w", err)
	}

	if err := os.WriteFile(output, jsonData, 0644); err != nil {
		return fmt.Errorf("write json: %w", err)
	}

	fmt.Printf("✓ JSON report saved: %s\n", output)
	return nil
}

func generateCSVReport(data AuditData, output string) error {
	if output == "" {
		output = fmt.Sprintf("netsentinel-snapshot-%s-%d.csv", data.HostID, time.Now().Unix())
	}

	csv := fmt.Sprintf("Host,Timestamp,Sockets,Processes,Anomalies,RiskScore\n%s,%s,%d,%d,%d,%.1f\n",
		data.Hostname, data.Timestamp.Format("2006-01-02 15:04:05"), data.TotalSockets, data.TotalProcesses, data.AnomaliesCount, data.RiskScore)

	if err := os.WriteFile(output, []byte(csv), 0644); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}

	fmt.Printf("✓ CSV report saved: %s\n", output)
	return nil
}

// ============================================================
// EXPORT Command
// ============================================================

func cmdExport() {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	format := fs.String("format", "csv", "Export format: csv, json, pdf")
	output := fs.String("output", "", "Output file path")
	hostID := fs.String("host-id", "localhost", "Host to export")

	fs.Bool("csv", false, "Export as CSV")
	fs.Bool("json", false, "Export as JSON")

	fs.Parse(os.Args[2:])

	// Determine format
	if *format == "" {
		if fs.Lookup("csv") != nil {
			*format = "csv"
		} else if fs.Lookup("json") != nil {
			*format = "json"
		}
	}

	data := fetchAuditData(*hostID)

	switch *format {
	case "csv":
		fail(generateCSVReport(data, *output))
	case "json":
		fail(generateJSONReport(data, *output))
	case "pdf":
		fail(generatePDFReport(data, *output))
	default:
		fmt.Printf("Unknown format: %s\n", *format)
	}
}

// ============================================================
// STATUS Command
// ============================================================

func cmdStatus() {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	checkAPI := fs.Bool("api", false, "Check API server")
	checkAgent := fs.Bool("agent", false, "Check agent")
	jsonOutput := fs.Bool("json", false, "JSON output")
	verbose := fs.Bool("verbose", false, "Verbose output")

	fs.Parse(os.Args[2:])

	if !*checkAPI && !*checkAgent {
		*checkAPI = true
		*checkAgent = true
	}

	status := make(map[string]interface{})

	if *checkAPI {
		status["api"] = checkAPIServer(*verbose)
	}

	if *checkAgent {
		status["agent"] = checkAgentStatus(*verbose)
	}

	if *jsonOutput {
		data, _ := json.MarshalIndent(status, "", "  ")
		fmt.Println(string(data))
	} else {
		for key, val := range status {
			fmt.Printf("%s: %v\n", strings.ToUpper(key), val)
		}
	}
}

func checkAPIServer(verbose bool) string {
	cmd := exec.Command("curl", "-s", "http://localhost:8080/health")
	output, err := cmd.Output()

	if err == nil && strings.Contains(string(output), "healthy") {
		if verbose {
			return "✓ API Server running on http://localhost:8080"
		}
		return "running"
	}

	if verbose {
		return "✗ API Server not responding"
	}
	return "stopped"
}

func checkAgentStatus(verbose bool) string {
	cmd := exec.Command("systemctl", "is-active", "netsentinel")
	output, _ := cmd.Output()
	status := strings.TrimSpace(string(output))

	if status == "active" {
		if verbose {
			return "✓ Agent running (systemd service active)"
		}
		return "running"
	}

	if verbose {
		return "✗ Agent not running"
	}
	return "stopped"
}

// ============================================================
// Utility Functions
// ============================================================

func getHostname() string {
	cmd := exec.Command("hostname")
	output, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(output))
	}
	return "localhost"
}
