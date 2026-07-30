package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"gorm.io/gorm"
	"netsentinel/internal/db"
)

// Server handles agent telemetry submissions
type Server struct {
	db          *gorm.DB
	repo        *db.Repository
	authMgr     *AuthManager
	workerPool  *WorkerPool
	httpAddr    string
	grpcAddr    string
	mu          sync.RWMutex
	running     bool
}

// WorkerPool handles async telemetry processing
type WorkerPool struct {
	workers   int
	jobChan   chan WorkerJob
	wg        sync.WaitGroup
	ctx       context.Context
	cancel    context.CancelFunc
}

// WorkerJob represents a telemetry write job
type WorkerJob struct {
	agent      *db.AgentNode
	snapshot   *db.SnapshotRecord
	anomalies  []db.AnomalyRecord
	callback   chan error
}

// NewServer creates a new telemetry server
func NewServer(database *gorm.DB, httpAddr, grpcAddr string) *Server {
	repo := db.NewRepository(database)
	authMgr := NewAuthManager()

	ctx, cancel := context.WithCancel(context.Background())
	pool := &WorkerPool{
		workers: 8,
		jobChan: make(chan WorkerJob, 1000),
		ctx:     ctx,
		cancel:  cancel,
	}

	return &Server{
		db:         database,
		repo:       repo,
		authMgr:    authMgr,
		workerPool: pool,
		httpAddr:   httpAddr,
		grpcAddr:   grpcAddr,
	}
}

// Start initializes the server and worker pool
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.running {
		return fmt.Errorf("server already running")
	}

	// Setup TimescaleDB hypertables
	if err := db.SetupHypertables(s.db); err != nil {
		return fmt.Errorf("setup hypertables: %w", err)
	}

	// Start worker pool
	if err := s.workerPool.Start(s.repo); err != nil {
		return fmt.Errorf("start workers: %w", err)
	}

	s.running = true
	return nil
}

// Stop gracefully shuts down the server
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.running {
		return nil
	}

	s.workerPool.Stop()
	s.running = false
	return nil
}

// SubmitTelemetry processes incoming agent telemetry
func (s *Server) SubmitTelemetry(ctx context.Context, agentID string, snapshot *db.SnapshotRecord, anomalies []db.AnomalyRecord) error {
	// Get or create agent
	agent := &db.AgentNode{
		AgentID:  agentID,
		Hostname: snapshot.HostID,
		Status:   "active",
		LastSeen: time.Now(),
	}

	if err := s.repo.CreateOrUpdateAgent(agent); err != nil {
		return fmt.Errorf("create agent: %w", err)
	}

	snapshot.AgentNodeID = agent.ID

	// Submit to worker pool
	job := WorkerJob{
		agent:     agent,
		snapshot:  snapshot,
		anomalies: anomalies,
		callback:  make(chan error, 1),
	}

	select {
	case s.workerPool.jobChan <- job:
		// Wait for job completion or timeout
		select {
		case err := <-job.callback:
			return err
		case <-time.After(10 * time.Second):
			return fmt.Errorf("telemetry processing timeout")
		case <-ctx.Done():
			return ctx.Err()
		}
	case <-ctx.Done():
		return ctx.Err()
	default:
		return fmt.Errorf("worker pool full")
	}
}

// GetStatus returns server status
func (s *Server) GetStatus() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return map[string]interface{}{
		"running":     s.running,
		"httpAddr":    s.httpAddr,
		"grpcAddr":    s.grpcAddr,
		"workerPool":  s.workerPool.GetStatus(),
	}
}

// WorkerPool methods

// Start initializes the worker pool
func (wp *WorkerPool) Start(repo *db.Repository) error {
	for i := 0; i < wp.workers; i++ {
		wp.wg.Add(1)
		go wp.workerLoop(repo)
	}
	return nil
}

// Stop gracefully shuts down the worker pool
func (wp *WorkerPool) Stop() {
	wp.cancel()
	wp.wg.Wait()
	close(wp.jobChan)
}

// workerLoop processes jobs from the queue
func (wp *WorkerPool) workerLoop(repo *db.Repository) {
	defer wp.wg.Done()

	for {
		select {
		case job, ok := <-wp.jobChan:
			if !ok {
				return
			}
			job.callback <- wp.processJob(repo, &job)
		case <-wp.ctx.Done():
			return
		}
	}
}

// processJob writes snapshot and anomalies to database
func (wp *WorkerPool) processJob(repo *db.Repository, job *WorkerJob) error {
	// Write snapshot
	if err := repo.db.Create(job.snapshot).Error; err != nil {
		return fmt.Errorf("insert snapshot: %w", err)
	}

	// Batch write anomalies if any
	if len(job.anomalies) > 0 {
		for i := range job.anomalies {
			job.anomalies[i].AgentNodeID = job.agent.ID
		}
		if err := repo.BatchInsertAnomalies(job.anomalies, 500); err != nil {
			return fmt.Errorf("batch insert anomalies: %w", err)
		}
	}

	return nil
}

// GetStatus returns pool status
func (wp *WorkerPool) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"workers":  wp.workers,
		"queueLen": len(wp.jobChan),
	}
}

// ParseSnapshotJSON parses JSON snapshot data into SnapshotRecord
func ParseSnapshotJSON(data []byte) (*db.SnapshotRecord, error) {
	var snapshot map[string]interface{}
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}

	record := &db.SnapshotRecord{
		Timestamp: time.Now(),
		Data:      data,
	}

	// Extract basic fields
	if hostID, ok := snapshot["host_id"].(string); ok {
		record.HostID = hostID
	}
	if seqNo, ok := snapshot["sequence_no"].(float64); ok {
		record.SequenceNo = int64(seqNo)
	}
	if hash, ok := snapshot["hash"].(string); ok {
		record.SnapshotHash = hash
	}

	return record, nil
}

// ParseAnomalyJSON parses JSON anomaly data into AnomalyRecord
func ParseAnomalyJSON(data []byte) (*db.AnomalyRecord, error) {
	var anomaly map[string]interface{}
	if err := json.Unmarshal(data, &anomaly); err != nil {
		return nil, fmt.Errorf("parse json: %w", err)
	}

	record := &db.AnomalyRecord{
		CreatedAt: time.Now(),
		Details:   data,
	}

	// Extract fields
	if id, ok := anomaly["id"].(string); ok {
		record.AnomalyType = id // Store ID as anomaly type for tracking
	}
	if severity, ok := anomaly["severity"].(string); ok {
		record.Severity = severity
	}
	if confidence, ok := anomaly["confidence"].(float64); ok {
		record.Confidence = confidence
	}
	if port, ok := anomaly["port"].(float64); ok {
		record.Port = int(port)
	}

	return record, nil
}

// HealthCheck verifies server and database connectivity
func (s *Server) HealthCheck(ctx context.Context) error {
	// Check database connection
	sqlDB, err := s.db.DB()
	if err != nil {
		return fmt.Errorf("db connection: %w", err)
	}

	if err := sqlDB.PingContext(ctx); err != nil {
		return fmt.Errorf("db ping: %w", err)
	}

	return nil
}
