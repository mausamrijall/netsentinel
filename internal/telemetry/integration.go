package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"gorm.io/gorm"
	"netsentinel/internal/collector"
	"netsentinel/internal/db"
	"netsentinel/internal/inspector"
)

// ServerWithEnterpriseFeatures extends the telemetry server with remediation and export capabilities
type ServerWithEnterpriseFeatures struct {
	*Server
	remediation *inspector.RemediationEngine
	exporter    *StandardExporter
	gateway     *HTTPServer
	logger      *log.Logger
	mu          sync.RWMutex
}

// EnhanceServer adds enterprise features to an existing server
func EnhanceServer(server *Server, remediation *inspector.RemediationEngine, exporter *StandardExporter) *ServerWithEnterpriseFeatures {
	return &ServerWithEnterpriseFeatures{
		Server:      server,
		remediation: remediation,
		exporter:    exporter,
		logger:      log.New(os.Stderr, "[server-enterprise] ", log.LstdFlags),
	}
}

// AttachGateway registers an HTTP server so processed anomalies are pushed to
// connected WebSocket clients.
func (s *ServerWithEnterpriseFeatures) AttachGateway(gateway *HTTPServer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gateway = gateway
}

// ProcessJobWithEnterpriseFeatures extends job processing to include remediation and export
func (s *ServerWithEnterpriseFeatures) ProcessJobWithEnterpriseFeatures(ctx context.Context, job *WorkerJob) error {
	// Process standard job (write to DB)
	if err := s.workerPool.processJob(s.repo, job); err != nil {
		return fmt.Errorf("process standard job: %w", err)
	}

	// Dispatch remediation for each anomaly
	if s.remediation != nil {
		for i, anomalyRecord := range job.anomalies {
			// Convert AnomalyRecord back to inspector.Anomaly
			anomaly := anomalyRecordToAnomaly(&anomalyRecord, job.agent)

			// Execute remediation
			result := s.remediation.ExecuteAction(ctx, anomaly)
			if !result.Success {
				s.logger.Printf("remediation failed for %s: %s", anomaly.ID, result.Message)
			} else {
				s.logger.Printf("remediation executed for %s: %s", anomaly.ID, result.Message)
			}

			// Store remediation result in AlertLog
			alertLog := &db.AlertLog{
				AnomalyRecordID: anomalyRecord.ID,
				DispatchStatus:  "completed",
			}

			if result.Success {
				alertLog.DispatchStatus = "succeeded"
			} else {
				alertLog.DispatchStatus = "failed"
				alertLog.LastError = result.Message
			}

			s.repo.DB().Create(alertLog)

			// Keep reference updated
			job.anomalies[i] = anomalyRecord
		}
	}

	// Dispatch export for each anomaly
	if s.exporter != nil {
		for _, anomalyRecord := range job.anomalies {
			anomaly := anomalyRecordToAnomaly(&anomalyRecord, job.agent)

			// Execute export to configured endpoints
			if err := s.exporter.Export(anomaly); err != nil {
				s.logger.Printf("export failed for %s: %v", anomaly.ID, err)
			} else {
				s.logger.Printf("export dispatched for %s", anomaly.ID)
			}
		}
	}

	// Broadcast to WebSocket clients if a gateway is attached.
	s.mu.RLock()
	gateway := s.gateway
	s.mu.RUnlock()
	if gateway != nil {
		for i := range job.anomalies {
			gateway.BroadcastAnomaly(&job.anomalies[i])
		}
	}

	return nil
}

// anomalyRecordToAnomaly converts a DB record back to an inspector.Anomaly for processing
func anomalyRecordToAnomaly(record *db.AnomalyRecord, agent *db.AgentNode) *inspector.Anomaly {
	// Details is stored as jsonb. A malformed or empty column must not stop
	// remediation, so decode failures yield an empty map rather than an error.
	details := map[string]interface{}{}
	if len(record.Details) > 0 {
		_ = json.Unmarshal(record.Details, &details)
	}

	return &inspector.Anomaly{
		ID:         fmt.Sprintf("%d", record.ID),
		Type:       inspector.AnomalyType(record.AnomalyType),
		Severity:   record.Severity,
		Confidence: record.Confidence,
		Port:       uint16(record.Port),
		Process: collector.ProcessInfo{
			PID:  uint32(record.ProcessPID),
			Comm: record.ProcessName,
			User: record.ProcessUser,
		},
		FirstSeen: record.FirstSeen,
		LastSeen:  record.LastSeen,
		Count:     record.OccurrenceCount,
		Resolved:  record.Resolved,
		Details:   details,
	}
}

// InitializeEnterpriseFeatures sets up remediation and export from environment variables
func InitializeEnterpriseFeatures(database *gorm.DB, allowlistRules []inspector.AllowlistEntry, agentID, siteName string) (*inspector.RemediationEngine, *StandardExporter) {
	logger := log.New(os.Stderr, "[enterprise-init] ", log.LstdFlags)

	// Initialize remediation engine
	remediationEngine := inspector.NewRemediationEngine(allowlistRules)
	logger.Println("Remediation engine initialized")

	// Initialize exporter
	exportConfig := ExportConfig{
		SlackWebhookURL: os.Getenv("SLACK_WEBHOOK_URL"),
		DatadogAPIKey:   os.Getenv("DATADOG_API_KEY"),
		SyslogEndpoint:  os.Getenv("SYSLOG_ENDPOINT"),
		AlertThreshold:  os.Getenv("EXPORT_ALERT_THRESHOLD"),
		Enabled: map[string]bool{
			"slack":   os.Getenv("EXPORT_SLACK") == "true",
			"datadog": os.Getenv("EXPORT_DATADOG") == "true",
			"cef":     os.Getenv("EXPORT_CEF") == "true",
		},
	}

	// Set defaults if not configured
	if exportConfig.AlertThreshold == "" {
		exportConfig.AlertThreshold = "high"
	}

	exporter := NewStandardExporter(exportConfig, agentID, siteName)
	logger.Printf("Exporter initialized: slack=%v, datadog=%v, cef=%v",
		exportConfig.Enabled["slack"],
		exportConfig.Enabled["datadog"],
		exportConfig.Enabled["cef"])

	return remediationEngine, exporter
}

// WorkerPoolWithEnterpriseFeatures extends worker pool to support enterprise callbacks
type WorkerPoolWithEnterpriseFeatures struct {
	*WorkerPool
	onAnomalyDetected func(context.Context, *inspector.Anomaly) error
	mu               sync.RWMutex
}

// SetAnomalyCallback registers a callback for when anomalies are detected
func (wp *WorkerPoolWithEnterpriseFeatures) SetAnomalyCallback(callback func(context.Context, *inspector.Anomaly) error) {
	wp.mu.Lock()
	defer wp.mu.Unlock()
	wp.onAnomalyDetected = callback
}

// processJobWithCallback processes jobs and calls the anomaly callback
func (wp *WorkerPoolWithEnterpriseFeatures) processJobWithCallback(ctx context.Context, repo *db.Repository, job *WorkerJob, callback func(context.Context, *inspector.Anomaly) error) error {
	// Process standard job (write to DB)
	if err := wp.processJob(repo, job); err != nil {
		return fmt.Errorf("process job: %w", err)
	}

	// Call callback for each anomaly
	if callback != nil {
		for _, anomalyRecord := range job.anomalies {
			anomaly := anomalyRecordToAnomaly(&anomalyRecord, job.agent)
			if err := callback(ctx, anomaly); err != nil {
				// Log but don't fail the job
				log.Printf("anomaly callback failed: %v", err)
			}
		}
	}

	return nil
}

// WatchRemediationStats monitors remediation engine statistics
type RemediationStatsMonitor struct {
	engine     *inspector.RemediationEngine
	ticker     *time.Ticker
	stopChan   chan struct{}
	onStats    func(map[string]interface{})
	mu         sync.RWMutex
}

// NewRemediationStatsMonitor creates a statistics monitor
func NewRemediationStatsMonitor(engine *inspector.RemediationEngine, interval time.Duration) *RemediationStatsMonitor {
	return &RemediationStatsMonitor{
		engine:   engine,
		ticker:   time.NewTicker(interval),
		stopChan: make(chan struct{}),
	}
}

// Start begins monitoring
func (m *RemediationStatsMonitor) Start(callback func(map[string]interface{})) {
	m.mu.Lock()
	m.onStats = callback
	m.mu.Unlock()

	go func() {
		for {
			select {
			case <-m.ticker.C:
				stats := map[string]interface{}{
					"timestamp": time.Now(),
					"engine":    "remediation",
				}

				m.mu.RLock()
				if m.onStats != nil {
					m.onStats(stats)
				}
				m.mu.RUnlock()

			case <-m.stopChan:
				return
			}
		}
	}()
}

// Stop halts monitoring
func (m *RemediationStatsMonitor) Stop() {
	m.ticker.Stop()
	close(m.stopChan)
}

// WatchExporterStats monitors exporter statistics
type ExporterStatsMonitor struct {
	exporter   *StandardExporter
	ticker     *time.Ticker
	stopChan   chan struct{}
	onStats    func(map[string]interface{})
	mu         sync.RWMutex
}

// NewExporterStatsMonitor creates an exporter statistics monitor
func NewExporterStatsMonitor(exporter *StandardExporter, interval time.Duration) *ExporterStatsMonitor {
	return &ExporterStatsMonitor{
		exporter: exporter,
		ticker:   time.NewTicker(interval),
		stopChan: make(chan struct{}),
	}
}

// Start begins monitoring
func (m *ExporterStatsMonitor) Start(callback func(map[string]interface{})) {
	m.mu.Lock()
	m.onStats = callback
	m.mu.Unlock()

	go func() {
		for {
			select {
			case <-m.ticker.C:
				metrics := m.exporter.GetMetrics()
				stats := map[string]interface{}{
					"timestamp": time.Now(),
					"engine":    "exporter",
					"metrics":   metrics,
				}

				m.mu.RLock()
				if m.onStats != nil {
					m.onStats(stats)
				}
				m.mu.RUnlock()

			case <-m.stopChan:
				return
			}
		}
	}()
}

// Stop halts monitoring
func (m *ExporterStatsMonitor) Stop() {
	m.ticker.Stop()
	close(m.stopChan)
}
