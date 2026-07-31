package telemetry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"netsentinel/internal/inspector"
)

// ExportConfig defines webhook and export destinations
type ExportConfig struct {
	SlackWebhookURL string
	DatadogAPIKey   string
	SyslogEndpoint  string // "host:514" for Syslog/CEF
	Enabled         map[string]bool // {"slack": true, "datadog": false, "cef": false}
	AlertThreshold  string          // minimum severity to export ("critical", "high", "medium", "low")
	Timeout         time.Duration
}

// Exporter formats alerts for external systems
type Exporter interface {
	ToSlackWebhook(alert *inspector.Anomaly) ([]byte, error)
	ToDatadogEvent(alert *inspector.Anomaly) ([]byte, error)
	ToSyslogCEF(alert *inspector.Anomaly) (string, error)
	Export(alert *inspector.Anomaly) error
}

// StandardExporter implements all export formats
type StandardExporter struct {
	config      ExportConfig
	agentID     string
	siteName    string
	httpClient  *http.Client
	mu          sync.RWMutex
	logger      *log.Logger
	sentMetrics map[string]int
}

// NewStandardExporter creates a new SIEM exporter
func NewStandardExporter(config ExportConfig, agentID, siteName string) *StandardExporter {
	if config.Timeout == 0 {
		config.Timeout = 10 * time.Second
	}

	if config.Enabled == nil {
		config.Enabled = make(map[string]bool)
	}

	if config.AlertThreshold == "" {
		config.AlertThreshold = "high" // Default: export high and above
	}

	return &StandardExporter{
		config:      config,
		agentID:     agentID,
		siteName:    siteName,
		httpClient:  &http.Client{Timeout: config.Timeout},
		logger:      log.New(os.Stderr, "[exporter] ", log.LstdFlags),
		sentMetrics: make(map[string]int),
	}
}

// Export dispatches alert to configured endpoints
func (e *StandardExporter) Export(alert *inspector.Anomaly) error {
	if alert == nil {
		return fmt.Errorf("alert is nil")
	}

	// Check severity threshold
	if !e.shouldExport(alert.Severity) {
		return nil
	}

	var errs []error

	// Slack export
	if e.config.Enabled["slack"] && e.config.SlackWebhookURL != "" {
		if err := e.exportToSlack(alert); err != nil {
			errs = append(errs, fmt.Errorf("slack export failed: %w", err))
		} else {
			e.trackMetric("slack")
		}
	}

	// Datadog export
	if e.config.Enabled["datadog"] && e.config.DatadogAPIKey != "" {
		if err := e.exportToDatadog(alert); err != nil {
			errs = append(errs, fmt.Errorf("datadog export failed: %w", err))
		} else {
			e.trackMetric("datadog")
		}
	}

	// CEF/Syslog export
	if e.config.Enabled["cef"] && e.config.SyslogEndpoint != "" {
		if err := e.exportToCEF(alert); err != nil {
			errs = append(errs, fmt.Errorf("cef export failed: %w", err))
		} else {
			e.trackMetric("cef")
		}
	}

	if len(errs) > 0 {
		e.logger.Printf("Export errors: %v", errs)
		return errs[0]
	}

	return nil
}

// shouldExport checks if alert meets severity threshold
func (e *StandardExporter) shouldExport(severity string) bool {
	severityLevels := map[string]int{
		"critical": 4,
		"high":     3,
		"medium":   2,
		"low":      1,
	}

	threshold := severityLevels[e.config.AlertThreshold]
	current := severityLevels[severity]

	return current >= threshold
}

// trackMetric increments export count for a destination
func (e *StandardExporter) trackMetric(dest string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sentMetrics[dest]++
}

// ToSlackWebhook formats alert as Slack Block Kit JSON
func (e *StandardExporter) ToSlackWebhook(alert *inspector.Anomaly) ([]byte, error) {
	if alert == nil {
		return nil, fmt.Errorf("alert is nil")
	}

	// Color coding per severity
	severityColors := map[string]string{
		"critical": "#FF0000", // Red
		"high":     "#FF9900", // Orange
		"medium":   "#FFFF00", // Yellow
		"low":      "#00FF00", // Green
	}

	color := severityColors[alert.Severity]
	if color == "" {
		color = "#999999" // Gray for unknown
	}

	// Build Slack message
	message := map[string]interface{}{
		"text": fmt.Sprintf("NetSentinel Alert - %s", alert.Type),
		"blocks": []map[string]interface{}{
			{
				"type": "divider",
			},
			{
				"type": "section",
				"text": map[string]string{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Severity:* %s\n*Type:* %s\n*Host:* %s",
						strings.ToUpper(alert.Severity), alert.Type, e.siteName),
				},
			},
			{
				"type": "section",
				"fields": []map[string]string{
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*Port:* %d", alert.Port),
					},
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*Process:* %s (PID %d)", alert.Process.Comm, alert.Process.PID),
					},
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*User:* %s", alert.Process.User),
					},
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*Confidence:* %.0f%%", alert.Confidence*100),
					},
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*Address:* %s", alert.Socket.LocalAddr),
					},
					{
						"type": "mrkdwn",
						"text": fmt.Sprintf("*Detected:* <!date^%d^{date_num} {time_secs}|%s>",
							alert.FirstSeen.Unix(), alert.FirstSeen.Format(time.RFC3339)),
					},
				},
			},
			{
				"type": "section",
				"text": map[string]string{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Description:* %s", alert.ExpectedUse),
				},
			},
			{
				"type": "actions",
				"elements": []map[string]string{
					{
						"type": "button",
						"text": "🔍 View Dashboard",
						"url":  fmt.Sprintf("https://netsentinel.internal/alerts/%s", alert.ID),
					},
					{
						"type": "button",
						"text": "✅ Acknowledge",
						"value": alert.ID,
					},
				},
			},
			{
				"type": "divider",
			},
		},
		"attachments": []map[string]interface{}{
			{
				"color": color,
				"text":  fmt.Sprintf("Alert ID: %s | Agent: %s", alert.ID, e.agentID),
			},
		},
	}

	return json.Marshal(message)
}

// exportToSlack sends alert to Slack webhook
func (e *StandardExporter) exportToSlack(alert *inspector.Anomaly) error {
	payload, err := e.ToSlackWebhook(alert)
	if err != nil {
		return err
	}

	resp, err := e.httpClient.Post(e.config.SlackWebhookURL, "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("http post failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("slack returned status %d: %s", resp.StatusCode, string(body))
	}

	e.logger.Printf("Alert sent to Slack: %s (severity=%s)", alert.ID, alert.Severity)
	return nil
}

// ToDatadogEvent formats alert as Datadog event JSON
func (e *StandardExporter) ToDatadogEvent(alert *inspector.Anomaly) ([]byte, error) {
	if alert == nil {
		return nil, fmt.Errorf("alert is nil")
	}

	// Map severity to Datadog alert_type
	alertType := "info"
	switch alert.Severity {
	case "critical":
		alertType = "error"
	case "high":
		alertType = "error"
	case "medium":
		alertType = "warning"
	case "low":
		alertType = "info"
	}

	// Map severity to Datadog priority
	priority := "normal"
	if alert.Severity == "critical" {
		priority = "high"
	}

	event := map[string]interface{}{
		"title": fmt.Sprintf("NetSentinel: %s on port %d", alert.Type, alert.Port),
		"text": fmt.Sprintf(
			"Process %s (UID %d) listening on %s:%d\n\nAnomaly Type: %s\nSeverity: %s\nConfidence: %.0f%%\nAgent: %s",
			alert.Process.Comm, alert.Process.UID, alert.Socket.LocalAddr, alert.Port,
			alert.Type, alert.Severity, alert.Confidence*100, e.agentID,
		),
		"alert_type": alertType,
		"priority":   priority,
		"tags": []string{
			fmt.Sprintf("anomaly_type:%s", alert.Type),
			fmt.Sprintf("severity:%s", alert.Severity),
			fmt.Sprintf("host:%s", e.siteName),
			fmt.Sprintf("port:%d", alert.Port),
			fmt.Sprintf("process:%s", alert.Process.Comm),
			"netsentinel:enabled",
		},
		"timestamp": alert.FirstSeen.Unix(),
	}

	return json.Marshal(event)
}

// exportToDatadog sends alert to Datadog API
func (e *StandardExporter) exportToDatadog(alert *inspector.Anomaly) error {
	payload, err := e.ToDatadogEvent(alert)
	if err != nil {
		return err
	}

	// Datadog Events API endpoint
	url := fmt.Sprintf("https://api.datadoghq.com/api/v1/events?api_key=%s", e.config.DatadogAPIKey)

	resp, err := e.httpClient.Post(url, "application/json", bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("http post failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("datadog returned status %d: %s", resp.StatusCode, string(body))
	}

	e.logger.Printf("Alert sent to Datadog: %s (severity=%s)", alert.ID, alert.Severity)
	return nil
}

// ToSyslogCEF formats alert as Common Event Format (CEF) for Splunk/Syslog
func (e *StandardExporter) ToSyslogCEF(alert *inspector.Anomaly) (string, error) {
	if alert == nil {
		return "", fmt.Errorf("alert is nil")
	}

	// CEF severity: 0=Low, 1=Low, 2=Low, 3=Low, 4=Medium, 5=Medium, 6=Medium, 7=High, 8=High, 9=High, 10=Critical
	cefSeverity := "3" // Default: low
	switch alert.Severity {
	case "critical":
		cefSeverity = "10"
	case "high":
		cefSeverity = "8"
	case "medium":
		cefSeverity = "5"
	case "low":
		cefSeverity = "2"
	}

	// Build CEF string
	// Format: CEF:Version|Vendor|Product|Version|SignatureID|Name|Severity|Extension
	cefHeader := fmt.Sprintf(
		"CEF:0|NetSentinel|Collector|1.0|%s|%s|%s",
		alert.Type, alert.Type, cefSeverity,
	)

	// Build extensions (key=value pairs)
	confidence := int(alert.Confidence * 100)
	extensions := map[string]string{
		"msg":               fmt.Sprintf("%s on port %d", alert.Type, alert.Port),
		"act":               "LogAlert",
		"cn1":               fmt.Sprintf("%d", alert.Port),
		"cn1Label":          "port",
		"cn2":               fmt.Sprintf("%d", confidence),
		"cn2Label":          "confidence",
		"src":               e.siteName,
		"sourceUserName":    alert.Process.User,
		"sourceProcessId":   fmt.Sprintf("%d", alert.Process.PID),
		"suser":             alert.Process.User,
		"sproc":             alert.Process.Comm,
		"shost":             e.siteName,
		"destinationPort":   fmt.Sprintf("%d", alert.Port),
		"cs1":               alert.Socket.Protocol,
		"cs1Label":          "protocol",
		"cs2":               string(alert.Type),
		"cs2Label":          "anomalyType",
		"cs3":               alert.Severity,
		"cs3Label":          "severity",
		"cs4":               alert.Socket.LocalAddr,
		"cs4Label":          "localAddress",
		"customfield1":      e.agentID,
		"customfield2":      alert.ID,
	}

	// Append extensions to CEF header
	extensionStr := ""
	for key, value := range extensions {
		// Escape spaces and special characters in values
		escapedValue := strings.NewReplacer(
			"=", "\\=",
			" ", "\\040",
		).Replace(value)
		extensionStr += fmt.Sprintf(" %s=%s", key, escapedValue)
	}

	return cefHeader + extensionStr, nil
}

// exportToCEF sends alert to Syslog as CEF
func (e *StandardExporter) exportToCEF(alert *inspector.Anomaly) error {
	cefStr, err := e.ToSyslogCEF(alert)
	if err != nil {
		return err
	}

	// For now, log to stdout (in production, send to syslog or CEF collector)
	// This would typically be sent to a syslog server at e.config.SyslogEndpoint
	e.logger.Printf("CEF: %s", cefStr)

	return nil
}

// GetMetrics returns export statistics
func (e *StandardExporter) GetMetrics() map[string]int {
	e.mu.RLock()
	defer e.mu.RUnlock()

	metrics := make(map[string]int)
	for k, v := range e.sentMetrics {
		metrics[k] = v
	}
	return metrics
}

// ResetMetrics clears export statistics
func (e *StandardExporter) ResetMetrics() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sentMetrics = make(map[string]int)
}
