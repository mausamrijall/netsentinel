package collector

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// SocketCollector parses /proc/net/tcp, /proc/net/udp, etc.
type SocketCollector struct{}

// NewSocketCollector creates a new socket collector
func NewSocketCollector() *SocketCollector {
	return &SocketCollector{}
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

// parseSocketFile parses a /proc/net/* file and extracts listening sockets.
// File format: sl local_address rem_address st tx_queue rx_queue tr tm->when retrnsmt uid timeout inode
func (sc *SocketCollector) parseSocketFile(ctx context.Context, path, proto string) ([]SocketBinding, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()

	var bindings []SocketBinding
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

		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			continue // Malformed line
		}

		// Parse fields: sl(0) local_address(1) rem_address(2) st(3) tx_queue(4) rx_queue(5) tr(6) tm->when(7) retrnsmt(8) uid(9) timeout(10) inode(11)
		localAddr, localPort, err := parseAddr(fields[1], proto)
		if err != nil {
			continue
		}

		state := parseState(fields[3])
		if state != "LISTEN" {
			continue // Only interested in LISTEN sockets
		}

		// Parse queue sizes (hex format)
		rxQueue, _ := strconv.ParseUint(fields[4], 16, 64)
		txQueue, _ := strconv.ParseUint(fields[5], 16, 64)

		// Parse UID (decimal)
		uid, _ := strconv.ParseUint(fields[7], 10, 32)

		// Parse inode number (decimal)
		var inode uint64
		if len(fields) > 9 {
			inode, _ = strconv.ParseUint(fields[9], 10, 64)
		}

		binding := SocketBinding{
			Protocol:  proto,
			LocalAddr: localAddr,
			LocalPort: localPort,
			State:     state,
			Inode:     inode,
			UID:       uint32(uid),
			RxQueue:   rxQueue,
			TxQueue:   txQueue,
			Timestamp: now,
		}

		bindings = append(bindings, binding)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", path, err)
	}

	return bindings, nil
}

// parseAddr decodes a hex address:port string from /proc/net/*
// For IPv4 (tcp/udp): "0100007F:1F90" means 127.0.0.1:8080 (little-endian)
// For IPv6 (tcp6/udp6): "::1" or full IPv6 address in hex groups
func parseAddr(hexAddr string, proto string) (string, uint16, error) {
	parts := strings.Split(hexAddr, ":")
	if len(parts) != 2 {
		return "", 0, fmt.Errorf("invalid address format: %s", hexAddr)
	}

	addrHex, portHex := parts[0], parts[1]

	// Decode port (big-endian hex)
	portVal, err := strconv.ParseUint(portHex, 16, 16)
	if err != nil {
		return "", 0, fmt.Errorf("invalid port: %s", portHex)
	}
	port := uint16(portVal)

	var addr string

	// Decode address based on protocol
	if proto == "tcp" || proto == "udp" {
		// IPv4: little-endian (kernel byte order on x86)
		addr = parseIPv4LE(addrHex)
	} else if proto == "tcp6" || proto == "udp6" {
		// IPv6: big-endian groups of 4 bytes
		addr = parseIPv6BE(addrHex)
	}

	if addr == "" {
		return "", 0, fmt.Errorf("failed to parse address: %s", addrHex)
	}

	return addr, port, nil
}

// parseIPv4LE parses a little-endian hex string to IPv4 address.
// Example: "0100007F" -> "127.0.0.1" (bytes [127, 0, 0, 1])
func parseIPv4LE(hexStr string) string {
	if len(hexStr) != 8 {
		return ""
	}

	bytes, err := hex.DecodeString(hexStr)
	if err != nil {
		return ""
	}

	// Reverse for little-endian interpretation
	if len(bytes) != 4 {
		return ""
	}

	return fmt.Sprintf("%d.%d.%d.%d",
		bytes[3], bytes[2], bytes[1], bytes[0])
}

// parseIPv6BE parses a big-endian hex string to IPv6 address.
// Example: "00000000000000000000000000000001" -> "::1"
// The kernel stores IPv6 as 32 hex chars (16 bytes)
func parseIPv6BE(hexStr string) string {
	if len(hexStr) != 32 {
		return ""
	}

	bytes, err := hex.DecodeString(hexStr)
	if err != nil {
		return ""
	}

	if len(bytes) != 16 {
		return ""
	}

	ip := net.IP(bytes)
	return ip.String()
}

// parseState converts hex state code to state name.
// Kernel socket states (from /include/net/tcp_states.h)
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

	// Try uppercase variants
	hexState = strings.ToUpper(hexState)
	if s, ok := states[hexState]; ok {
		return s
	}

	return "UNKNOWN"
}
