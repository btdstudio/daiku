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

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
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

// ordinaryMarkdown is about n bytes of headings, paragraphs, lists and the
// odd short fence: a file that renders.
func ordinaryMarkdown(n int) string {
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "## Section %d\n\n", i)
		fmt.Fprintf(&b, "Paragraph %d has *emphasis*, **strong**, `code` and a [link](https://example.com/%d). %s\n\n", i, i, strings.Repeat("Some ordinary words. ", 12))
		fmt.Fprintf(&b, "- item %d one\n- item %d two\n  - nested\n\n", i, i)
		if i%20 == 0 {
			b.WriteString("```go\nfunc f() int { return 1 }\n```\n\n")
		}
	}
	return b.String()[:n]
}

// mdTimed opens body as a markdown file and returns the time from Enter to a
// drawn frame, and the fallback the render reported.
func mdTimed(t *testing.T, m *Model, root, body string) (time.Duration, shown.Fallback) {
	t.Helper()
	writeFile(t, root, "docs/b.md", body)
	m.tabs[m.tab].targets[draftFile] = target{path: "docs/b.md"}
	m.tabs[m.tab].sel = draftFile
	fb := shown.Fallback(-1)
	old := renderMarkdown
	renderMarkdown = func(raw []byte, w int, links bool) ([]shown.Shown, shown.Fallback) {
		l, f := old(raw, w, links)
		fb = f
		return l, f
	}
	defer func() { renderMarkdown = old }()
	start := time.Now()
	feed(m, enter(m)) // the read, then the render
	if m.top() != nil && m.top().kind == lvReading {
		t.Fatal("still reading after the read was delivered")
	}
	_ = m.View()
	return time.Since(start), fb
}

// TestBoundMarkdown covers AC10, N2: 128 KiB within 1 s, 1 MiB within 2 s,
// nested content within 1 s, and 200 j steps each under 100 ms. Under -race
// the times are only logged.
func TestBoundMarkdown(t *testing.T) {
	if testing.Short() {
		t.Skip("builds large files")
	}
	t.Cleanup(func() { waitIdle(t) })
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	for _, c := range []struct {
		name  string
		size  int
		bound time.Duration
	}{{"128 KiB", 128 << 10, time.Second}, {"1 MiB", 1 << 20, 2 * time.Second}} {
		body := ordinaryMarkdown(c.size)
		var times []time.Duration
		for range 3 {
			press(m, "esc")
			d, fb := mdTimed(t, m, root, body)
			if fb != shown.FbNone || !m.top().md {
				t.Fatalf("%s: fallback %v, want the rendered path", c.name, fb)
			}
			times = append(times, d)
		}
		med := median(times)
		t.Logf("%s ordinary markdown: median %v of %v (bound %v)", c.name, med, times, c.bound)
		if med >= c.bound && !raceOn {
			t.Errorf("%s: median %v, want under %v", c.name, med, c.bound)
		}
	}

	// 200 j steps in the 1 MiB file (still open).
	var steps []time.Duration
	for range 200 {
		start := time.Now()
		press(m, "j")
		_ = m.View()
		steps = append(steps, time.Since(start))
	}
	t.Logf("markdown step: median %v of %d, max %v", median(steps), len(steps), slices.Max(steps))
	if mx := slices.Max(steps); mx >= 100*time.Millisecond && !raceOn {
		t.Errorf("slowest step %v, want under 100ms", mx)
	}
	if m.top().off == 0 {
		t.Error("j did not scroll")
	}

	// Deep nesting: 32 levels of quotes, and of list items.
	var lists strings.Builder
	for i := range 32 {
		lists.WriteString(strings.Repeat("  ", i) + "- level\n")
	}
	for name, body := range map[string]string{
		"32 quotes": strings.Repeat("> ", 32) + "deep\n",
		"32 lists":  lists.String(),
	} {
		press(m, "esc")
		d, fb := mdTimed(t, m, root, body)
		t.Logf("%s: %v (fallback %v)", name, d, fb)
		if d >= time.Second && !raceOn {
			t.Errorf("%s: %v, want under 1s", name, d)
		}
	}

	// A 1 MiB file of only fences renders over the output cap and falls back.
	// Under load the render can miss the deadline first: either note is a
	// plain-text fallback.
	press(m, "esc")
	fences := strings.Repeat("```\nx\n```\n", (1<<20)/10)
	d, fb := mdTimed(t, m, root, fences)
	t.Logf("1 MiB of fences: %v (fallback %v)", d, fb)
	// A missed deadline leaves fb unset: the note says which path ran.
	note := wrappedText(m.top())[0]
	t.Logf("note: %q", note)
	if note != noteTooLarge && note != noteSlow {
		t.Errorf("fences: note %q (fallback %v), want too large or slow", note, fb)
	}
}

// ordinaryJSON is about n bytes (under n) of a JSON array of ordinary objects.
func ordinaryJSON(n int) string {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; b.Len() < n-400; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"item %d","tags":["a","b","c"],"nested":{"ok":true,"n":%d.5,"none":null},"text":"%s"}`, i, i, i, strings.Repeat("word ", 20))
	}
	b.WriteString("]")
	return b.String()
}

// TestBoundJSON times a 1 MiB valid .json file (N2, AC12): the reading line at
// once, a drawn frame within 1 s and 200 j steps under 100 ms at the median.
// Under -race the times are only logged.
func TestBoundJSON(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a 1 MiB file")
	}
	root := copyFixture(t, "next-mixed")
	body := ordinaryJSON(readCap)
	if len(body) < readCap-1024 || len(body) > readCap {
		t.Fatalf("file is %d bytes", len(body))
	}
	m := open(t, root, 100, 30)
	writeFile(t, root, "docs/big.json", body)
	m.tabs[m.tab].targets[draftFile] = target{path: "docs/big.json"}
	m.tabs[m.tab].sel = draftFile
	var first, reading []time.Duration
	for i := 0; i < 5; i++ {
		press(m, "esc")
		start := time.Now()
		c := enter(m)
		if l := m.top(); l == nil || l.kind != lvReading {
			t.Fatalf("no reading line after Enter: %v", l)
		}
		_ = m.View()
		reading = append(reading, time.Since(start))
		feed(m, c)
		_ = m.View()
		first = append(first, time.Since(start))
		if l := m.top(); l == nil || l.kind != lvFile || l.fb != shown.FbNone {
			t.Fatalf("the 1 MiB file did not open as JSON: %v", l)
		}
	}
	rm, med := median(reading), median(first)
	t.Logf("json %d bytes, %d lines: reading line %v, open median %v of %v", len(body), len(m.top().wrapped), rm, med, first)
	if rm >= 100*time.Millisecond && !raceOn {
		t.Errorf("reading line took %v, want at once", rm)
	}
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
	t.Logf("json step: median %v of %d steps, max %v", sm, len(steps), slices.Max(steps))
	if sm >= 100*time.Millisecond && !raceOn {
		t.Errorf("json step median %v, want under 100ms", sm)
	}
	if mx := slices.Max(steps); mx >= 100*time.Millisecond && !raceOn {
		t.Errorf("slowest json step %v, want under 100ms", mx)
	}
	if m.top().off == 0 {
		t.Error("j did not scroll the file")
	}
}

// TestBoundReload times a reload on the planning-size workspace (AC20):
// applyView under 100 ms, and a watch batch to the new frame under 1 s.
func TestBoundReload(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a large workspace")
	}
	root := largeWorkspace(t)
	m := open(t, root, 120, 40)
	v, warns, err := viewrules.Compute(root, testEnv())
	if err != nil {
		t.Fatal(err)
	}
	var applies, frames []time.Duration
	for i := 0; i < 5; i++ {
		start := time.Now()
		m.applyView(loaded{view: v, warns: warns})
		applies = append(applies, time.Since(start))
	}
	am := median(applies)
	t.Logf("applyView: median %v of %v", am, applies)
	if am >= 100*time.Millisecond && !raceOn {
		t.Errorf("applyView median %v, want under 100ms", am)
	}
	for i := 0; i < 5; i++ {
		// A change on disk, then the batch through the model to the frame.
		writeFile(t, root, "build/tickets/N-0300.md", fmt.Sprintf("---\nschema: 1\nid: N-0300\ntype: task\ntitle: Changed %d\nrepo: api\nlabels: []\nstatus: ready\n---\n\nbody\n", i))
		start := time.Now()
		batch(m)
		_ = m.View()
		frames = append(frames, time.Since(start))
	}
	fm := median(frames)
	t.Logf("batch to frame: median %v of %v", fm, frames)
	if fm >= time.Second && !raceOn {
		t.Errorf("batch to frame median %v, want under 1s", fm)
	}
	landed := false
	for _, g := range m.view.Build.ListOrder {
		for _, r := range columnRows(m.view.Build.Columns, group(g)) {
			landed = landed || r.Title == "Changed 4"
		}
	}
	if !landed {
		t.Error("the last change did not land in the view")
	}
}
