package inspector

import (
	"fmt"
	"sync"
	"time"

	"netsentinel/internal/collector"
)

// Evaluator detects anomalies by correlating sockets against declared routes
type Evaluator struct {
	allowlist   []AllowlistEntry
	anomalyMap  map[string]*Anomaly // anomaly ID -> Anomaly
	anomalyMu   sync.RWMutex
	seenSockets map[string]bool // "proto:addr:port" -> seen before
	seenMu      sync.RWMutex
}

// NewEvaluator creates a new evaluator with an allowlist
func NewEvaluator(allowlist []AllowlistEntry) *Evaluator {
	return &Evaluator{
		allowlist:   allowlist,
		anomalyMap:  make(map[string]*Anomaly),
		seenSockets: make(map[string]bool),
	}
}

// EvaluateSnapshot analyzes a socket snapshot against Nginx routes
// Returns detected anomalies
func (e *Evaluator) EvaluateSnapshot(snap *collector.SocketSnapshot, model *NginxModel) []Anomaly {
	if model == nil {
		return nil
	}

	var anomalies []Anomaly

	for _, socket := range snap.Sockets {
		// Get process info if available
		proc, exists := snap.Processes[socket.UID]
		if !exists {
			// Create minimal process info from UID
			proc = collector.ProcessInfo{UID: socket.UID}
		}

		// Evaluate socket against routes
		if anomaly := e.evaluateSocket(socket, proc, model, snap); anomaly != nil {
			anomalies = append(anomalies, *anomaly)
		}
	}

	return anomalies
}

// evaluateSocket checks a single socket against routes and policies
func (e *Evaluator) evaluateSocket(
	socket collector.SocketBinding,
	proc collector.ProcessInfo,
	model *NginxModel,
	snap *collector.SocketSnapshot,
) *Anomaly {
	// Skip internal-only bindings (for production use, not test)
	if socket.LocalAddr == "127.0.0.1" || socket.LocalAddr == "::1" {
		return nil
	}

	// Check 1: Is the port in declared routes?
	portDeclared := model.ListenPorts[socket.LocalPort]

	// Check 2: Is the process on allowlist?
	allowlisted := e.isAllowlisted(proc, socket)

	// Check 3: Is it binding to 0.0.0.0 or :: (wildcard)?
	isWildcard := socket.LocalAddr == "0.0.0.0" || socket.LocalAddr == "::"

	// Check 4: Is it a high-risk port?
	_, isHighRisk := HighRiskPorts[socket.LocalPort]

	// Track if we've seen this socket before
	socketKey := fmt.Sprintf("%s:%s:%d", socket.Protocol, socket.LocalAddr, socket.LocalPort)
	e.seenMu.Lock()
	alreadySeen := e.seenSockets[socketKey]
	if !alreadySeen {
		e.seenSockets[socketKey] = true
	}
	e.seenMu.Unlock()

	// Decision tree for anomaly detection
	now := time.Now()

	// High-risk port detection
	if isHighRisk && !allowlisted {
		return &Anomaly{
			ID:         fmt.Sprintf("hrp-%s-%d-%d", snap.HostID, socket.LocalPort, snap.SequenceNo),
			Type:       AnomalyHighRiskPort,
			Severity:   "critical",
			Confidence: 0.95,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  now,
			LastSeen:   now,
			Count:      1,
			Details: map[string]interface{}{
				"risk_type": HighRiskPorts[socket.LocalPort],
			},
		}
	}

	// Wildcard binding without explicit allowlisting
	if isWildcard && !allowlisted && !portDeclared {
		return &Anomaly{
			ID:         fmt.Sprintf("wb-%s-%d-%d", snap.HostID, socket.LocalPort, snap.SequenceNo),
			Type:       AnomalyWildcardBinding,
			Severity:   "high",
			Confidence: 0.90,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  now,
			LastSeen:   now,
			Count:      1,
			Details: map[string]interface{}{
				"binding": socket.LocalAddr,
				"new":     !alreadySeen,
			},
		}
	}

	// Unmapped port (not in Nginx routes and not allowlisted)
	if !portDeclared && !allowlisted {
		severity := "medium"
		confidence := 0.75

		// Higher confidence if it's a new port
		if !alreadySeen {
			severity = "high"
			confidence = 0.85
		}

		return &Anomaly{
			ID:         fmt.Sprintf("up-%s-%d-%d", snap.HostID, socket.LocalPort, snap.SequenceNo),
			Type:       AnomalyUnmappedPort,
			Severity:   severity,
			Confidence: confidence,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  now,
			LastSeen:   now,
			Count:      1,
			Details: map[string]interface{}{
				"declared":    portDeclared,
				"allowlisted": allowlisted,
				"new":         !alreadySeen,
			},
		}
	}

	// Unknown/suspicious process on allowed port
	if portDeclared && !allowlisted && proc.UID > 0 && proc.UID != 33 && proc.UID != 0 {
		// UID 33 = www-data (standard web server), UID 0 = root
		return &Anomaly{
			ID:         fmt.Sprintf("up-%s-%d-%d", snap.HostID, socket.LocalPort, snap.SequenceNo),
			Type:       AnomalyUnknownProcess,
			Severity:   "medium",
			Confidence: 0.70,
			Socket:     socket,
			Process:    proc,
			Port:       socket.LocalPort,
			FirstSeen:  now,
			LastSeen:   now,
			Count:      1,
			Details: map[string]interface{}{
				"process_uid": proc.UID,
				"process_name": proc.Comm,
			},
		}
	}

	return nil
}

// isAllowlisted checks if a process is on the allowlist
func (e *Evaluator) isAllowlisted(proc collector.ProcessInfo, socket collector.SocketBinding) bool {
	for _, entry := range e.allowlist {
		// Check binary path match
		binaryMatch := entry.BinaryPath == "*" || entry.BinaryPath == proc.BinaryPath

		// Check user match
		userMatch := entry.User == "*" || entry.User == proc.User

		if !binaryMatch || !userMatch {
			continue
		}

		// If allow all ports is set, return true
		if entry.AllowAll {
			return true
		}

		// Check port list
		for _, port := range entry.Ports {
			if port == socket.LocalPort {
				return true
			}
		}
	}
	return false
}

// TrackAnomaly stores an anomaly for aggregation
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

	anomalies := make([]Anomaly, 0, len(e.anomalyMap))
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
		now := time.Now()
		anomaly.ResolvedAt = &now
	}
}

// ClearSeenSockets clears the seen socket cache (useful for testing)
func (e *Evaluator) ClearSeenSockets() {
	e.seenMu.Lock()
	defer e.seenMu.Unlock()
	e.seenSockets = make(map[string]bool)
}

// DefaultAllowlist returns a default allowlist for common services
func DefaultAllowlist() []AllowlistEntry {
	return []AllowlistEntry{
		{
			BinaryPath: "/usr/sbin/nginx",
			User:       "www-data",
			Ports:      []uint16{80, 443},
			Notes:      "Nginx reverse proxy",
		},
		{
			BinaryPath: "/usr/bin/nginx",
			User:       "www-data",
			Ports:      []uint16{80, 443},
			Notes:      "Nginx reverse proxy (alt path)",
		},
		{
			BinaryPath: "/usr/sbin/apache2",
			User:       "www-data",
			Ports:      []uint16{80, 443},
			Notes:      "Apache web server",
		},
		{
			BinaryPath: "/usr/sbin/sshd",
			User:       "root",
			Ports:      []uint16{22},
			Notes:      "SSH server",
		},
		{
			BinaryPath: "*",
			User:       "root",
			Ports:      []uint16{22},
			Notes:      "Any root process on SSH",
		},
		{
			BinaryPath: "*",
			User:       "systemd-resolve",
			Ports:      []uint16{53},
			Notes:      "systemd DNS resolver",
		},
	}
}
