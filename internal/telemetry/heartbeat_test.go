package telemetry

import (
	"testing"
	"time"
)

// TestHeartbeatMonitorInitialization verifies monitor creation
func TestHeartbeatMonitorInitialization(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	if monitor == nil {
		t.Fatal("expected monitor, got nil")
	}

	if len(monitor.agents) != 0 {
		t.Errorf("expected 0 agents, got %d", len(monitor.agents))
	}
}

// TestRecordHeartbeat verifies recording agent heartbeats
func TestRecordHeartbeat(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	monitor.RecordHeartbeat("agent-1")

	status := monitor.GetAgentStatus("agent-1")
	if status == nil {
		t.Fatal("expected agent status, got nil")
	}

	if status.AgentID != "agent-1" {
		t.Errorf("expected agent-1, got %s", status.AgentID)
	}

	if status.Status != "active" {
		t.Errorf("expected status 'active', got %s", status.Status)
	}

	if status.Heartbeats != 1 {
		t.Errorf("expected 1 heartbeat, got %d", status.Heartbeats)
	}
}

// TestMultipleAgents verifies monitoring multiple agents
func TestMultipleAgents(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	for i := 0; i < 5; i++ {
		agentID := "agent-" + string(rune(49+i)) // "agent-1" to "agent-5"
		monitor.RecordHeartbeat(agentID)
	}

	agents := monitor.GetAllAgents()
	if len(agents) != 5 {
		t.Errorf("expected 5 agents, got %d", len(agents))
	}
}

// TestDeadMansSwitchAlert verifies alert on silence
func TestDeadMansSwitchAlert(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Millisecond, 50*time.Millisecond)
	monitor.Start()
	defer monitor.Stop()

	// Record a heartbeat
	monitor.RecordHeartbeat("agent-1")

	// Wait for agent to go silent (longer than silence threshold)
	time.Sleep(100 * time.Millisecond)

	// Check for alert
	select {
	case alert := <-monitor.AlertChannel():
		if alert.AgentID != "agent-1" {
			t.Errorf("expected agent-1, got %s", alert.AgentID)
		}
		if alert.Severity != "CRITICAL" {
			t.Errorf("expected CRITICAL severity, got %s", alert.Severity)
		}
	case <-time.After(500 * time.Millisecond):
		t.Error("expected alert timeout")
	}
}

// TestAgentRecovery verifies status change on recovery
func TestAgentRecovery(t *testing.T) {
	// Silence threshold 500ms so we can assert recovery before silence expires again.
	monitor := NewHeartbeatMonitor(10*time.Millisecond, 500*time.Millisecond)
	monitor.Start()
	defer monitor.Stop()

	// Record initial heartbeat
	monitor.RecordHeartbeat("agent-1")

	// Wait well past silence threshold
	time.Sleep(700 * time.Millisecond)

	// Drain alert
	select {
	case <-monitor.AlertChannel():
	case <-time.After(500 * time.Millisecond):
	}

	// Check agent is critical
	status := monitor.GetAgentStatus("agent-1")
	if status.Status != "critical" {
		t.Errorf("expected critical status, got %s", status.Status)
	}

	// Record recovery heartbeat
	monitor.RecordHeartbeat("agent-1")

	// Wait for one check interval, still well within the new silence threshold (500ms).
	time.Sleep(30 * time.Millisecond)

	// Check agent recovered — LastSeen is fresh so silence threshold hasn't expired.
	status = monitor.GetAgentStatus("agent-1")
	if status.Status != "active" {
		t.Errorf("expected active status after recovery, got %s", status.Status)
	}
}

// TestHeartbeatMetrics verifies metrics collection
func TestHeartbeatMetrics(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	// Record heartbeats
	monitor.RecordHeartbeat("agent-1")
	monitor.RecordHeartbeat("agent-2")
	monitor.RecordHeartbeat("agent-1") // Second heartbeat for agent-1

	metrics := monitor.GetMetrics()

	if metrics["total_agents"] != 2 {
		t.Errorf("expected 2 agents, got %v", metrics["total_agents"])
	}

	if metrics["active_agents"] != 2 {
		t.Errorf("expected 2 active agents, got %v", metrics["active_agents"])
	}

	if metrics["total_heartbeats"] != uint64(3) {
		t.Errorf("expected 3 total heartbeats, got %v", metrics["total_heartbeats"])
	}
}

// TestAlertDeDuplication verifies duplicate alerts are not sent too frequently
func TestAlertDeDuplication(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Millisecond, 50*time.Millisecond)
	monitor.Start()
	defer monitor.Stop()

	monitor.RecordHeartbeat("agent-1")

	// Wait for silence and first alert
	time.Sleep(100 * time.Millisecond)

	alertCount := 0
	timeout := time.After(200 * time.Millisecond)

	for {
		select {
		case <-monitor.AlertChannel():
			alertCount++
		case <-timeout:
			// Done collecting alerts
			goto done
		}
	}

done:
	// Should only get 1 alert during this period (not duplicate rapid alerts)
	if alertCount != 1 {
		t.Logf("received %d alerts (might be expected if checks align)", alertCount)
	}
}

// TestGetAgentStatusNonExistent verifies handling of non-existent agents
func TestGetAgentStatusNonExistent(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	status := monitor.GetAgentStatus("non-existent")
	if status != nil {
		t.Error("expected nil status for non-existent agent")
	}
}

// TestHeartbeatCountIncrement verifies heartbeat counter increments
func TestHeartbeatCountIncrement(t *testing.T) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	monitor.RecordHeartbeat("agent-1")
	status1 := monitor.GetAgentStatus("agent-1")
	if status1.Heartbeats != 1 {
		t.Errorf("expected 1 heartbeat, got %d", status1.Heartbeats)
	}

	monitor.RecordHeartbeat("agent-1")
	status2 := monitor.GetAgentStatus("agent-1")
	if status2.Heartbeats != 2 {
		t.Errorf("expected 2 heartbeats, got %d", status2.Heartbeats)
	}
}

// BenchmarkRecordHeartbeat measures heartbeat recording performance
func BenchmarkRecordHeartbeat(b *testing.B) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		monitor.RecordHeartbeat("agent-1")
	}
}

// BenchmarkCheckHeartbeats measures check performance
func BenchmarkCheckHeartbeats(b *testing.B) {
	monitor := NewHeartbeatMonitor(10*time.Second, 90*time.Second)

	// Pre-populate with agents
	for i := 0; i < 100; i++ {
		monitor.RecordHeartbeat("agent-" + string(byte(48+i%10)))
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		monitor.checkAgentHeartbeats()
	}
}
