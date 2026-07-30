package telemetry

import (
	"log"
	"os"
	"sync"
	"time"
)

// HeartbeatMonitor tracks agent liveness and triggers dead-man's switch alerts
type HeartbeatMonitor struct {
	agents              map[string]*AgentHeartbeat
	checkInterval       time.Duration   // How often to check heartbeats (10 seconds)
	silenceThreshold    time.Duration   // Alert if no heartbeat for 90 seconds (3x cycle)
	alertChan           chan HeartbeatAlert
	stopChan            chan struct{}
	ticker              *time.Ticker
	mu                  sync.RWMutex
	logger              *log.Logger
	alertedAgents       map[string]time.Time // Track which agents have been alerted
}

// AgentHeartbeat tracks an agent's liveness status
type AgentHeartbeat struct {
	AgentID    string
	LastSeen   time.Time
	Status     string    // "active", "inactive", "critical"
	Heartbeats uint64    // Number of heartbeats received
	Failures   uint64    // Number of missed heartbeats
}

// HeartbeatAlert represents a dead-man's switch alert
type HeartbeatAlert struct {
	AgentID      string
	LastSeen     time.Time
	Severity     string    // "CRITICAL", "HIGH"
	Message      string
	Timestamp    time.Time
	SilenceDelta time.Duration // How long agent has been silent
}

// NewHeartbeatMonitor creates a new heartbeat monitor
func NewHeartbeatMonitor(checkInterval, silenceThreshold time.Duration) *HeartbeatMonitor {
	if checkInterval == 0 {
		checkInterval = 10 * time.Second
	}
	if silenceThreshold == 0 {
		silenceThreshold = 90 * time.Second // 3x collection cycle
	}

	return &HeartbeatMonitor{
		agents:         make(map[string]*AgentHeartbeat),
		checkInterval:  checkInterval,
		silenceThreshold: silenceThreshold,
		alertChan:      make(chan HeartbeatAlert, 100),
		stopChan:       make(chan struct{}),
		alertedAgents:  make(map[string]time.Time),
		logger:         log.New(os.Stderr, "[heartbeat] ", log.LstdFlags),
	}
}

// Start begins monitoring agent heartbeats
func (hm *HeartbeatMonitor) Start() {
	hm.ticker = time.NewTicker(hm.checkInterval)

	go func() {
		for {
			select {
			case <-hm.ticker.C:
				hm.checkAgentHeartbeats()
			case <-hm.stopChan:
				hm.ticker.Stop()
				close(hm.alertChan)
				return
			}
		}
	}()

	hm.logger.Printf("HeartbeatMonitor started (check interval: %v, silence threshold: %v)",
		hm.checkInterval, hm.silenceThreshold)
}

// Stop stops the heartbeat monitor
func (hm *HeartbeatMonitor) Stop() {
	close(hm.stopChan)
}

// RecordHeartbeat records a heartbeat from an agent
func (hm *HeartbeatMonitor) RecordHeartbeat(agentID string) {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	heartbeat, exists := hm.agents[agentID]
	if !exists {
		heartbeat = &AgentHeartbeat{
			AgentID: agentID,
			Status:  "active",
		}
		hm.agents[agentID] = heartbeat
	}

	heartbeat.LastSeen = time.Now()
	heartbeat.Heartbeats++
	heartbeat.Status = "active"

	// Clear alert status if agent recovers
	delete(hm.alertedAgents, agentID)
}

// GetAgentStatus returns the current status of an agent
func (hm *HeartbeatMonitor) GetAgentStatus(agentID string) *AgentHeartbeat {
	hm.mu.RLock()
	defer hm.mu.RUnlock()

	if hb, ok := hm.agents[agentID]; ok {
		// Return a copy to avoid race conditions
		copy := *hb
		return &copy
	}

	return nil
}

// GetAllAgents returns all monitored agents
func (hm *HeartbeatMonitor) GetAllAgents() []*AgentHeartbeat {
	hm.mu.RLock()
	defer hm.mu.RUnlock()

	agents := make([]*AgentHeartbeat, 0, len(hm.agents))
	for _, hb := range hm.agents {
		copy := *hb
		agents = append(agents, &copy)
	}

	return agents
}

// checkAgentHeartbeats detects silent agents and triggers dead-man's switch alerts
func (hm *HeartbeatMonitor) checkAgentHeartbeats() {
	hm.mu.Lock()
	defer hm.mu.Unlock()

	now := time.Now()

	for _, agent := range hm.agents {
		timeSinceLastSeen := now.Sub(agent.LastSeen)

		// Dead-man's switch: no heartbeat for threshold duration
		if agent.Status == "active" && timeSinceLastSeen > hm.silenceThreshold {
			// Check if we've already alerted recently (avoid duplicate alerts)
			if lastAlertTime, alerted := hm.alertedAgents[agent.AgentID]; alerted {
				// Only re-alert if 5 minutes have passed since last alert
				if now.Sub(lastAlertTime) < 5*time.Minute {
					continue
				}
			}

			alert := HeartbeatAlert{
				AgentID:      agent.AgentID,
				LastSeen:     agent.LastSeen,
				Severity:     "CRITICAL",
				Message:      "Agent silent for " + timeSinceLastSeen.String() + " (threshold: " + hm.silenceThreshold.String() + ")",
				Timestamp:    now,
				SilenceDelta: timeSinceLastSeen,
			}

			// Send alert (non-blocking)
			select {
			case hm.alertChan <- alert:
				hm.logger.Printf("CRITICAL: Agent %s silent for %v", agent.AgentID, timeSinceLastSeen)
				hm.alertedAgents[agent.AgentID] = now
				agent.Status = "critical"
				agent.Failures++
			default:
				hm.logger.Printf("WARNING: Alert queue full for agent %s", agent.AgentID)
			}
		}

		// Check for agent recovery (resuming heartbeats after silence)
		if agent.Status == "critical" && timeSinceLastSeen < hm.silenceThreshold {
			agent.Status = "active"
			hm.logger.Printf("Agent %s recovered (resumed heartbeat)", agent.AgentID)
		}
	}
}

// AlertChannel returns the channel for receiving dead-man's switch alerts
func (hm *HeartbeatMonitor) AlertChannel() <-chan HeartbeatAlert {
	return hm.alertChan
}

// GetMetrics returns monitoring metrics
func (hm *HeartbeatMonitor) GetMetrics() map[string]interface{} {
	hm.mu.RLock()
	defer hm.mu.RUnlock()

	activeCount := 0
	criticalCount := 0
	totalHeartbeats := uint64(0)
	totalFailures := uint64(0)

	for _, agent := range hm.agents {
		if agent.Status == "active" {
			activeCount++
		} else if agent.Status == "critical" {
			criticalCount++
		}
		totalHeartbeats += agent.Heartbeats
		totalFailures += agent.Failures
	}

	return map[string]interface{}{
		"total_agents":     len(hm.agents),
		"active_agents":    activeCount,
		"critical_agents":  criticalCount,
		"total_heartbeats": totalHeartbeats,
		"total_failures":   totalFailures,
	}
}
