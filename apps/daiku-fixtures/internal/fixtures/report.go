package fixtures

import (
	"fmt"
	"strings"
)

// OutcomeKind says how one case went.
type OutcomeKind int

const (
	// Pass: the case matched.
	Pass OutcomeKind = iota
	// Fail: the case ran and differed.
	Fail
	// Errored: the case couldn't run (bad case, timeout, missing git).
	Errored
	// Skip: the case doesn't run on this OS.
	Skip
)

// Outcome is how one case went.
type Outcome struct {
	Kind  OutcomeKind
	Diffs []Difference // Fail
	Err   error        // Errored
	Os    Os           // Skip
}

// CaseReport is the lines printed for one case: "ok NAME", "skip NAME (os)", or
// "FAIL NAME" followed by each differing part and its diff, indented.
func CaseReport(name string, o Outcome) string {
	switch o.Kind {
	case Pass:
		return fmt.Sprintf("ok   %s\n", name)
	case Skip:
		return fmt.Sprintf("skip %s (%s)\n", name, o.Os.Name())
	case Errored:
		return fmt.Sprintf("FAIL %s\n  error: %s\n", name, o.Err)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "FAIL %s\n", name)
	for _, d := range o.Diffs {
		fmt.Fprintf(&b, "  %s:\n", d.Part)
		for _, line := range rustLines(d.Detail) {
			fmt.Fprintf(&b, "    %s\n", line)
		}
	}
	return b.String()
}

// Summary counts passed, failed and skipped cases.
type Summary struct {
	Passed, Failed, Skipped int
}

// Add counts one outcome.
func (s *Summary) Add(o Outcome) {
	switch o.Kind {
	case Pass:
		s.Passed++
	case Fail, Errored:
		s.Failed++
	case Skip:
		s.Skipped++
	}
}

// Line is the summary line.
func (s Summary) Line() string {
	return fmt.Sprintf("%d passed, %d failed, %d skipped\n", s.Passed, s.Failed, s.Skipped)
}
