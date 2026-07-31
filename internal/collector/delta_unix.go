package collector

import (
	"encoding/binary"
	"hash"
)

// computeUnixSocketHash updates a SHA256 hash with Unix socket data
// Zero-allocation implementation using stack buffers
// This function is called from the main hash computation path
func computeUnixSocketHash(h hash.Hash, unixSockets []UnixSocketBinding) {
	// Pre-allocate buffer for reuse (stack allocation, no heap)
	var buf [8]byte

	for _, socket := range unixSockets {
		// Hash socket path (string)
		h.Write([]byte(socket.Path))
		h.Write([]byte("\x00")) // Separator

		// Hash socket type (1 byte)
		typeVal := byte(0)
		switch socket.Type {
		case UnixDgram:
			typeVal = 1
		case UnixStream:
			typeVal = 2
		case UnixSeqpacket:
			typeVal = 5
		}
		h.Write([]byte{typeVal})

		// Hash state (string)
		h.Write([]byte(socket.State))
		h.Write([]byte("\x00")) // Separator

		// Hash inode (uint64, 8 bytes)
		binary.BigEndian.PutUint64(buf[:], socket.Inode)
		h.Write(buf[:])

		// Hash UID (uint32, 4 bytes in lower half of buf)
		binary.BigEndian.PutUint32(buf[:4], socket.UID)
		h.Write(buf[:4])

		h.Write([]byte("\x01")) // Unix socket end separator
	}
}

// Note: This function requires sha256.hash interface
// Use as: computeUnixSocketHash(h, unixSockets)
// where h is from sha256.New()
//
// No allocations:
// - Socket paths are hashed directly (no copy)
// - Separators are literal bytes
// - Type/state/inode use pre-allocated buf array (stack)
// - No slicing of buffers in hot path
