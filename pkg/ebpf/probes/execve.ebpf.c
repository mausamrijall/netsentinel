// SPDX-License-Identifier: GPL-2.0 OR BSD-3-Clause
/* NetSentinel eBPF: Process Execution Tracking
 *
 * Probes sys_enter_execve to detect process creation at syscall boundary
 * Captures before /proc updates, immune to rootkit hiding
 */

#include "vmlinux.h"
#include <bpf/bpf_helpers.h>

#define MAX_FILENAME_LEN 256
#define MAX_ARGV_LEN 512
#define RING_BUFFER_SIZE (256 * 1024)

// Event structure sent to userspace
struct process_event {
	__u64 timestamp_ns;      // Kernel nanosecond clock (unmodifiable)
	__u32 pid;               // Process ID (from kernel task_struct)
	__u32 tid;               // Thread ID
	__u32 ppid;              // Parent PID
	__u32 uid;               // User ID
	__u32 gid;               // Group ID
	__u32 exit_code;         // Exit code (0 for execve)
	char comm[16];           // Process name (from task_struct->comm)
	char filename[MAX_FILENAME_LEN];    // Executable path
	char argv[MAX_ARGV_LEN];            // First argv bytes
	__u64 start_time;        // Task creation time (kernel ticks)
	__u8 type;               // Event type: 1=exec, 2=exit
};

// Ring buffer for userspace consumption
struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, RING_BUFFER_SIZE);
} events = {.data = 0};

// Hash map to track active processes
struct {
	__uint(type, BPF_MAP_TYPE_HASH);
	__uint(max_entries, 10000);
	__type(key, __u32);
	__type(value, struct process_event);
} process_cache = {.data = 0};

/* Hooking sys_enter_execve fires BEFORE /proc updates
 * This is before the process is added to the task list
 * Timestamp is captured by kernel, unmodifiable
 */
SEC("tp/syscalls/sys_enter_execve")
int trace_execve(struct trace_event_raw_sys_enter *ctx)
{
	struct process_event *event;
	struct task_struct *task;
	void *filename_ptr;
	__u32 pid_tgid;
	__u64 uid_gid;

	// Reserve space in ring buffer
	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	// Get current PID/TID from kernel
	pid_tgid = bpf_get_current_pid_tgid();
	__u32 pid = pid_tgid >> 32;
	__u32 tid = pid_tgid & 0xFFFFFFFF;

	// Get UID/GID from kernel
	uid_gid = bpf_get_current_uid_gid();
	__u32 uid = uid_gid & 0xFFFFFFFF;
	__u32 gid = uid_gid >> 32;

	// Capture timestamp from kernel (immutable, cannot be forged)
	event->timestamp_ns = bpf_ktime_get_ns();

	// Get current task_struct
	task = (struct task_struct *)bpf_get_current_task();

	// Read from kernel memory (bypasses userspace I/O)
	bpf_probe_read_kernel_str(&event->comm, sizeof(event->comm),
				  &task->comm);

	// Get filename from syscall argument (arg[0])
	filename_ptr = (void *)ctx->args[0];
	bpf_probe_read_kernel_str(&event->filename, sizeof(event->filename),
				  filename_ptr);

	// Attempt to read argv (arg[1]) - pointer to char**
	void **argv_ptr = (void **)ctx->args[1];
	if (argv_ptr) {
		void *argv0;
		// Read first argv pointer
		bpf_probe_read_kernel(&argv0, sizeof(argv0), argv_ptr);
		if (argv0) {
			// Read first argument string
			bpf_probe_read_kernel_str(&event->argv, sizeof(event->argv),
						  argv0);
		}
	}

	// Populate event fields
	event->pid = pid;
	event->tid = tid;
	event->uid = uid;
	event->gid = gid;
	event->ppid = 0;  // Will be filled from task_struct if needed
	event->exit_code = 0;  // Process just starting
	event->start_time = bpf_ktime_get_ns();  // Use kernel clock
	event->type = 1;  // Type: exec

	// Try to read parent PID from task_struct
	// (this is a kernel structure, safe to read)
	void *parent_task = NULL;
	bpf_probe_read_kernel(&parent_task, sizeof(parent_task),
			      &task->real_parent);
	if (parent_task) {
		__u32 ppid = 0;
		// Navigate to PID field in parent task
		bpf_probe_read_kernel(&ppid, sizeof(__u32),
				      &((struct task_struct *)parent_task)->tgid);
		event->ppid = ppid;
	}

	// Cache in hash map for later reference
	bpf_map_update_elem(&process_cache, &pid, event, BPF_ANY);

	// Submit to ring buffer for userspace
	bpf_ringbuf_submit(event, 0);

	return 0;
}

/* Process exit tracing - optional
 * Capture when processes terminate
 */
SEC("tp/sched/sched_process_exit")
int trace_exit(struct trace_event_raw_sched_process_template *ctx)
{
	struct process_event *event;

	event = bpf_ringbuf_reserve(&events, sizeof(*event), 0);
	if (!event)
		return 0;

	event->timestamp_ns = bpf_ktime_get_ns();
	event->pid = ctx->pid;
	event->exit_code = 0;
	event->type = 2;  // Type: exit
	__builtin_memcpy(&event->comm, ctx->comm, sizeof(event->comm));

	bpf_ringbuf_submit(event, 0);

	// Remove from cache
	bpf_map_delete_elem(&process_cache, &ctx->pid);

	return 0;
}

char LICENSE[] SEC("license") = "Dual BSD/GPL";
