package collector

import (
	"context"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ProcessCollector extracts metadata from /proc/[pid]/ entries
type ProcessCollector struct{}

// NewProcessCollector creates a new process collector
func NewProcessCollector() *ProcessCollector {
	return &ProcessCollector{}
}

// CollectAllProcesses scans /proc to find all running processes.
// Returns:
// - map of PID -> ProcessInfo
// - map of inode -> PID (for socket-to-process mapping)
// - error if collection fails
func (pc *ProcessCollector) CollectAllProcesses(ctx context.Context) (
	map[uint32]ProcessInfo,
	map[uint64]uint32,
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

	now := time.Now().UnixNano()

	for _, entry := range entries {
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		default:
		}

		// Only process numeric directories (PIDs)
		pid, err := strconv.ParseUint(entry, 10, 32)
		if err != nil {
			continue
		}

		pidVal := uint32(pid)
		procInfo, fdMap, err := pc.collectProcessInfo(pidVal, now)
		if err != nil {
			continue // Process may have exited; skip it
		}

		if procInfo != nil {
			processes[pidVal] = *procInfo
			// Map all socket inodes for this process to its PID
			for inode := range fdMap {
				inodeToPID[inode] = pidVal
			}
		}
	}

	return processes, inodeToPID, nil
}

// collectProcessInfo extracts metadata for a single process.
// Returns ProcessInfo, a map of socket inodes, and error.
func (pc *ProcessCollector) collectProcessInfo(pid uint32, now int64) (*ProcessInfo, map[uint64]bool, error) {
	procPath := fmt.Sprintf("/proc/%d", pid)

	// Read stat file for basic info (PPID, UID, GID, comm, etc.)
	stat, err := os.ReadFile(filepath.Join(procPath, "stat"))
	if err != nil {
		return nil, nil, fmt.Errorf("read stat: %w", err)
	}

	statInfo := parseStatFile(string(stat), pid)

	// Read cmdline
	cmdlineData, _ := os.ReadFile(filepath.Join(procPath, "cmdline"))
	cmdline := parseCmdline(cmdlineData)

	// Read exe symlink (binary path)
	exePath, _ := os.Readlink(filepath.Join(procPath, "exe"))

	// Read cgroup for container detection
	cgroupData, _ := os.ReadFile(filepath.Join(procPath, "cgroup"))
	cgroup := strings.TrimSpace(string(cgroupData))

	// Resolve username from UID
	userName := fmt.Sprintf("uid:%d", statInfo.UID)
	if u, err := user.LookupId(fmt.Sprintf("%d", statInfo.UID)); err == nil {
		userName = u.Username
	}

	procInfo := &ProcessInfo{
		PID:         pid,
		PPID:        statInfo.PPID,
		Comm:        statInfo.Comm,
		Cmdline:     cmdline,
		BinaryPath:  exePath,
		UID:         statInfo.UID,
		GID:         statInfo.GID,
		User:        userName,
		Cgroup:      cgroup,
		Environment: extractRelevantEnv(),
		Timestamp:   now,
	}

	// Extract file descriptors (for socket inodes)
	fdMap := pc.extractSocketInodes(pid)

	return procInfo, fdMap, nil
}

// StatInfo is parsed from /proc/[pid]/stat
type StatInfo struct {
	PID      uint32
	Comm     string
	State    byte
	PPID     uint32
	UID      uint32
	GID      uint32
	Vsize    uint64
	RSS      uint64
}

// parseStatFile parses /proc/[pid]/stat.
// Format: pid (comm) state ppid pgrp session tty_nr tpgid flags minflt cminflt majflt cmajflt
//         utime stime cutime cstime priority nice num_threads itrealvalue starttime vsize rss ...
func parseStatFile(stat string, pid uint32) StatInfo {
	info := StatInfo{PID: pid}

	// Find closing paren to handle comm with spaces
	endParen := strings.LastIndex(stat, ")")
	if endParen < 0 {
		return info
	}

	// Extract comm between ( and )
	startParen := strings.Index(stat, "(")
	if startParen >= 0 && endParen > startParen {
		info.Comm = stat[startParen+1 : endParen]
	}

	// Parse remaining fields after comm
	remaining := stat[endParen+1:]
	fields := strings.Fields(remaining)

	if len(fields) < 1 {
		return info
	}

	// fields[0] is state
	if len(fields[0]) > 0 {
		info.State = fields[0][0]
	}

	// fields[1] is ppid
	if len(fields) > 1 {
		if ppid, err := strconv.ParseUint(fields[1], 10, 32); err == nil {
			info.PPID = uint32(ppid)
		}
	}

	// For UID/GID, we need to read /proc/[pid]/status (more reliable than stat)
	// For now, attempt to get it from stat file via syscall
	if stat, err := os.Stat(fmt.Sprintf("/proc/%d", pid)); err == nil {
		if sys := stat.Sys(); sys != nil {
			if statT, ok := sys.(*syscall.Stat_t); ok {
				info.UID = statT.Uid
				info.GID = statT.Gid
			}
		}
	}

	// fields[19] is vsize, fields[20] is rss (from /proc/[pid]/stat fields)
	// Index adjustment: after removing pid and comm, field indices shift
	// Original indices: 0=pid, 1=(comm), 2=state, 3=ppid, ..., 20=vsize, 21=rss
	// After removing first two, they become: 0=state, 1=ppid, ..., 18=vsize, 19=rss
	if len(fields) > 18 {
		if vsize, err := strconv.ParseUint(fields[18], 10, 64); err == nil {
			info.Vsize = vsize
		}
	}
	if len(fields) > 19 {
		if rss, err := strconv.ParseUint(fields[19], 10, 64); err == nil {
			info.RSS = rss * 4096 // RSS is in pages
		}
	}

	return info
}

// parseCmdline parses /proc/[pid]/cmdline (null-byte separated)
func parseCmdline(data []byte) string {
	// Convert null bytes to spaces
	cmdline := strings.ReplaceAll(string(data), "\x00", " ")
	return strings.TrimSpace(cmdline)
}

// extractSocketInodes reads /proc/[pid]/fd and returns inode -> true map for sockets
func (pc *ProcessCollector) extractSocketInodes(pid uint32) map[uint64]bool {
	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	socketInodes := make(map[uint64]bool)

	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return socketInodes
	}

	for _, entry := range entries {
		// Check if it's potentially a socket (symlinks in /proc/[pid]/fd point to sockets)
		if entry.IsDir() {
			continue
		}

		fdPath := filepath.Join(fdDir, entry.Name())

		// Read the link target to check if it's a socket
		linkTarget, err := os.Readlink(fdPath)
		if err != nil {
			continue
		}

		// Sockets appear as "socket:[inode_number]"
		if strings.HasPrefix(linkTarget, "socket:[") {
			// Extract inode number from "socket:[12345]"
			inode, err := extractSocketInode(linkTarget)
			if err == nil {
				socketInodes[inode] = true
			}
			continue
		}

		// Alternative: stat the fd directly
		if fi, err := os.Stat(fdPath); err == nil {
			if sys := fi.Sys(); sys != nil {
				if statT, ok := sys.(*syscall.Stat_t); ok {
					// For sockets, S_ISSOCK would be true
					// But in /proc/[pid]/fd, we check if it's a socket fd
					// Sockets have inode in the socket namespace
					if fi.Mode()&os.ModeSocket != 0 {
						socketInodes[statT.Ino] = true
					}
				}
			}
		}
	}

	return socketInodes
}

// extractSocketInode extracts inode from "socket:[12345]" format
func extractSocketInode(linkTarget string) (uint64, error) {
	// Format: "socket:[12345]"
	if !strings.HasPrefix(linkTarget, "socket:[") || !strings.HasSuffix(linkTarget, "]") {
		return 0, fmt.Errorf("invalid socket link format: %s", linkTarget)
	}

	inodeStr := linkTarget[8 : len(linkTarget)-1]
	inode, err := strconv.ParseUint(inodeStr, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse inode: %w", err)
	}

	return inode, nil
}

// extractRelevantEnv returns a subset of environment variables (excludes large/sensitive ones)
func extractRelevantEnv() map[string]string {
	env := make(map[string]string)

	// List of environment variables to capture
	relevant := []string{
		"PATH", "HOME", "SHELL", "USER", "LANG",
		"JAVA_HOME", "PYTHONHOME", "NODE_ENV", "RAILS_ENV",
		"CONTAINER", "DOCKER_HOST", "KUBERNETES_SERVICE_HOST",
	}

	for _, key := range relevant {
		if val := os.Getenv(key); val != "" {
			// Truncate very long values
			if len(val) > 256 {
				val = val[:256] + "..."
			}
			env[key] = val
		}
	}

	return env
}
