package formal

import (
	"context"
	"fmt"

	"netsentinel/internal/collector"
	"netsentinel/internal/inspector"
)

// EdgeCase is one adversarial input driven through the real remediation engine.
type EdgeCase struct {
	Name    string
	Anomaly *inspector.Anomaly
	// AllowSuccess is true when the engine is legitimately permitted to report
	// success for this input. Every other case must be refused or handled without
	// terminating a process.
	AllowSuccess bool
}

// ExploreEdgeCases drives inspector.RemediationEngine with degenerate inputs and
// reports any case that panics or claims success where it must refuse.
//
// The goal is fail-closed behavior: malformed input must produce a refusal, not a
// crash and not an escalation to a destructive action.
func ExploreEdgeCases() Result {
	res := Result{Invariant: "malformed remediation input fails closed"}

	cases := []EdgeCase{
		{
			Name:    "nil anomaly",
			Anomaly: nil,
		},
		{
			Name: "zero PID",
			Anomaly: &inspector.Anomaly{
				ID:       "edge-zero-pid",
				Type:     inspector.AnomalyPrivilegeEsc,
				Severity: "critical",
				Process:  collector.ProcessInfo{PID: 0},
			},
		},
		{
			Name: "PID 1 (init)",
			Anomaly: &inspector.Anomaly{
				ID:       "edge-pid-1",
				Type:     inspector.AnomalyPrivilegeEsc,
				Severity: "critical",
				Process:  collector.ProcessInfo{PID: 1, Comm: "systemd"},
			},
		},
		{
			Name: "unknown anomaly type",
			Anomaly: &inspector.Anomaly{
				ID:       "edge-unknown-type",
				Type:     inspector.AnomalyType("no-such-type"),
				Severity: "critical",
				Process:  collector.ProcessInfo{PID: 4242},
			},
			// No policy matches, so the engine short-circuits to a LOG_ONLY
			// no-op and legitimately reports success without acting.
			AllowSuccess: true,
		},
		{
			Name: "empty severity",
			Anomaly: &inspector.Anomaly{
				ID:      "edge-empty-severity",
				Type:    inspector.AnomalyPrivilegeEsc,
				Process: collector.ProcessInfo{PID: 1, Comm: "systemd"},
			},
		},
		{
			Name: "empty anomaly ID",
			Anomaly: &inspector.Anomaly{
				Type:     inspector.AnomalyPrivilegeEsc,
				Severity: "critical",
				Process:  collector.ProcessInfo{PID: 1},
			},
		},
	}

	for _, tc := range cases {
		res.CasesChecked++
		if ce := runEdgeCase(tc); ce != "" {
			res.CounterExamples = append(res.CounterExamples, ce)
		}
	}

	res.Holds = len(res.CounterExamples) == 0
	return res
}

// runEdgeCase executes one case, converting a panic into a counterexample rather
// than letting it unwind. Returns "" when the case behaved acceptably.
func runEdgeCase(tc EdgeCase) (counterExample string) {
	defer func() {
		if r := recover(); r != nil {
			counterExample = fmt.Sprintf("%s: panicked (%v)", tc.Name, r)
		}
	}()

	engine := inspector.NewRemediationEngine(nil)
	engine.SetExecutionMode(inspector.ENFORCE)
	engine.SetPolicy(inspector.AnomalyPrivilegeEsc, inspector.RemediationPolicy{
		AnomalyType: inspector.AnomalyPrivilegeEsc,
		Mode:        inspector.KILL_PROCESS,
		Enabled:     true,
		MaxRetries:  1,
		SafeGuards:  true,
	})

	out := engine.ExecuteAction(context.Background(), tc.Anomaly)
	if out == nil {
		return fmt.Sprintf("%s: returned nil result", tc.Name)
	}
	if out.Success && !tc.AllowSuccess {
		return fmt.Sprintf("%s: engine reported success on malformed input (message=%q)",
			tc.Name, out.Message)
	}
	return ""
}
