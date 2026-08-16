package report

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/phpdave11/gofpdf"
	"gorm.io/gorm"

	"netsentinel/internal/db"
)

// Finding represents a single audit finding
type Finding struct {
	ID            string    `json:"id"`
	Title         string    `json:"title"`
	Severity      string    `json:"severity"`
	Description   string    `json:"description"`
	Remediation   string    `json:"remediation"`
	AffectedPorts []int     `json:"affected_ports"`
	ProcessName   string    `json:"process_name"`
	Evidence      string    `json:"evidence"`
	FirstDetected time.Time `json:"first_detected"`
	LastDetected  time.Time `json:"last_detected"`
}

// AuditReport represents a security audit report
type AuditReport struct {
	HostID           string          `json:"host_id"`
	Hostname         string          `json:"hostname"`
	ReportDate       time.Time       `json:"report_date"`
	ExecSummary      string          `json:"exec_summary"`
	Findings         []Finding       `json:"findings"`
	Recommendations  []string        `json:"recommendations"`
	ComplianceStatus map[string]bool `json:"compliance_status"`
	RiskScore        float64         `json:"risk_score"`
	TotalSockets     int             `json:"total_sockets"`
	TotalProcesses   int             `json:"total_processes"`
	ScanPeriod       string          `json:"scan_period"`
	FindingsCount    int             `json:"findings_count"`
}

// severityWeight maps severity to risk points
var severityWeight = map[string]float64{
	"critical": 3.0,
	"high":     2.0,
	"medium":   1.0,
	"low":      0.5,
}

// NewAuditReport creates an audit report from database records
func NewAuditReport(dbConn *gorm.DB, hostID string) (*AuditReport, error) {
	// Fetch agent node
	var agent db.AgentNode
	if err := dbConn.Where("agent_id = ?", hostID).First(&agent).Error; err != nil {
		return nil, fmt.Errorf("host not found: %w", err)
	}

	// Fetch anomalies from last 30 days
	var anomalies []db.AnomalyRecord
	thirtyDaysAgo := time.Now().AddDate(0, 0, -30)
	if err := dbConn.Where("agent_node_id = ? AND created_at >= ?", agent.ID, thirtyDaysAgo).
		Find(&anomalies).Error; err != nil {
		return nil, fmt.Errorf("failed to fetch anomalies: %w", err)
	}

	// Fetch latest snapshot
	var latestSnapshot db.SnapshotRecord
	dbConn.Where("agent_node_id = ?", agent.ID).
		Order("created_at DESC").
		First(&latestSnapshot)

	// Convert anomalies to findings
	findings := make([]Finding, 0, len(anomalies))
	for _, anomaly := range anomalies {
		finding := Finding{
			ID:            fmt.Sprintf("F-%d", anomaly.ID),
			Title:         formatAnomalyTitle(anomaly.AnomalyType, anomaly.Port, anomaly.ProcessName),
			Severity:      anomaly.Severity,
			Description:   formatAnomalyDescription(anomaly),
			Remediation:   getRemediationForType(anomaly.AnomalyType),
			AffectedPorts: []int{anomaly.Port},
			ProcessName:   anomaly.ProcessName,
			FirstDetected: anomaly.FirstSeen,
			LastDetected:  anomaly.LastSeen,
			Evidence: fmt.Sprintf("First detected: %s, Last detected: %s, Occurrences: %d",
				anomaly.FirstSeen.Format("2006-01-02 15:04:05"),
				anomaly.LastSeen.Format("2006-01-02 15:04:05"),
				anomaly.OccurrenceCount),
		}
		findings = append(findings, finding)
	}

	// Calculate risk score
	riskScore := 0.0
	for _, anomaly := range anomalies {
		if weight, ok := severityWeight[anomaly.Severity]; ok {
			riskScore += weight
		}
	}
	riskScore = min(10.0, riskScore)

	// Generate findings count by severity
	criticalCount := len([]*db.AnomalyRecord{})
	highCount := 0
	for _, a := range anomalies {
		switch a.Severity {
		case "critical":
			criticalCount++
		case "high":
			highCount++
		}
	}

	// Executive summary
	execSummary := fmt.Sprintf(
		"Security assessment of %s conducted on %s identified %d security findings requiring attention. "+
			"Overall risk score: %.1f/10.0. The system has %d listening socket(s) and %d process(es) under monitoring. "+
			"Immediate action required for %d critical finding(s).",
		agent.Hostname,
		time.Now().Format("2006-01-02"),
		len(findings),
		riskScore,
		latestSnapshot.SocketsCount,
		latestSnapshot.ProcessesCount,
		criticalCount,
	)

	// Recommendations
	recommendations := generateRecommendations(anomalies)

	// Compliance status
	complianceStatus := map[string]bool{
		"CIS":  riskScore < 3.0,
		"NIST": riskScore < 5.0,
		"PCI":  criticalCount == 0,
	}

	report := &AuditReport{
		HostID:           hostID,
		Hostname:         agent.Hostname,
		ReportDate:       time.Now(),
		ExecSummary:      execSummary,
		Findings:         findings,
		Recommendations:  recommendations,
		ComplianceStatus: complianceStatus,
		RiskScore:        riskScore,
		TotalSockets:     latestSnapshot.SocketsCount,
		TotalProcesses:   latestSnapshot.ProcessesCount,
		ScanPeriod:       "30 days",
		FindingsCount:    len(findings),
	}

	return report, nil
}

// GeneratePDF creates a formatted PDF audit report
func (r *AuditReport) GeneratePDF(filename string) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Arial", "B", 20)
	pdf.CellFormat(0, 15, "NetSentinel Security Audit Report", "0", 1, "C", false, 0, "")

	pdf.SetFont("Arial", "", 10)
	pdf.SetTextColor(100, 100, 100)
	pdf.CellFormat(0, 5, fmt.Sprintf("Host: %s", r.Hostname), "0", 1, "", false, 0, "")
	pdf.CellFormat(0, 5, fmt.Sprintf("Report Date: %s", r.ReportDate.Format("2006-01-02 15:04 MST")), "0", 1, "", false, 0, "")
	pdf.CellFormat(0, 5, fmt.Sprintf("Risk Score: %.1f/10.0", r.RiskScore), "0", 1, "", false, 0, "")
	pdf.SetTextColor(0, 0, 0)
	pdf.Ln(5)

	// Executive Summary
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(0, 10, "Executive Summary", "0", 1, "", false, 0, "")
	pdf.SetFont("Arial", "", 10)
	pdf.MultiCell(0, 5, r.ExecSummary, "0", "J", false)
	pdf.Ln(5)

	// Key Metrics
	pdf.SetFont("Arial", "B", 12)
	pdf.CellFormat(0, 8, "Key Metrics", "0", 1, "", false, 0, "")
	pdf.SetFont("Arial", "", 10)

	pdf.SetFillColor(220, 220, 220)
	pdf.CellFormat(50, 6, "Total Sockets", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 6, fmt.Sprintf("%d", r.TotalSockets), "1", 1, "L", true, 0, "")

	pdf.CellFormat(50, 6, "Total Processes", "1", 0, "L", false, 0, "")
	pdf.CellFormat(50, 6, fmt.Sprintf("%d", r.TotalProcesses), "1", 1, "L", false, 0, "")

	pdf.CellFormat(50, 6, "Findings", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 6, fmt.Sprintf("%d", r.FindingsCount), "1", 1, "L", true, 0, "")

	pdf.CellFormat(50, 6, "Scan Period", "1", 0, "L", false, 0, "")
	pdf.CellFormat(50, 6, r.ScanPeriod, "1", 1, "L", false, 0, "")

	pdf.Ln(5)

	// Findings
	if len(r.Findings) > 0 {
		pdf.SetFont("Arial", "B", 14)
		pdf.CellFormat(0, 10, fmt.Sprintf("Findings (%d)", len(r.Findings)), "0", 1, "", false, 0, "")

		for _, finding := range r.Findings {
			pdf.SetFont("Arial", "B", 11)
			pdf.SetTextColor(0, 0, 0)

			// Severity color coding
			switch finding.Severity {
			case "critical":
				pdf.SetTextColor(244, 67, 54) // Red
			case "high":
				pdf.SetTextColor(255, 152, 0) // Orange
			case "medium":
				pdf.SetTextColor(255, 193, 7) // Yellow
			case "low":
				pdf.SetTextColor(76, 175, 80) // Green
			}

			pdf.CellFormat(0, 7, fmt.Sprintf("%s [%s]", finding.Title, finding.Severity), "0", 1, "", false, 0, "")
			pdf.SetTextColor(0, 0, 0)

			pdf.SetFont("Arial", "", 9)
			pdf.MultiCell(0, 4, fmt.Sprintf("Description: %s", finding.Description), "0", "J", false)
			pdf.MultiCell(0, 4, fmt.Sprintf("Remediation: %s", finding.Remediation), "0", "J", false)
			pdf.MultiCell(0, 4, fmt.Sprintf("Evidence: %s", finding.Evidence), "0", "J", false)
			pdf.Ln(3)
		}
	}

	// Recommendations
	if len(r.Recommendations) > 0 {
		pdf.SetFont("Arial", "B", 14)
		pdf.CellFormat(0, 10, "Recommendations", "0", 1, "", false, 0, "")
		pdf.SetFont("Arial", "", 10)

		for i, rec := range r.Recommendations {
			pdf.MultiCell(0, 5, fmt.Sprintf("%d. %s", i+1, rec), "0", "J", false)
		}
		pdf.Ln(5)
	}

	// Compliance Status
	pdf.SetFont("Arial", "B", 14)
	pdf.CellFormat(0, 10, "Compliance Status", "0", 1, "", false, 0, "")
	pdf.SetFont("Arial", "", 10)

	for framework, compliant := range r.ComplianceStatus {
		status := "Non-Compliant"
		color := "Red"
		if compliant {
			status = "Compliant"
			color = "Green"
		}

		pdf.CellFormat(50, 6, framework, "1", 0, "L", false, 0, "")

		if color == "Red" {
			pdf.SetTextColor(244, 67, 54)
		} else {
			pdf.SetTextColor(76, 175, 80)
		}
		pdf.CellFormat(50, 6, status, "1", 1, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
	}

	// Footer
	pdf.SetY(-15)
	pdf.SetFont("Arial", "I", 8)
	pdf.CellFormat(0, 10, fmt.Sprintf("Page %d | Confidential - This report contains sensitive security information", pdf.PageNo()), "0", 0, "C", false, 0, "")

	return pdf.OutputFileAndClose(filename)
}

// GenerateJSON creates a machine-readable JSON report
func (r *AuditReport) GenerateJSON() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// GenerateCSV writes a flat per-finding CSV with a leading summary row.
func (r *AuditReport) GenerateCSV(filename string) error {
	var b strings.Builder

	b.WriteString("section,key,value\n")
	b.WriteString(fmt.Sprintf("summary,hostname,%s\n", r.Hostname))
	b.WriteString(fmt.Sprintf("summary,host_id,%s\n", r.HostID))
	b.WriteString(fmt.Sprintf("summary,report_date,%s\n", r.ReportDate.Format(time.RFC3339)))
	b.WriteString(fmt.Sprintf("summary,risk_score,%.1f\n", r.RiskScore))
	b.WriteString(fmt.Sprintf("summary,total_sockets,%d\n", r.TotalSockets))
	b.WriteString(fmt.Sprintf("summary,total_processes,%d\n", r.TotalProcesses))
	b.WriteString(fmt.Sprintf("summary,findings_count,%d\n", r.FindingsCount))
	b.WriteString(fmt.Sprintf("summary,scan_period,%s\n", r.ScanPeriod))
	b.WriteString("section,key,value\n")
	b.WriteString("exec_summary,text," + csvQuote(r.ExecSummary) + "\n")

	b.WriteString("section,key,value\n")
	b.WriteString("finding,id,title,severity,description,remediation,process_name,evidence\n")
	for _, f := range r.Findings {
		ports := make([]string, 0, len(f.AffectedPorts))
		for _, p := range f.AffectedPorts {
			ports = append(ports, fmt.Sprintf("%d", p))
		}
		b.WriteString(fmt.Sprintf("finding,%s,%s,%s,%s,%s,%s,%s\n",
			csvQuote(f.ID), csvQuote(f.Title), csvQuote(f.Severity),
			csvQuote(f.Description), csvQuote(f.Remediation),
			csvQuote(f.ProcessName), csvQuote(strings.Join(ports, " "))))
	}

	b.WriteString("section,key,value\n")
	b.WriteString("recommendation,index,text\n")
	for i, rec := range r.Recommendations {
		b.WriteString(fmt.Sprintf("recommendation,%d,%s\n", i+1, csvQuote(rec)))
	}

	b.WriteString("section,key,value\n")
	b.WriteString("compliance,framework,status\n")
	for framework, compliant := range r.ComplianceStatus {
		b.WriteString(fmt.Sprintf("compliance,%s,%t\n", csvQuote(framework), compliant))
	}

	if err := os.WriteFile(filename, []byte(b.String()), 0644); err != nil {
		return fmt.Errorf("write csv: %w", err)
	}
	return nil
}

func csvQuote(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

// LiveSnapshotSource is the minimal input NewLiveAuditReport needs so the
// report generator does not depend on the collector package.
type LiveSnapshotSource struct {
	HostID         string
	Hostname       string
	TotalSockets   int
	TotalProcesses int
	Findings       []LiveFinding
}

// LiveFinding is a report finding produced from a live snapshot anomaly.
type LiveFinding struct {
	Title         string
	Severity      string
	Description   string
	Remediation   string
	AffectedPorts []int
	ProcessName   string
	Evidence      string
	FirstDetected time.Time
	LastDetected  time.Time
}

// NewLiveAuditReport builds an AuditReport directly from live collection data,
// without needing a database. Anomalies are mapped to findings using the same
// severity weights and formatting as the database path.
func NewLiveAuditReport(src LiveSnapshotSource) *AuditReport {
	findings := make([]Finding, 0, len(src.Findings))
	riskScore := 0.0
	criticalCount := 0
	highCount := 0
	for i, f := range src.Findings {
		finding := Finding{
			ID:            fmt.Sprintf("F-%d", i+1),
			Title:         f.Title,
			Severity:      f.Severity,
			Description:   f.Description,
			Remediation:   f.Remediation,
			AffectedPorts: f.AffectedPorts,
			ProcessName:   f.ProcessName,
			Evidence:      f.Evidence,
			FirstDetected: f.FirstDetected,
			LastDetected:  f.LastDetected,
		}
		if f.LastDetected.IsZero() {
			finding.LastDetected = time.Now()
		}
		if f.FirstDetected.IsZero() {
			finding.FirstDetected = finding.LastDetected
		}
		findings = append(findings, finding)

		if weight, ok := severityWeight[f.Severity]; ok {
			riskScore += weight
		}
		switch f.Severity {
		case "critical":
			criticalCount++
		case "high":
			highCount++
		}
	}
	riskScore = min(10.0, riskScore)

	hostname := src.Hostname
	if hostname == "" {
		hostname = src.HostID
	}

	execSummary := fmt.Sprintf(
		"Security assessment of %s conducted on %s identified %d security finding(s) requiring attention. "+
			"Overall risk score: %.1f/10.0. The system has %d listening socket(s) and %d process(es) under monitoring. "+
			"Immediate action required for %d critical finding(s).",
		hostname,
		time.Now().Format("2006-01-02"),
		len(findings),
		riskScore,
		src.TotalSockets,
		src.TotalProcesses,
		criticalCount,
	)

	recommendations := []string{
		"Implement a centralized configuration management system to track all approved processes and ports.",
		"Deploy automated alerting for unauthorized process execution and port binding changes.",
		"Conduct regular security audits (monthly) to identify shadow endpoints and unauthorized services.",
		"Establish a formal process for approving new services and ports before deployment.",
		"Implement network segmentation to restrict access to sensitive ports.",
	}
	if criticalCount > 0 {
		recommendations = append(recommendations, "URGENT: Address all critical findings immediately before proceeding with other tasks.")
	}
	if highCount > 0 {
		recommendations = append(recommendations, "Review high-severity findings and remediate before the next audit cycle.")
	}

	return &AuditReport{
		HostID:          src.HostID,
		Hostname:        hostname,
		ReportDate:      time.Now(),
		ExecSummary:     execSummary,
		Findings:        findings,
		Recommendations: recommendations,
		ComplianceStatus: map[string]bool{
			"CIS":  riskScore < 3.0,
			"NIST": riskScore < 5.0,
			"PCI":  criticalCount == 0,
		},
		RiskScore:      riskScore,
		TotalSockets:   src.TotalSockets,
		TotalProcesses: src.TotalProcesses,
		ScanPeriod:     "live snapshot",
		FindingsCount:  len(findings),
	}
}

// Helper functions

func formatAnomalyTitle(aType string, port int, processName string) string {
	switch aType {
	case "unmapped_port":
		return fmt.Sprintf("Shadow Endpoint on Port %d", port)
	case "wildcard_binding":
		return fmt.Sprintf("Wildcard Binding on Port %d", port)
	case "high_risk_port":
		return fmt.Sprintf("High-Risk Service Port %d", port)
	case "unknown_process":
		return fmt.Sprintf("Unauthorized Process %s", processName)
	case "privilege_escalation":
		return fmt.Sprintf("Privilege Escalation - %s", processName)
	default:
		return fmt.Sprintf("Anomaly: %s on port %d", aType, port)
	}
}

func formatAnomalyDescription(a db.AnomalyRecord) string {
	switch a.AnomalyType {
	case "unmapped_port":
		return fmt.Sprintf("Process %s (UID %d) is listening on port %d which is not declared in the web server configuration.",
			a.ProcessName, 0, a.Port)
	case "wildcard_binding":
		return fmt.Sprintf("Process %s is bound to 0.0.0.0:%d, accepting connections from any interface.",
			a.ProcessName, a.Port)
	case "high_risk_port":
		return fmt.Sprintf("Port %d is a known high-risk service port (e.g., database, cache, message queue) and should be restricted.",
			a.Port)
	case "unknown_process":
		return fmt.Sprintf("Process %s is not recognized in the approved allowlist and should be investigated.",
			a.ProcessName)
	case "privilege_escalation":
		return fmt.Sprintf("Process %s (%s) is running with elevated privileges.",
			a.ProcessName, a.ProcessUser)
	default:
		return fmt.Sprintf("Anomaly detected: %s on port %d from process %s",
			a.AnomalyType, a.Port, a.ProcessName)
	}
}

func getRemediationForType(aType string) string {
	switch aType {
	case "unmapped_port":
		return "Either add the port to the web server configuration or stop the unauthorized process."
	case "wildcard_binding":
		return "Restrict the binding to specific interfaces (127.0.0.1 or internal network) instead of 0.0.0.0."
	case "high_risk_port":
		return "Restrict access to high-risk ports using firewall rules and network segmentation."
	case "unknown_process":
		return "Investigate the process purpose and either approve it in the allowlist or remove it."
	case "privilege_escalation":
		return "Run the process with minimal required privileges or investigate if elevation is necessary."
	default:
		return "Investigate and remediate the detected anomaly."
	}
}

func generateRecommendations(anomalies []db.AnomalyRecord) []string {
	recs := []string{
		"Implement a centralized configuration management system to track all approved processes and ports.",
		"Deploy automated alerting for unauthorized process execution and port binding changes.",
		"Conduct regular security audits (monthly) to identify shadow endpoints and unauthorized services.",
		"Establish a formal process for approving new services and ports before deployment.",
		"Implement network segmentation to restrict access to sensitive ports.",
	}

	// Add severity-based recommendations
	hasCritical := false
	for _, a := range anomalies {
		if a.Severity == "critical" {
			hasCritical = true
			break
		}
	}

	if hasCritical {
		recs = append(recs, "URGENT: Address all critical findings immediately before proceeding with other tasks.")
	}

	return recs
}

func min(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
