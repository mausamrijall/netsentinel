package db

import (
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// SetupHypertables configures TimescaleDB hypertables for time-series tables
func SetupHypertables(db *gorm.DB) error {
	// Create hypertable for snapshots partitioned by created_at
	if err := db.Exec(`
		SELECT create_hypertable(
			'snapshot_records',
			'created_at',
			if_not_exists => TRUE
		);
	`).Error; err != nil {
		// It's OK if it fails - hypertable might already exist
		fmt.Printf("Warning creating snapshot_records hypertable: %v\n", err)
	}

	// Create hypertable for anomalies partitioned by created_at
	if err := db.Exec(`
		SELECT create_hypertable(
			'anomaly_records',
			'created_at',
			if_not_exists => TRUE
		);
	`).Error; err != nil {
		// It's OK if it fails - hypertable might already exist
		fmt.Printf("Warning creating anomaly_records hypertable: %v\n", err)
	}

	// Enable compression for snapshots older than 7 days
	if err := db.Exec(`
		ALTER TABLE snapshot_records SET (
			timescaledb.compress,
			timescaledb.compress_orderby = 'created_at DESC'
		);
	`).Error; err != nil {
		fmt.Printf("Warning enabling compression on snapshots: %v\n", err)
	}

	// Enable compression for anomalies older than 7 days
	if err := db.Exec(`
		ALTER TABLE anomaly_records SET (
			timescaledb.compress,
			timescaledb.compress_orderby = 'created_at DESC'
		);
	`).Error; err != nil {
		fmt.Printf("Warning enabling compression on anomalies: %v\n", err)
	}

	// Add compression policy for snapshots (compress data older than 7 days)
	if err := db.Exec(`
		SELECT add_compression_policy(
			'snapshot_records',
			INTERVAL '7 days',
			if_not_exists => true
		);
	`).Error; err != nil {
		fmt.Printf("Warning adding compression policy to snapshots: %v\n", err)
	}

	// Add compression policy for anomalies (compress data older than 7 days)
	if err := db.Exec(`
		SELECT add_compression_policy(
			'anomaly_records',
			INTERVAL '7 days',
			if_not_exists => true
		);
	`).Error; err != nil {
		fmt.Printf("Warning adding compression policy to anomalies: %v\n", err)
	}

	// Add retention policy for snapshots (keep for 90 days)
	if err := db.Exec(`
		SELECT add_retention_policy(
			'snapshot_records',
			INTERVAL '90 days',
			if_not_exists => true
		);
	`).Error; err != nil {
		fmt.Printf("Warning adding retention policy to snapshots: %v\n", err)
	}

	// Add retention policy for anomalies (keep for 180 days)
	if err := db.Exec(`
		SELECT add_retention_policy(
			'anomaly_records',
			INTERVAL '180 days',
			if_not_exists => true
		);
	`).Error; err != nil {
		fmt.Printf("Warning adding retention policy to anomalies: %v\n", err)
	}

	// Create useful indexes
	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_snapshots_agent_time
		ON snapshot_records (agent_node_id, created_at DESC)
		WHERE status IS NULL;
	`).Error; err != nil {
		fmt.Printf("Warning creating snapshot index: %v\n", err)
	}

	if err := db.Exec(`
		CREATE INDEX IF NOT EXISTS idx_anomalies_host_type_severity
		ON anomaly_records (host_id, anomaly_type, severity, created_at DESC)
		WHERE resolved = FALSE;
	`).Error; err != nil {
		fmt.Printf("Warning creating anomaly index: %v\n", err)
	}

	return nil
}

// Repository provides database operations
type Repository struct {
	db *gorm.DB
}

// NewRepository creates a new repository
func NewRepository(db *gorm.DB) *Repository {
	return &Repository{db: db}
}

// DB exposes the underlying handle for callers that need to build queries the
// repository does not wrap, such as the reporting and gateway layers.
func (r *Repository) DB() *gorm.DB {
	return r.db
}

// CreateOrUpdateAgent creates or updates an agent node
func (r *Repository) CreateOrUpdateAgent(agent *AgentNode) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "agent_id"}},
		UpdateAll: true,
	}).Create(agent).Error
}

// BatchInsertSnapshots inserts multiple snapshots efficiently
func (r *Repository) BatchInsertSnapshots(snapshots []SnapshotRecord, batchSize int) error {
	if len(snapshots) == 0 {
		return nil
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	return r.db.Clauses(clause.OnConflict{
		DoNothing: true,
	}).CreateInBatches(snapshots, batchSize).Error
}

// BatchInsertAnomalies inserts multiple anomalies efficiently
func (r *Repository) BatchInsertAnomalies(anomalies []AnomalyRecord, batchSize int) error {
	if len(anomalies) == 0 {
		return nil
	}
	if batchSize <= 0 {
		batchSize = 500
	}
	return r.db.CreateInBatches(anomalies, batchSize).Error
}

// GetAnomalies retrieves anomalies with filters
func (r *Repository) GetAnomalies(hostID string, limit int, unresolved bool) ([]AnomalyRecord, error) {
	var anomalies []AnomalyRecord
	query := r.db

	if hostID != "" {
		query = query.Where("host_id = ?", hostID)
	}
	if unresolved {
		query = query.Where("resolved = ?", false)
	}

	query = query.Order("created_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}

	if err := query.Find(&anomalies).Error; err != nil {
		return nil, err
	}
	return anomalies, nil
}

// GetLatestSnapshot retrieves the most recent snapshot for an agent
func (r *Repository) GetLatestSnapshot(agentID string) (*SnapshotRecord, error) {
	var snapshot SnapshotRecord
	if err := r.db.
		Where("host_id = ?", agentID).
		Order("created_at DESC").
		First(&snapshot).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &snapshot, nil
}

// ResolveAnomaly marks an anomaly as resolved
func (r *Repository) ResolveAnomaly(anomalyID uint) error {
	now := time.Now()
	return r.db.Model(&AnomalyRecord{}).
		Where("id = ?", anomalyID).
		Updates(map[string]interface{}{
			"resolved":    true,
			"resolved_at": now,
		}).Error
}

// GetPolicyVersion retrieves the latest policy version
func (r *Repository) GetPolicyVersion(policyType string) (*PolicyVersion, error) {
	var policy PolicyVersion
	if err := r.db.
		Where("type = ?", policyType).
		Order("version DESC").
		First(&policy).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &policy, nil
}

// SavePolicyVersion saves a new policy version
func (r *Repository) SavePolicyVersion(policy *PolicyVersion) error {
	return r.db.Create(policy).Error
}
