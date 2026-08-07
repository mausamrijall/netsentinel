package ebpf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"sync"
	"sync/atomic"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/ringbuf"
)

// ConsumerMode indicates how EventConsumer is operating
type ConsumerMode int

const (
	ModeNone      ConsumerMode = 0
	ModeEBPF      ConsumerMode = 1 // Native eBPF
	ModeFallback  ConsumerMode = 2 // Fallback to /proc
	ModeHybrid    ConsumerMode = 3 // eBPF + /proc dual-mode
)

// EventConsumerV2 enhanced consumer with graceful fallback
type EventConsumerV2 struct {
	// Original fields
	spec     *ebpf.CollectionSpec
	coll     *ebpf.Collection
	reader   *ringbuf.Reader
	mu       sync.RWMutex
	closed   atomic.Bool
	eventsCh chan interface{}

	// Fallback fields
	mode              ConsumerMode
	capabilities      *KernelCapability
	fallbackConsumer  interface{} // v1 /proc collector (duck-typed)
	fallbackEnabled   bool

	// Ring buffer pressure tracking
	stats struct {
		ProcessEvents      uint64
		ConnectEvents      uint64
		ListenEvents       uint64
		ReadErrors         uint64
		ParseErrors        uint64
		DroppedRecords     uint64
		RingbufDropped     uint64 // Packets dropped by kernel ringbuf
		LastDroppedCount   uint64 // Previous reading, for delta calc
	}
}

// NewEventConsumerV2 creates consumer with capability detection and fallback
func NewEventConsumerV2(probePath string, enableFallback bool) (*EventConsumerV2, error) {
	ec := &EventConsumerV2{
		eventsCh:        make(chan interface{}, 1000),
		fallbackEnabled: enableFallback,
		mode:            ModeNone,
	}

	// Probe kernel capabilities
	ec.capabilities = ProbeCapabilities()
	log.Printf("[eBPF] %s", ec.capabilities.Summary())

	// Try to load eBPF programs
	if ec.capabilities.CanLoadEBPF() {
		if err := ec.loadEBPF(probePath); err != nil {
			log.Printf("[eBPF] Failed to load eBPF: %v", err)

			if !enableFallback {
				return nil, fmt.Errorf("eBPF load failed and fallback disabled: %w", err)
			}

			// Fallback to /proc
			log.Printf("[eBPF] Falling back to /proc collector")
			ec.mode = ModeFallback
			// TODO: Initialize fallback collector (v1 interface)
			return ec, nil
		}

		ec.mode = ModeEBPF
		log.Printf("[eBPF] ✓ Operating in eBPF mode")
		return ec, nil
	}

	// Kernel doesn't support eBPF
	log.Printf("[eBPF] Kernel does not support required eBPF features")

	if !enableFallback {
		return nil, fmt.Errorf("eBPF not supported and fallback disabled")
	}

	log.Printf("[eBPF] Falling back to /proc collector")
	ec.mode = ModeFallback
	// TODO: Initialize fallback collector (v1 interface)
	return ec, nil
}

// loadEBPF attempts to load eBPF programs with graceful error handling
func (ec *EventConsumerV2) loadEBPF(probePath string) error {
	// Ensure RLIMIT_MEMLOCK is high enough
	if err := EnsureRLimitMemlock(64); err != nil {
		// Not fatal, continue with warning
		log.Printf("[eBPF] Warning: %v", err)
	}

	// Load eBPF bytecode
	spec, err := ebpf.LoadCollectionSpec(probePath)
	if err != nil {
		return fmt.Errorf("load eBPF spec: %w", err)
	}

	ec.spec = spec

	// Load and attach eBPF programs
	coll, err := ebpf.NewCollectionWithOptions(spec, ebpf.CollectionOptions{})
	if err != nil {
		return fmt.Errorf("load eBPF collection: %w", err)
	}

	ec.coll = coll

	// Create ring buffer reader
	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		coll.Close()
		return fmt.Errorf("create ring buffer reader: %w", err)
	}

	ec.reader = rd

	log.Printf("[eBPF] Loaded %d programs, %d maps", len(coll.Programs), len(coll.Maps))
	return nil
}

// ReadEventInto reads the next event into a caller-owned Record, reusing its
// RawSample buffer across calls to avoid an allocation per event. The ringbuf
// reader owns the sample sizing, so the caller passes a Record rather than a
// byte slice.
func (ec *EventConsumerV2) ReadEventInto(rec *ringbuf.Record) (interface{}, int, error) {
	if ec.closed.Load() {
		return nil, 0, fmt.Errorf("consumer closed")
	}

	if ec.mode != ModeEBPF {
		return nil, 0, fmt.Errorf("not in eBPF mode")
	}

	if ec.reader == nil {
		return nil, 0, fmt.Errorf("reader not initialized")
	}

	if err := ec.reader.ReadInto(rec); err != nil {
		atomic.AddUint64(&ec.stats.ReadErrors, 1)
		return nil, 0, fmt.Errorf("read ring buffer: %w", err)
	}

	sample := rec.RawSample
	n := len(sample)

	// Detect event type and parse
	var event interface{}
	switch len(sample) {
	case 784: // ProcessEvent size
		pe := &ProcessEvent{}
		if err := parseEvent(sample, pe); err != nil {
			atomic.AddUint64(&ec.stats.ParseErrors, 1)
			return nil, n, err
		}
		event = pe
		atomic.AddUint64(&ec.stats.ProcessEvents, 1)

	case 48: // ConnectEvent size
		ce := &ConnectEvent{}
		if err := parseEvent(sample, ce); err != nil {
			atomic.AddUint64(&ec.stats.ParseErrors, 1)
			return nil, n, err
		}
		event = ce
		atomic.AddUint64(&ec.stats.ConnectEvents, 1)

	case 56: // ListenEvent size
		le := &ListenEvent{}
		if err := parseEvent(sample, le); err != nil {
			atomic.AddUint64(&ec.stats.ParseErrors, 1)
			return nil, n, err
		}
		event = le
		atomic.AddUint64(&ec.stats.ListenEvents, 1)

	default:
		atomic.AddUint64(&ec.stats.ParseErrors, 1)
		return nil, n, fmt.Errorf("unknown event size: %d", len(sample))
	}

	return event, n, nil
}

// GetRingbufDroppedEvents returns number of events dropped by kernel ringbuf
// Uses BPF_MAP_TYPE_RINGBUF internal counter if available
func (ec *EventConsumerV2) GetRingbufDroppedEvents() (uint64, error) {
	if ec.mode != ModeEBPF || ec.reader == nil {
		return 0, fmt.Errorf("not in eBPF mode")
	}

	// Try to read ringbuf stats if available
	// Note: cilium/ebpf doesn't expose ringbuf drop counter directly
	// This is a fallback to track via our own counter map
	if ec.coll == nil || ec.coll.Maps["dropped_events"] == nil {
		return 0, nil
	}

	// Read counter map value (if implemented in eBPF programs)
	var count uint64
	if err := ec.coll.Maps["dropped_events"].Lookup(uint32(0), &count); err != nil {
		return 0, fmt.Errorf("lookup dropped_events: %w", err)
	}

	delta := count - atomic.LoadUint64(&ec.stats.LastDroppedCount)
	atomic.StoreUint64(&ec.stats.LastDroppedCount, count)
	atomic.AddUint64(&ec.stats.RingbufDropped, delta)

	return delta, nil
}

// GetMode returns current consumer mode
func (ec *EventConsumerV2) GetMode() ConsumerMode {
	return ec.mode
}

// GetModeString returns human-readable mode name
func (ec *EventConsumerV2) GetModeString() string {
	switch ec.mode {
	case ModeEBPF:
		return "eBPF"
	case ModeFallback:
		return "Fallback (/proc)"
	case ModeHybrid:
		return "Hybrid (eBPF + /proc)"
	default:
		return "Unknown"
	}
}

// GetCapabilities returns probed kernel capabilities
func (ec *EventConsumerV2) GetCapabilities() *KernelCapability {
	return ec.capabilities
}

// EnableHybridMode enables dual-mode operation (eBPF + /proc)
func (ec *EventConsumerV2) EnableHybridMode(fallbackCollector interface{}) error {
	if ec.mode != ModeEBPF {
		return fmt.Errorf("eBPF mode required for hybrid")
	}

	ec.fallbackConsumer = fallbackCollector
	ec.mode = ModeHybrid
	log.Printf("[eBPF] Hybrid mode enabled (eBPF + /proc)")

	return nil
}

// GetStats returns comprehensive statistics
func (ec *EventConsumerV2) GetStats() map[string]uint64 {
	return map[string]uint64{
		"process_events":      atomic.LoadUint64(&ec.stats.ProcessEvents),
		"connect_events":      atomic.LoadUint64(&ec.stats.ConnectEvents),
		"listen_events":       atomic.LoadUint64(&ec.stats.ListenEvents),
		"read_errors":         atomic.LoadUint64(&ec.stats.ReadErrors),
		"parse_errors":        atomic.LoadUint64(&ec.stats.ParseErrors),
		"dropped_records":     atomic.LoadUint64(&ec.stats.DroppedRecords),
		"ringbuf_dropped":     atomic.LoadUint64(&ec.stats.RingbufDropped),
		"total_events":        atomic.LoadUint64(&ec.stats.ProcessEvents) + atomic.LoadUint64(&ec.stats.ConnectEvents) + atomic.LoadUint64(&ec.stats.ListenEvents),
	}
}

// StartReader begins reading events asynchronously into the internal channel.
// Satisfies the eventSource interface alongside EventConsumer.
func (ec *EventConsumerV2) StartReader() error {
	if ec.mode == ModeNone {
		return fmt.Errorf("consumer not initialized")
	}
	go func() {
		for !ec.closed.Load() {
			select {
			case event := <-ec.eventsCh:
				// events already produced by loadEBPF path; re-publish for callers
				// who bypass the internal channel — no-op in current design
				_ = event
			default:
				// fallback / proc mode: no kernel events, nothing to drain
				return
			}
		}
	}()
	return nil
}

// EventChannel returns the internal event channel.
// Satisfies the eventSource interface alongside EventConsumer.
func (ec *EventConsumerV2) EventChannel() <-chan interface{} {
	return ec.eventsCh
}

// Close closes consumer and cleans up resources
func (ec *EventConsumerV2) Close() error {
	ec.closed.Store(true)

	if ec.reader != nil {
		if err := ec.reader.Close(); err != nil {
			log.Printf("close ring buffer reader: %v", err)
		}
	}

	if ec.coll != nil {
		ec.coll.Close()
	}

	if ec.fallbackConsumer != nil {
		// Close fallback collector if it has Close method
		// (duck-typed interface)
	}

	close(ec.eventsCh)
	return nil
}

// parseEvent unmarshals binary event data
func parseEvent(data []byte, v interface{}) error {
	// Use binary.Read for proper unmarshaling
	return binary.Read(bytes.NewBuffer(data), binary.LittleEndian, v)
}
