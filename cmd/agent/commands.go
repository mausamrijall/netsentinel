package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	"netsentinel/internal/collector"
	"netsentinel/internal/inspector"
	"netsentinel/internal/report"
)

const commandsUsage = `NetSentinel Agent - Monitoring & Reporting

Usage: netsentinel-agent <command> [options]

Commands:
  export     Export audit report (pdf, json, csv)
    --format pdf|json|csv   Export format (default: pdf)
    --output FILE           Output file path (default: auto-generated)
    --host-id ID            Host identifier (default: hostname)

  audit      Generate security audit report (alias for export)
    --pdf                   Generate PDF audit report
    --json                  Generate JSON report
    --csv                   Generate CSV report
    --output FILE           Output file path

  scan       Scan for listening ports and anomalies
    --json                  Output in JSON format

  status     Show agent status
    --json                  Output in JSON format

  version    Show version information
  help       Show this help message

Examples:
  netsentinel-agent export --format pdf --output report.pdf
  netsentinel-agent audit --pdf --output audit.pdf
  netsentinel-agent export --format json --output snapshot.json
  netsentinel-agent export --format csv --output data.csv
  netsentinel-agent scan
  netsentinel-agent status

Report generation uses live collection: sockets, processes, and the Nginx
route model are gathered at export time, so no server or database is needed.
`

// dispatchSubcommand returns true if os.Args[1] was handled as a subcommand.
func dispatchSubcommand() bool {
	if len(os.Args) < 2 {
		return false
	}
	switch os.Args[1] {
	case "export", "audit", "scan", "status", "version", "help":
		runSubcommand(os.Args[1], os.Args[2:])
		return true
	default:
		return false
	}
}

func runSubcommand(name string, args []string) {
	switch name {
	case "export":
		cmdExport(args)
	case "audit":
		cmdAudit(args)
	case "scan":
		cmdScan(args)
	case "status":
		cmdStatus(args)
	case "version":
		fmt.Printf("NetSentinel Agent %s (built %s)\n", Version, BuildTime)
	case "help":
		fmt.Print(commandsUsage)
	}
}

func cmdExport(args []string) {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	format := fs.String("format", "pdf", "Export format: pdf, json, csv")
	output := fs.String("output", "", "Output file path")
	hostID := fs.String("host-id", "", "Host identifier (default: hostname)")
	fs.Parse(args)

	switch *format {
	case "pdf", "json", "csv":
	default:
		fmt.Fprintf(os.Stderr, "error: unknown format %q (must be pdf, json, or csv)\n", *format)
		os.Exit(1)
	}

	reportData, live := collectLiveReport(*hostID)
	timestamp := time.Now().Format("20060102-150405")
	if *output == "" {
		*output = fmt.Sprintf("netsentinel-report-%s-%s.%s", reportData.HostID, timestamp, *format)
	}

	switch *format {
	case "pdf":
		failExport(reportData.GeneratePDF(*output))
	case "json":
		data, err := reportData.GenerateJSON()
		if err != nil {
			failExport(err)
		}
		failExport(os.WriteFile(*output, data, 0644))
	case "csv":
		failExport(reportData.GenerateCSV(*output))
	}

	fmt.Printf("✓ %s report saved: %s (%d sockets, %d processes, %d findings)\n",
		strings.ToUpper(*format), *output, live.TotalSockets, live.TotalProcesses, reportData.FindingsCount)
}

func cmdAudit(args []string) {
	fs := flag.NewFlagSet("audit", flag.ExitOnError)
	genPDF := fs.Bool("pdf", false, "Generate PDF report")
	genJSON := fs.Bool("json", false, "Generate JSON report")
	genCSV := fs.Bool("csv", false, "Generate CSV report")
	output := fs.String("output", "", "Output file path")
	hostID := fs.String("host-id", "", "Host identifier (default: hostname)")
	fs.Parse(args)

	if !*genPDF && !*genJSON && !*genCSV {
		*genPDF = true
	}

	reportData, live := collectLiveReport(*hostID)
	timestamp := time.Now().Format("20060102-150405")

	if *genPDF {
		path := *output
		if path == "" {
			path = fmt.Sprintf("netsentinel-audit-%s-%s.pdf", reportData.HostID, timestamp)
		}
		failExport(reportData.GeneratePDF(path))
		fmt.Printf("✓ PDF audit report saved: %s\n", path)
	}
	if *genJSON {
		path := *output
		if path == "" {
			path = fmt.Sprintf("netsentinel-audit-%s-%s.json", reportData.HostID, timestamp)
		}
		data, err := reportData.GenerateJSON()
		if err != nil {
			failExport(err)
		}
		failExport(os.WriteFile(path, data, 0644))
		fmt.Printf("✓ JSON audit report saved: %s\n", path)
	}
	if *genCSV {
		path := *output
		if path == "" {
			path = fmt.Sprintf("netsentinel-audit-%s-%s.csv", reportData.HostID, timestamp)
		}
		failExport(reportData.GenerateCSV(path))
		fmt.Printf("✓ CSV audit report saved: %s\n", path)
	}
	fmt.Printf("  (%d sockets, %d processes, %d findings)\n", live.TotalSockets, live.TotalProcesses, reportData.FindingsCount)
}

func cmdScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	jsonOutput := fs.Bool("json", false, "Output in JSON format")
	fs.Parse(args)

	snapshot := collectLiveSnapshot()
	anomalies := evaluateSnapshot(snapshot)

	type socketRow struct {
		Protocol    string `json:"protocol"`
		Address     string `json:"address"`
		Port        uint16 `json:"port"`
		State       string `json:"state"`
		ProcessName string `json:"process_name"`
		PID         uint32 `json:"pid,omitempty"`
		Anomaly     string `json:"anomaly,omitempty"`
	}

	anomalyByPort := make(map[uint16]string)
	for _, a := range anomalies {
		anomalyByPort[a.Port] = string(a.Type)
	}

	rows := make([]socketRow, 0, len(snapshot.Sockets))
	for _, s := range snapshot.Sockets {
		row := socketRow{
			Protocol: s.Protocol,
			Address:  s.LocalAddr,
			Port:     s.LocalPort,
			State:    s.State,
		}
		if proc, ok := snapshot.Processes[s.UID]; ok {
			row.ProcessName = proc.Comm
			row.PID = proc.PID
		}
		if a, ok := anomalyByPort[s.LocalPort]; ok {
			row.Anomaly = a
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Port != rows[j].Port {
			return rows[i].Port < rows[j].Port
		}
		return rows[i].Protocol < rows[j].Protocol
	})

	if *jsonOutput {
		out := map[string]interface{}{
			"host_id":   snapshot.HostID,
			"timestamp": time.Now().Format(time.RFC3339),
			"sockets":   rows,
			"processes": len(snapshot.Processes),
			"anomalies": len(anomalies),
			"scan_time": snapshot.Timestamp,
		}
		data, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			failExport(err)
		}
		fmt.Println(string(data))
		return
	}

	fmt.Printf("Scanning %s at %s...\n", snapshot.HostID, time.Now().Format(time.RFC3339))
	fmt.Println()
	if len(rows) == 0 {
		fmt.Println("No listening sockets found")
		return
	}
	fmt.Printf("%-5s %-8s %-20s %-6s %-20s %-8s %s\n", "PORT", "PROTO", "ADDRESS", "STATE", "PROCESS", "PID", "ANOMALY")
	fmt.Println(strings.Repeat("-", 90))
	for _, r := range rows {
		fmt.Printf("%-5d %-8s %-20s %-6s %-20s %-8d %s\n",
			r.Port, r.Protocol, r.Address, r.State, r.ProcessName, r.PID, r.Anomaly)
	}
	fmt.Println()
	fmt.Printf("Summary: %d listening sockets, %d processes, %d anomalies\n",
		len(rows), len(snapshot.Processes), len(anomalies))
}

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	jsonOutput := fs.Bool("json", false, "Output in JSON format")
	fs.Parse(args)

	hostname, _ := os.Hostname()
	status := map[string]interface{}{
		"agent":    "running",
		"hostname": hostname,
		"version":  Version,
	}

	if out, err := exec.Command("systemctl", "is-active", "netsentinel").Output(); err == nil {
		status["service"] = strings.TrimSpace(string(out))
	} else {
		status["service"] = "not-installed"
	}

	if *jsonOutput {
		data, err := json.MarshalIndent(status, "", "  ")
		if err != nil {
			failExport(err)
		}
		fmt.Println(string(data))
		return
	}
	for k, v := range status {
		fmt.Printf("%s: %v\n", strings.ToUpper(k), v)
	}
}

func failExport(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func collectLiveSnapshot() *collector.SocketSnapshot {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	hostname, _ := os.Hostname()

	socketCollector := collector.NewSocketCollector()
	processCollector := collector.NewProcessCollector()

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

	return &collector.SocketSnapshot{
		HostID:    hostname,
		Timestamp: time.Now().UnixNano(),
		Sockets:   allSockets,
		Processes: procMap,
	}
}

// evaluateSnapshot runs the inspector evaluator against the live snapshot
// using the default allowlist and the Nginx model if present.
func evaluateSnapshot(snapshot *collector.SocketSnapshot) []inspector.Anomaly {
	allowlist := inspector.DefaultAllowlist()

	var model *inspector.NginxModel
	inspectorSvc := inspector.NewNginxInspector(
		[]string{"/etc/nginx/sites-enabled", "/etc/nginx/conf.d"},
		"/var/log/nginx/access.log",
	)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := inspectorSvc.LoadConfig(ctx); err == nil {
		model = inspectorSvc.GetModel()
	} else {
		// No Nginx config: use an empty model so high-risk/wildcard checks
		// still run while no ports are treated as declared.
		model = &inspector.NginxModel{ListenPorts: make(map[uint16]bool)}
	}

	evaluator := inspector.NewEvaluator(allowlist)
	return evaluator.EvaluateSnapshot(snapshot, model)
}

// collectLiveReport gathers live data and builds a report object.
func collectLiveReport(hostID string) (*report.AuditReport, report.LiveSnapshotSource) {
	snapshot := collectLiveSnapshot()
	if hostID == "" {
		hostID = snapshot.HostID
	}

	anomalies := evaluateSnapshot(snapshot)

	findings := make([]report.LiveFinding, 0, len(anomalies))
	for _, a := range anomalies {
		findings = append(findings, report.LiveFinding{
			Title:         formatAnomalyTitle(a),
			Severity:      a.Severity,
			Description:   formatAnomalyDescription(a),
			Remediation:   getRemediationForType(a.Type),
			AffectedPorts: []int{int(a.Port)},
			ProcessName:   a.Process.Comm,
			Evidence: fmt.Sprintf("%s:%d %s pid=%d user=%s",
				a.Socket.LocalAddr, a.Port, a.Socket.State, a.Process.PID, a.Process.User),
			FirstDetected: a.FirstSeen,
			LastDetected:  a.LastSeen,
		})
	}

	src := report.LiveSnapshotSource{
		HostID:         hostID,
		Hostname:       snapshot.HostID,
		TotalSockets:   len(snapshot.Sockets),
		TotalProcesses: len(snapshot.Processes),
		Findings:       findings,
	}

	return report.NewLiveAuditReport(src), src
}

func formatAnomalyTitle(a inspector.Anomaly) string {
	switch a.Type {
	case inspector.AnomalyUnmappedPort:
		return fmt.Sprintf("Shadow Endpoint on Port %d", a.Port)
	case inspector.AnomalyWildcardBinding:
		return fmt.Sprintf("Wildcard Binding on Port %d", a.Port)
	case inspector.AnomalyHighRiskPort:
		return fmt.Sprintf("High-Risk Service Port %d", a.Port)
	case inspector.AnomalyUnknownProcess:
		return fmt.Sprintf("Unauthorized Process %s", a.Process.Comm)
	case inspector.AnomalyPrivilegeEsc:
		return fmt.Sprintf("Privilege Escalation - %s", a.Process.Comm)
	default:
		return fmt.Sprintf("Anomaly: %s on port %d", a.Type, a.Port)
	}
}

func formatAnomalyDescription(a inspector.Anomaly) string {
	switch a.Type {
	case inspector.AnomalyUnmappedPort:
		return fmt.Sprintf("Process %s is listening on port %d which is not declared in the web server configuration.",
			a.Process.Comm, a.Port)
	case inspector.AnomalyWildcardBinding:
		return fmt.Sprintf("Process %s is bound to %s:%d, accepting connections from any interface.",
			a.Process.Comm, a.Socket.LocalAddr, a.Port)
	case inspector.AnomalyHighRiskPort:
		return fmt.Sprintf("Port %d is a known high-risk service port (e.g., database, cache, message queue) and should be restricted.",
			a.Port)
	case inspector.AnomalyUnknownProcess:
		return fmt.Sprintf("Process %s is not recognized in the approved allowlist and should be investigated.",
			a.Process.Comm)
	case inspector.AnomalyPrivilegeEsc:
		return fmt.Sprintf("Process %s is running with elevated privileges.", a.Process.Comm)
	default:
		return fmt.Sprintf("Anomaly detected: %s on port %d from process %s",
			a.Type, a.Port, a.Process.Comm)
	}
}

func getRemediationForType(aType inspector.AnomalyType) string {
	switch aType {
	case inspector.AnomalyUnmappedPort:
		return "Either add the port to the web server configuration or stop the unauthorized process."
	case inspector.AnomalyWildcardBinding:
		return "Restrict the binding to specific interfaces (127.0.0.1 or internal network) instead of 0.0.0.0."
	case inspector.AnomalyHighRiskPort:
		return "Restrict access to high-risk ports using firewall rules and network segmentation."
	case inspector.AnomalyUnknownProcess:
		return "Investigate the process purpose and either approve it in the allowlist or remove it."
	case inspector.AnomalyPrivilegeEsc:
		return "Run the process with minimal required privileges or investigate if elevation is necessary."
	default:
		return "Investigate and remediate the detected anomaly."
	}
}
