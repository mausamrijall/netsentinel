package db

import (
	"database/sql/driver"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// AgentNode represents a registered monitoring agent
type AgentNode struct {
	ID        uint                   `gorm:"primaryKey"`
	AgentID   string                 `gorm:"uniqueIndex;size:255"`
	Hostname  string                 `gorm:"index;size:255"`
	APIKey    string                 `gorm:"uniqueIndex;size:255"`
	Status    string                 `gorm:"index;size:50"` // "active", "inactive", "error"
	FirstSeen time.Time
	LastSeen  time.Time
	Metadata  datatypes.JSONType     `gorm:"type:jsonb;default:'{}'"` // Additional metadata
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SnapshotRecord stores socket inventory snapshots
type SnapshotRecord struct {
	ID              uint                   `gorm:"primaryKey"`
	AgentNodeID     uint                   `gorm:"index"`
	AgentNode       *AgentNode             `gorm:"foreignKey:AgentNodeID"`
	HostID          string                 `gorm:"index;size:255"`
	SequenceNo      int64                  `gorm:"index"`
	Timestamp       time.Time              `gorm:"index"`
	SnapshotHash    string                 `gorm:"uniqueIndex:snapshot_hash;size:255"`
	SocketsCount    int
	ProcessesCount  int
	Data            datatypes.JSONType     `gorm:"type:jsonb"` // Full snapshot JSON
	CreatedAt       time.Time              `gorm:"index"`
}

// AnomalyRecord stores detected security anomalies
type AnomalyRecord struct {
	ID              uint                   `gorm:"primaryKey"`
	AgentNodeID     uint                   `gorm:"index"`
	AgentNode       *AgentNode             `gorm:"foreignKey:AgentNodeID"`
	HostID          string                 `gorm:"index;size:255"`
	AnomalyType     string                 `gorm:"index;size:100"` // "unmapped_port", etc.
	Severity        string                 `gorm:"index;size:50"`  // "critical", "high", "medium", "low"
	Confidence      float64
	Port            int                    `gorm:"index"`
	ProcessName     string                 `gorm:"size:255"`
	ProcessPID      int
	ProcessUser     string                 `gorm:"size:100"`
	FirstSeen       time.Time              `gorm:"index"`
	LastSeen        time.Time
	OccurrenceCount int
	Resolved        bool                   `gorm:"index"`
	ResolvedAt      *time.Time
	Details         datatypes.JSONType     `gorm:"type:jsonb;default:'{}'"` // Additional context
	CreatedAt       time.Time              `gorm:"index"`
	UpdatedAt       time.Time
}

// AllowlistRule defines approved processes and ports
type AllowlistRule struct {
	ID          uint                   `gorm:"primaryKey"`
	AgentNodeID uint                   `gorm:"index"`
	AgentNode   *AgentNode             `gorm:"foreignKey:AgentNodeID"`
	BinaryPath  string                 `gorm:"index;size:255"`
	User        string                 `gorm:"index;size:100"`
	AllowAllPorts bool
	Ports       datatypes.JSONType     `gorm:"type:jsonb;default:'[]'"` // JSON array of ports
	Notes       string                 `gorm:"type:text"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// PolicyVersion tracks security policies
type PolicyVersion struct {
	ID        uint                   `gorm:"primaryKey"`
	Version   int64                  `gorm:"uniqueIndex"`
	Type      string                 `gorm:"index;size:100"` // "allowlist", "rules", etc.
	Content   datatypes.JSONType     `gorm:"type:jsonb"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AlertLog stores alert dispatch attempts
type AlertLog struct {
	ID              uint      `gorm:"primaryKey"`
	AnomalyRecordID uint      `gorm:"index"`
	AnomalyRecord   *AnomalyRecord `gorm:"foreignKey:AnomalyRecordID"`
	DispatchStatus  string    `gorm:"index;size:50"` // "pending", "sent", "failed"
	Retries         int
	LastError       string    `gorm:"type:text"`
	DispatchedAt    *time.Time
	CreatedAt       time.Time
}

// TableName overrides default table naming
func (AgentNode) TableName() string {
	return "agent_nodes"
}

func (SnapshotRecord) TableName() string {
	return "snapshot_records"
}

func (AnomalyRecord) TableName() string {
	return "anomaly_records"
}

func (AllowlistRule) TableName() string {
	return "allowlist_rules"
}

func (PolicyVersion) TableName() string {
	return "policy_versions"
}

func (AlertLog) TableName() string {
	return "alert_logs"
}

// ExportAsCSV converts snapshot to CSV format (fixes Bug 1.2: CSV export)
func (sr *SnapshotRecord) ExportAsCSV() string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	defer w.Flush()

	// Header section
	w.Write([]string{"NetSentinel Process Snapshot"})
	w.Write([]string{})
	w.Write([]string{"Host ID", sr.HostID})
	w.Write([]string{"Timestamp", sr.Timestamp.Format("2006-01-02 15:04:05")})
	w.Write([]string{"Sequence No", fmt.Sprintf("%d", sr.SequenceNo)})
	w.Write([]string{"Sockets Count", fmt.Sprintf("%d", sr.SocketsCount)})
	w.Write([]string{"Processes Count", fmt.Sprintf("%d", sr.ProcessesCount)})
	w.Write([]string{})

	// Socket data section
	w.Write([]string{"Protocol", "Local Address", "Local Port", "Remote Address", "Remote Port", "State", "Process Name"})

	// Parse and write socket data
	if len(sr.Data) > 0 {
		var snapData map[string]interface{}
		if err := json.Unmarshal(sr.Data, &snapData); err == nil {
			if sockets, ok := snapData["sockets"].([]interface{}); ok && len(sockets) > 0 {
				for _, s := range sockets {
					if socket, ok := s.(map[string]interface{}); ok {
						protocol := "N/A"
						if p, ok := socket["protocol"]; ok {
							protocol = fmt.Sprintf("%v", p)
						}
						localAddr := "N/A"
						if a, ok := socket["local_address"]; ok {
							localAddr = fmt.Sprintf("%v", a)
						}
						localPort := "N/A"
						if p, ok := socket["local_port"]; ok {
							localPort = fmt.Sprintf("%v", p)
						}
						remoteAddr := "N/A"
						if a, ok := socket["remote_address"]; ok {
							remoteAddr = fmt.Sprintf("%v", a)
						}
						remotePort := "N/A"
						if p, ok := socket["remote_port"]; ok {
							remotePort = fmt.Sprintf("%v", p)
						}
						state := "N/A"
						if s, ok := socket["state"]; ok {
							state = fmt.Sprintf("%v", s)
						}
						process := "N/A"
						if pn, ok := socket["process_name"]; ok {
							process = fmt.Sprintf("%v", pn)
						}

						w.Write([]string{protocol, localAddr, localPort, remoteAddr, remotePort, state, process})
					}
				}
			} else {
				// No sockets in data
				w.Write([]string{"(no socket data)", "", "", "", "", "", ""})
			}
		} else {
			// JSON parse error
			w.Write([]string{"(error parsing data)", "", "", "", "", "", ""})
		}
	} else {
		// Empty data
		w.Write([]string{"(no data)", "", "", "", "", "", ""})
	}

	return buf.String()
}

// Scan implements sql.Scanner interface for JSONB
func (j datatypes.JSONType) Scan(value interface{}) error {
	return j.Scan(value)
}

// Value implements driver.Valuer interface
func (j datatypes.JSONType) Value() (driver.Value, error) {
	return j.Value()
}

// MigrationModels returns all models for AutoMigrate
func MigrationModels() []interface{} {
	return []interface{}{
		&AgentNode{},
		&SnapshotRecord{},
		&AnomalyRecord{},
		&AllowlistRule{},
		&PolicyVersion{},
		&AlertLog{},
	}
}
