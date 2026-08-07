package ebpf

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// Anomaly represents detected anomaly or security event
type Anomaly struct {
	Type      string    // "unmapped_port", "unauthorized_process", "suspicious_connection"
	Severity  int       // 1-10 scale
	PID       uint32
	Timestamp time.Time
	Evidence  string
	KernelNs  uint64 // Original kernel timestamp (immutable)
}

// eventSource is satisfied by both EventConsumer and EventConsumerV2.
type eventSource interface {
	StartReader() error
	EventChannel() <-chan interface{}
}

// EventDetector detects anomalies from eBPF events
type EventDetector struct {
	consumer    eventSource
	allowlist   *Allowlist
	anomalies   chan Anomaly
	stopChan    chan struct{}
	wg          sync.WaitGroup
	running     atomic.Bool

	// Detection statistics
	Stats struct {
		AnomaliesDetected  uint64
		ProcessesAllowed   uint64
		ProcessesDenied    uint64
		ConnectionsAllowed uint64
		ConnectionsDenied  uint64
		PortsAllowed       uint64
		PortsDenied        uint64
	}
}

// NewEventDetector creates detector from an event source (EventConsumer or EventConsumerV2).
func NewEventDetector(consumer eventSource, allowlist *Allowlist) *EventDetector {
	return &EventDetector{
		consumer:  consumer,
		allowlist: allowlist,
		anomalies: make(chan Anomaly, 100),
		stopChan:  make(chan struct{}),
	}
}

// Start begins detection loop
func (ed *EventDetector) Start() error {
	if ed.running.Load() {
		return fmt.Errorf("detector already running")
	}

	ed.running.Store(true)

	// Start async reader if not already running
	if err := ed.consumer.StartReader(); err != nil {
		return fmt.Errorf("start consumer reader: %w", err)
	}

	ed.wg.Add(1)
	go ed.run()

	log.Printf("[Detector] Started")
	return nil
}

// Stop halts detection loop
func (ed *EventDetector) Stop() {
	if !ed.running.Load() {
		return
	}

	ed.running.Store(false)
	close(ed.stopChan)
	ed.wg.Wait()

	log.Printf("[Detector] Stopped")
}

// run is the main detection loop
func (ed *EventDetector) run() {
	defer ed.wg.Done()

	for {
		select {
		case <-ed.stopChan:
			return

		case event := <-ed.consumer.EventChannel():
			if event == nil {
				continue
			}

			ed.processEvent(event)
		}
	}
}

// processEvent analyzes event for anomalies
func (ed *EventDetector) processEvent(event interface{}) {
	switch e := event.(type) {
	case *ProcessEvent:
		ed.detectProcessAnomaly(e)

	case *ConnectEvent:
		ed.detectConnectionAnomaly(e)

	case *ListenEvent:
		ed.detectListeningAnomaly(e)
	}
}

// detectProcessAnomaly checks process against allowlist
func (ed *EventDetector) detectProcessAnomaly(event *ProcessEvent) {
	procName := string(cstring(event.Comm[:]))

	if ed.allowlist.IsAllowed(procName) {
		atomic.AddUint64(&ed.Stats.ProcessesAllowed, 1)
		return
	}

	atomic.AddUint64(&ed.Stats.ProcessesDenied, 1)

	// Process not in allowlist
	anomaly := Anomaly{
		Type:      "unauthorized_process",
		Severity:  7,
		PID:       event.PID,
		Timestamp: time.Now(),
		Evidence: fmt.Sprintf(
			"Process '%s' (PID %d, UID %d) not in allowlist; executed from '%s'",
			procName, event.PID, event.UID, string(cstring(event.Filename[:])),
		),
		KernelNs: event.TimestampNs,
	}

	ed.reportAnomaly(anomaly)
}

// detectConnectionAnomaly checks network connections for suspicious activity
func (ed *EventDetector) detectConnectionAnomaly(event *ConnectEvent) {
	procName := string(cstring(event.Comm[:]))
	dstIP := event.GetDestIP()
	dstPort := event.GetDestPort()

	// Check if connection from unauthorized process
	if !ed.allowlist.IsAllowed(procName) {
		atomic.AddUint64(&ed.Stats.ConnectionsDenied, 1)

		anomaly := Anomaly{
			Type:      "unauthorized_connection",
			Severity:  8,
			PID:       event.PID,
			Timestamp: time.Now(),
			Evidence: fmt.Sprintf(
				"Unauthorized process '%s' (PID %d) attempted connection to %s:%d",
				procName, event.PID, dstIP.String(), dstPort,
			),
			KernelNs: event.TimestampNs,
		}

		ed.reportAnomaly(anomaly)
		return
	}

	// Check for suspicious destinations (e.g., suspicious IPs, command & control)
	if ed.isSuspiciousDestination(dstIP) {
		atomic.AddUint64(&ed.Stats.ConnectionsDenied, 1)

		anomaly := Anomaly{
			Type:      "suspicious_connection",
			Severity:  6,
			PID:       event.PID,
			Timestamp: time.Now(),
			Evidence: fmt.Sprintf(
				"Process '%s' (PID %d) connected to suspicious IP %s:%d",
				procName, event.PID, dstIP.String(), dstPort,
			),
			KernelNs: event.TimestampNs,
		}

		ed.reportAnomaly(anomaly)
		return
	}

	atomic.AddUint64(&ed.Stats.ConnectionsAllowed, 1)
}

// detectListeningAnomaly checks listening sockets for anomalies
func (ed *EventDetector) detectListeningAnomaly(event *ListenEvent) {
	procName := string(cstring(event.Comm[:]))
	port := event.GetPort()

	// Check if listening from authorized process
	if !ed.allowlist.IsAllowed(procName) {
		atomic.AddUint64(&ed.Stats.PortsDenied, 1)

		anomaly := Anomaly{
			Type:      "unauthorized_listen",
			Severity:  9,
			PID:       event.PID,
			Timestamp: time.Now(),
			Evidence: fmt.Sprintf(
				"Unauthorized process '%s' (PID %d, UID %d) opened listening socket on port %d",
				procName, event.PID, event.UID, port,
			),
			KernelNs: event.TimestampNs,
		}

		ed.reportAnomaly(anomaly)
		return
	}

	// Check for unexpected port mapping
	expected := ed.allowlist.GetExpectedPort(procName)
	if expected != 0 && expected != port {
		atomic.AddUint64(&ed.Stats.PortsDenied, 1)

		anomaly := Anomaly{
			Type:      "unexpected_port",
			Severity:  5,
			PID:       event.PID,
			Timestamp: time.Now(),
			Evidence: fmt.Sprintf(
				"Process '%s' listening on port %d (expected %d)",
				procName, port, expected,
			),
			KernelNs: event.TimestampNs,
		}

		ed.reportAnomaly(anomaly)
		return
	}

	atomic.AddUint64(&ed.Stats.PortsAllowed, 1)
}

// reportAnomaly sends anomaly to channel and logs
func (ed *EventDetector) reportAnomaly(a Anomaly) {
	log.Printf("[ALERT] %s [Severity %d/%d] %s", a.Type, a.Severity, 10, a.Evidence)

	atomic.AddUint64(&ed.Stats.AnomaliesDetected, 1)

	select {
	case ed.anomalies <- a:
	default:
		log.Printf("[Warning] Anomaly channel full, dropping event")
	}
}

// isSuspiciousDestination checks if IP is known malicious
func (ed *EventDetector) isSuspiciousDestination(ip interface{}) bool {
	// TODO: Integrate with threat intelligence feeds
	// For now, hardcoded list of known-bad IPs
	// In production: check against IP reputation database

	return false  // No suspicious destinations configured yet
}

// AnomalyStream returns channel for receiving anomalies
func (ed *EventDetector) AnomalyStream() <-chan Anomaly {
	return ed.anomalies
}

// GetStats returns detection statistics
func (ed *EventDetector) GetStats() map[string]uint64 {
	return map[string]uint64{
		"anomalies_detected":    atomic.LoadUint64(&ed.Stats.AnomaliesDetected),
		"processes_allowed":     atomic.LoadUint64(&ed.Stats.ProcessesAllowed),
		"processes_denied":      atomic.LoadUint64(&ed.Stats.ProcessesDenied),
		"connections_allowed":   atomic.LoadUint64(&ed.Stats.ConnectionsAllowed),
		"connections_denied":    atomic.LoadUint64(&ed.Stats.ConnectionsDenied),
		"ports_allowed":         atomic.LoadUint64(&ed.Stats.PortsAllowed),
		"ports_denied":          atomic.LoadUint64(&ed.Stats.PortsDenied),
	}
}

// IsRunning returns whether detector is actively detecting
func (ed *EventDetector) IsRunning() bool {
	return ed.running.Load()
}
