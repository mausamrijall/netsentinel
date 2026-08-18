package ebpf

import (
	"encoding/binary"
	"testing"
	"time"
)

func benchEventDetector(b *testing.B, allowlist *Allowlist) *EventDetector {
	b.Helper()
	ed := NewEventDetector(nil, allowlist)
	return ed
}

func putComm(dst *[16]byte, name string) {
	copy(dst[:], name)
}

func BenchmarkDetectProcessAnomalyAllowed(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	var comm [16]byte
	putComm(&comm, "sshd")

	evt := &ProcessEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         1234,
		UID:         0,
		Comm:        comm,
	}

	var filename [256]byte
	copy(filename[:], "/usr/sbin/sshd")
	evt.Filename = filename

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.detectProcessAnomaly(evt)
	}
}

func BenchmarkDetectProcessAnomalyDenied(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	var comm [16]byte
	putComm(&comm, "minerd")

	evt := &ProcessEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         4242,
		UID:         1000,
		Comm:        comm,
	}

	var filename [256]byte
	copy(filename[:], "/tmp/.x/evil")
	evt.Filename = filename

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.detectProcessAnomaly(evt)
	}
}

func BenchmarkDetectConnectionAnomaly(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	var comm [16]byte
	putComm(&comm, "evil")

	evt := &ConnectEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         7777,
		UID:         1000,
		SPort:       40000,
		DPort:       binary.BigEndian.Uint16([]byte{0x01, 0xBB}),
		DAddr:       binary.BigEndian.Uint32([]byte{45, 155, 205, 233}),
		Protocol:    6,
		Family:      2,
		Comm:        comm,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.detectConnectionAnomaly(evt)
	}
}

func BenchmarkDetectListeningAnomalyDenied(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	var comm [16]byte
	putComm(&comm, "cryptod")

	evt := &ListenEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         9999,
		UID:         1000,
		Port:        binary.BigEndian.Uint16([]byte{0x0C, 0xE8}), // 3304
		Addr:        0,
		Backlog:     128,
		Protocol:    6,
		Family:      2,
		Comm:        comm,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.detectListeningAnomaly(evt)
	}
}

func BenchmarkDetectListeningAnomalyUnexpectedPort(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	// nginx is allowlisted for 80/443; listen on 9001 is unexpected
	var comm [16]byte
	putComm(&comm, "nginx")

	evt := &ListenEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         5555,
		UID:         33,
		Port:        binary.BigEndian.Uint16([]byte{0x23, 0x29}), // 9001
		Addr:        0,
		Backlog:     128,
		Protocol:    6,
		Family:      2,
		Comm:        comm,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.detectListeningAnomaly(evt)
	}
}

func BenchmarkProcessEventDispatch(b *testing.B) {
	ed := benchEventDetector(b, DefaultAllowlist())

	var comm [16]byte
	putComm(&comm, "nginx")

	evt := &ProcessEvent{
		TimestampNs: uint64(time.Now().UnixNano()),
		PID:         5555,
		UID:         33,
		Comm:        comm,
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ed.processEvent(evt)
	}
}
