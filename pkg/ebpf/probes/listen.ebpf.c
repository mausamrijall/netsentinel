// SPDX-License-Identifier: GPL-2.0 OR BSD-3-Clause
/* NetSentinel eBPF: Socket Listen Tracking
 *
 * Probes sys_enter_listen to detect socket listening (port binding)
 * Captures listening sockets before they appear in /proc/net/tcp
 */

#include "vmlinux.h"
#include <bpf/bpf_helpers.h>

#define RING_BUFFER_SIZE (256 * 1024)
#define IPPROTO_TCP 6
#define IPPROTO_UDP 17
#define AF_INET 2

// Port listening event
struct listen_event {
	__u64 timestamp_ns;      // Kernel nanosecond clock (immutable)
	__u32 pid;               // Process ID (from kernel)
	__u32 tid;               // Thread ID
	__u32 uid;               // User ID
	__u32 gid;               // Group ID
	__u16 port;              // Listening port (network byte order)
	__u32 addr;              // Bind address (0.0.0.0 = all interfaces)
	__u32 backlog;           // Listen queue depth
	__u8 protocol;           // IPPROTO_TCP or IPPROTO_UDP
	__u8 family;             // AF_INET or AF_INET6
	char comm[16];           // Process name
	char inode[16];          // Socket inode (for correlation)
};

// Ring buffer for userspace
struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, RING_BUFFER_SIZE);
} events = {.data = 0};

// Track listening sockets
struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 10000);
	__type(key, __u64);  // (pid << 32) | fd
	__type(value, struct listen_event);
} listening_sockets = {.data = 0};

/* Helper: Get socket struct from file descriptor
 * In production, this would read from the task's file descriptor table
 * For now, we track what we can from syscall arguments
 */
static __always_inline struct sock* get_socket_from_fd(__u32 fd)
{
	// Simplified - actual implementation would navigate kernel structures
	// This is intentionally conservative to avoid false reads
	return NULL;
}

/* Syscall: listen(int sockfd, int backlog)
 * Args:
 *   args[0] = sockfd (file descriptor)
 *   args[1] = backlog (queue depth)
 */
SEC("tp/syscalls/sys_enter_listen")
int trace_listen(struct trace_event_raw_sys_enter *ctx)
{
	struct listen_event *event;
	struct task_struct *task;
	__u32 pid_tgid;
	__u64 uid_gid;
	__u32 fd;
	__u32 backlog;

	// Reserve ring buffer space
	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	// Get kernel IDs
	pid_tgid = bpf_get_current_pid_tgid();
	uid_gid = bpf_get_current_uid_gid();

	__u32 pid = pid_tgid >> 32;
	__u32 tid = pid_tgid & 0xFFFFFFFF;
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	// Capture kernel timestamp (unmodifiable)
	event->timestamp_ns = bpf_ktime_get_ns();

	// Get process info from task_struct
	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	// Read syscall arguments
	fd = (__u32)ctx->args[0];
	backlog = (__u32)ctx->args[1];

	// Populate event
	event->pid = pid;
	event->tid = tid;
	event->uid = uid;
	event->gid = gid;
	event->backlog = backlog;
	event->protocol = IPPROTO_TCP;
	event->family = AF_INET;

	// Format inode as string for tracking
	bpf_snprintf((char *)&event->inode, sizeof(event->inode),
		     "%d:%d", pid, fd);

	// Submit to ring buffer
	bpf_ringbuf_submit(event, 0);

	// Cache for later correlation
	__u64 cache_key = ((__u64)pid << 32) | fd;
	bpf_map_update_elem(&listening_sockets, &cache_key, event, BPF_ANY);

	return 0;
}

/* Syscall: accept(int sockfd, struct sockaddr *addr, socklen_t *addrlen)
 * Fired when accepting an inbound connection
 * Indicates active listening socket with incoming data
 */
SEC("tp/syscalls/sys_enter_accept4")
int trace_accept(struct trace_event_raw_sys_enter *ctx)
{
	struct listen_event *event;
	struct task_struct *task;
	__u32 pid_tgid;
	__u64 uid_gid;
	__u32 fd;
	__u32 flags;

	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	pid_tgid = bpf_get_current_pid_tgid();
	uid_gid = bpf_get_current_uid_gid();

	__u32 pid = pid_tgid >> 32;
	__u32 tid = pid_tgid & 0xFFFFFFFF;
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	event->timestamp_ns = bpf_ktime_get_ns();

	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	fd = (__u32)ctx->args[0];
	flags = (__u32)ctx->args[3];

	event->pid = pid;
	event->tid = tid;
	event->uid = uid;
	event->gid = gid;
	event->protocol = IPPROTO_TCP;
	event->family = AF_INET;
	event->backlog = flags;  // Reuse for flags

	bpf_snprintf((char *)&event->inode, sizeof(event->inode),
		     "%d:accept:%d", pid, fd);

	bpf_ringbuf_submit(event, 0);

	return 0;
}

/* Syscall: bind(int sockfd, const struct sockaddr *addr, socklen_t addrlen)
 * Fires before listen(), indicates port binding
 * Allows us to capture listening port and address
 */
SEC("tp/syscalls/sys_enter_bind")
int trace_bind(struct trace_event_raw_sys_enter *ctx)
{
	struct listen_event *event;
	struct sockaddr_in *addr_in;
	struct task_struct *task;
	__u32 pid_tgid;
	__u64 uid_gid;
	void *addr_ptr;

	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	pid_tgid = bpf_get_current_pid_tgid();
	uid_gid = bpf_get_current_uid_gid();

	__u32 pid = pid_tgid >> 32;
	__u32 tid = pid_tgid & 0xFFFFFFFF;
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	event->timestamp_ns = bpf_ktime_get_ns();

	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	// Get sockaddr pointer from args[1]
	addr_ptr = (void *)ctx->args[1];

	// Parse sockaddr_in
	addr_in = (struct sockaddr_in *)addr_ptr;

	// Read port and address from kernel memory
	bpf_probe_read_kernel(&event->port, sizeof(__u16),
			      &addr_in->sin_port);
	bpf_probe_read_kernel(&event->addr, sizeof(__u32),
			      &addr_in->sin_addr.s_addr);

	event->pid = pid;
	event->tid = tid;
	event->uid = uid;
	event->gid = gid;
	event->protocol = IPPROTO_TCP;
	event->family = AF_INET;
	event->backlog = 0;

	// Format inode
	bpf_snprintf((char *)&event->inode, sizeof(event->inode),
		     "%d:bind", pid);

	bpf_ringbuf_submit(event, 0);

	return 0;
}

/* Syscall: close(int fd)
 * Fired when process closes a listening socket
 * Clean up tracking
 */
SEC("tp/syscalls/sys_enter_close")
int trace_close(struct trace_event_raw_sys_enter *ctx)
{
	__u32 fd = (__u32)ctx->args[0];
	__u32 pid_tgid = bpf_get_current_pid_tgid();
	__u32 pid = pid_tgid >> 32;
	__u64 cache_key = ((__u64)pid << 32) | fd;

	// Remove from tracking
	bpf_map_delete_elem(&listening_sockets, &cache_key);

	return 0;
}

char LICENSE[] SEC("license") = "Dual BSD/GPL";
