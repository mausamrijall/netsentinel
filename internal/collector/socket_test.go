package collector

import (
	"context"
	"os"
	"testing"
)

func TestParseIPv4LE(t *testing.T) {
	tests := []struct {
		name     string
		hexStr   string
		expected string
	}{
		{
			name:     "localhost",
			hexStr:   "0100007F",
			expected: "127.0.0.1",
		},
		{
			name:     "0.0.0.0",
			hexStr:   "00000000",
			expected: "0.0.0.0",
		},
		{
			name:     "192.168.1.1",
			hexStr:   "0101A8C0",
			expected: "192.168.1.1",
		},
		{
			name:     "invalid length",
			hexStr:   "01000",
			expected: "",
		},
		{
			name:     "invalid hex",
			hexStr:   "0100007Z",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseIPv4LE(tt.hexStr)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestParseIPv6BE(t *testing.T) {
	tests := []struct {
		name     string
		hexStr   string
		expected string
	}{
		{
			name:     "localhost",
			hexStr:   "00000000000000000000000000000001",
			expected: "::1",
		},
		{
			name:     "all zeros",
			hexStr:   "00000000000000000000000000000000",
			expected: "::",
		},
		{
			name:     "invalid length",
			hexStr:   "0000000000000000000000000000000",
			expected: "",
		},
		{
			name:     "invalid hex",
			hexStr:   "0000000000000000000000000000000Z",
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseIPv6BE(tt.hexStr)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestParseState(t *testing.T) {
	tests := []struct {
		name     string
		hexState string
		expected string
	}{
		{"ESTABLISHED", "01", "ESTABLISHED"},
		{"SYN_SENT", "02", "SYN_SENT"},
		{"LISTEN", "0A", "LISTEN"},
		{"LISTEN uppercase", "0a", "LISTEN"},
		{"UNKNOWN", "FF", "UNKNOWN"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseState(tt.hexState)
			if result != tt.expected {
				t.Errorf("got %q, want %q", result, tt.expected)
			}
		})
	}
}

func TestParseAddr(t *testing.T) {
	tests := []struct {
		name      string
		hexAddr   string
		proto     string
		wantAddr  string
		wantPort  uint16
		wantError bool
	}{
		{
			name:     "IPv4 localhost:8080",
			hexAddr:  "0100007F:1F90",
			proto:    "tcp",
			wantAddr: "127.0.0.1",
			wantPort: 8080,
		},
		{
			name:     "IPv4 0.0.0.0:443",
			hexAddr:  "00000000:01BB",
			proto:    "tcp",
			wantAddr: "0.0.0.0",
			wantPort: 443,
		},
		{
			name:     "IPv6 localhost:80",
			hexAddr:  "00000000000000000000000000000001:0050",
			proto:    "tcp6",
			wantAddr: "::1",
			wantPort: 80,
		},
		{
			name:      "invalid format (no colon)",
			hexAddr:   "0100007F1F90",
			proto:     "tcp",
			wantError: true,
		},
		{
			name:      "invalid port",
			hexAddr:   "0100007F:GGGG",
			proto:     "tcp",
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr, port, err := parseAddr(tt.hexAddr, tt.proto)
			if (err != nil) != tt.wantError {
				t.Errorf("error = %v, wantError %v", err, tt.wantError)
			}
			if !tt.wantError {
				if addr != tt.wantAddr {
					t.Errorf("address got %q, want %q", addr, tt.wantAddr)
				}
				if port != tt.wantPort {
					t.Errorf("port got %d, want %d", port, tt.wantPort)
				}
			}
		})
	}
}

func TestExtractSocketInode(t *testing.T) {
	tests := []struct {
		name      string
		linkTarget string
		wantInode uint64
		wantError bool
	}{
		{
			name:       "valid socket inode",
			linkTarget: "socket:[12345]",
			wantInode:  12345,
		},
		{
			name:       "large inode",
			linkTarget: "socket:[999999999]",
			wantInode:  999999999,
		},
		{
			name:       "invalid format (no brackets)",
			linkTarget: "socket:12345",
			wantError:  true,
		},
		{
			name:       "invalid format (no prefix)",
			linkTarget: "[12345]",
			wantError:  true,
		},
		{
			name:       "invalid inode number",
			linkTarget: "socket:[abc]",
			wantError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			inode, err := extractSocketInode(tt.linkTarget)
			if (err != nil) != tt.wantError {
				t.Errorf("error = %v, wantError %v", err, tt.wantError)
			}
			if !tt.wantError && inode != tt.wantInode {
				t.Errorf("inode got %d, want %d", inode, tt.wantInode)
			}
		})
	}
}

// TestSocketCollectorIntegration tests actual /proc file parsing if available
func TestSocketCollectorIntegration(t *testing.T) {
	ctx := context.Background()
	sc := NewSocketCollector()

	// Try to collect TCP sockets (should work on Linux)
	tcpSockets, err := sc.CollectTCP(ctx)
	if err != nil {
		t.Logf("CollectTCP skipped (not on Linux or /proc/net/tcp not readable): %v", err)
		t.Skip()
	}

	// Should have at least one listening socket (localhost:22 or similar)
	if len(tcpSockets) == 0 {
		t.Logf("no TCP sockets found (might be in container), skipping")
		t.Skip()
	}

	// Verify structure
	for i, sock := range tcpSockets {
		if sock.Protocol != "tcp" {
			t.Errorf("socket[%d]: protocol = %q, want tcp", i, sock.Protocol)
		}
		if sock.State != "LISTEN" {
			t.Errorf("socket[%d]: state = %q, want LISTEN", i, sock.State)
		}
		if sock.LocalPort == 0 {
			t.Errorf("socket[%d]: port = 0, want > 0", i)
		}
		if sock.Timestamp == 0 {
			t.Errorf("socket[%d]: timestamp = 0, want > 0", i)
		}
	}

	t.Logf("collected %d TCP listening sockets", len(tcpSockets))
}

func TestContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Cancel immediately

	sc := NewSocketCollector()
	_, err := sc.CollectTCP(ctx)

	if err != context.Canceled {
		t.Errorf("got error %v, want context.Canceled", err)
	}
}

func BenchmarkParseAddrIPv4(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parseAddr("0100007F:1F90", "tcp")
	}
}

func BenchmarkParseAddrIPv6(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parseAddr("00000000000000000000000000000001:0050", "tcp6")
	}
}

func BenchmarkParseState(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		parseState("0A")
	}
}

func BenchmarkParseSocketFile(b *testing.B) {
	sample := "sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		"  0: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000    33        0 12345 1 0000000000000000 100 0 0 10 0\n" +
		"  1: 0100007F:1F91 00000000:0000 0A 00000000:00000000 00:00000000 00000000    33        0 12346 1 0000000000000000 100 0 0 10 0\n" +
		"  2: 00000000:01BB 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12347 1 0000000000000000 100 0 0 10 0\n" +
		"  3: 0100007F:1F92 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 12348 1 0000000000000000 100 0 0 10 0\n"

	dir := b.TempDir()
	path := dir + "/proc_net_tcp"
	if err := os.WriteFile(path, []byte(sample), 0600); err != nil {
		b.Fatal(err)
	}
	sc := NewSocketCollector()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sc.parseSocketFile(context.Background(), path, "tcp"); err != nil {
			b.Fatal(err)
		}
	}
}
