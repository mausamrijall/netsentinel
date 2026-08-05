package ebpf

import (
	"encoding/binary"
	"fmt"
	"net"
	"time"
)

// ProcessEvent represents a process execution event from eBPF
type ProcessEvent struct {
	TimestampNs uint64
	PID         uint32
	TID         uint32
	PPID        uint32
	UID         uint32
	GID         uint32
	ExitCode    uint32
	Comm        [16]byte
	Filename    [256]byte
	Argv        [512]byte
	StartTime   uint64
	Type        uint8 // 1=exec, 2=exit
}

// ConnectEvent represents a socket connection event from eBPF
type ConnectEvent struct {
	TimestampNs uint64
	PID         uint32
	UID         uint32
	GID         uint32
	SPort       uint16 // Source port (network byte order)
	DPort       uint16 // Destination port (network byte order)
	SAddr       uint32 // Source IP (network byte order)
	DAddr       uint32 // Destination IP (network byte order)
	Protocol    uint8  // IPPROTO_TCP=6, IPPROTO_UDP=17
	Family      uint8  // AF_INET=2, AF_INET6=10
	Direction   uint8  // 1=outbound, 2=inbound
	Comm        [16]byte
	Result      uint32
}

// ListenEvent represents a socket listen event from eBPF
type ListenEvent struct {
	TimestampNs uint64
	PID         uint32
	TID         uint32
	UID         uint32
	GID         uint32
	Port        uint16 // Listening port (network byte order)
	Addr        uint32 // Bind address (network byte order)
	Backlog     uint32 // Listen queue depth
	Protocol    uint8  // IPPROTO_TCP or IPPROTO_UDP
	Family      uint8  // AF_INET or AF_INET6
	Comm        [16]byte
	Inode       [16]byte
}

// GetTimestamp returns event timestamp as time.Time
func (pe *ProcessEvent) GetTimestamp() time.Time {
	return time.Unix(0, int64(pe.TimestampNs))
}

// GetComm returns process name (null-terminated string)
func (pe *ProcessEvent) GetComm() string {
	return string(cstring(pe.Comm[:]))
}

// GetFilename returns executable path
func (pe *ProcessEvent) GetFilename() string {
	return string(cstring(pe.Filename[:]))
}

// GetArgv returns first argument
func (pe *ProcessEvent) GetArgv() string {
	return string(cstring(pe.Argv[:]))
}

// GetComm returns process name
func (ce *ConnectEvent) GetComm() string {
	return string(cstring(ce.Comm[:]))
}

// GetSourceIP returns source IP address
func (ce *ConnectEvent) GetSourceIP() net.IP {
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, ce.SAddr)
	return ip
}

// GetDestIP returns destination IP address
func (ce *ConnectEvent) GetDestIP() net.IP {
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, ce.DAddr)
	return ip
}

// GetSourcePort returns source port (host byte order)
func (ce *ConnectEvent) GetSourcePort() uint16 {
	return binary.BigEndian.Uint16([]byte{byte(ce.SPort >> 8), byte(ce.SPort)})
}

// GetDestPort returns destination port (host byte order)
func (ce *ConnectEvent) GetDestPort() uint16 {
	return binary.BigEndian.Uint16([]byte{byte(ce.DPort >> 8), byte(ce.DPort)})
}

// String returns human-readable event description
func (ce *ConnectEvent) String() string {
	return fmt.Sprintf(
		"[%s] PID %d (%s): %s:%d -> %s:%d",
		time.Unix(0, int64(ce.TimestampNs)).Format("15:04:05"),
		ce.PID,
		ce.GetComm(),
		ce.GetSourceIP().String(),
		ce.GetSourcePort(),
		ce.GetDestIP().String(),
		ce.GetDestPort(),
	)
}

// GetComm returns process name
func (le *ListenEvent) GetComm() string {
	return string(cstring(le.Comm[:]))
}

// GetAddr returns bind address as IP
func (le *ListenEvent) GetAddr() net.IP {
	ip := make(net.IP, 4)
	binary.BigEndian.PutUint32(ip, le.Addr)
	return ip
}

// GetPort returns listening port (host byte order)
func (le *ListenEvent) GetPort() uint16 {
	return binary.BigEndian.Uint16([]byte{byte(le.Port >> 8), byte(le.Port)})
}

// String returns human-readable event description
func (le *ListenEvent) String() string {
	return fmt.Sprintf(
		"[%s] PID %d (%s): LISTEN %s:%d (backlog=%d)",
		time.Unix(0, int64(le.TimestampNs)).Format("15:04:05"),
		le.PID,
		le.GetComm(),
		le.GetAddr().String(),
		le.GetPort(),
		le.Backlog,
	)
}

// cstring extracts null-terminated string from byte array
func cstring(b []byte) []byte {
	for i, v := range b {
		if v == 0 {
			return b[:i]
		}
	}
	return b
}
