# Phase 2: Correlation Engine — Route Inspection & Anomaly Detection

## Overview

The Correlation Engine consumes socket snapshots from the Core Agent and compares them against the declared public routes (Nginx configurations) to identify shadow API endpoints, unmapped listeners, and unauthorized socket activity. It runs on the same host as the agent and builds an in-memory evaluation model of expected vs. actual network topology.

**Key Responsibilities:**
- Parse Nginx configuration files (`/etc/nginx/sites-enabled/*`, `/etc/nginx/conf.d/*`)
- Extract all declared upstream servers, proxy_pass targets, and listen directives
- Tail Nginx access logs to track legitimate route activity
- Evaluate each collected socket against the declared routes
- Detect anomalies: unmapped ports, 0.0.0.0 bindings, process restarts, shadow endpoints
- Emit structured anomaly alerts for upstream consumption by the Ingestion Server

---

## Architecture

### Module Structure

```
internal/inspector/
├── nginx.go          # Nginx config parser and log tailer
├── evaluator.go      # Anomaly detection and correlation logic
├── types.go          # Data types for routes, anomalies, alerts
└── inspector.go      # Orchestration and event dispatch
```

### Data Flow

```
+------------------+         +------------------+         +------------------+
| /etc/nginx/       |         | /var/log/nginx/  |         | In-Memory        |
| sites-enabled/*   | ------> | access.log       | ------> | Route Model      |
| /etc/nginx/       |         | error.log        |         | + Activity Map   |
| conf.d/*          |         +------------------+         +------------------+
+------------------+
       |
       v
+------------------------------------------+
| Nginx Inspector                         |
| - Parse upstream directives             |
| - Extract proxy_pass targets            |
| - Track listen ports                    |
| - Tail access logs for route hits       |
+------------------------------------------+
       |
       v
[SocketSnapshot from Phase 1]
       |
       v
+------------------------------------------+
| Correlation Engine                      |
| - For each socket in snapshot:          |
|   1. Is port in declared routes?        |
|   2. Is binding to 0.0.0.0 or ::?       |
|   3. Is process on approved list?       |
|   4. Has socket been seen before?       |
|   5. What user owns the process?        |
+------------------------------------------+
       |
       v
+------------------------------------------+
| Anomaly Detection Engine                |
| - Flag unmapped ports                   |
| - Flag unauthorized bindings            |
| - Flag process anomalies (binary changed)|
| - Flag shadow endpoints                 |
| - Generate alert with confidence score  |
+------------------------------------------+
       |
       v
+------------------------------------------+
| Alert Queue (Async Dispatch)            |
| [Ready for Phase 3 ingestion]           |
+------------------------------------------+
```

---

## Implementation Details

### 1. Types Definition (`types.go`)

Define data structures for route models and anomalies:

```go
package inspector

import "time"

// NginxRoute represents a single declared route in Nginx configuration
type NginxRoute struct {
	Listen      uint16   // Port Nginx listens on
	ServerName  string   // Server name / virtual host
	Location    string   // Path pattern (e.g., /api/v1/*)
	ProxyPass   string   // Upstream target (http://backend:8080, etc.)
	Upstream    string   // Upstream block name
	Methods     []string // ["GET", "POST", etc.]
	ConfigPath  string   // File where route was declared
	LineNo      int      // Line number in config
}

// UpstreamServer represents a backend server in an upstream block
type UpstreamServer struct {
	Addr       string // 127.0.0.1:8080, unix:/tmp/sock
	Port       uint16 // 8080 (if TCP)
	IsUnix     bool   // true if unix socket
	Weight     int    // Load balancing weight
	MaxFails   int    // fail detection threshold
	FailTimeout time.Duration
}

// NginxModel represents the current Nginx configuration state
type NginxModel struct {
	ListenPorts   map[uint16]bool           // Ports Nginx listens on (e.g., 80, 443)
	Routes        []NginxRoute              // All declared routes
	UpstreamMap   map[string][]UpstreamServer // upstream_name -> servers
	ReloadTime    time.Time                 // When config was last reloaded
	LastAccessLog int64                     // Byte offset of last processed access log
}

// AnomalyType classifies the type of detected anomaly
type AnomalyType string

const (
	AnomalyUnmappedPort    AnomalyType = "unmapped_port"     // Port not in declared routes
	AnomalyWildcardBinding AnomalyType = "wildcard_binding"  // Binding to 0.0.0.0 or ::
	AnomalyUnknownProcess  AnomalyType = "unknown_process"   // Process not in approved list
	AnomalyShadowEndpoint  AnomalyType = "shadow_endpoint"   // Direct access bypassing proxy
	AnomalyProcessChange   AnomalyType = "process_change"    // Binary/user changed
	AnomalyRapidFlap       AnomalyType = "rapid_flap"        // Port opened/closed rapidly
	AnomalyPrivilegeEsc    AnomalyType = "privilege_escalation" // Process elevated UID
)

// Anomaly represents a detected security or operational issue
type Anomaly struct {
	ID            string      // Unique anomaly ID
	Type          AnomalyType // Type of anomaly
	Severity      string      // "critical", "high", "medium", "low"
	Confidence    float64     // 0.0 - 1.0 confidence score
	Socket        SocketBinding // The socket in question
	Process       ProcessInfo // Process owning the socket
	Port          uint16      // Listened port
	ExpectedUse   string      // Description of expected use (if known)
	Details       map[string]interface{} // Additional context
	FirstSeen     time.Time   // When anomaly first detected
	LastSeen      time.Time   // Last occurrence
	Count         int         // Number of occurrences
	Resolved      bool        // Whether anomaly was resolved
	ResolvedAt    time.Time   // When resolved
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
	BinaryPath string      // /usr/bin/nginx
	User       string      // "www-data"
	Ports      []uint16    // Approved ports
	AllowAll   bool        // Allow all ports for this binary/user
	Notes      string      // Documentation
}
```

### 2. Nginx Inspector (`nginx.go`)

Parse Nginx configs and extract routes:

```go
package inspector

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// NginxInspector parses Nginx configurations and monitors activity
type NginxInspector struct {
	configDirs   []string  // Paths to scan: /etc/nginx/sites-enabled, /etc/nginx/conf.d
	logPath      string    // /var/log/nginx/access.log
	model        *NginxModel
	modelMu      sync.RWMutex
}

// NewNginxInspector creates a new Nginx inspector
func NewNginxInspector(configDirs []string, logPath string) *NginxInspector {
	return &NginxInspector{
		configDirs: configDirs,
		logPath:    logPath,
		model: &NginxModel{
			ListenPorts: make(map[uint16]bool),
			Routes:      []NginxRoute{},
			UpstreamMap: make(map[string][]UpstreamServer),
			ReloadTime:  time.Now(),
		},
	}
}

// LoadConfig parses all Nginx config files and builds the route model
func (ni *NginxInspector) LoadConfig(ctx context.Context) error {
	ni.modelMu.Lock()
	defer ni.modelMu.Unlock()

	ni.model = &NginxModel{
		ListenPorts: make(map[uint16]bool),
		Routes:      []NginxRoute{},
		UpstreamMap: make(map[string][]UpstreamServer),
		ReloadTime:  time.Now(),
	}

	for _, configDir := range ni.configDirs {
		if err := ni.parseDir(configDir); err != nil {
			return fmt.Errorf("parse %s: %w", configDir, err)
		}
	}

	return nil
}

// parseDir recursively parses all .conf files in a directory
func (ni *NginxInspector) parseDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() {
			ni.parseDir(path)
		} else if strings.HasSuffix(entry.Name(), ".conf") {
			if err := ni.parseFile(path); err != nil {
				fmt.Fprintf(os.Stderr, "parse %s: %v\n", path, err)
			}
		}
	}

	return nil
}

// parseFile parses a single Nginx config file
func (ni *NginxInspector) parseFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)

	var (
		lineNo        = 0
		upstreamName  string
		serverBlock   *NginxRoute
		inUpstream    bool
		inServer      bool
	)

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse upstream blocks
		if strings.HasPrefix(line, "upstream ") {
			upstreamName = extractValue(line, "upstream", "{")
			inUpstream = true
			ni.model.UpstreamMap[upstreamName] = []UpstreamServer{}
			continue
		}

		if inUpstream {
			if strings.HasPrefix(line, "server ") {
				ni.parseUpstreamServer(&ni.model.UpstreamMap[upstreamName], line)
			}
			if strings.Contains(line, "}") {
				inUpstream = false
			}
			continue
		}

		// Parse server blocks
		if strings.HasPrefix(line, "server ") && strings.Contains(line, "{") {
			inServer = true
			serverBlock = &NginxRoute{ConfigPath: path, LineNo: lineNo}
			continue
		}

		if inServer && serverBlock != nil {
			if strings.HasPrefix(line, "listen ") {
				ni.parseListenDirective(serverBlock, line)
			}
			if strings.HasPrefix(line, "server_name ") {
				serverBlock.ServerName = extractValue(line, "server_name", ";")
			}
			if strings.HasPrefix(line, "location ") {
				ni.parseLocationBlock(serverBlock, line)
			}
			if strings.Contains(line, "}") && !strings.HasPrefix(line, "location") {
				inServer = false
				if serverBlock.Listen > 0 {
					ni.model.Routes = append(ni.model.Routes, *serverBlock)
				}
				serverBlock = nil
			}
		}
	}

	return scanner.Err()
}

// parseListenDirective extracts the port from "listen 80;" or "listen [::]:443 ssl;"
func (ni *NginxInspector) parseListenDirective(route *NginxRoute, line string) {
	// Remove trailing semicolon and "listen" keyword
	addr := strings.TrimPrefix(strings.TrimSuffix(line, ";"), "listen")
	addr = strings.TrimSpace(addr)

	// Remove flags like "ssl", "default_server"
	fields := strings.Fields(addr)
	addrPart := fields[0]

	// Parse port: could be "80", "[::]:443", "127.0.0.1:8080"
	if strings.Contains(addrPart, ":") {
		parts := strings.Split(addrPart, ":")
		portStr := parts[len(parts)-1]
		portStr = strings.Trim(portStr, "[]")
		if port, err := parsePort(portStr); err == nil {
			route.Listen = port
			ni.model.ListenPorts[port] = true
		}
	} else {
		// Just a port number
		if port, err := parsePort(addrPart); err == nil {
			route.Listen = port
			ni.model.ListenPorts[port] = true
		}
	}
}

// parseLocationBlock extracts location path and proxy_pass from a location block
func (ni *NginxInspector) parseLocationBlock(route *NginxRoute, line string) {
	// Extract location path: "location /api/v1 {" -> "/api/v1"
	location := strings.TrimPrefix(strings.TrimSuffix(line, "{"), "location")
	location = strings.TrimSpace(location)
	location = strings.TrimPrefix(location, "~")
	location = strings.TrimSpace(location)
	if location == "/" {
		location = "/"
	}
	route.Location = location
}

// parseUpstreamServer extracts a backend server from upstream block
func (ni *NginxInspector) parseUpstreamServer(servers *[]UpstreamServer, line string) {
	// Format: "server 127.0.0.1:8080 weight=2;"
	line = strings.TrimPrefix(strings.TrimSuffix(line, ";"), "server")
	line = strings.TrimSpace(line)

	server := UpstreamServer{}

	fields := strings.Fields(line)
	if len(fields) > 0 {
		addrPart := fields[0]
		server.Addr = addrPart

		// Parse port
		if strings.Contains(addrPart, ":") {
			parts := strings.Split(addrPart, ":")
			portStr := parts[len(parts)-1]
			portStr = strings.Trim(portStr, "[]")
			if port, err := parsePort(portStr); err == nil {
				server.Port = port
			}
		}

		// Parse additional params (weight, max_fails, fail_timeout)
		for i := 1; i < len(fields); i++ {
			if strings.HasPrefix(fields[i], "weight=") {
				fmt.Sscanf(fields[i], "weight=%d", &server.Weight)
			}
			if strings.HasPrefix(fields[i], "max_fails=") {
				fmt.Sscanf(fields[i], "max_fails=%d", &server.MaxFails)
			}
		}
	}

	*servers = append(*servers, server)
}

// parsePort converts a port string to uint16
func parsePort(portStr string) (uint16, error) {
	var port int
	_, err := fmt.Sscanf(portStr, "%d", &port)
	if err != nil || port < 0 || port > 65535 {
		return 0, fmt.Errorf("invalid port: %s", portStr)
	}
	return uint16(port), nil
}

// extractValue extracts a value between keywords, e.g., "upstream myname {" -> "myname"
func extractValue(line, prefix, suffix string) string {
	line = strings.TrimPrefix(line, prefix)
	if idx := strings.Index(line, suffix); idx >= 0 {
		line = line[:idx]
	}
	return strings.TrimSpace(line)
}

// GetModel returns the current Nginx model
func (ni *NginxInspector) GetModel() *NginxModel {
	ni.modelMu.RLock()
	defer ni.modelMu.RUnlock()
	return ni.model
}

// TailAccessLog monitors Nginx access logs for route activity
// Returns a channel that emits route hit events
func (ni *NginxInspector) TailAccessLog(ctx context.Context) (<-chan RouteHit, error) {
	hitChan := make(chan RouteHit, 100)

	go func() {
		defer close(hitChan)
		f, err := os.Open(ni.logPath)
		if err != nil {
			return
		}
		defer f.Close()

		// Seek to end initially (or resume from last offset)
		f.Seek(0, 2)

		scanner := bufio.NewScanner(f)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			if scanner.Scan() {
				line := scanner.Text()
				if hit := parseAccessLogLine(line); hit != nil {
					select {
					case hitChan <- *hit:
					case <-ctx.Done():
						return
					}
				}
			}

			// Check for log rotation
			time.Sleep(500 * time.Millisecond)
		}
	}()

	return hitChan, nil
}

// RouteHit represents a single access log entry
type RouteHit struct {
	Timestamp  time.Time
	RemoteAddr string
	Method     string
	Path       string
	Status     int
	BytesSent  int64
}

// parseAccessLogLine extracts route hit information from access log
// Format: 192.168.1.1 - - [30/Jul/2026:12:34:56 +0000] "GET /api/v1/users HTTP/1.1" 200 1234
func parseAccessLogLine(line string) *RouteHit {
	// Simplified parser; production version should handle nginx $http_x_forwarded_for, etc.
	// Regex: (\S+) \S+ \S+ \[(.*?)\] "(\w+) (\S+).*?" (\d+) (\d+)
	re := regexp.MustCompile(`^(\S+) \S+ \S+ \[(.*?)\] "(\w+) (\S+).*?" (\d+) (\d+)`)
	matches := re.FindStringSubmatch(line)
	if len(matches) < 7 {
		return nil
	}

	hit := &RouteHit{
		RemoteAddr: matches[1],
		Method:     matches[3],
		Path:       matches[4],
		Status:     parseIntDefault(matches[5], 0),
		BytesSent:  int64(parseIntDefault(matches[6], 0)),
	}

	// Parse timestamp: "30/Jul/2026:12:34:56 +0000"
	if ts, err := time.Parse("02/Jan/2006:15:04:05 -0700", matches[2]); err == nil {
		hit.Timestamp = ts
	}

	return hit
}

func parseIntDefault(s string, def int) int {
	var val int
	if _, err := fmt.Sscanf(s, "%d", &val); err != nil {
		return def
	}
	return val
}
```

### 3. Anomaly Evaluator (`evaluator.go`)

Correlate sockets against routes and detect anomalies:

```go
package inspector

import (
	"fmt"
	"sync"
	"time"

	"github.com/mgo-framework/mgo/internal/collector"
)

// Evaluator detects anomalies by correlating sockets against declared routes
type Evaluator struct {
	inspector   *NginxInspector
	allowlist   []AllowlistEntry
	anomalyMap  map[string]*Anomaly // anomaly ID -> Anomaly
	anomalyMu   sync.RWMutex
	portalert   chan<- Anomaly // Channel for real-time anomaly dispatch
}

// NewEvaluator creates a new evaluator with an allowlist
func NewEvaluator(inspector *NginxInspector, allowlist []AllowlistEntry) *Evaluator {
	return &Evaluator{
		inspector:  inspector,
		allowlist:  allowlist,
		anomalyMap: make(map[string]*Anomaly),
	}
}

// EvaluateSnapshot analyzes a socket snapshot against Nginx routes
// Returns detected anomalies and confidence metrics
func (e *Evaluator) EvaluateSnapshot(snap *collector.SocketSnapshot) ([]Anomaly, error) {
	model := e.inspector.GetModel()
	if model == nil {
		return nil, fmt.Errorf("nginx model not loaded")
	}

	var anomalies []Anomaly

	for _, socket := range snap.Sockets {
		// Skip internal-only bindings (e.g., 127.0.0.1, ::1)
		if socket.LocalAddr == "127.0.0.1" || socket.LocalAddr == "::1" {
			continue
		}

		proc, exists := snap.Processes[socket.UID]
		if !exists {
			proc = collector.ProcessInfo{UID: socket.UID}
		}

		// Evaluate the socket against routes and policies
		if anomaly := e.evaluateSocket(socket, proc, model, snap); anomaly != nil {
			anomalies = append(anomalies, *anomaly)
		}
	}

	return anomalies, nil
}

// evaluateSocket checks a single socket against routes and policies
func (e *Evaluator) evaluateSocket(
	socket collector.SocketBinding,
	proc collector.ProcessInfo,
	model *NginxModel,
	snap *collector.SocketSnapshot,
) *Anomaly {
	// Check 1: Is the port in declared routes?
	portDeclared := model.ListenPorts[socket.LocalPort]

	// Check 2: Is the process on allowlist?
	allowlisted := e.isAllowlisted(proc, socket)

	// Check 3: Is it binding to 0.0.0.0 or :: (wildcard)?
	isWildcard := socket.LocalAddr == "0.0.0.0" || socket.LocalAddr == "::"

	// Build anomaly if any check fails
	if !portDeclared && !allowlisted {
		severity := "medium"
		confidence := 0.75
		if isWildcard {
			severity = "high"
			confidence = 0.95
		}

		anomaly := &Anomaly{
			ID:         fmt.Sprintf("%s-%d-%d", snap.HostID, socket.LocalPort, snap.SequenceNo),
			Type:       AnomalyUnmappedPort,
			Severity:   severity,
			Confidence: confidence,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  time.Now(),
			LastSeen:   time.Now(),
			Count:      1,
			Details: map[string]interface{}{
				"is_wildcard": isWildcard,
				"declared":    portDeclared,
				"allowlisted": allowlisted,
			},
		}

		// Set expected use if we know it
		for _, route := range model.Routes {
			if route.Listen == socket.LocalPort {
				anomaly.ExpectedUse = fmt.Sprintf("%s %s", route.ServerName, route.Location)
				break
			}
		}

		return anomaly
	}

	// Check for privilege escalation
	if socket.UID == 0 && proc.UID != 0 {
		return &Anomaly{
			ID:         fmt.Sprintf("%s-privesc-%d", snap.HostID, snap.SequenceNo),
			Type:       AnomalyPrivilegeEsc,
			Severity:   "critical",
			Confidence: 0.9,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  time.Now(),
			LastSeen:   time.Now(),
			Count:      1,
			Details: map[string]interface{}{
				"real_uid":  proc.UID,
				"exec_uid":  socket.UID,
			},
		}
	}

	return nil
}

// isAllowlisted checks if a process is on the allowlist
func (e *Evaluator) isAllowlisted(proc collector.ProcessInfo, socket collector.SocketBinding) bool {
	for _, entry := range e.allowlist {
		if entry.BinaryPath == proc.BinaryPath || entry.BinaryPath == "*" {
			if entry.User == proc.User || entry.User == "*" {
				if entry.AllowAll {
					return true
				}
				for _, port := range entry.Ports {
					if port == socket.LocalPort {
						return true
					}
				}
			}
		}
	}
	return false
}

// TrackAnomaly stores an anomaly in the tracker for aggregation
func (e *Evaluator) TrackAnomaly(anomaly Anomaly) {
	e.anomalyMu.Lock()
	defer e.anomalyMu.Unlock()

	if existing, ok := e.anomalyMap[anomaly.ID]; ok {
		existing.Count++
		existing.LastSeen = time.Now()
	} else {
		anomaly := anomaly
		e.anomalyMap[anomaly.ID] = &anomaly
	}
}

// GetAnomalies returns all tracked anomalies
func (e *Evaluator) GetAnomalies() []Anomaly {
	e.anomalyMu.RLock()
	defer e.anomalyMu.RUnlock()

	var anomalies []Anomaly
	for _, a := range e.anomalyMap {
		if !a.Resolved {
			anomalies = append(anomalies, *a)
		}
	}
	return anomalies
}

// ResolveAnomaly marks an anomaly as resolved
func (e *Evaluator) ResolveAnomaly(id string) {
	e.anomalyMu.Lock()
	defer e.anomalyMu.Unlock()

	if anomaly, ok := e.anomalyMap[id]; ok {
		anomaly.Resolved = true
		anomaly.ResolvedAt = time.Now()
	}
}
```

### 4. Inspector Orchestrator (`inspector.go`)

Coordinate Nginx inspection and anomaly dispatch:

```go
package inspector

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mgo-framework/mgo/internal/collector"
)

// Inspector is the main entry point for route inspection and anomaly detection
type Inspector struct {
	nginxInspector *NginxInspector
	evaluator      *Evaluator
	anomalyChan    chan<- AnomalyAlert
	configReloadTicker *time.Ticker
	processingMu   sync.Mutex
}

// NewInspector creates a new inspector
func NewInspector(
	configDirs []string,
	logPath string,
	allowlist []AllowlistEntry,
	anomalyChan chan<- AnomalyAlert,
) *Inspector {
	nginxIns := NewNginxInspector(configDirs, logPath)
	evaluator := NewEvaluator(nginxIns, allowlist)

	return &Inspector{
		nginxInspector: nginxIns,
		evaluator:      evaluator,
		anomalyChan:    anomalyChan,
	}
}

// Bootstrap loads Nginx config and starts monitoring
func (i *Inspector) Bootstrap(ctx context.Context) error {
	if err := i.nginxInspector.LoadConfig(ctx); err != nil {
		return fmt.Errorf("load nginx config: %w", err)
	}

	// Periodically reload config (every 5 minutes or on file watch)
	i.configReloadTicker = time.NewTicker(5 * time.Minute)

	go func() {
		for {
			select {
			case <-ctx.Done():
				i.configReloadTicker.Stop()
				return
			case <-i.configReloadTicker.C:
				if err := i.nginxInspector.LoadConfig(ctx); err != nil {
					fmt.Fprintf(os.Stderr, "reload nginx config: %v\n", err)
				}
			}
		}
	}()

	return nil
}

// ProcessSnapshot evaluates a socket snapshot and dispatches anomalies
func (i *Inspector) ProcessSnapshot(ctx context.Context, snap *collector.SocketSnapshot) error {
	i.processingMu.Lock()
	defer i.processingMu.Unlock()

	anomalies, err := i.evaluator.EvaluateSnapshot(snap)
	if err != nil {
		return err
	}

	// Track anomalies for aggregation
	for _, a := range anomalies {
		i.evaluator.TrackAnomaly(a)
	}

	// Dispatch alert if there are anomalies
	if len(anomalies) > 0 {
		alert := AnomalyAlert{
			HostID:      snap.HostID,
			Timestamp:   time.Now(),
			Anomalies:   anomalies,
			SnapshotSeq: snap.SequenceNo,
			Confidence:  calculateConfidence(anomalies),
		}

		select {
		case i.anomalyChan <- alert:
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	return nil
}

// calculateConfidence computes overall alert confidence based on anomalies
func calculateConfidence(anomalies []Anomaly) float64 {
	if len(anomalies) == 0 {
		return 0.0
	}

	sum := 0.0
	for _, a := range anomalies {
		sum += a.Confidence
	}
	return sum / float64(len(anomalies))
}

// GetAnomalies returns all tracked anomalies
func (i *Inspector) GetAnomalies() []Anomaly {
	return i.evaluator.GetAnomalies()
}
```

---

## Testing Strategy

### Unit Tests

- **Config parsing**: Test parsing of complex Nginx configs with multiple upstream blocks
- **Route extraction**: Verify listen ports, locations, and proxy_pass targets are correctly extracted
- **Anomaly detection**: Test each anomaly type with mock sockets and processes
- **Allowlist matching**: Verify allowlist entries correctly whitelist processes

### Integration Tests

- Deploy a test Nginx config with known routes
- Create sockets that match and don't match declared routes
- Verify anomalies are detected correctly
- Tail access logs and verify route hits are tracked

### Benchmarks

- Measure config parsing time on large Nginx configs
- Profile evaluator throughput (snapshots/sec)
- Memory usage for anomaly tracking

---

## Configuration

### Allowlist Structure

```go
AllowlistEntry{
	BinaryPath: "/usr/bin/nginx",
	User:       "www-data",
	Ports:      []uint16{80, 443},
	AllowAll:   false,
	Notes:      "Nginx reverse proxy",
},
AllowlistEntry{
	BinaryPath: "/app/server",
	User:       "appuser",
	AllowAll:   true, // Allow all ports
	Notes:      "Custom application server",
},
```

---

## Performance Considerations

1. **Lazy Nginx config reload**: Only reload when files change (use file watch)
2. **Anomaly aggregation**: Batch anomalies per snapshot, not per socket
3. **Access log tailing**: Use efficient file seeking and rotation detection
4. **Concurrent evaluation**: Parallelize socket evaluation for large snapshots

---

## Next Steps (Phase 3)

- Implement HTTP/gRPC ingestion API
- Store anomalies in TimescaleDB
- Implement real-time alert dispatch
