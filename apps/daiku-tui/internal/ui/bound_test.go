package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

// largeWorkspace is next-mixed grown to the size of the planning workspace
// (D18): 88 plan changes, 99 tickets, 15 ideas and 16 ADRs, in their real
// file formats.
func largeWorkspace(t *testing.T) string {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	write := func(rel, s string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Plan changes: copies of an existing entry under new names.
	statePath := filepath.Join(root, "STATE.json")
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Schema  int                        `json:"schema"`
		Changes map[string]json.RawMessage `json:"changes"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	proto := state.Changes["2-payments"]
	for i := 0; i < 88; i++ {
		state.Changes[fmt.Sprintf("%d-change-%d", 10+i, i)] = proto
	}
	data, err = json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	statuses := []string{"draft", "ready", "published"}
	for i := 0; i < 99; i++ {
		id := fmt.Sprintf("N-%04d", 300+i)
		write("build/tickets/"+id+".md", "---\nschema: 1\nid: "+id+"\ntype: task\ntitle: Bound ticket "+id+" with a title of some length\nrepo: api\nlabels: []\nstatus: "+statuses[i%3]+"\n---\n\nbody\n")
	}
	for i := 1; i <= 15; i++ {
		write(fmt.Sprintf("ideas/%d-idea-%d/summary.md", i, i),
			fmt.Sprintf("---\nid: %d\ntitle: Idea number %d\nstatus: open\nreason:\nupdated: 2026-01-15\nchanges:\n---\n\n## Problem\n", i, i))
	}
	for i := 1; i <= 16; i++ {
		write(fmt.Sprintf("plan/04_architecture/adr/%04d-adr-%d.md", i, i),
			fmt.Sprintf("# %04d - ADR number %d\n\n- Status: accepted\n- Date: 2026-01-15\n- Deciders: team\n", i, i))
	}
	return root
}

func median(d []time.Duration) time.Duration {
	s := append([]time.Duration(nil), d...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	return s[len(s)/2]
}

// TestBound times the first screen (under 1 s) and each down-key step (under
// 100 ms) on a workspace as large as the planning one (AC10, N2, N3).
func TestBound(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a large workspace")
	}
	root := largeWorkspace(t)
	v, warns, err := viewrules.Compute(root, testEnv())
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range warns {
		t.Logf("warning: %s", w.Message)
	}
	if len(v.Plan.Plans) < 80 || len(v.Plan.Ideas) != 15 || len(v.Plan.Adrs) != 16 {
		t.Fatalf("workspace not as large as planned: %d plans, %d ideas, %d ADRs", len(v.Plan.Plans), len(v.Plan.Ideas), len(v.Plan.Adrs))
	}
	rows := 0
	for _, g := range v.Build.ListOrder {
		rows += len(columnRows(v.Build.Columns, group(g)))
	}
	if rows < 99 {
		t.Fatalf("only %d ticket rows", rows)
	}

	var first []time.Duration
	var m *Model
	for i := 0; i < 5; i++ {
		start := time.Now()
		m = New(root, testEnv())
		var tm tea.Model = m
		tm, _ = tm.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		v, _, err := viewrules.Compute(root, testEnv()) // what Init's command runs
		tm, _ = tm.Update(loaded{view: v, err: err})
		_ = tm.(*Model).View()
		first = append(first, time.Since(start))
	}
	med := median(first)
	t.Logf("first screen: median %v of %v", med, first)
	if med >= time.Second {
		t.Errorf("first screen median %v, want under 1s", med)
	}

	var steps []time.Duration
	for i := 0; i < 200; i++ {
		start := time.Now()
		press(m, "j")
		_ = m.View()
		steps = append(steps, time.Since(start))
	}
	sm := median(steps)
	t.Logf("down-key step: median %v of %d steps", sm, len(steps))
	if sm >= 100*time.Millisecond {
		t.Errorf("step median %v, want under 100ms", sm)
	}

	// Board steps: alternate l and j on the Build board.
	press(m, "v")
	steps = steps[:0]
	for i := 0; i < 200; i++ {
		k := key("l")
		if i%2 == 1 {
			k = "j"
		}
		start := time.Now()
		press(m, k)
		_ = m.View()
		steps = append(steps, time.Since(start))
	}
	bm := median(steps)
	t.Logf("board step: median %v of %d steps", bm, len(steps))
	if bm >= 100*time.Millisecond {
		t.Errorf("board step median %v, want under 100ms", bm)
	}
}

// capFile is a text file of readCap-1 bytes: short lines and a few long ones.
func capFile() string {
	var b strings.Builder
	for i := 0; b.Len() < readCap-1; i++ {
		if i%50 == 0 {
			fmt.Fprintf(&b, "long %d %s\n", i, strings.Repeat("word ", 400))
		}
		fmt.Fprintf(&b, "line %d of the cap-size file\n", i)
	}
	return b.String()[:readCap-1]
}

// TestBoundDetail times Enter on a file of 1 MiB minus 1 byte to a drawn frame
// (under 1 s), then 200 j steps in it (each under 100 ms at the median, as in
// TestBound) (N2). Under -race the times are only logged: the detector slows
// this about 15 times, and the runs without it hold the bound.
func TestBoundDetail(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a 1 MiB file")
	}
	root := copyFixture(t, "next-mixed")
	body := capFile()
	if len(body) != readCap-1 {
		t.Fatalf("file is %d bytes", len(body))
	}
	m := open(t, root, 100, 30)
	writeFile(t, root, draftFile, body) // after the read, so the row stays a ticket
	var first []time.Duration
	for i := 0; i < 5; i++ {
		press(m, "esc")
		start := time.Now()
		openList(m, draftFile)
		_ = m.View()
		first = append(first, time.Since(start))
		if l := m.top(); l == nil || l.kind != lvFile {
			t.Fatalf("the cap-size file did not open: %v", l)
		}
	}
	med := median(first)
	t.Logf("open: median %v of %v", med, first)
	if med >= time.Second && !raceOn {
		t.Errorf("open median %v, want under 1s", med)
	}
	var steps []time.Duration
	for i := 0; i < 200; i++ {
		start := time.Now()
		press(m, "j")
		_ = m.View()
		steps = append(steps, time.Since(start))
	}
	sm := median(steps)
	t.Logf("file step: median %v of %d steps, max %v", sm, len(steps), slices.Max(steps))
	if sm >= 100*time.Millisecond && !raceOn {
		t.Errorf("file step median %v, want under 100ms", sm)
	}
	if mx := slices.Max(steps); mx >= 100*time.Millisecond && !raceOn {
		t.Errorf("slowest file step %v, want under 100ms", mx)
	}
	if m.top().off == 0 {
		t.Error("j did not scroll the file")
	}
}
