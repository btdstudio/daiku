package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// synthetic feeds the model a View directly, with no workspace read.
func synthetic(v viewrules.View, w, h int) *Model {
	m := New("unused", testEnv())
	m.Update(loaded{view: v})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

func planRow(name, gate string) viewrules.PlanRow {
	kind, icon := viewrules.KindOfGate(gate)
	return viewrules.PlanRow{Name: name, Phase: "intake", Gate: gate, GateKind: kind, Icon: icon, Column: "intake"}
}

func rowOf(t *testing.T, frame, name string) string {
	t.Helper()
	for _, l := range strings.Split(frame, "\n") {
		if strings.Contains(l, name) {
			return l
		}
	}
	t.Fatalf("no row for %q in\n%s", name, frame)
	return ""
}

// glyph is the first icon character on a plan row.
func glyph(row string) string {
	for _, r := range row {
		if strings.ContainsRune("◐○◌●⊘", r) {
			return string(r)
		}
	}
	return ""
}

func TestPlanSkippedDiffersFromApproved(t *testing.T) {
	var v viewrules.View
	v.Plan.Plans = []viewrules.PlanRow{planRow("1-approved", "approved"), planRow("2-skipped", "skipped")}
	for _, sz := range sizes {
		m := synthetic(v, sz.w, sz.h)
		press(m, "tab")
		f := plain(m)
		a, s := rowOf(t, f, "1-approved"), rowOf(t, f, "2-skipped")
		if glyph(a) == "" || glyph(a) == glyph(s) {
			t.Errorf("%dx%d: glyphs %q and %q should differ", sz.w, sz.h, glyph(a), glyph(s))
		}
		if sz.w == 120 && (!strings.Contains(a, "approved") || !strings.Contains(s, "skipped")) {
			t.Errorf("120: words missing:\n%s\n%s", a, s)
		}
	}
}

func TestPlanEveryGateStatus(t *testing.T) {
	gates := []string{"draft", "in-progress", "await-approval", "approved", "complete", "skipped", "not started"}
	var v viewrules.View
	for i, g := range gates {
		v.Plan.Plans = append(v.Plan.Plans, planRow(string(rune('a'+i))+"-plan", g))
	}
	m := synthetic(v, 120, 40)
	press(m, "tab")
	f := plain(m)
	// draft and in-progress share a glyph, and so do approved and complete.
	want := []string{"◐", "◐", "○", "●", "●", "⊘", "◌"}
	for i, g := range gates {
		row := rowOf(t, f, string(rune('a'+i))+"-plan")
		if !strings.Contains(row, g) {
			t.Errorf("%s: word missing: %q", g, row)
		}
		if got := glyph(row); got != want[i] {
			t.Errorf("%s: glyph %q, want %q", g, got, want[i])
		}
	}
}

// TestInvalidBytesEndToEnd feeds raw invalid UTF-8 through the View (AC7).
func TestInvalidBytesEndToEnd(t *testing.T) {
	const bad = "a\xffb"
	var v viewrules.View
	v.Build.ListOrder = []string{viewrules.ColReady}
	v.Build.ColumnKinds.Ready = viewrules.KindIcon{Kind: viewrules.KindReady, Icon: "open"}
	v.Build.Columns.Ready = []viewrules.Row{{
		Ticket: "t", ID: "N-1", Column: viewrules.ColReady, Kind: viewrules.KindReady, Icon: "open",
		Title: "title " + bad, Repo: "repo" + bad,
	}}
	v.Plan.Plans = []viewrules.PlanRow{planRow("plan"+bad, "draft")}
	v.Next.Nudge = viewrules.Nudge{Long: "nudge " + bad, Short: "n " + bad}
	m := synthetic(v, 120, 40)
	for _, tab := range []string{"build", "plan"} {
		if tab == "plan" {
			press(m, "tab")
		}
		raw := m.View().Content
		if !utf8.ValidString(raw) {
			t.Errorf("%s: raw frame is not valid UTF-8", tab)
		}
		got := shown.Plain(raw)
		for _, want := range []string{`a\xffb`, `nudge a\xffb`} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q not shown:\n%s", tab, want, got)
			}
		}
	}
	press(m, "tab")
	if got := plain(m); !strings.Contains(got, `title a\xffb`) || !strings.Contains(got, `repoa\xffb`) {
		t.Errorf("build row not escaped:\n%s", got)
	}
}
