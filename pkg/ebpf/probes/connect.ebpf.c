// SPDX-License-Identifier: GPL-2.0 OR BSD-3-Clause
/* NetSentinel eBPF: Socket Connection Tracking
 *
 * Probes sys_enter_connect to detect socket connections at syscall boundary
 * Captures network events atomically before socket state changes
 */

#include "vmlinux.h"
#include <bpf/bpf_helpers.h>

#define RING_BUFFER_SIZE (256 * 1024)
#define IPPROTO_TCP 6
#define IPPROTO_UDP 17
#define AF_INET 2
#define AF_INET6 10

// Socket connection event
struct connect_event {
	__u64 timestamp_ns;      // Kernel nanosecond clock
	__u32 pid;               // Process ID
	__u32 uid;               // User ID
	__u32 gid;               // Group ID
	__u16 sport;             // Source port (network byte order)
	__u16 dport;             // Destination port (network byte order)
	__u32 saddr;             // Source IP (IPv4, network byte order)
	__u32 daddr;             // Destination IP
	__u8 protocol;           // IPPROTO_TCP (6) or IPPROTO_UDP (17)
	__u8 family;             // AF_INET (2) or AF_INET6 (10)
	__u8 direction;          // 1=outbound, 2=inbound (determined by role)
	char comm[16];           // Process name
	__u32 result;            // Connection result (0=pending, 1=success, -1=error)
};

// Ring buffer for userspace
struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, RING_BUFFER_SIZE);
} events = {.data = 0};

// Track pending connections
struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 10000);
	__type(key, __u64);  // (pid << 32) | fd
	__type(value, struct connect_event);
} pending_connects = {.data = 0};

/* Syscall: connect(int sockfd, const struct sockaddr *addr, socklen_t addrlen)
 * Fires when process calls connect()
 * Argument 1 (args[1]): pointer to sockaddr
 */
SEC("tp/syscalls/sys_enter_connect")
int trace_connect(struct trace_event_raw_sys_enter *ctx)
{
	struct connect_event *event;
	struct sockaddr_in *addr_in;
	struct sockaddr_in6 *addr_in6;
	struct task_struct *task;
	__u32 pid_tgid;
	__u64 uid_gid;
	__u8 family;
	void *addr_ptr;

	// Reserve ring buffer space
	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	// Get IDs from kernel
	pid_tgid = bpf_get_current_pid_tgid();
	uid_gid = bpf_get_current_uid_gid();

	__u32 pid = pid_tgid >> 32;
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	// Capture kernel timestamp (immutable)
	event->timestamp_ns = bpf_ktime_get_ns();

	// Get process name from task_struct
	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	// Get sockaddr pointer from syscall arg[1]
	addr_ptr = (void *)ctx->args[1];

	// Read address family first to determine structure
	bpf_probe_read_kernel(&family, sizeof(__u8), addr_ptr);

	// Parse sockaddr based on family
	if (family == AF_INET) {
		addr_in = (struct sockaddr_in *)addr_ptr;

		// Read destination port and IP
		bpf_probe_read_kernel(&event->dport, sizeof(__u16),
				      &addr_in->sin_port);
		bpf_probe_read_kernel(&event->daddr, sizeof(__u32),
				      &addr_in->sin_addr.s_addr);

		event->family = AF_INET;
		event->direction = 1;  // Outbound (initiated by process)
		event->saddr = 0;  // Will be filled after connect completes
	}
	// IPv6 would require more complex parsing, skip for v1

	// Populate event fields
	event->pid = pid;
	event->uid = uid;
	event->gid = gid;
	event->protocol = IPPROTO_TCP;  // Typically TCP for connect()
	event->result = 0;  // Pending (actual result in exit handler)

	// Submit to ring buffer
	bpf_ringbuf_submit(event, 0);

	return 0;
}

/* Syscall: bind(int sockfd, const struct sockaddr *addr, socklen_t addrlen)
 * Fires when process calls bind()
 * Indicates process is setting up to listen
 */
SEC("tp/syscalls/sys_enter_bind")
int trace_bind(struct trace_event_raw_sys_enter *ctx)
{
	struct connect_event *event;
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
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	event->timestamp_ns = bpf_ktime_get_ns();

	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	// Get sockaddr pointer
	addr_ptr = (void *)ctx->args[1];

	// Parse IPv4 address
	addr_in = (struct sockaddr_in *)addr_ptr;
	bpf_probe_read_kernel(&event->sport, sizeof(__u16),
			      &addr_in->sin_port);
	bpf_probe_read_kernel(&event->saddr, sizeof(__u32),
			      &addr_in->sin_addr.s_addr);

	event->pid = pid;
	event->uid = uid;
	event->gid = gid;
	event->family = AF_INET;
	event->direction = 2;  // Inbound (listening)
	event->protocol = IPPROTO_TCP;
	event->result = 0;

	bpf_ringbuf_submit(event, 0);

	return 0;
}

/* Syscall: listen(int sockfd, int backlog)
 * Marks socket as listening for connections
 */
SEC("tp/syscalls/sys_enter_listen")
int trace_listen(struct trace_event_raw_sys_enter *ctx)
{
	struct connect_event *event;
	struct task_struct *task;
	__u32 pid_tgid;
	__u64 uid_gid;

	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	pid_tgid = bpf_get_current_pid_tgid();
	uid_gid = bpf_get_current_uid_gid();

	__u32 pid = pid_tgid >> 32;
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	event->timestamp_ns = bpf_ktime_get_ns();

	task = (struct task_struct *)bpf_get_current_task();
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	event->pid = pid;
	event->uid = uid;
	event->gid = gid;
	event->direction = 2;  // Inbound (listening)
	event->protocol = IPPROTO_TCP;
	event->result = __u32(ctx->args[1]);  // backlog

	bpf_ringbuf_submit(event, 0);

	return 0;
}

char LICENSE[] SEC("license") = "Dual BSD/GPL";
