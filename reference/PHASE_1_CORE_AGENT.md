# Phase 1: Core Agent — Process & Socket Collection Daemon

## Overview

The Core Agent is a lightweight, high-performance Go daemon that runs on each monitored Linux host. It scans the `/proc` filesystem to extract active socket bindings, resolve them to processes, and emit structured telemetry for upstream consumption by the Correlation Engine.

**Key Responsibilities:**
- Scan `/proc/net/tcp`, `/proc/net/udp`, `/proc/net/tcp6`, `/proc/net/udp6` for active listening sockets
- Parse `/proc/[pid]/fd` to resolve socket inodes back to process PIDs
- Extract binary paths, process ownership, and bound interfaces
- Collect process metadata (cmdline, environment, effective user)
- Emit structured JSON snapshots at configurable intervals
- Maintain internal cache to detect rapid changes (port flip, process restart)

---

## Architecture

### Module Structure

```
internal/collector/
├── process.go       # Process metadata extraction (/proc/[pid]/ scanning)
├── socket.go        # Socket binding resolution (/proc/net/* parsing)
├── cache.go         # In-memory snapshot cache with change detection
├── types.go         # Shared data types for telemetry
└── collector.go     # Orchestration & concurrent worker pool
```

### Data Flow

```
+------------------+         +------------------+         +------------------+
| /proc/net/tcp    |         | /proc/[pid]/fd   |         | /proc/[pid]/     |
| /proc/net/udp    | ------> | Socket Inode Map | ------> | cmdline, cgroup  |
| /proc/net/tcp6   |         | PID → Inode      |         | exe symlink      |
| /proc/net/udp6   |         +------------------+         +------------------+
+------------------+
       |
       v
+------------------------------------------+
| Collector Worker Pool (Concurrent)      |
| - Parse socket listings                 |
| - Resolve inodes to PIDs                |
| - Extract process metadata              |
| - Merge into unified snapshot           |
+------------------------------------------+
       |
       v
+------------------------------------------+
| Snapshot Cache & Change Detection       |
| - Deduplicate identical snapshots       |
| - Flag port opens/closes                |
| - Timestamp and sequence number         |
+------------------------------------------+
       |
       v
+------------------------------------------+
| Telemetry Ready (JSON / Protobuf)       |
| [Emitted to Agent upstack]              |
+------------------------------------------+
```

---

## Implementation Details

### 1. Types Definition (`types.go`)

Define shared data structures for collection and telemetry:

```go
package collector

// SocketBinding represents a single listening socket endpoint
type SocketBinding struct {
	Protocol      string // "tcp", "udp", "tcp6", "udp6"
	LocalAddr     string // "127.0.0.1" or "::" for IPv6
	LocalPort     uint16 // 8080, 443, etc.
	State         string // "LISTEN", "ESTABLISHED" (for diagnostics)
	Inode         uint64 // FS inode number
	UID           uint32 // Effective user ID
	RxQueue       uint64 // Receive queue size
	TxQueue       uint64 // Transmit queue size
	Timestamp     int64  // Unix nanoseconds
}

// ProcessInfo represents metadata about a process
type ProcessInfo struct {
	PID           uint32   // Process ID
	PPID          uint32   // Parent PID
	Comm          string   // Process name from /proc/[pid]/comm
	Cmdline       string   // Full command line (parsed from /proc/[pid]/cmdline)
	BinaryPath    string   // Resolved path to executable (/proc/[pid]/exe symlink)
	UID           uint32   // Real UID
	GID           uint32   // Real GID
	User          string   // Username (resolved from UID)
	Cgroup        string   // cgroup v2 path (for container detection)
	Environment   map[string]string // Key environment variables (subset)
	Timestamp     int64    // Unix nanoseconds
}

// SocketSnapshot represents a point-in-time inventory of all listening sockets
// and the processes that own them
type SocketSnapshot struct {
	HostID        string                 // Unique host identifier (hostname or static UUID)
	SequenceNo    uint64                 // Monotonically increasing counter
	Timestamp     int64                  // Unix nanoseconds when snapshot was taken
	Sockets       []SocketBinding        // All active listening sockets
	Processes     map[uint32]ProcessInfo // Map of PID -> ProcessInfo for sockets
	Hash          string                 // SHA256(bincode(snapshot)) for dedup
	Changes       SnapshotChanges        // Delta from previous snapshot
}

// SnapshotChanges tracks what changed between successive snapshots
type SnapshotChanges struct {
	NewSockets    []SocketBinding  // Sockets that appeared
	ClosedSockets []SocketBinding  // Sockets that disappeared
	ModifiedSockets []SocketBinding // Sockets with state changes
}
```

### 2. Socket Collector (`socket.go`)

Parse `/proc/net/*` entries and extract listening sockets:

```go
package collector

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
)

// SocketCollector parses /proc/net/tcp, /proc/net/udp, etc.
type SocketCollector struct {
	// Cached inode → PID map (built by ProcessCollector)
	inodeToPID map[uint64]uint32
}

// CollectTCP parses /proc/net/tcp and returns listening sockets
func (sc *SocketCollector) CollectTCP(ctx context.Context) ([]SocketBinding, error) {
	return sc.parseSocketFile(ctx, "/proc/net/tcp", "tcp")
}

// CollectUDP parses /proc/net/udp and returns listening sockets
func (sc *SocketCollector) CollectUDP(ctx context.Context) ([]SocketBinding, error) {
	return sc.parseSocketFile(ctx, "/proc/net/udp", "udp")
}

// CollectTCP6 parses /proc/net/tcp6 and returns listening sockets
func (sc *SocketCollector) CollectTCP6(ctx context.Context) ([]SocketBinding, error) {
	return sc.parseSocketFile(ctx, "/proc/net/tcp6", "tcp6")
}

// CollectUDP6 parses /proc/net/udp6 and returns listening sockets
func (sc *SocketCollector) CollectUDP6(ctx context.Context) ([]SocketBinding, error) {
	return sc.parseSocketFile(ctx, "/proc/net/udp6", "udp6")
}

// parseSocketFile parses a /proc/net/* file and extracts listening sockets
func (sc *SocketCollector) parseSocketFile(ctx context.Context, path, proto string) ([]SocketBinding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var bindings []SocketBinding
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024) // Allocate buffer once

	lineNo := 0
	for scanner.Scan() {
		lineNo++
		if lineNo == 1 { // Skip header
			continue
		}

		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue // Malformed line
		}

		// Parse: sl local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode ...
		localAddr, localPort, err := parseAddr(fields[1], proto)
		if err != nil {
			continue
		}

		state := parseState(fields[3])
		if state != "LISTEN" {
			continue // Only interested in LISTEN sockets
		}

		rxQueue, _ := strconv.ParseUint(fields[4], 16, 64)
		txQueue, _ := strconv.ParseUint(fields[5], 16, 64)
		uid, _ := strconv.ParseUint(fields[7], 10, 32)
		inode, _ := strconv.ParseUint(fields[9], 10, 64)

		binding := SocketBinding{
			Protocol:  proto,
			LocalAddr: localAddr,
			LocalPort: localPort,
			State:     state,
			Inode:     inode,
			UID:       uint32(uid),
			RxQueue:   rxQueue,
			TxQueue:   txQueue,
			Timestamp: time.Now().UnixNano(),
		}

		bindings = append(bindings, binding)
	}

	return bindings, scanner.Err()
}

// parseAddr decodes a hex address:port string from /proc/net/*
// Format: "0100007F:1F90" (127.0.0.1:8080 in little-endian hex)
func parseAddr(hexAddr string, proto string) (string, uint16, error) {
	parts := strings.Split(hexAddr, ":")
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("invalid address format: %s", hexAddr)
	}

	addrHex, portHex := parts[0], parts[1]

	// Decode port (big-endian)
	portVal, _ := strconv.ParseUint(portHex, 16, 16)
	port := uint16(portVal)

	// Decode address (little-endian for IPv4, big-endian for IPv6)
	var addr string
	if proto == "tcp" || proto == "udp" {
		// IPv4: little-endian
		addrBytes, _ := hex.DecodeString(addrHex)
		// Reverse for display (kernel stores in little-endian)
		if len(addrBytes) == 4 {
			addr = fmt.Sprintf("%d.%d.%d.%d", addrBytes[3], addrBytes[2], addrBytes[1], addrBytes[0])
		}
	} else {
		// IPv6: big-endian groups of 4 bytes
		addr = formatIPv6(addrHex)
	}

	return addr, port, nil
}

func formatIPv6(hexAddr string) string {
	// Convert hex string like "0000000000000000FFFF0000127000001" to IPv6 notation
	// This is a simplified version; full implementation handles IPv6 properly
	addrBytes, _ := hex.DecodeString(hexAddr)
	if len(addrBytes) == 16 {
		return net.IP(addrBytes).String()
	}
	return "::"
}

func parseState(hexState string) string {
	states := map[string]string{
		"01": "ESTABLISHED",
		"02": "SYN_SENT",
		"03": "SYN_RECV",
		"04": "FIN_WAIT1",
		"05": "FIN_WAIT2",
		"06": "TIME_WAIT",
		"07": "CLOSE",
		"08": "CLOSE_WAIT",
		"09": "LAST_ACK",
		"0A": "LISTEN",
		"0B": "CLOSING",
	}
	if s, ok := states[hexState]; ok {
		return s
	}
	return "UNKNOWN"
}
```

### 3. Process Collector (`process.go`)

Extract process metadata and build inode-to-PID mapping:

```go
package collector

import (
	"bufio"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ProcessCollector extracts metadata from /proc/[pid]/ entries
type ProcessCollector struct{}

// CollectAllProcesses scans /proc to find all running processes
// Returns map of PID -> ProcessInfo and inode -> PID mapping
func (pc *ProcessCollector) CollectAllProcesses(ctx context.Context) (
	map[uint32]ProcessInfo,
	map[uint64]uint32, // inode -> PID
	error,
) {
	pidDir, err := os.Open("/proc")
	if err != nil {
		return nil, nil, fmt.Errorf("open /proc: %w", err)
	}
	defer pidDir.Close()

	entries, err := pidDir.Readdirnames(-1)
	if err != nil {
		return nil, nil, fmt.Errorf("readdir /proc: %w", err)
	}

	processes := make(map[uint32]ProcessInfo)
	inodeToPID := make(map[uint64]uint32)

	for _, entry := range entries {
		pid, err := strconv.ParseUint(entry, 10, 32)
		if err != nil {
			continue // Not a PID directory
		}

		pidVal := uint32(pid)
		procInfo, fdMap, err := pc.collectProcessInfo(pidVal)
		if err != nil {
			continue // Process may have exited
		}

		if procInfo != nil {
			processes[pidVal] = *procInfo
			for inode := range fdMap {
				inodeToPID[inode] = pidVal
			}
		}
	}

	return processes, inodeToPID, nil
}

// collectProcessInfo extracts metadata for a single process
func (pc *ProcessCollector) collectProcessInfo(pid uint32) (*ProcessInfo, map[uint64]bool, error) {
	procPath := fmt.Sprintf("/proc/%d", pid)

	// Read /proc/[pid]/stat for basic info
	statData, err := os.ReadFile(filepath.Join(procPath, "stat"))
	if err != nil {
		return nil, nil, err
	}

	stat := parseStatFile(string(statData))

	// Read /proc/[pid]/cmdline
	cmdlineData, _ := os.ReadFile(filepath.Join(procPath, "cmdline"))
	cmdline := strings.ReplaceAll(string(cmdlineData), "\x00", " ")

	// Read /proc/[pid]/exe symlink
	exePath, _ := os.Readlink(filepath.Join(procPath, "exe"))

	// Read /proc/[pid]/cgroup for container detection
	cgroupData, _ := os.ReadFile(filepath.Join(procPath, "cgroup"))
	cgroup := strings.TrimSpace(string(cgroupData))

	// Resolve username
	userName := fmt.Sprintf("uid:%d", stat.UID)
	if u, err := user.LookupId(fmt.Sprintf("%d", stat.UID)); err == nil {
		userName = u.Username
	}

	procInfo := &ProcessInfo{
		PID:        pid,
		PPID:       stat.PPID,
		Comm:       stat.Comm,
		Cmdline:    strings.TrimSpace(cmdline),
		BinaryPath: exePath,
		UID:        stat.UID,
		GID:        stat.GID,
		User:       userName,
		Cgroup:     strings.TrimSpace(cgroup),
		Timestamp:  time.Now().UnixNano(),
	}

	// Extract file descriptors and socket inodes
	fdMap := pc.extractFDs(pid)

	return procInfo, fdMap, nil
}

// extractFDs reads /proc/[pid]/fd to find socket inodes
func (pc *ProcessCollector) extractFDs(pid uint32) map[uint64]bool {
	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	fdInodes := make(map[uint64]bool)

	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return fdInodes
	}

	for _, entry := range entries {
		fdPath := filepath.Join(fdDir, entry.Name())
		stat, err := os.Stat(fdPath)
		if err != nil {
			continue
		}
		sys := stat.Sys()
		if sys != nil && sys.(*syscall.Stat_t) != nil {
			inode := sys.(*syscall.Stat_t).Ino
			fdInodes[inode] = true
		}
	}

	return fdInodes
}

// StatInfo parsed from /proc/[pid]/stat
type StatInfo struct {
	Comm  string
	PID   uint32
	PPID  uint32
	UID   uint32
	GID   uint32
	Vsize uint64
	RSS   uint64
}

func parseStatFile(stat string) StatInfo {
	// Format: pid (comm) state ppid pgrp session tty_nr tpgid flags minflt cminflt majflt cmajflt utime stime cutime cstime priority nice num_threads itrealvalue starttime vsize rss ...
	// Extract carefully due to (comm) with spaces
	endParen := strings.LastIndex(stat, ")")
	fields := strings.Fields(stat[endParen+1:])

	info := StatInfo{}
	if len(fields) > 2 {
		info.PPID, _ = strconv.ParseUint(fields[1], 10, 32)
	}
	if len(fields) > 18 {
		info.Vsize, _ = strconv.ParseUint(fields[18], 10, 64)
		info.RSS, _ = strconv.ParseUint(fields[19], 10, 64)
	}

	// Extract comm from original stat
	startParen := strings.Index(stat, "(")
	if startParen >= 0 && endParen > startParen {
		info.Comm = stat[startParen+1 : endParen]
	}

	// Status file has cleaner UID/GID
	pidVal, _ := strconv.ParseUint(stat[:strings.Index(stat, " ")], 10, 32)
	info.PID = uint32(pidVal)

	return info
}
```

### 4. Collector Orchestrator (`collector.go`)

Coordinate concurrent collection and snapshot management:

```go
package collector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"time"
)

// Collector is the main entry point for socket and process collection
type Collector struct {
	socketCollector   *SocketCollector
	processCollector  *ProcessCollector
	lastSnapshot      *SocketSnapshot
	snapshotMu        sync.RWMutex
	collectionTimeout time.Duration
	workers           int
}

// NewCollector creates a new collector instance
func NewCollector(workers int, timeout time.Duration) *Collector {
	if workers <= 0 {
		workers = 4
	}
	if timeout == 0 {
		timeout = 10 * time.Second
	}

	return &Collector{
		socketCollector:   &SocketCollector{},
		processCollector:  &ProcessCollector{},
		collectionTimeout: timeout,
		workers:           workers,
	}
}

// CollectSnapshot captures a point-in-time snapshot of all listening sockets
func (c *Collector) CollectSnapshot(ctx context.Context, hostID string) (*SocketSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, c.collectionTimeout)
	defer cancel()

	// Collect processes and build inode map (sequential, required for socket resolution)
	processes, inodeToPID, err := c.processCollector.CollectAllProcesses(ctx)
	if err != nil {
		return nil, fmt.Errorf("collect processes: %w", err)
	}

	// Collect sockets concurrently
	socketChan := make(chan []SocketBinding, 4)
	errChan := make(chan error, 4)
	var wg sync.WaitGroup

	protocols := []struct {
		name string
		fn   func(context.Context) ([]SocketBinding, error)
	}{
		{"tcp", c.socketCollector.CollectTCP},
		{"udp", c.socketCollector.CollectUDP},
		{"tcp6", c.socketCollector.CollectTCP6},
		{"udp6", c.socketCollector.CollectUDP6},
	}

	wg.Add(len(protocols))
	for _, proto := range protocols {
		go func(p struct {
			name string
			fn   func(context.Context) ([]SocketBinding, error)
		}) {
			defer wg.Done()
			sockets, err := p.fn(ctx)
			if err != nil {
				errChan <- err
				return
			}
			socketChan <- sockets
		}(proto)
	}

	go func() {
		wg.Wait()
		close(socketChan)
		close(errChan)
	}()

	// Merge socket results
	var allSockets []SocketBinding
	for sockets := range socketChan {
		allSockets = append(allSockets, sockets...)
	}

	// Check for collection errors
	for err := range errChan {
		if err != nil {
			return nil, err
		}
	}

	// Build snapshot
	snapshot := &SocketSnapshot{
		HostID:    hostID,
		Timestamp: time.Now().UnixNano(),
		Sockets:   allSockets,
		Processes: processes,
	}

	// Increment sequence number
	c.snapshotMu.RLock()
	if c.lastSnapshot != nil {
		snapshot.SequenceNo = c.lastSnapshot.SequenceNo + 1
	}
	c.snapshotMu.RUnlock()

	// Compute hash for deduplication
	snapshot.Hash = c.hashSnapshot(snapshot)

	// Detect changes
	snapshot.Changes = c.detectChanges(snapshot)

	c.snapshotMu.Lock()
	c.lastSnapshot = snapshot
	c.snapshotMu.Unlock()

	return snapshot, nil
}

// hashSnapshot computes a SHA256 hash of the snapshot for deduplication
func (c *Collector) hashSnapshot(snap *SocketSnapshot) string {
	h := sha256.New()

	for _, s := range snap.Sockets {
		fmt.Fprintf(h, "%s:%s:%d\n", s.Protocol, s.LocalAddr, s.LocalPort)
	}

	return hex.EncodeToString(h.Sum(nil))
}

// detectChanges compares current snapshot to previous one
func (c *Collector) detectChanges(snap *SocketSnapshot) SnapshotChanges {
	c.snapshotMu.RLock()
	defer c.snapshotMu.RUnlock()

	if c.lastSnapshot == nil {
		return SnapshotChanges{}
	}

	// Simple change detection: compare socket sets
	oldSocketMap := make(map[string]SocketBinding)
	for _, s := range c.lastSnapshot.Sockets {
		key := fmt.Sprintf("%s:%s:%d", s.Protocol, s.LocalAddr, s.LocalPort)
		oldSocketMap[key] = s
	}

	var changes SnapshotChanges
	for _, s := range snap.Sockets {
		key := fmt.Sprintf("%s:%s:%d", s.Protocol, s.LocalAddr, s.LocalPort)
		if _, exists := oldSocketMap[key]; !exists {
			changes.NewSockets = append(changes.NewSockets, s)
		}
		delete(oldSocketMap, key)
	}

	for _, s := range oldSocketMap {
		changes.ClosedSockets = append(changes.ClosedSockets, s)
	}

	return changes
}

// LastSnapshot returns the most recent snapshot
func (c *Collector) LastSnapshot() *SocketSnapshot {
	c.snapshotMu.RLock()
	defer c.snapshotMu.RUnlock()
	return c.lastSnapshot
}
```

---

## Testing Strategy

### Unit Tests (`collector_test.go`, `socket_test.go`, `process_test.go`)

- **Socket parsing**: Test `/proc/net/*` file parsing with mock data
- **Process extraction**: Verify cmdline parsing, UID resolution
- **Change detection**: Confirm SnapshotChanges correctly identifies deltas
- **Concurrent safety**: Race detection on collector state
- **Error handling**: Handle missing/malformed `/proc` files gracefully

### Integration Tests

- Launch a test HTTP server on a random port
- Collect snapshots before and after
- Verify socket appears in collection
- Kill server, verify socket removal detected

### Benchmarks

- Profile allocation rates (aim for <100 allocs per snapshot)
- Measure collection latency on 1k+ processes
- Test concurrent collection scaling

---

## Configuration & Deployment

### Collector Configuration (injected via mgo DI)

```go
type Config struct {
	// Interval between snapshots
	CollectionInterval time.Duration
	// Worker count for concurrent collection
	Workers int
	// Timeout per collection cycle
	CollectionTimeout time.Duration
	// Enable process environment capture (security consideration)
	CaptureEnvironment bool
	// Process filter (e.g., exclude system daemons)
	ProcessFilter func(p ProcessInfo) bool
}
```

### Lifecycle (mgo Provider)

The collector integrates into mgo's boot sequence as a registered service in the DI container. On shutdown, flush any pending snapshots.

---

## Performance Considerations

1. **Zero-allocation for repeated collections**: Reuse buffers, preallocate slices
2. **Concurrent protocol parsing**: TCP, UDP, TCP6, UDP6 collected in parallel
3. **Change-based emission**: Only emit snapshots when sockets change
4. **Caching**: Keep inode → PID mapping across collections for quick lookups
5. **Memory efficiency**: Don't store full cmdline for every process; truncate if > 256 bytes

---

## Security & Permissions

- Runs as root or with `CAP_SYS_ADMIN` (required for reliable `/proc` access)
- Does not modify `/proc` files; read-only
- Sanitize binary paths and cmdlines before logging (no secrets exposure)

---

## Next Steps (Phase 2)

- Parse Nginx configuration files
- Tail access logs in real-time
- Correlate collected sockets against public routes
- Flag unmapped listeners as anomalies
