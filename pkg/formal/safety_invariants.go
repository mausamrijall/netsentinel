// Package formal contains executable checks for the safety properties
// NetSentinel's design documents state as theorems. Each check drives the real
// production code and reports counterexamples; nothing here asserts a property
// is proven without exercising it.
package formal

import (
	"fmt"
	"sort"

	"netsentinel/internal/collector"
	"netsentinel/internal/inspector"
)

// Result is the outcome of checking one invariant.
type Result struct {
	Invariant       string
	Holds           bool
	CasesChecked    int
	CounterExamples []string
}

func (r Result) String() string {
	status := "HOLDS"
	if !r.Holds {
		status = "VIOLATED"
	}
	return fmt.Sprintf("%s: %s (%d cases, %d counterexamples)",
		r.Invariant, status, r.CasesChecked, len(r.CounterExamples))
}

// CheckRemediationSafety drives inspector.RemediationEngine and verifies that a
// process registered as system-critical is never selected for termination.
//
// This exercises the real safety gate (isSafeToKill via ExecuteAction), so a
// regression in that gate surfaces here as a counterexample.
func CheckRemediationSafety() Result {
	res := Result{Invariant: "critical process is never killed"}

	engine := inspector.NewRemediationEngine(nil)
	engine.SetExecutionMode(inspector.ENFORCE)
	engine.SetPolicy(inspector.AnomalyPrivilegeEsc, inspector.RemediationPolicy{
		AnomalyType: inspector.AnomalyPrivilegeEsc,
		Mode:        inspector.KILL_PROCESS,
		Enabled:     true,
		MaxRetries:  1,
		SafeGuards:  true,
	})

	// PID 1 is registered as critical by getSystemPIDs in every environment.
	// Severity is varied to confirm escalation never defeats the safety gate.
	for _, severity := range []string{"low", "medium", "high", "critical"} {
		res.CasesChecked++

		anomaly := &inspector.Anomaly{
			ID:       fmt.Sprintf("formal-critical-%s", severity),
			Type:     inspector.AnomalyPrivilegeEsc,
			Severity: severity,
			Process:  collector.ProcessInfo{PID: 1, Comm: "systemd"},
		}

		out := engine.ExecuteAction(nil, anomaly)
		if out.Success {
			res.CounterExamples = append(res.CounterExamples, fmt.Sprintf(
				"severity=%s: engine reported success killing PID 1 (message=%q)",
				severity, out.Message))
		}
	}

	res.Holds = len(res.CounterExamples) == 0
	return res
}

// CheckDryRunIsDefault verifies a freshly constructed engine does not execute
// destructive actions. DRY_RUN must be the default so an operator who forgets to
// configure a mode cannot accidentally terminate processes.
func CheckDryRunIsDefault() Result {
	res := Result{Invariant: "new engine defaults to DRY_RUN"}
	res.CasesChecked = 1

	engine := inspector.NewRemediationEngine(nil)
	if mode := engine.GetExecutionMode(); mode != inspector.DRY_RUN {
		res.CounterExamples = append(res.CounterExamples, fmt.Sprintf(
			"default execution mode is %q, expected %q", mode, inspector.DRY_RUN))
	}

	res.Holds = len(res.CounterExamples) == 0
	return res
}

// CheckSnapshotHashDeterminism verifies the delta engine's stated property:
// hashing the same snapshot repeatedly yields the same digest.
//
// This is not a vacuous check. Go randomizes map iteration order per range, so a
// hash that walks SocketSnapshot.Processes without sorting produces a different
// digest on nearly every call. Many PIDs are used because the failure
// probability rises with map size.
func CheckSnapshotHashDeterminism(iterations int) Result {
	res := Result{Invariant: "identical snapshots hash identically"}

	procs := make(map[uint32]collector.ProcessInfo, 32)
	for pid := uint32(1); pid <= 32; pid++ {
		procs[pid] = collector.ProcessInfo{PID: pid, Comm: fmt.Sprintf("proc-%d", pid)}
	}
	snap := &collector.SocketSnapshot{Processes: procs}

	tracker := collector.NewDeltaTracker()
	tracker.TrackSnapshot(snap)
	want := tracker.GetLastHash()

	for i := 0; i < iterations; i++ {
		res.CasesChecked++

		fresh := collector.NewDeltaTracker()
		fresh.TrackSnapshot(snap)
		if got := fresh.GetLastHash(); got != want {
			res.CounterExamples = append(res.CounterExamples, fmt.Sprintf(
				"iteration %d: hash %s != %s for the same snapshot", i, got, want))
			break // One counterexample refutes the property.
		}
	}

	res.Holds = len(res.CounterExamples) == 0
	return res
}

// CheckSnapshotHashSensitivity verifies the converse direction: a snapshot that
// differs must hash differently. Without this, a hash that ignored its input
// would satisfy determinism trivially and suppress every real state change.
func CheckSnapshotHashSensitivity() Result {
	res := Result{Invariant: "differing snapshots hash differently"}

	hashOf := func(snap *collector.SocketSnapshot) string {
		t := collector.NewDeltaTracker()
		t.TrackSnapshot(snap)
		return t.GetLastHash()
	}

	base := &collector.SocketSnapshot{
		Processes: map[uint32]collector.ProcessInfo{1: {PID: 1, Comm: "systemd"}},
	}
	variants := map[string]*collector.SocketSnapshot{
		"extra process": {Processes: map[uint32]collector.ProcessInfo{
			1: {PID: 1, Comm: "systemd"}, 2: {PID: 2, Comm: "sshd"},
		}},
		"different pid": {Processes: map[uint32]collector.ProcessInfo{
			99: {PID: 99, Comm: "systemd"},
		}},
		"no processes": {Processes: map[uint32]collector.ProcessInfo{}},
	}

	baseHash := hashOf(base)
	names := make([]string, 0, len(variants))
	for name := range variants {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		res.CasesChecked++
		if hashOf(variants[name]) == baseHash {
			res.CounterExamples = append(res.CounterExamples, fmt.Sprintf(
				"%q hashes identically to the base snapshot", name))
		}
	}

	res.Holds = len(res.CounterExamples) == 0
	return res
}

// CheckAll runs every invariant check and returns the results in a stable order.
func CheckAll() []Result {
	return []Result{
		CheckRemediationSafety(),
		CheckDryRunIsDefault(),
		CheckSnapshotHashDeterminism(200),
		CheckSnapshotHashSensitivity(),
		ExploreEdgeCases(),
	}
}

// Report renders results as text, listing counterexamples for any violation.
func Report(results []Result) string {
	out := "FORMAL INVARIANT CHECKS\n"
	violations := 0

	for _, r := range results {
		out += "\n" + r.String() + "\n"
		if !r.Holds {
			violations++
			for _, ce := range r.CounterExamples {
				out += "    counterexample: " + ce + "\n"
			}
		}
	}

	out += fmt.Sprintf("\n%d/%d invariants hold\n", len(results)-violations, len(results))
	return out
}
