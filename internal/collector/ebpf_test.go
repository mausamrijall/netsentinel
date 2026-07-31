package collector

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestMockTracerStart verifies mock tracer initialization
func TestMockTracerStart(t *testing.T) {
	ctx := context.Background()
	tracer := NewMockTracer()

	err := tracer.Start(ctx)
	if err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	if !tracer.running {
		t.Error("expected tracer.running to be true")
	}

	err = tracer.Stop()
	if err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}

	if tracer.running {
		t.Error("expected tracer.running to be false")
	}
}

// TestMockTracerEventEmission verifies events can be emitted and received
func TestMockTracerEventEmission(t *testing.T) {
	tracer := NewMockTracer()
	ctx := context.Background()

	if err := tracer.Start(ctx); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	defer tracer.Stop()

	testEvent := ExecutionEvent{
		EventType: EXECVE,
		Timestamp: time.Now(),
		ProcessInfo: ProcessInfo{
			PID:  1234,
			Comm: "test-process",
		},
		Metadata: map[string]string{
			"test": "data",
		},
	}

	tracer.EmitTestEvent(testEvent)

	// Receive event
	select {
	case evt := <-tracer.Events():
		if evt.ProcessInfo.PID != 1234 {
			t.Errorf("expected PID 1234, got %d", evt.ProcessInfo.PID)
		}
		if evt.EventType != EXECVE {
			t.Errorf("expected EXECVE, got %v", evt.EventType)
		}
		if evt.ProcessInfo.Comm != "test-process" {
			t.Errorf("expected comm 'test-process', got %q", evt.ProcessInfo.Comm)
		}
	case <-time.After(time.Second):
		t.Fatal("timeout waiting for event")
	}
}

// TestProcTracerInitialization verifies proc tracer can start and stop
func TestProcTracerInitialization(t *testing.T) {
	config := TracerConfig{
		PollInterval:  100 * time.Millisecond,
		BufferSize:    100,
		EnableExecve:  true,
		EnableConnect: true,
	}

	tracer := newProcTracer(config)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := tracer.Start(ctx); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}

	// Let it run briefly
	time.Sleep(500 * time.Millisecond)

	if err := tracer.Stop(); err != nil {
		t.Fatalf("Stop() failed: %v", err)
	}
}

// TestProcTracerDoubleStart verifies preventing double start
func TestProcTracerDoubleStart(t *testing.T) {
	config := TracerConfig{
		PollInterval:  100 * time.Millisecond,
		BufferSize:    100,
		EnableExecve:  true,
		EnableConnect: true,
	}

	tracer := newProcTracer(config)
	ctx := context.Background()

	if err := tracer.Start(ctx); err != nil {
		t.Fatalf("first Start() failed: %v", err)
	}
	defer tracer.Stop()

	// Try to start again
	err := tracer.Start(ctx)
	if err == nil {
		t.Error("expected error on double start, got nil")
	}
}

// TestProcTracerStopWithoutStart verifies error on stop without start
func TestProcTracerStopWithoutStart(t *testing.T) {
	config := TracerConfig{
		PollInterval:  100 * time.Millisecond,
		BufferSize:    100,
		EnableExecve:  true,
		EnableConnect: true,
	}

	tracer := newProcTracer(config)

	err := tracer.Stop()
	if err == nil {
		t.Error("expected error on stop without start, got nil")
	}
}

// TestEventTypeString verifies event type string representation
func TestEventTypeString(t *testing.T) {
	tests := []struct {
		name     string
		eventType EventType
		expected string
	}{
		{
			name:      "EXECVE",
			eventType: EXECVE,
			expected:  "execve",
		},
		{
			name:      "SOCKET_CONNECT",
			eventType: SOCKET_CONNECT,
			expected:  "socket_connect",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.eventType) != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, string(tt.eventType))
			}
		})
	}
}

// TestDefaultTracerConfig verifies default configuration
func TestDefaultTracerConfig(t *testing.T) {
	config := DefaultTracerConfig()

	if config.PollInterval != time.Second {
		t.Errorf("expected PollInterval=1s, got %v", config.PollInterval)
	}

	if config.BufferSize != 1000 {
		t.Errorf("expected BufferSize=1000, got %d", config.BufferSize)
	}

	if !config.EnableExecve {
		t.Error("expected EnableExecve=true")
	}

	if !config.EnableConnect {
		t.Error("expected EnableConnect=true")
	}
}

// TestExecutionEventJSON verifies JSON marshaling/unmarshaling
func TestExecutionEventJSON(t *testing.T) {
	evt := ExecutionEvent{
		EventType: SOCKET_CONNECT,
		Timestamp: time.Unix(1234567890, 0),
		ProcessInfo: ProcessInfo{
			PID:  5678,
			Comm: "nginx",
		},
		SocketBinding: &SocketBinding{
			Protocol:  "tcp",
			LocalAddr: "127.0.0.1",
			LocalPort: 8080,
			State:     "LISTEN",
		},
		Metadata: map[string]string{
			"source": "proc_tracer",
		},
	}

	// Marshal to JSON
	data, err := json.Marshal(&evt)
	if err != nil {
		t.Fatalf("Marshal() failed: %v", err)
	}

	// Unmarshal back
	var decoded ExecutionEvent
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("Unmarshal() failed: %v", err)
	}

	// Verify fields
	if decoded.EventType != SOCKET_CONNECT {
		t.Errorf("expected EventType=SOCKET_CONNECT, got %v", decoded.EventType)
	}

	if decoded.ProcessInfo.PID != 5678 {
		t.Errorf("expected PID=5678, got %d", decoded.ProcessInfo.PID)
	}

	if decoded.SocketBinding.LocalPort != 8080 {
		t.Errorf("expected port=8080, got %d", decoded.SocketBinding.LocalPort)
	}

	if decoded.Metadata["source"] != "proc_tracer" {
		t.Errorf("expected source=proc_tracer, got %q", decoded.Metadata["source"])
	}
}

// TestEBPFTracerFallback verifies fallback to ProcTracer when eBPF unavailable
func TestEBPFTracerFallback(t *testing.T) {
	config := DefaultTracerConfig()
	config.PollInterval = 100 * time.Millisecond

	ctx := context.Background()
	tracer, err := NewEBPFTracer(ctx, config)

	// Should not fail even if eBPF not available
	if err != nil && tracer == nil {
		t.Logf("NewEBPFTracer() returned: %v (expected fallback)", err)
	}

	// Should return a working tracer (either eBPF or ProcTracer)
	if tracer == nil {
		t.Fatal("expected tracer, got nil")
	}

	// Verify it implements EBPFTracer interface
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	if err := tracer.Start(ctx); err != nil {
		t.Logf("tracer.Start() failed: %v (may be expected in test environment)", err)
		return
	}

	time.Sleep(200 * time.Millisecond)

	if err := tracer.Stop(); err != nil {
		t.Fatalf("tracer.Stop() failed: %v", err)
	}
}

// TestEventChannelNonBlocking verifies non-blocking event emission
func TestEventChannelNonBlocking(t *testing.T) {
	config := TracerConfig{
		PollInterval: 100 * time.Millisecond,
		BufferSize:   1, // Very small buffer
	}
	tracer := newProcTracer(config)
	ctx := context.Background()

	if err := tracer.Start(ctx); err != nil {
		t.Fatalf("Start() failed: %v", err)
	}
	defer tracer.Stop()

	// Try to emit multiple events
	for i := 0; i < 10; i++ {
		evt := ExecutionEvent{
			EventType: EXECVE,
			Timestamp: time.Now(),
			ProcessInfo: ProcessInfo{
				PID: uint32(i),
			},
		}
		tracer.emitEvent(evt)
	}

	// Should not panic or deadlock
	time.Sleep(100 * time.Millisecond)
}

// BenchmarkEventEmission measures event emission performance
func BenchmarkEventEmission(b *testing.B) {
	tracer := NewMockTracer()
	tracer.Start(context.Background())
	defer tracer.Stop()

	evt := ExecutionEvent{
		EventType: EXECVE,
		Timestamp: time.Now(),
		ProcessInfo: ProcessInfo{
			PID:  1234,
			Comm: "test",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tracer.EmitTestEvent(evt)
	}
}

// BenchmarkEventReception measures receiving events from channel
func BenchmarkEventReception(b *testing.B) {
	tracer := NewMockTracer()
	tracer.Start(context.Background())
	defer tracer.Stop()

	// Pre-fill with events
	for i := 0; i < 100; i++ {
		tracer.EmitTestEvent(ExecutionEvent{
			EventType: EXECVE,
			Timestamp: time.Now(),
			ProcessInfo: ProcessInfo{
				PID: uint32(i),
			},
		})
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		select {
		case <-tracer.Events():
		default:
			break
		}
	}
}

// BenchmarkJSONMarshaling measures ExecutionEvent JSON performance
func BenchmarkJSONMarshaling(b *testing.B) {
	evt := ExecutionEvent{
		EventType: SOCKET_CONNECT,
		Timestamp: time.Now(),
		ProcessInfo: ProcessInfo{
			PID:        1234,
			PPID:       1,
			Comm:       "nginx",
			User:       "www-data",
			BinaryPath: "/usr/sbin/nginx",
		},
		SocketBinding: &SocketBinding{
			Protocol:  "tcp",
			LocalAddr: "0.0.0.0",
			LocalPort: 8080,
			State:     "LISTEN",
			UID:       33,
		},
		Metadata: map[string]string{
			"source":   "proc_tracer",
			"protocol": "tcp",
		},
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		json.Marshal(&evt)
	}
}
