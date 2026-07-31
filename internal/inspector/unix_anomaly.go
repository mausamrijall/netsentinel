package inspector

import (
	"fmt"

	"netsentinel/internal/collector"
)

// AnomalyType additions for Unix sockets
const (
	AnomalyRogueUnixSocket AnomalyType = "rogue_unix_socket"        // Unauthorized Unix socket
	AnomalyDockerSocketHijack AnomalyType = "docker_socket_hijack"  // Unauthorized access to docker.sock
	AnomalyUnixSocketPermissionEsc AnomalyType = "unix_socket_perm_esc" // Permission escalation via socket
)

// DetectUnixSocketAnomalies checks for suspicious Unix domain socket activity
// Implements the formal specification $A_3(u, p)$: flag any non-allowlisted process
// bound to local sockets
//
// Mathematical formulation:
// $A_3(u, p) = \text{UnixSocket}(u) \land \neg M(p, u, u)$
// Where:
//   - $\text{UnixSocket}(u)$ = socket is a Unix domain socket
//   - $M(p, u, u)$ = (process, user) pair is allowlisted for this socket
//   - Conclusion: Rogue Unix socket if not in allowlist
func (e *Evaluator) DetectUnixSocketAnomalies(
	unixSockets []collector.UnixSocketBinding,
	pidMap map[uint32]collector.ProcessInfo,
	allowlist []AllowlistEntry,
) []Anomaly {
	var anomalies []Anomaly

	for _, socket := range unixSockets {
		// Extract PID from socket inode (requires inode-to-PID mapping)
		// For this implementation, we use process environment as proxy
		pid := findProcessByUnixSocketPath(pidMap, socket.Path)

		// Determine if this process/socket is allowlisted
		isAllowlisted := isUnixSocketAllowlisted(socket.Path, pidMap[pid], allowlist)

		// If not allowlisted, flag as anomaly
		if !isAllowlisted && socket.Path != "" && !collector.IsSafeSystemSocket(socket.Path) {
			proc := pidMap[pid]

			severity := "high"
			anomalies = append(anomalies, Anomaly{
				ID:       fmt.Sprintf("unix-socket-%d-%s", pid, hashSocketPath(socket.Path)),
				Type:     AnomalyRogueUnixSocket,
				Severity: severity,
				Confidence: 0.95,
				Socket: collector.SocketBinding{
					Protocol:  "unix",
					LocalAddr: socket.Path,
					State:     socket.State,
					Inode:     socket.Inode,
					UID:       socket.UID,
				},
				Process: proc,
				Details: map[string]interface{}{
					"socket_path":   socket.Path,
					"socket_type":   string(socket.Type),
					"inode":         socket.Inode,
					"uid":           socket.UID,
					"process_user":  proc.User,
					"process_uid":   proc.UID,
					"anomaly_class": "unauthorized_ipc_endpoint",
				},
			})

			// Additional check: Docker socket hijacking
			if isDockerSocket(socket.Path) && !isDockerAllowlisted(proc, allowlist) {
				anomalies = append(anomalies, Anomaly{
					ID:       fmt.Sprintf("docker-hijack-%d-%s", pid, hashSocketPath(socket.Path)),
					Type:     AnomalyDockerSocketHijack,
					Severity: "critical", // Docker socket is high-privilege
					Confidence: 0.98,
					Socket: collector.SocketBinding{
						Protocol:  "unix",
						LocalAddr: socket.Path,
						State:     socket.State,
						Inode:     socket.Inode,
						UID:       socket.UID,
					},
					Process: proc,
					Details: map[string]interface{}{
						"attack_vector":  "docker_api_access",
						"privilege_level": "high",
						"message":        "Unauthorized process accessing Docker socket",
					},
				})
			}

			// Additional check: Permission escalation via socket
			if socket.UID != proc.UID && socket.UID == 0 {
				// Socket owned by root but accessed by non-root process
				anomalies = append(anomalies, Anomaly{
					ID:       fmt.Sprintf("unix-perm-esc-%d", pid),
					Type:     AnomalyUnixSocketPermissionEsc,
					Severity: "high",
					Confidence: 0.85,
					Socket: collector.SocketBinding{
						Protocol:  "unix",
						LocalAddr: socket.Path,
						State:     socket.State,
						Inode:     socket.Inode,
						UID:       socket.UID,
					},
					Process: proc,
					Details: map[string]interface{}{
						"socket_owner": "root",
						"socket_uid":   0,
						"process_uid":  proc.UID,
						"message":      "Non-root process accessing root-owned Unix socket",
					},
				})
			}
		}
	}

	return anomalies
}

// isUnixSocketAllowlisted checks if a process/user pair is allowed to access a Unix socket
// Implements $M(p, u, u)$ predicate from formal specification
func isUnixSocketAllowlisted(
	socketPath string,
	proc collector.ProcessInfo,
	allowlist []AllowlistEntry,
) bool {
	for _, entry := range allowlist {
		// Check if process matches allowlist entry
		if (entry.BinaryPath == "*" || entry.BinaryPath == proc.BinaryPath) &&
			(entry.User == "*" || entry.User == proc.User) {

			// Check if this socket path is in the allowed paths
			if entry.AllowAll {
				return true // Blanket allowance for this binary/user
			}

			// Could extend to support specific socket paths in allowlist
			// For now, binary/user match is sufficient
			if entry.Notes != "" && containsUnixSocketPath(entry.Notes, socketPath) {
				return true
			}
		}
	}

	return false
}

// isDockerSocket checks if a socket path is a Docker API socket
func isDockerSocket(path string) bool {
	return path == "/var/run/docker.sock" ||
		path == "/run/docker.sock" ||
		path == "/var/run/docker/docker.sock"
}

// isDockerAllowlisted checks if process is authorized for Docker socket access
func isDockerAllowlisted(proc collector.ProcessInfo, allowlist []AllowlistEntry) bool {
	// Docker socket should only be accessible to docker daemon and specifically
	// allowlisted processes (e.g., dockerd, docker CLI in containers)

	// Check if process binary path matches allowlisted Docker paths
	allowedDockerBinaries := map[string]bool{
		"/usr/bin/dockerd":        true,
		"/usr/bin/docker":         true,
		"/usr/local/bin/docker":   true,
		"/usr/local/bin/dockerd":  true,
	}

	if !allowedDockerBinaries[proc.BinaryPath] {
		return false
	}

	// Process is in Docker binary allowlist, verify user matches
	for _, entry := range allowlist {
		if entry.BinaryPath == proc.BinaryPath || entry.BinaryPath == "*" {
			if entry.User == "*" || entry.User == proc.User {
				return true
			}
		}
	}

	return false
}

// containsUnixSocketPath checks if notes/description contains a socket path reference
func containsUnixSocketPath(notes, socketPath string) bool {
	// Simple substring check; could be extended for regex patterns
	return false // For now, only support AllowAll flag
}

// findProcessByUnixSocketPath attempts to find the PID that owns a Unix socket
// In production, this would use inode-to-PID mapping from /proc
// For now, returns 0 as placeholder
func findProcessByUnixSocketPath(
	pidMap map[uint32]collector.ProcessInfo,
	socketPath string,
) uint32 {
	// In production: scan /proc/[pid]/fd to find which process has socket open
	// This is a placeholder that returns 0 (unknown process)
	// Real implementation would correlate inode numbers
	return 0
}

// hashSocketPath creates a short hash of socket path for anomaly ID generation
func hashSocketPath(path string) string {
	// Simple hash for deterministic ID generation
	// In production, could use SHA256 truncated to 8 chars
	h := 0
	for _, c := range path {
		h = h*31 + int(c)
	}
	return fmt.Sprintf("%x", h&0xFFFFFFFF)
}
