package collector

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// CollectUnixSockets parses /proc/net/unix and returns all Unix domain sockets
// Format: Num RefCount Protocol Flags Type St Inode Path
// Example: 0: 00000003 0     0     0000 2  1
//          1: 00000003 0     0     0000 1  2216 /run/systemd/journal/stdout
func (sc *SocketCollector) CollectUnixSockets(ctx context.Context) ([]UnixSocketBinding, error) {
	f, err := os.Open("/proc/net/unix")
	if err != nil {
		// Unix sockets might not be available in all containers
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("open /proc/net/unix: %w", err)
	}
	defer f.Close()

	var bindings []UnixSocketBinding
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 64*1024)

	lineNo := 0
	now := time.Now().UnixNano()

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}

		lineNo++
		if lineNo == 1 { // Skip header line
			continue
		}

		text := scanner.Text()
		fields := strings.Fields(text)

		// Minimum fields: Num(0) RefCount(1) Protocol(2) Flags(3) Type(4) St(5) Inode(6)
		// Path is everything after the 7th field (can contain spaces)
		if len(fields) < 7 {
			continue
		}

		// Parse socket type (field 4: "1" = DGRAM, "2" = STREAM, etc.)
		sockType := parseUnixSocketType(fields[4])

		// Parse state (field 5)
		state := parseUnixSocketState(fields[5])

		// Parse inode (field 6)
		inode, _ := strconv.ParseUint(fields[6], 10, 64)

		// Parse UID (field 7 if present, otherwise 0)
		var uid uint32
		if len(fields) > 7 {
			uidVal, _ := strconv.ParseUint(fields[7], 10, 32)
			uid = uint32(uidVal)
		}

		// Path is everything from field 8 onwards (reconstructs spaces in path)
		path := ""
		if len(fields) > 8 {
			path = strings.Join(fields[8:], " ")
		}

		// Skip abstract sockets (path starts with @) by default
		// They can be included with a configuration flag, but most are ephemeral
		if strings.HasPrefix(path, "@") {
			continue
		}

		// Only collect sockets in LISTEN state (like we do for TCP/UDP)
		if state != "LISTEN" {
			continue
		}

		binding := UnixSocketBinding{
			Path:      path,
			Type:      sockType,
			State:     state,
			Inode:     inode,
			UID:       uid,
			RxQueue:   0, // Unix sockets don't have queue sizes in /proc/net/unix
			TxQueue:   0,
			Timestamp: now,
		}

		bindings = append(bindings, binding)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan /proc/net/unix: %w", err)
	}

	return bindings, nil
}

// parseUnixSocketType converts /proc/net/unix type field to human-readable string
func parseUnixSocketType(typeField string) UnixSocketType {
	// Type field: 1 = DGRAM, 2 = STREAM, 5 = SEQPACKET
	switch typeField {
	case "1":
		return UnixDgram
	case "2":
		return UnixStream
	case "5":
		return UnixSeqpacket
	default:
		return UnixStream // Default to stream
	}
}

// parseUnixSocketState converts /proc/net/unix state field to human-readable string
func parseUnixSocketState(stateField string) string {
	// Unix socket states (from /include/net/af_unix.h)
	// -1: unbound
	// 0: close
	// 1: bound
	// 2: listen
	states := map[string]string{
		"-1": "UNBOUND",
		"0":  "CLOSE",
		"1":  "BOUND",
		"2":  "LISTEN",
	}

	if s, ok := states[stateField]; ok {
		return s
	}

	// Try decimal parsing (some kernels use decimal)
	if val, err := strconv.ParseInt(stateField, 10, 64); err == nil {
		switch val {
		case -1:
			return "UNBOUND"
		case 0:
			return "CLOSE"
		case 1:
			return "BOUND"
		case 2:
			return "LISTEN"
		}
	}

	return "UNKNOWN"
}

// IsSafeSystemSocket checks if a Unix socket path is a critical system socket
// that should never be monitored for anomalies (used in allowlist logic)
func IsSafeSystemSocket(path string) bool {
	// Critical system sockets
	systemSockets := map[string]bool{
		"/run/systemd/journal/stdout":    true,
		"/run/systemd/journal/stderr":    true,
		"/run/systemd/journal/audit":     true,
		"/run/systemd/notify":            true,
		"/dev/log":                       true,
		"/run/syslog":                    true,
		"/var/run/syslog":                true,
		"/var/run/audit.sock":            true,
	}

	// Exact match
	if systemSockets[path] {
		return true
	}

	// Prefix match for common system paths
	systemPrefixes := []string{
		"/run/systemd/",
		"/var/run/systemd/",
		"/dev/",
		"/proc/",
		"/sys/",
	}

	for _, prefix := range systemPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}

	return false
}
