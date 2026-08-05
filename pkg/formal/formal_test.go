package formal

import (
	"strings"
	"testing"
)

func TestAllInvariantsHold(t *testing.T) {
	for _, r := range CheckAll() {
		if !r.Holds {
			t.Errorf("invariant %q violated:\n  %s", r.Invariant,
				strings.Join(r.CounterExamples, "\n  "))
		}
		if r.CasesChecked == 0 {
			t.Errorf("invariant %q checked zero cases (vacuous)", r.Invariant)
		}
	}
}

// TestDeterminismCheckIsNotVacuous guards the checker itself: if
// CheckSnapshotHashDeterminism were rewritten to compare a hash against itself it
// would pass trivially. A hash that ignores its input fails the sensitivity
// check, so the two together pin down the real property.
func TestDeterminismCheckIsNotVacuous(t *testing.T) {
	if r := CheckSnapshotHashSensitivity(); !r.Holds {
		t.Errorf("hash is insensitive to snapshot content:\n  %s",
			strings.Join(r.CounterExamples, "\n  "))
	}
}

func TestReportListsCounterexamples(t *testing.T) {
	out := Report([]Result{{
		Invariant:       "example",
		Holds:           false,
		CasesChecked:    1,
		CounterExamples: []string{"boom"},
	}})

	if !strings.Contains(out, "VIOLATED") || !strings.Contains(out, "boom") {
		t.Errorf("report omitted violation detail:\n%s", out)
	}
}
