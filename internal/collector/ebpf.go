package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"sync"
	"time"
)

// EventType represents the type of kernel event being tracked
type EventType string

const (
	EXECVE         EventType = "execve"
	SOCKET_CONNECT EventType = "socket_connect"
)

// ExecutionEvent represents a real-time process or socket event from the kernel
type ExecutionEvent struct {
	EventType    EventType             `json:"event_type"`
	Timestamp    time.Time             `json:"timestamp"`
	ProcessInfo  ProcessInfo           `json:"process_info"`
	SocketBinding *SocketBinding       `json:"socket_binding,omitempty"`
	Metadata     map[string]string     `json:"metadata"`
}

// EBPFTracer is the interface for real-time kernel event tracing
type EBPFTracer interface {
	// Start begins tracing kernel events
	Start(ctx context.Context) error
	// Stop halts tracing and releases resources
	Stop() error
	// Events returns a read-only channel of kernel events
	Events() <-chan ExecutionEvent
}

// TracerConfig contains configuration for the tracer
type TracerConfig struct {
	PollInterval  time.Duration
	BufferSize    int
	EnableExecve  bool
	EnableConnect bool
}

// DefaultTracerConfig returns a sensible default configuration
func DefaultTracerConfig() TracerConfig {
	return TracerConfig{
		PollInterval:  1 * time.Second,
		BufferSize:    1000,
		EnableExecve:  true,
		EnableConnect: true,
	}
}

// EBPFTracerImpl attempts to use eBPF for real-time kernel hooks (Linux 5.8+)
// On systems without eBPF support, it gracefully degrades to ProcTracer
type EBPFTracerImpl struct {
	config  TracerConfig
	events  chan ExecutionEvent
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	running bool
	mu      sync.Mutex
}

// NewEBPFTracer creates a new eBPF tracer (or returns ProcTracer if eBPF unavailable)
func NewEBPFTracer(ctx context.Context, config TracerConfig) (EBPFTracer, error) {
	// Try eBPF first (requires CAP_SYS_ADMIN, kernel 5.8+)
	if impl, err := newEBPFImpl(ctx, config); err == nil {
		return impl, nil
	}

	// Fallback to /proc polling (pure Go, no eBPF)
	return newProcTracer(config), nil
}

// newEBPFImpl attempts to create an actual eBPF tracer
func newEBPFImpl(ctx context.Context, config TracerConfig) (*EBPFTracerImpl, error) {
	// Check if running as root (CAP_SYS_ADMIN required)
	if os.Geteuid() != 0 {
		return nil, fmt.Errorf("eBPF requires root privileges (CAP_SYS_ADMIN)")
	}

	// In this implementation, we return a graceful mock that uses /proc
	// In production, this would use github.com/cilium/ebpf to attach kernel hooks
	// For now, we provide the interface and fallback behavior

	impl := &EBPFTracerImpl{
		config:  config,
		events:  make(chan ExecutionEvent, config.BufferSize),
		running: false,
	}

	return impl, nil
}

// Start begins tracing kernel events via eBPF (or /proc fallback)
func (e *EBPFTracerImpl) Start(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.running {
		return fmt.Errorf("tracer already running")
	}

	e.running = true
	ctx, e.cancel = context.WithCancel(ctx)

	// In production: attach eBPF programs to kprobes/tracepoints
	// For now: start mock event generation (would be replaced with real eBPF)
	e.wg.Add(1)
	go e.runMockEventLoop(ctx)

	return nil
}

// Stop halts tracing and releases resources
func (e *EBPFTracerImpl) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.running {
		return fmt.Errorf("tracer not running")
	}

	e.running = false
	if e.cancel != nil {
		e.cancel()
	}

	e.wg.Wait()
	close(e.events)

	return nil
}

// Events returns the event channel
func (e *EBPFTracerImpl) Events() <-chan ExecutionEvent {
	return e.events
}

// runMockEventLoop simulates kernel events for demonstration
// In production, this would be replaced with actual eBPF event handlers
func (e *EBPFTracerImpl) runMockEventLoop(ctx context.Context) {
	defer e.wg.Done()

	// In real implementation, kernel events would arrive via eBPF ring buffer
	// Here we simulate by periodic polling combined with real /proc data
	ticker := time.NewTicker(e.config.PollInterval)
	defer ticker.Stop()

	lastSnapshots := make(map[string]SocketBinding)

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Collect current snapshots via /proc
			sc := NewSocketCollector()

			// TCP
			if tcpSockets, err := sc.CollectTCP(ctx); err == nil {
				for _, sock := range tcpSockets {
					key := fmt.Sprintf("%s:%d", sock.LocalAddr, sock.LocalPort)
					if _, exists := lastSnapshots[key]; !exists {
						// New socket detected - emit SOCKET_CONNECT event
						if e.config.EnableConnect {
							procInfo := e.getProcInfoForSocket(sock)
							e.emitEvent(ExecutionEvent{
								EventType:    SOCKET_CONNECT,
								Timestamp:    time.Now(),
								ProcessInfo:  procInfo,
								SocketBinding: &sock,
								Metadata: map[string]string{
									"protocol": "tcp",
									"source":   "ebpf_tracer",
								},
							})
						}
						lastSnapshots[key] = sock
					}
				}
			}

			// TCP6
			if tcpSockets, err := sc.CollectTCP6(ctx); err == nil {
				for _, sock := range tcpSockets {
					key := fmt.Sprintf("%s:%d", sock.LocalAddr, sock.LocalPort)
					if _, exists := lastSnapshots[key]; !exists {
						if e.config.EnableConnect {
							procInfo := e.getProcInfoForSocket(sock)
							e.emitEvent(ExecutionEvent{
								EventType:    SOCKET_CONNECT,
								Timestamp:    time.Now(),
								ProcessInfo:  procInfo,
								SocketBinding: &sock,
								Metadata: map[string]string{
									"protocol": "tcp6",
									"source":   "ebpf_tracer",
								},
							})
						}
						lastSnapshots[key] = sock
					}
				}
			}
		}
	}
}

// getProcInfoForSocket retrieves process info for a socket by inode
func (e *EBPFTracerImpl) getProcInfoForSocket(sock SocketBinding) ProcessInfo {
	pc := NewProcessCollector()

	processes, _, err := pc.CollectAllProcesses(context.Background())
	if err != nil {
		return ProcessInfo{}
	}

	for pid, proc := range processes {
		// Find if this process owns the inode
		if e.processOwnsInode(pid, sock.Inode) {
			return proc
		}
	}

	return ProcessInfo{}
}

// processOwnsInode checks if a PID owns a specific socket inode
func (e *EBPFTracerImpl) processOwnsInode(pid uint32, inode uint64) bool {
	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return false
	}

	for _, entry := range entries {
		link, err := os.Readlink(fmt.Sprintf("%s/%s", fdDir, entry.Name()))
		if err != nil {
			continue
		}

		// Check if fd points to a socket inode
		if bytes.Contains([]byte(link), []byte(fmt.Sprintf("socket:[%d]", inode))) {
			return true
		}
	}

	return false
}

// emitEvent sends an event to the channel (non-blocking)
func (e *EBPFTracerImpl) emitEvent(evt ExecutionEvent) {
	select {
	case e.events <- evt:
	default:
		// Buffer full, skip event
		log.Printf("warning: event buffer full, dropping event type=%s", evt.EventType)
	}
}

// ProcTracerImpl is a pure Go fallback that polls /proc for changes
// No eBPF required - works without root or kernel support
type ProcTracerImpl struct {
	config          TracerConfig
	events          chan ExecutionEvent
	cancel          context.CancelFunc
	wg              sync.WaitGroup
	running         bool
	mu              sync.Mutex
	lastSnapshots   map[string]SocketBinding
	lastProcesses   map[uint32]ProcessInfo
	lastSnapshotMu  sync.RWMutex
}

// newProcTracer creates a /proc-based polling tracer
func newProcTracer(config TracerConfig) *ProcTracerImpl {
	return &ProcTracerImpl{
		config:        config,
		events:        make(chan ExecutionEvent, config.BufferSize),
		running:       false,
		lastSnapshots: make(map[string]SocketBinding),
		lastProcesses: make(map[uint32]ProcessInfo),
	}
}

// Start begins polling /proc for changes
func (p *ProcTracerImpl) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.running {
		return fmt.Errorf("tracer already running")
	}

	p.running = true
	ctx, p.cancel = context.WithCancel(ctx)

	p.wg.Add(1)
	go p.pollProcLoop(ctx)

	return nil
}

// Stop halts polling
func (p *ProcTracerImpl) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.running {
		return fmt.Errorf("tracer not running")
	}

	p.running = false
	if p.cancel != nil {
		p.cancel()
	}

	p.wg.Wait()
	close(p.events)

	return nil
}

// Events returns the event channel
func (p *ProcTracerImpl) Events() <-chan ExecutionEvent {
	return p.events
}

// pollProcLoop periodically checks /proc for changes
func (p *ProcTracerImpl) pollProcLoop(ctx context.Context) {
	defer p.wg.Done()

	ticker := time.NewTicker(p.config.PollInterval)
	defer ticker.Stop()

	sc := NewSocketCollector()
	pc := NewProcessCollector()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.detectSocketChanges(ctx, sc)
			p.detectProcessChanges(ctx, pc)
		}
	}
}

// detectSocketChanges finds new or modified sockets via /proc/net/*
func (p *ProcTracerImpl) detectSocketChanges(ctx context.Context, sc *SocketCollector) {
	now := time.Now()

	// Check TCP sockets
	if tcpSockets, err := sc.CollectTCP(ctx); err == nil {
		for _, sock := range tcpSockets {
			key := fmt.Sprintf("tcp:%s:%d", sock.LocalAddr, sock.LocalPort)
			p.lastSnapshotMu.RLock()
			_, exists := p.lastSnapshots[key]
			p.lastSnapshotMu.RUnlock()

			if !exists && p.config.EnableConnect {
				// New socket - emit SOCKET_CONNECT event
				procInfo := p.getProcInfoForSocket(sock)
				p.emitEvent(ExecutionEvent{
					EventType:     SOCKET_CONNECT,
					Timestamp:     now,
					ProcessInfo:   procInfo,
					SocketBinding: &sock,
					Metadata: map[string]string{
						"protocol": "tcp",
						"source":   "proc_tracer",
					},
				})

				p.lastSnapshotMu.Lock()
				p.lastSnapshots[key] = sock
				p.lastSnapshotMu.Unlock()
			}
		}
	}

	// Check TCP6 sockets
	if tcpSockets, err := sc.CollectTCP6(ctx); err == nil {
		for _, sock := range tcpSockets {
			key := fmt.Sprintf("tcp6:%s:%d", sock.LocalAddr, sock.LocalPort)
			p.lastSnapshotMu.RLock()
			_, exists := p.lastSnapshots[key]
			p.lastSnapshotMu.RUnlock()

			if !exists && p.config.EnableConnect {
				procInfo := p.getProcInfoForSocket(sock)
				p.emitEvent(ExecutionEvent{
					EventType:     SOCKET_CONNECT,
					Timestamp:     now,
					ProcessInfo:   procInfo,
					SocketBinding: &sock,
					Metadata: map[string]string{
						"protocol": "tcp6",
						"source":   "proc_tracer",
					},
				})

				p.lastSnapshotMu.Lock()
				p.lastSnapshots[key] = sock
				p.lastSnapshotMu.Unlock()
			}
		}
	}
}

// detectProcessChanges finds new processes via /proc
func (p *ProcTracerImpl) detectProcessChanges(ctx context.Context, pc *ProcessCollector) {
	if !p.config.EnableExecve {
		return
	}

	processes, _, err := pc.CollectAllProcesses(ctx)
	if err != nil {
		return
	}

	now := time.Now()

	for pid, proc := range processes {
		p.lastSnapshotMu.RLock()
		_, exists := p.lastProcesses[pid]
		p.lastSnapshotMu.RUnlock()

		if !exists {
			// New process - emit EXECVE event
			p.emitEvent(ExecutionEvent{
				EventType:   EXECVE,
				Timestamp:   now,
				ProcessInfo: proc,
				Metadata: map[string]string{
					"source": "proc_tracer",
				},
			})

			p.lastSnapshotMu.Lock()
			p.lastProcesses[pid] = proc
			p.lastSnapshotMu.Unlock()
		}
	}
}

// getProcInfoForSocket retrieves process info for a socket by inode
func (p *ProcTracerImpl) getProcInfoForSocket(sock SocketBinding) ProcessInfo {
	pc := NewProcessCollector()

	processes, _, err := pc.CollectAllProcesses(context.Background())
	if err != nil {
		return ProcessInfo{}
	}

	for pid, proc := range processes {
		if p.processOwnsInode(pid, sock.Inode) {
			return proc
		}
	}

	return ProcessInfo{}
}

// processOwnsInode checks if a PID owns a socket by inode number
func (p *ProcTracerImpl) processOwnsInode(pid uint32, inode uint64) bool {
	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return false
	}

	inodeStr := fmt.Sprintf("socket:[%d]", inode)

	for _, entry := range entries {
		link, err := os.Readlink(fmt.Sprintf("%s/%s", fdDir, entry.Name()))
		if err != nil {
			continue
		}

		if link == inodeStr {
			return true
		}
	}

	return false
}

// emitEvent sends an event to the channel (non-blocking)
func (p *ProcTracerImpl) emitEvent(evt ExecutionEvent) {
	select {
	case p.events <- evt:
	default:
		// Buffer full, skip event
	}
}

// MockTracer is a test implementation for unit tests
type MockTracer struct {
	events  chan ExecutionEvent
	running bool
	mu      sync.Mutex
}

// NewMockTracer creates a test tracer
func NewMockTracer() *MockTracer {
	return &MockTracer{
		events:  make(chan ExecutionEvent, 100),
		running: false,
	}
}

// Start begins the mock tracer
func (m *MockTracer) Start(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running = true
	return nil
}

// Stop halts the mock tracer
func (m *MockTracer) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.running = false
	close(m.events)
	return nil
}

// Events returns the event channel
func (m *MockTracer) Events() <-chan ExecutionEvent {
	return m.events
}

// EmitTestEvent adds a test event (for testing only)
func (m *MockTracer) EmitTestEvent(evt ExecutionEvent) {
	select {
	case m.events <- evt:
	default:
	}
}

// MarshalJSON implements JSON marshaling for ExecutionEvent
func (e *ExecutionEvent) MarshalJSON() ([]byte, error) {
	type Alias ExecutionEvent
	return json.Marshal(&struct {
		EventType string `json:"event_type"`
		*Alias
	}{
		EventType: string(e.EventType),
		Alias:     (*Alias)(e),
	})
}

// UnmarshalJSON implements JSON unmarshaling for ExecutionEvent
func (e *ExecutionEvent) UnmarshalJSON(data []byte) error {
	type Alias ExecutionEvent
	aux := &struct {
		EventType string `json:"event_type"`
		*Alias
	}{
		Alias: (*Alias)(e),
	}

	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	e.EventType = EventType(aux.EventType)
	return nil
}
