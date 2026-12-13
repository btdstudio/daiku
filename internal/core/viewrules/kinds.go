// Package viewrules holds the view rules the desktop app and the TUI share
// (ADR-0021): where a ticket sits, the order, the next marks, the nudge text,
// status kinds and phase strips. It prints nothing and reads the clock only
// through env.Env.
package viewrules

// Status kinds, as the desktop's StatusKind (status/status.tsx:16).
const (
	KindInBuild = "inBuild"
	KindReady   = "ready"
	KindDraft   = "draft"
	KindDone    = "done"
)

// Neutral icon names; each client maps them to its own symbols.
const (
	IconHalf    = "half"
	IconOpen    = "open"
	IconDashed  = "dashed"
	IconCheck   = "check"
	IconSlashed = "slashed"
)

// Build columns.
const (
	ColDraft   = "draft"
	ColReady   = "ready"
	ColInBuild = "inBuild"
	ColDone    = "done"
	ColClosed  = "closed"
)

// NotStarted is the gate of a phase that has none yet.
const NotStarted = "not started"

// KindOfColumn is a column as a status kind and its icon. Closed reads as done
// (status/status.tsx:38-40, ADR-0014).
func KindOfColumn(column string) (kind, icon string) {
	switch column {
	case ColInBuild:
		return KindInBuild, IconHalf
	case ColReady:
		return KindReady, IconOpen
	case ColDone, ColClosed:
		return KindDone, IconCheck
	}
	return KindDraft, IconDashed
}

// KindOfGate is a gate status as a kind and its icon (status/status.tsx:43-56).
// Anything unknown, empty or "not started" is draft.
func KindOfGate(gate string) (kind, icon string) {
	switch gate {
	case "draft", "in-progress":
		return KindInBuild, IconHalf
	case "await-approval":
		return KindReady, IconOpen
	case "approved", "complete":
		return KindDone, IconCheck
	case "skipped":
		return KindDone, IconSlashed
	}
	return KindDraft, IconDashed
}
