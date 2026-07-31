package collector

// SocketBinding represents a single listening socket endpoint
type SocketBinding struct {
	Protocol  string // "tcp", "udp", "tcp6", "udp6", "unix"
	LocalAddr string // "127.0.0.1" or "::" for IPv6, or "/var/run/socket" for unix
	LocalPort uint16 // 8080, 443, etc. (0 for unix sockets)
	State     string // "LISTEN"
	Inode     uint64 // FS inode number
	UID       uint32 // Effective user ID
	RxQueue   uint64 // Receive queue size
	TxQueue   uint64 // Transmit queue size
	Timestamp int64  // Unix nanoseconds
}

// UnixSocketType represents the type of Unix domain socket
type UnixSocketType string

const (
	UnixDgram   UnixSocketType = "DGRAM"   // Datagram socket
	UnixStream  UnixSocketType = "STREAM"  // Stream socket
	UnixSeqpacket UnixSocketType = "SEQPACKET" // Sequenced packet socket
)

// UnixSocketBinding represents a Unix domain socket
type UnixSocketBinding struct {
	Path      string         // Socket path (e.g., "/var/run/docker.sock")
	Type      UnixSocketType // DGRAM, STREAM, SEQPACKET
	State     string         // Socket state (LISTEN, ESTAB, etc.)
	Inode     uint64         // FS inode number (for process correlation)
	UID       uint32         // Effective user ID
	RxQueue   uint64         // Receive queue size (in /proc format)
	TxQueue   uint64         // Transmit queue size (in /proc format)
	Timestamp int64          // Unix nanoseconds
}

// ProcessInfo represents metadata about a process
type ProcessInfo struct {
	PID         uint32            // Process ID
	PPID        uint32            // Parent PID
	Comm        string            // Process name from /proc/[pid]/comm
	Cmdline     string            // Full command line (parsed from /proc/[pid]/cmdline)
	BinaryPath  string            // Resolved path to executable (/proc/[pid]/exe symlink)
	UID         uint32            // Real UID
	GID         uint32            // Real GID
	User        string            // Username (resolved from UID)
	Cgroup      string            // cgroup v2 path (for container detection)
	Environment map[string]string // Key environment variables (subset)
	Timestamp   int64             // Unix nanoseconds
}

// SocketSnapshot represents a point-in-time inventory of all listening sockets
// and the processes that own them
type SocketSnapshot struct {
	HostID      string                 // Unique host identifier (hostname or static UUID)
	SequenceNo  uint64                 // Monotonically increasing counter
	Timestamp   int64                  // Unix nanoseconds when snapshot was taken
	Sockets     []SocketBinding        // All active listening sockets
	Processes   map[uint32]ProcessInfo // Map of PID -> ProcessInfo for sockets
	Hash        string                 // SHA256(bincode(snapshot)) for dedup
	Changes     SnapshotChanges        // Delta from previous snapshot
}

// SnapshotChanges tracks what changed between successive snapshots
type SnapshotChanges struct {
	NewSockets      []SocketBinding // Sockets that appeared
	ClosedSockets   []SocketBinding // Sockets that disappeared
	ModifiedSockets []SocketBinding // Sockets with state changes
}
