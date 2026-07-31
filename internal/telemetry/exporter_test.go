package telemetry

import (
	"encoding/json"
	"testing"
	"time"

	"netsentinel/internal/collector"
	"netsentinel/internal/inspector"
)

// TestStandardExporterInitialization verifies exporter creation
func TestStandardExporterInitialization(t *testing.T) {
	config := ExportConfig{
		SlackWebhookURL: "https://hooks.slack.com/services/test",
		Enabled: map[string]bool{
			"slack": true,
		},
	}

	exporter := NewStandardExporter(config, "agent-123", "prod-web-01")

	if exporter == nil {
		t.Fatal("expected exporter, got nil")
	}

	if exporter.agentID != "agent-123" {
		t.Errorf("expected agentID agent-123, got %s", exporter.agentID)
	}

	if exporter.siteName != "prod-web-01" {
		t.Errorf("expected siteName prod-web-01, got %s", exporter.siteName)
	}

	if exporter.config.Timeout == 0 {
		t.Error("expected default timeout to be set")
	}
}

// TestSlackWebhookFormat verifies Slack Block Kit JSON structure
func TestSlackWebhookFormat(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent-1", "test-host")

	alert := &inspector.Anomaly{
		ID:       "test-123",
		Type:     inspector.AnomalyUnmappedPort,
		Severity: "critical",
		Confidence: 0.95,
		Port:     8080,
		Process: collector.ProcessInfo{
			PID:        1234,
			Comm:       "nginx",
			User:       "www-data",
		},
		Socket: collector.SocketBinding{
			LocalAddr: "127.0.0.1",
			LocalPort: 8080,
			Protocol:  "tcp",
		},
		ExpectedUse: "Test anomaly",
		FirstSeen:   time.Now(),
	}

	payload, err := exporter.ToSlackWebhook(alert)
	if err != nil {
		t.Fatalf("ToSlackWebhook() failed: %v", err)
	}

	// Parse JSON
	var message map[string]interface{}
	if err := json.Unmarshal(payload, &message); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Verify structure
	if _, ok := message["blocks"]; !ok {
		t.Error("expected 'blocks' field in message")
	}

	if _, ok := message["text"]; !ok {
		t.Error("expected 'text' field in message")
	}

	// Verify content
	text := message["text"].(string)
	if !contains(text, string(alert.Type)) {
		t.Errorf("expected anomaly type in text, got: %s", text)
	}
}

// TestDatadogEventFormat verifies Datadog event JSON structure
func TestDatadogEventFormat(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent-2", "test-host")

	alert := &inspector.Anomaly{
		ID:       "dd-test",
		Type:     inspector.AnomalyWildcardBinding,
		Severity: "high",
		Confidence: 0.90,
		Port:     3306,
		Process: collector.ProcessInfo{
			PID:        5678,
			UID:        33,
			Comm:       "mysql",
			User:       "mysql",
		},
		Socket: collector.SocketBinding{
			LocalAddr: "0.0.0.0",
			LocalPort: 3306,
		},
		FirstSeen: time.Now(),
	}

	payload, err := exporter.ToDatadogEvent(alert)
	if err != nil {
		t.Fatalf("ToDatadogEvent() failed: %v", err)
	}

	var event map[string]interface{}
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatalf("failed to parse JSON: %v", err)
	}

	// Verify fields
	if _, ok := event["title"]; !ok {
		t.Error("expected 'title' field")
	}

	if _, ok := event["alert_type"]; !ok {
		t.Error("expected 'alert_type' field")
	}

	if _, ok := event["tags"]; !ok {
		t.Error("expected 'tags' field")
	}

	// Verify alert_type is correctly mapped
	alertType := event["alert_type"].(string)
	if alert.Severity == "high" && alertType != "error" {
		t.Errorf("expected alert_type=error for high severity, got %s", alertType)
	}
}

// TestCEFFormat verifies CEF string structure
func TestCEFFormat(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent-3", "test-host")

	alert := &inspector.Anomaly{
		ID:       "cef-test",
		Type:     inspector.AnomalyHighRiskPort,
		Severity: "critical",
		Confidence: 1.0,
		Port:     3306,
		Process: collector.ProcessInfo{
			PID:  9999,
			UID:  0,
			Comm: "exploit",
			User: "root",
		},
		Socket: collector.SocketBinding{
			LocalAddr: "0.0.0.0",
			Protocol:  "tcp",
		},
		FirstSeen: time.Now(),
	}

	cefStr, err := exporter.ToSyslogCEF(alert)
	if err != nil {
		t.Fatalf("ToSyslogCEF() failed: %v", err)
	}

	// Verify CEF header
	if !contains(cefStr, "CEF:0|") {
		t.Error("expected CEF header")
	}

	if !contains(cefStr, "NetSentinel") {
		t.Error("expected NetSentinel vendor")
	}

	if !contains(cefStr, string(alert.Type)) {
		t.Error("expected anomaly type in CEF")
	}

	// Verify severity
	if !contains(cefStr, "10") { // Critical = 10
		t.Error("expected severity 10 for critical")
	}

	// Verify extensions
	if !contains(cefStr, "destinationPort=3306") {
		t.Error("expected destinationPort extension")
	}
}

// TestSeverityThreshold verifies filtering by severity
func TestSeverityThreshold(t *testing.T) {
	tests := []struct {
		name       string
		threshold  string
		severity   string
		shouldExport bool
	}{
		{
			name:       "critical_threshold_accepts_critical",
			threshold:  "critical",
			severity:   "critical",
			shouldExport: true,
		},
		{
			name:       "high_threshold_accepts_high",
			threshold:  "high",
			severity:   "high",
			shouldExport: true,
		},
		{
			name:       "high_threshold_rejects_low",
			threshold:  "high",
			severity:   "low",
			shouldExport: false,
		},
		{
			name:       "medium_threshold_accepts_all_above",
			threshold:  "medium",
			severity:   "critical",
			shouldExport: true,
		},
		{
			name:       "low_threshold_accepts_all",
			threshold:  "low",
			severity:   "low",
			shouldExport: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := ExportConfig{
				AlertThreshold: tt.threshold,
			}
			exporter := NewStandardExporter(config, "agent", "host")

			result := exporter.shouldExport(tt.severity)
			if result != tt.shouldExport {
				t.Errorf("expected %v, got %v", tt.shouldExport, result)
			}
		})
	}
}

// TestMetricsTracking verifies export metrics are tracked
func TestMetricsTracking(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	exporter.trackMetric("slack")
	exporter.trackMetric("slack")
	exporter.trackMetric("datadog")

	metrics := exporter.GetMetrics()

	if metrics["slack"] != 2 {
		t.Errorf("expected slack=2, got %d", metrics["slack"])
	}

	if metrics["datadog"] != 1 {
		t.Errorf("expected datadog=1, got %d", metrics["datadog"])
	}

	// Reset metrics
	exporter.ResetMetrics()
	metrics = exporter.GetMetrics()

	if len(metrics) != 0 {
		t.Errorf("expected empty metrics after reset, got %v", metrics)
	}
}

// TestNilAlertHandling verifies nil alerts are handled gracefully
func TestNilAlertHandling(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	_, err := exporter.ToSlackWebhook(nil)
	if err == nil {
		t.Error("expected error for nil alert in ToSlackWebhook")
	}

	_, err = exporter.ToDatadogEvent(nil)
	if err == nil {
		t.Error("expected error for nil alert in ToDatadogEvent")
	}

	_, err = exporter.ToSyslogCEF(nil)
	if err == nil {
		t.Error("expected error for nil alert in ToSyslogCEF")
	}
}

// TestDefaultTimeout verifies default timeout is set
func TestDefaultTimeout(t *testing.T) {
	config := ExportConfig{}
	exporter := NewStandardExporter(config, "agent", "host")

	if exporter.config.Timeout == 0 {
		t.Error("expected default timeout to be set")
	}

	if exporter.config.Timeout != 10*time.Second {
		t.Errorf("expected 10s timeout, got %v", exporter.config.Timeout)
	}
}

// TestDefaultThreshold verifies default alert threshold
func TestDefaultThreshold(t *testing.T) {
	config := ExportConfig{}
	exporter := NewStandardExporter(config, "agent", "host")

	if exporter.config.AlertThreshold != "high" {
		t.Errorf("expected default threshold 'high', got %s", exporter.config.AlertThreshold)
	}
}

// TestAnomalyTypeInSlackMessage verifies anomaly type is in Slack message
func TestAnomalyTypeInSlackMessage(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	alert := &inspector.Anomaly{
		ID:       "test",
		Type:     inspector.AnomalyHighRiskPort,
		Severity: "critical",
		Port:     5432,
		Process: collector.ProcessInfo{
			PID:  1,
			Comm: "postgres",
		},
		FirstSeen: time.Now(),
	}

	payload, _ := exporter.ToSlackWebhook(alert)
	slackStr := string(payload)

	if !contains(slackStr, string(alert.Type)) {
		t.Errorf("expected anomaly type %s in message", alert.Type)
	}

	if !contains(slackStr, "5432") {
		t.Error("expected port in message")
	}

	if !contains(slackStr, "postgres") {
		t.Error("expected process name in message")
	}
}

// TestDatadogTagFormat verifies tag structure
func TestDatadogTagFormat(t *testing.T) {
	exporter := NewStandardExporter(ExportConfig{}, "test-agent", "test-site")

	alert := &inspector.Anomaly{
		ID:       "test",
		Type:     inspector.AnomalyUnknownProcess,
		Severity: "medium",
		Port:     9000,
		Process: collector.ProcessInfo{
			PID:  100,
			Comm: "service",
		},
		FirstSeen: time.Now(),
	}

	payload, _ := exporter.ToDatadogEvent(alert)

	var event map[string]interface{}
	json.Unmarshal(payload, &event)

	tags := event["tags"].([]interface{})
	tagStrings := make([]string, len(tags))
	for i, tag := range tags {
		tagStrings[i] = tag.(string)
	}

	expectedTags := []string{
		"anomaly_type:" + string(alert.Type),
		"severity:medium",
		"host:test-site",
		"port:9000",
		"process:service",
	}

	for _, expected := range expectedTags {
		found := false
		for _, tag := range tagStrings {
			if tag == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected tag %s not found in %v", expected, tagStrings)
		}
	}
}

// BenchmarkSlackExport measures Slack export performance
func BenchmarkSlackExport(b *testing.B) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	alert := &inspector.Anomaly{
		ID:        "bench",
		Type:      inspector.AnomalyUnmappedPort,
		Severity:  "high",
		Confidence: 0.85,
		Port:      8080,
		Process: collector.ProcessInfo{
			PID:  1234,
			Comm: "test",
		},
		FirstSeen: time.Now(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		exporter.ToSlackWebhook(alert)
	}
}

// BenchmarkDatadogExport measures Datadog export performance
func BenchmarkDatadogExport(b *testing.B) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	alert := &inspector.Anomaly{
		ID:       "bench",
		Type:     inspector.AnomalyWildcardBinding,
		Severity: "high",
		Port:     3306,
		Process: collector.ProcessInfo{
			PID:  5678,
			Comm: "mysql",
		},
		FirstSeen: time.Now(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		exporter.ToDatadogEvent(alert)
	}
}

// BenchmarkCEFExport measures CEF export performance
func BenchmarkCEFExport(b *testing.B) {
	exporter := NewStandardExporter(ExportConfig{}, "agent", "host")

	alert := &inspector.Anomaly{
		ID:       "bench",
		Type:     inspector.AnomalyHighRiskPort,
		Severity: "critical",
		Port:     5432,
		Process: collector.ProcessInfo{
			PID:  9999,
			Comm: "postgres",
		},
		FirstSeen: time.Now(),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		exporter.ToSyslogCEF(alert)
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) > 0 && len(substr) > 0 &&
		(s == substr ||
		(len(substr) <= len(s) && findString(s, substr) >= 0))
}

// Helper function to find substring
func findString(haystack, needle string) int {
	for i := 0; i < len(haystack)-len(needle)+1; i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
