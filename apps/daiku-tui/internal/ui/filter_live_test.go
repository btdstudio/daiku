package ui

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

const s3 = "plan/specs/1-auth-flow/tickets/S-0003.md"

// filteredReady is a next-mixed board under plan 1-auth-flow with S-0003 selected.
func filteredReady(t *testing.T) (*Model, string) {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	var f fakeHost
	m := open(t, root, 120, 40).WithHost(f.host("", "", "", "linux"))
	press(m, "v")
	if m.view.Build.Columns.Ready == nil {
		t.Fatal("no ready column")
	}
	press(m, "p") // 1-auth-flow
	if m.bf.plan.name != "1-auth-flow" {
		t.Fatalf("plan filter %+v", m.bf.plan)
	}
	// Focus the Ready column and select S-0003.
	ts := &m.tabs[tabBuild]
	for i, c := range ts.brd.cols {
		if c.index(key(s3)) >= 0 {
			ts.bd.focus = i
			ts.bd.cols[i].sel = key(s3)
		}
	}
	if selOf(m) != key(s3) {
		t.Fatalf("selected %q", selOf(m))
	}
	return m, root
}

// AC19: a reload under a filter, by r and by a watch batch, keeps the filter and
// the selection by ticket path.
func TestReloadUnderFilterKeepsSelection(t *testing.T) {
	for _, via := range []struct {
		name string
		do   func(m *Model)
	}{
		{"r key", func(m *Model) { _, c := m.Update(keyMsg("r")); run(m, c) }},
		{"watch batch", func(m *Model) { _, c := m.Update(watchBatch{all: true}); run(m, c) }},
		{"tick", func(m *Model) { _, c := m.Update(reloadTick{}); run(m, c) }},
	} {
		t.Run(via.name, func(t *testing.T) {
			m, _ := filteredReady(t)
			via.do(m)
			if m.bf.plan.name != "1-auth-flow" {
				t.Errorf("filter lost: %+v", m.bf)
			}
			if got := selOf(m); got != key(s3) {
				t.Errorf("selection %q, want %q", got, s3)
			}
			for _, id := range allKeys(m.tabs[tabBuild].brd) {
				if id == "build/tickets/N-0001" {
					t.Error("the inbox ticket shows under a plan filter")
				}
			}
		})
	}
}

// AC19: when the selected card leaves on a reload, the card at its old index
// (clamped) takes over.
func TestReloadUnderFilterClamps(t *testing.T) {
	m, root := filteredReady(t)
	ts := &m.tabs[tabBuild]
	old := ts.brd.cols[ts.bd.focus].cards
	at := ts.brd.cols[ts.bd.focus].index(key(s3))
	if at < 1 {
		t.Fatalf("S-0003 at %d", at)
	}
	want := old[at-1].key // S-0003 is the last card: clamped to the one before it
	if at != len(old)-1 {
		t.Fatalf("S-0003 is not last (%d of %d)", at, len(old))
	}
	if err := os.Remove(abs(root, key(s3))); err != nil {
		t.Fatal(err)
	}
	_, c := m.Update(keyMsg("r"))
	run(m, c)
	if got := selOf(m); got != want {
		t.Errorf("selection %q, want %q", got, want)
	}
	if m.bf.plan.name != "1-auth-flow" {
		t.Errorf("filter %+v", m.bf)
	}
}

// AC20: while a filter value is vanished, the status segment still names it.
func TestVanishedValueShowsInStatus(t *testing.T) {
	m := boardModel(fview(parityRows()...), 120, 30)
	press(m, "p") // 4-plan
	m.Update(loaded{view: fview(fr("N-1", viewrules.ColReady, "6-new", false, "api"))})
	if m.bf.plan.name != "4-plan" {
		t.Fatalf("filter %+v", m.bf)
	}
	got := text(status(m.statusIn(), 120), 120)
	if !strings.Contains(got, "plan: 4-plan, repo: All") {
		t.Errorf("status %q", got)
	}
	press(m, "p")
	if got = text(status(m.statusIn(), 120), 120); !strings.Contains(got, "plan: 6-new, repo: All") {
		t.Errorf("after p: %q", got)
	}
	press(m, "x")
	if got = text(status(m.statusIn(), 120), 120); strings.Contains(got, "plan:") {
		t.Errorf("after x: %q", got)
	}
}

// AC22, AC27: p, f, x and q write no file and run no process.
func TestFilterKeysWriteNothingRunNothing(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	before := readTree(t, root)
	var f fakeHost
	m := open(t, root, 120, 40).WithHost(f.host("nvim", "", "vi", "linux"))
	press(m, "v")
	for _, k := range []key{"p", "f", "x", "f", "f", "p", "p", "x", "v", "p", "f", "x", "v", "p", "f"} {
		_, c := m.Update(keyMsg(k))
		if c != nil {
			t.Fatalf("%q returned a command", k)
		}
	}
	if m.bf.none() {
		t.Fatal("no filter set")
	}
	if _, c := m.Update(keyMsg("q")); c == nil {
		t.Error("q did not quit")
	}
	if len(f.runs)+len(f.starts)+len(f.fgs) != 0 {
		t.Errorf("a process ran: %v %v %v", f.runs, f.starts, f.fgs)
	}
	if after := readTree(t, root); !reflect.DeepEqual(before, after) {
		t.Error("the workspace changed")
	}
}

// AC26: every row has the window's width with a filter set at wide windows.
func TestFilteredBoardWidthsWide(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{160, 40}, {200, 50}} {
		for _, keys := range [][]key{{"p"}, {"p", "f"}, {"p", "p", "f", "f"}} {
			m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
			press(m, "v")
			press(m, keys...)
			got := plain(m)
			checkWidths(t, "wide filter", got, sz.w, sz.h)
			if !strings.Contains(got, "plan: ") {
				t.Errorf("%dx%d %v: no segment in\n%s", sz.w, sz.h, keys, got)
			}
		}
	}
}
