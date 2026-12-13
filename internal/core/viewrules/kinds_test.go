package viewrules

import "testing"

// Ported from status/status.test.tsx:17-26 (columnStatus).
func TestKindOfColumn(t *testing.T) {
	cases := []struct{ col, kind, icon string }{
		{ColInBuild, KindInBuild, IconHalf},
		{ColReady, KindReady, IconOpen},
		{ColDraft, KindDraft, IconDashed},
		{ColDone, KindDone, IconCheck},
		{ColClosed, KindDone, IconCheck},
	}
	for _, c := range cases {
		kind, icon := KindOfColumn(c.col)
		if kind != c.kind || icon != c.icon {
			t.Errorf("KindOfColumn(%q) = %q, %q; want %q, %q", c.col, kind, icon, c.kind, c.icon)
		}
	}
}

// Ported from status/status.test.tsx:30-46 (gateStatus table and icons).
func TestKindOfGate(t *testing.T) {
	cases := []struct{ gate, kind, icon string }{
		{"draft", KindInBuild, IconHalf},
		{"in-progress", KindInBuild, IconHalf},
		{"await-approval", KindReady, IconOpen},
		{"approved", KindDone, IconCheck},
		{"complete", KindDone, IconCheck},
		{"skipped", KindDone, IconSlashed},
		{"not started", KindDraft, IconDashed},
		{"", KindDraft, IconDashed},
		{"something-new", KindDraft, IconDashed},
	}
	for _, c := range cases {
		kind, icon := KindOfGate(c.gate)
		if kind != c.kind || icon != c.icon {
			t.Errorf("KindOfGate(%q) = %q, %q; want %q, %q", c.gate, kind, icon, c.kind, c.icon)
		}
	}
}
