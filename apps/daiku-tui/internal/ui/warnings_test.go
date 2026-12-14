package ui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/btdstudio/daiku/internal/core/views"

	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

func warnView() viewrules.View {
	var v viewrules.View
	v.Build.ListOrder = []string{viewrules.ColReady}
	v.Build.Columns.Ready = []viewrules.Row{{Ticket: "S-1", ID: "S-1", Title: "one", Repo: "r"}}
	v.Build.Unreadable = []views.Problem{{ID: "S-9", Message: "bad ticket"}}
	return v
}

func warnModel(v viewrules.View, ws []outcome.Warning, w, h int) *Model {
	m := New("unused", testEnv())
	m.Update(loaded{view: v, warns: ws})
	m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return m
}

// AC22: the block follows the groups and the Unreadable block, and is inert.
func TestWarningsBlock(t *testing.T) {
	ws := []outcome.Warning{{Message: "adr folder unreadable"}, {Message: "second"}}
	m := warnModel(warnView(), ws, 80, 24)
	got := plain(m)
	i := strings.Index(got, "Ready (1)")
	j := strings.Index(got, "Unreadable tickets")
	k := strings.Index(got, "Warnings")
	if !(0 <= i && i < j && j < k) {
		t.Fatalf("order: %q", got)
	}
	if !strings.Contains(got, "\n  adr folder unreadable") || !strings.Contains(got, "\n  second") {
		t.Errorf("warning lines: %q", got)
	}
	if !strings.Contains(got, "2 warnings") {
		t.Errorf("count: %q", got)
	}
	// Not selectable, not a target.
	for _, l := range m.tabs[tabBuild].lines {
		if l.kind == kindBlock && l.selectable {
			t.Errorf("selectable block %q", l.head)
		}
	}
	for key := range m.tabs[tabBuild].targets {
		if strings.Contains(string(key), "warn") {
			t.Errorf("target %q", key)
		}
	}
	sel := m.tabs[tabBuild].sel
	press(m, "j", "j", "j")
	if m.tabs[tabBuild].sel != sel {
		t.Errorf("j moved onto a block: %q", m.tabs[tabBuild].sel)
	}
	press(m, "k", "k")
	if m.tabs[tabBuild].sel != sel {
		t.Errorf("k moved: %q", m.tabs[tabBuild].sel)
	}
	// The selection never rests on a block, so Enter can only act on a row.
}

func TestNoWarningsNoBlock(t *testing.T) {
	m := warnModel(warnView(), nil, 80, 24)
	got := plain(m)
	if strings.Contains(got, "Warnings") || strings.Contains(got, "warning") {
		t.Errorf("block or count with no warnings: %q", got)
	}
}

func TestWarningsOnlyOnBuildList(t *testing.T) {
	m := warnModel(warnView(), []outcome.Warning{{Message: "w1"}}, 80, 24)
	press(m, "tab")
	if got := plain(m); strings.Contains(got, "Warnings") || !strings.Contains(got, "1 warning") {
		t.Errorf("plan tab: %q", got)
	}
}

// AC24: hostile bytes in a warning show only as visible escapes.
func TestWarningsHostile(t *testing.T) {
	ws := []outcome.Warning{{Message: "esc \x1b[31m rlo \u202e bad \xff nl\nsep \u2028 end"}}
	for _, sz := range [][2]int{{40, 20}, {80, 24}, {100, 30}} {
		m := warnModel(warnView(), ws, sz[0], sz[1])
		raw := m.View().Content
		checkClean(t, "warnings", raw)
		if got := shown.Plain(raw); !strings.Contains(got, `\x1b`) && sz[0] >= 80 {
			t.Errorf("%dx%d: escape not shown: %q", sz[0], sz[1], got)
		}
	}
}
