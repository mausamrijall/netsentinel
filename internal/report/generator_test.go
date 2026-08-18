package report

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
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

func TestGenerateCSVWritesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.csv")

	if err := sampleReport().GenerateCSV(path); err != nil {
		t.Fatalf("GenerateCSV: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "Shadow Endpoint on Port 9200") {
		t.Errorf("CSV missing finding title")
	}
	if !strings.Contains(content, "finding,") {
		t.Errorf("CSV missing findings section")
	}
	if !strings.Contains(content, "recommendation,") {
		t.Errorf("CSV missing recommendations section")
	}
	if !strings.Contains(content, "compliance,") {
		t.Errorf("CSV missing compliance section")
	}
}

func TestNewLiveAuditReport(t *testing.T) {
	now := time.Now()
	r := NewLiveAuditReport(LiveSnapshotSource{
		HostID:         "host-live",
		Hostname:       "live.example.com",
		TotalSockets:   12,
		TotalProcesses: 88,
		Findings: []LiveFinding{
			{
				Title:         "Shadow Endpoint on Port 9200",
				Severity:      "critical",
				Description:   "elasticsearch listening on undeclared port.",
				Remediation:   "Declare the port or stop the process.",
				AffectedPorts: []int{9200},
				ProcessName:   "elasticsearch",
				Evidence:      "0.0.0.0:9200 LISTEN pid=4092",
				FirstDetected: now.Add(-time.Hour),
				LastDetected:  now,
			},
			{
				Title:         "Wildcard Binding on Port 6379",
				Severity:      "high",
				Description:   "redis-server bound to 0.0.0.0.",
				Remediation:   "Bind to 127.0.0.1.",
				AffectedPorts: []int{6379},
				ProcessName:   "redis-server",
				Evidence:      "0.0.0.0:6379 LISTEN pid=2210",
			},
		},
	})

	if r.Hostname != "live.example.com" {
		t.Errorf("hostname = %q, want live.example.com", r.Hostname)
	}
	if r.FindingsCount != 2 {
		t.Errorf("findings count = %d, want 2", r.FindingsCount)
	}
	// critical (3.0) + high (2.0) = 5.0
	if r.RiskScore != 5.0 {
		t.Errorf("risk score = %v, want 5.0", r.RiskScore)
	}
	if r.TotalSockets != 12 || r.TotalProcesses != 88 {
		t.Errorf("totals = %d/%d, want 12/88", r.TotalSockets, r.TotalProcesses)
	}
	if r.ScanPeriod != "live snapshot" {
		t.Errorf("scan period = %q, want live snapshot", r.ScanPeriod)
	}
	if r.ComplianceStatus["NIST"] {
		t.Error("expected NIST non-compliant for risk 5.0 (requires < 5.0)")
	}
	if r.ComplianceStatus["CIS"] {
		t.Error("expected CIS non-compliant for risk 5.0")
	}
	if r.ComplianceStatus["PCI"] {
		t.Error("expected PCI non-compliant with a critical finding")
	}
	if len(r.Findings) != 2 {
		t.Fatalf("findings = %d, want 2", len(r.Findings))
	}
	if r.Findings[1].LastDetected.IsZero() {
		t.Error("expected zero LastDetected to be backfilled")
	}
	if r.Findings[1].FirstDetected.IsZero() {
		t.Error("expected FirstDetected to be backfilled")
	}
}

func hasSuffixTrimmed(data []byte, suffix string) bool {
	end := len(data)
	for end > 0 && (data[end-1] == '\n' || data[end-1] == '\r' || data[end-1] == ' ') {
		end--
	}
	return end >= len(suffix) && string(data[end-len(suffix):end]) == suffix
}

func BenchmarkGenerateJSON(b *testing.B) {
	r := sampleReport()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := r.GenerateJSON(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGenerateCSV(b *testing.B) {
	r := sampleReport()
	path := filepath.Join(b.TempDir(), "audit.csv")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.GenerateCSV(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkGeneratePDF(b *testing.B) {
	r := sampleReport()
	path := filepath.Join(b.TempDir(), "audit.pdf")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := r.GeneratePDF(path); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkNewLiveAuditReport(b *testing.B) {
	now := time.Now()
	findings := make([]LiveFinding, 0, 50)
	for i := 0; i < 50; i++ {
		findings = append(findings, LiveFinding{
			Title:         "Shadow Endpoint on Port",
			Severity:      "high",
			Description:   "Process listening on undeclared port.",
			Remediation:   "Declare the port or stop the process.",
			AffectedPorts: []int{8000 + i},
			ProcessName:   "shadow-svc",
			Evidence:      "0.0.0.0:PORT LISTEN pid=4092",
			FirstDetected: now.Add(-time.Hour),
			LastDetected:  now,
		})
	}
	src := LiveSnapshotSource{
		HostID:         "host-live",
		Hostname:       "live.example.com",
		TotalSockets:   120,
		TotalProcesses: 880,
		Findings:       findings,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := NewLiveAuditReport(src)
		if r.FindingsCount != 50 {
			b.Fatalf("findings count = %d, want 50", r.FindingsCount)
		}
	}
}
