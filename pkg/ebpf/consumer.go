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

// EventConsumer reads events from eBPF ring buffer
type EventConsumer struct {
	spec     *ebpf.CollectionSpec
	coll     *ebpf.Collection
	reader   *ringbuf.Reader
	mu       sync.RWMutex
	closed   atomic.Bool
	eventsCh chan interface{} // For async reading

	// Statistics
	Stats struct {
		ProcessEvents  uint64
		ConnectEvents  uint64
		ListenEvents   uint64
		ReadErrors     uint64
		ParseErrors    uint64
		droppedRecords uint64
	}
}

// NewEventConsumer creates new consumer and loads eBPF programs
func NewEventConsumer(probePath string) (*EventConsumer, error) {
	ec := &EventConsumer{
		eventsCh: make(chan interface{}, 1000),
	}

	// Load eBPF bytecode from compiled object file
	spec, err := ebpf.LoadCollectionSpec(probePath)
	if err != nil {
		return nil, fmt.Errorf("load eBPF spec: %w", err)
	}

	ec.spec = spec

	// Load and attach eBPF programs
	coll, err := ebpf.NewCollectionWithOptions(spec, ebpf.CollectionOptions{})
	if err != nil {
		return nil, fmt.Errorf("load eBPF collection: %w", err)
	}

	ec.coll = coll

	// Create ring buffer reader
	rd, err := ringbuf.NewReader(coll.Maps["events"])
	if err != nil {
		coll.Close()
		return nil, fmt.Errorf("create ring buffer reader: %w", err)
	}

	ec.reader = rd

	log.Printf("[eBPF] Consumer initialized with %d programs", len(coll.Programs))

	return ec, nil
}

// Close closes eBPF programs and cleans up resources
func (ec *EventConsumer) Close() error {
	ec.closed.Store(true)

	if ec.reader != nil {
		if err := ec.reader.Close(); err != nil {
			log.Printf("close ring buffer reader: %v", err)
		}
	}

	if ec.coll != nil {
		ec.coll.Close()
	}

	close(ec.eventsCh)

	return nil
}

// ReadEvent reads next event from ring buffer (blocking)
func (ec *EventConsumer) ReadEvent() (interface{}, error) {
	if ec.closed.Load() {
		return nil, fmt.Errorf("consumer closed")
	}

	record, err := ec.reader.Read()
	if err != nil {
		atomic.AddUint64(&ec.Stats.ReadErrors, 1)
		return nil, fmt.Errorf("read ring buffer: %w", err)
	}

	// Detect event type by size and parse accordingly
	if len(record.RawSample) == binary.Size(&ProcessEvent{}) {
		event := &ProcessEvent{}
		if err := binary.Read(bytes.NewBuffer(record.RawSample), binary.LittleEndian, event); err != nil {
			atomic.AddUint64(&ec.Stats.ParseErrors, 1)
			return nil, fmt.Errorf("parse process event: %w", err)
		}
		atomic.AddUint64(&ec.Stats.ProcessEvents, 1)
		return event, nil
	}

	if len(record.RawSample) == binary.Size(&ConnectEvent{}) {
		event := &ConnectEvent{}
		if err := binary.Read(bytes.NewBuffer(record.RawSample), binary.LittleEndian, event); err != nil {
			atomic.AddUint64(&ec.Stats.ParseErrors, 1)
			return nil, fmt.Errorf("parse connect event: %w", err)
		}
		atomic.AddUint64(&ec.Stats.ConnectEvents, 1)
		return event, nil
	}

	if len(record.RawSample) == binary.Size(&ListenEvent{}) {
		event := &ListenEvent{}
		if err := binary.Read(bytes.NewBuffer(record.RawSample), binary.LittleEndian, event); err != nil {
			atomic.AddUint64(&ec.Stats.ParseErrors, 1)
			return nil, fmt.Errorf("parse listen event: %w", err)
		}
		atomic.AddUint64(&ec.Stats.ListenEvents, 1)
		return event, nil
	}

	return nil, fmt.Errorf("unknown event size: %d bytes", len(record.RawSample))
}

// StartReader begins reading events asynchronously and sends to channel
func (ec *EventConsumer) StartReader() error {
	go func() {
		for !ec.closed.Load() {
			event, err := ec.ReadEvent()
			if err != nil {
				log.Printf("[eBPF] Read error: %v", err)
				continue
			}

			select {
			case ec.eventsCh <- event:
			default:
				// Channel full, drop event
				atomic.AddUint64(&ec.Stats.droppedRecords, 1)
			}
		}
	}()

	return nil
}

// EventChannel returns channel for async event reading
func (ec *EventConsumer) EventChannel() <-chan interface{} {
	return ec.eventsCh
}

// GetStats returns event statistics
func (ec *EventConsumer) GetStats() map[string]uint64 {
	return map[string]uint64{
		"process_events":  atomic.LoadUint64(&ec.Stats.ProcessEvents),
		"connect_events":  atomic.LoadUint64(&ec.Stats.ConnectEvents),
		"listen_events":   atomic.LoadUint64(&ec.Stats.ListenEvents),
		"read_errors":     atomic.LoadUint64(&ec.Stats.ReadErrors),
		"parse_errors":    atomic.LoadUint64(&ec.Stats.ParseErrors),
		"dropped_records": atomic.LoadUint64(&ec.Stats.droppedRecords),
	}
}

// GetPrograms returns list of loaded eBPF programs
func (ec *EventConsumer) GetPrograms() []string {
	var progs []string
	if ec.coll == nil {
		return progs
	}

	for name := range ec.coll.Programs {
		progs = append(progs, name)
	}

	return progs
}

// GetMaps returns list of loaded eBPF maps
func (ec *EventConsumer) GetMaps() []string {
	var maps []string
	if ec.coll == nil {
		return maps
	}

	for name := range ec.coll.Maps {
		maps = append(maps, name)
	}

	return maps
}

// IsClosed returns whether consumer is closed
func (ec *EventConsumer) IsClosed() bool {
	return ec.closed.Load()
}
