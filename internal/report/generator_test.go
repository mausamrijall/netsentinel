package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sampleReport() *AuditReport {
	return &AuditReport{
		HostID:      "host-1",
		Hostname:    "sentinel-test",
		ReportDate:  time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		ExecSummary: "Two shadow endpoints were observed during the scan window.",
		Findings: []Finding{
			{
				ID:            "f-1",
				Title:         "Shadow Endpoint on Port 9200",
				Severity:      "critical",
				Description:   "Process elasticsearch is listening on an undeclared port.",
				Remediation:   "Declare the port or stop the process.",
				AffectedPorts: []int{9200},
				ProcessName:   "elasticsearch",
				Evidence:      "0.0.0.0:9200 LISTEN pid=4092",
				FirstDetected: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
				LastDetected:  time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC),
			},
			{
				ID:          "f-2",
				Title:       "Wildcard Binding on Port 6379",
				Severity:    "low",
				Description: "redis-server is bound to 0.0.0.0.",
				Remediation: "Bind to 127.0.0.1.",
				Evidence:    "0.0.0.0:6379 LISTEN pid=2210",
			},
		},
		Recommendations:  []string{"Segment the network.", "Alert on new bindings."},
		ComplianceStatus: map[string]bool{"SOC2": false, "PCI-DSS": true},
		RiskScore:        7.5,
		TotalSockets:     42,
		TotalProcesses:   310,
		ScanPeriod:       "30 days",
		FindingsCount:    2,
	}
}

// TestGeneratePDFWritesValidFile guards the gofpdf call signatures. The package
// previously called Cell with CellFormat's argument list, so it did not compile;
// this exercises every branch that builds the document.
func TestGeneratePDFWritesValidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.pdf")

	if err := sampleReport().GeneratePDF(path); err != nil {
		t.Fatalf("GeneratePDF: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("PDF is empty (0 bytes)")
	}
	if got := string(data[:5]); got != "%PDF-" {
		t.Errorf("missing PDF magic header, got %q", got)
	}
	if !hasSuffixTrimmed(data, "%%EOF") {
		t.Error("PDF is truncated: no EOF trailer")
	}
}

// TestGeneratePDFEmptyReport covers the no-findings path, where the findings and
// recommendations sections are skipped entirely.
func TestGeneratePDFEmptyReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.pdf")

	empty := &AuditReport{
		Hostname:         "bare",
		ReportDate:       time.Date(2026, 8, 5, 12, 0, 0, 0, time.UTC),
		ExecSummary:      "No findings.",
		ComplianceStatus: map[string]bool{},
		ScanPeriod:       "30 days",
	}

	if err := empty.GeneratePDF(path); err != nil {
		t.Fatalf("GeneratePDF on empty report: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat output: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("PDF is empty (0 bytes)")
	}
}

func TestGenerateJSONRoundTrips(t *testing.T) {
	data, err := sampleReport().GenerateJSON()
	if err != nil {
		t.Fatalf("GenerateJSON: %v", err)
	}

	var back AuditReport
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if back.Hostname != "sentinel-test" {
		t.Errorf("hostname = %q, want sentinel-test", back.Hostname)
	}
	if len(back.Findings) != 2 {
		t.Errorf("findings = %d, want 2", len(back.Findings))
	}
	if back.RiskScore != 7.5 {
		t.Errorf("risk score = %v, want 7.5", back.RiskScore)
	}
}

func hasSuffixTrimmed(data []byte, suffix string) bool {
	end := len(data)
	for end > 0 && (data[end-1] == '\n' || data[end-1] == '\r' || data[end-1] == ' ') {
		end--
	}
	return end >= len(suffix) && string(data[end-len(suffix):end]) == suffix
}
