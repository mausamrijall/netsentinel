package inspector

import (
	"time"

	"netsentinel/internal/collector"
)

// NginxRoute represents a single declared route in Nginx configuration
type NginxRoute struct {
	Listen     uint16   // Port Nginx listens on
	ServerName string   // Server name / virtual host
	Location   string   // Path pattern (e.g., /api/v1/*)
	ProxyPass  string   // Upstream target (http://backend:8080, etc.)
	Upstream   string   // Upstream block name
	Methods    []string // ["GET", "POST", etc.]
	ConfigPath string   // File where route was declared
	LineNo     int      // Line number in config
}

// UpstreamServer represents a backend server in an upstream block
type UpstreamServer struct {
	Addr        string        // 127.0.0.1:8080, unix:/tmp/sock
	Port        uint16        // 8080 (if TCP)
	IsUnix      bool          // true if unix socket
	Weight      int           // Load balancing weight
	MaxFails    int           // fail detection threshold
	FailTimeout time.Duration // fail timeout
}

// NginxModel represents the current Nginx configuration state
type NginxModel struct {
	ListenPorts   map[uint16]bool              // Ports Nginx listens on (e.g., 80, 443)
	Routes        []NginxRoute                 // All declared routes
	UpstreamMap   map[string][]UpstreamServer  // upstream_name -> servers
	ReloadTime    time.Time                    // When config was last reloaded
	LastAccessLog int64                        // Byte offset of last processed access log
}

// AnomalyType classifies the type of detected anomaly
type AnomalyType string

const (
	AnomalyUnmappedPort       AnomalyType = "unmapped_port"         // Port not in declared routes
	AnomalyWildcardBinding    AnomalyType = "wildcard_binding"      // Binding to 0.0.0.0 or ::
	AnomalyUnknownProcess     AnomalyType = "unknown_process"       // Process not in approved list
	AnomalyShadowEndpoint     AnomalyType = "shadow_endpoint"       // Direct access bypassing proxy
	AnomalyProcessChange      AnomalyType = "process_change"        // Binary/user changed
	AnomalyRapidFlap          AnomalyType = "rapid_flap"            // Port opened/closed rapidly
	AnomalyPrivilegeEsc       AnomalyType = "privilege_escalation"  // Process elevated UID
	AnomalyHighRiskPort       AnomalyType = "high_risk_port"        // Database/admin port exposed
)

// Anomaly represents a detected security or operational issue
type Anomaly struct {
	ID          string                 // Unique anomaly ID
	Type        AnomalyType            // Type of anomaly
	Severity    string                 // "critical", "high", "medium", "low"
	Confidence  float64                // 0.0 - 1.0 confidence score
	Socket      collector.SocketBinding // The socket in question
	Process     collector.ProcessInfo   // Process owning the socket
	Port        uint16                 // Listened port
	ExpectedUse string                 // Description of expected use (if known)
	Details     map[string]interface{} // Additional context
	FirstSeen   time.Time              // When anomaly first detected
	LastSeen    time.Time              // Last occurrence
	Count       int                    // Number of occurrences
	Resolved    bool                   // Whether anomaly was resolved
	ResolvedAt  *time.Time             // When resolved
}

// AnomalyAlert wraps anomalies for dispatch to ingestion server
type AnomalyAlert struct {
	HostID      string      // Host identifier
	Timestamp   time.Time   // When alert was generated
	Anomalies   []Anomaly   // Detected anomalies
	SnapshotSeq uint64      // Sequence number of snapshot that triggered alert
	Confidence  float64     // Overall alert confidence
}

// AllowlistEntry defines approved processes and ports
type AllowlistEntry struct {
	BinaryPath string   // /usr/bin/nginx
	User       string   // "www-data"
	Ports      []uint16 // Approved ports
	AllowAll   bool     // Allow all ports for this binary/user
	Notes      string   // Documentation
}

// High-risk ports (databases, admin services, etc.)
var HighRiskPorts = map[uint16]string{
	3306:  "MySQL",
	5432:  "PostgreSQL",
	6379:  "Redis",
	6380:  "Redis",
	7000:  "Redis Cluster",
	9042:  "Cassandra",
	27017: "MongoDB",
	27018: "MongoDB",
	27019: "MongoDB",
	9200:  "Elasticsearch",
	9300:  "Elasticsearch",
	8086:  "InfluxDB",
	5984:  "CouchDB",
	2181:  "ZooKeeper",
	9090:  "Prometheus",
	8080:  "Admin Panel",
	8081:  "Admin Panel",
	8443:  "Admin Panel",
	9000:  "Admin Panel",
}
