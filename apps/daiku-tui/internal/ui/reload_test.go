package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

// tickArmed is what the test tickAfter returns, so no test waits on a timer.
type tickArmed struct{ d time.Duration }

func init() {
	tickAfter = func(d time.Duration) tea.Cmd { return func() tea.Msg { return tickArmed{d} } }
}

// flatten runs c and any batch inside it, and returns every message.
func flatten(c tea.Cmd) []tea.Msg {
	if c == nil {
		return nil
	}
	msg := c()
	if b, ok := msg.(tea.BatchMsg); ok {
		var out []tea.Msg
		for _, c := range b {
			out = append(out, flatten(c)...)
		}
		return out
	}
	if msg == nil {
		return nil
	}
	return []tea.Msg{msg}
}

// run feeds every message of c to the model, and returns the commands they
// returned, flattened once more until none are left.
func run(m *Model, c tea.Cmd) []tea.Msg {
	var all []tea.Msg
	for _, msg := range flatten(c) {
		all = append(all, msg)
		if _, ok := msg.(tickArmed); ok {
			continue
		}
		_, next := m.Update(msg)
		all = append(all, run(m, next)...)
	}
	return all
}

const (
	draftPath = key("build/tickets/N-0001.md")
	bigDraft  = "build/tickets/N-0001.md"
)

// loadedCount is how many view reads a command batch holds.
func loadedCount(msgs []tea.Msg) int {
	n := 0
	for _, m := range msgs {
		if _, ok := m.(loaded); ok {
			n++
		}
	}
	return n
}

// makeReady rewrites the draft ticket as ready.
func makeReady(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(bigDraft))
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, bigDraft, strings.Replace(string(b), "status: draft", "status: ready", 1))
}

// agePlan makes the nudge's plan older, so the nudge text changes.
func agePlan(t *testing.T, root string) {
	t.Helper()
	editState(t, root, func(ch map[string]map[string]any) {
		ch["3-billing"]["updatedAt"] = "2026-01-10T00:00:00.000Z"
	})
}

// inColumn reports whether the Build tab's list and board both draw N-0001
// under g. It reads what the tab draws, not the view a reload brought.
func inColumn(m *Model, g group) bool {
	ts := m.tabs[tabBuild]
	inList, under := false, false
	for _, l := range ts.rows.lines {
		if l.kind == kindHeader {
			under = strings.Contains(text(l.head, 80), text(groupLabel(g), 80)+" (")
		} else if under && l.key == draftPath {
			inList = true
		}
	}
	inBoard := false
	for _, c := range ts.brd.cols {
		for _, card := range c.cards {
			inBoard = inBoard || c.name == g && card.key == draftPath
		}
	}
	return inList && inBoard
}

func TestReloadMovesTicketAndKeepsSelection(t *testing.T) { // AC1
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	m.tabs[tabBuild].sel = draftPath
	if !inColumn(m, "draft") {
		t.Fatal("fixture: N-0001 is not a draft")
	}
	makeReady(t, root)
	agePlan(t, root)
	_, c := m.Update(watchBatch{})
	if loadedCount(run(m, c)) != 1 {
		t.Fatal("watchBatch did not start exactly one view read")
	}
	if !inColumn(m, "ready") || inColumn(m, "draft") {
		t.Error("N-0001 did not move to Ready")
	}
	if m.tabs[tabBuild].sel != draftPath {
		t.Errorf("selection is %q", m.tabs[tabBuild].sel)
	}
	if !strings.Contains(plain(m), "N-0001") {
		t.Error("N-0001 is not visible")
	}
	if !strings.HasSuffix(m.view.Next.Nudge.Long, "\u00b7 10d") || !strings.Contains(plain(m), "\u00b7 10d") {
		t.Errorf("nudge %q is from the old view", m.view.Next.Nudge.Long)
	}
}

func TestReloadOnPlanTab(t *testing.T) { // AC9
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	press(m, "tab")
	planSel := m.tabs[tabPlan].sel
	makeReady(t, root)
	agePlan(t, root)
	editState(t, root, func(ch map[string]map[string]any) {
		ch["2-payments"]["gates"].(map[string]any)["intake"] = "draft"
	})
	if row := rowOf(t, plain(m), "2-payments"); !strings.Contains(row, "await-approval") {
		t.Fatalf("fixture: %q", row)
	}
	_, c := m.Update(watchBatch{})
	run(m, c)
	if row := rowOf(t, plain(m), "2-payments"); !strings.Contains(row, "draft") {
		t.Errorf("the Plan list still shows the old gate: %q", row)
	}
	if m.tab != tabPlan || m.tabs[tabPlan].sel != planSel {
		t.Error("the Plan tab or its selection changed")
	}
	if !inColumn(m, "ready") {
		t.Error("the Build change did not land")
	}
	if !strings.Contains(plain(m), "\u00b7 10d") {
		t.Error("the nudge is from the old view")
	}
	press(m, "tab")
	if m.tab != tabBuild || !strings.Contains(plain(m), "N-0001") {
		t.Error("the Build tab does not show the new view")
	}
}

func TestReloadErrorKeepsLastGoodView(t *testing.T) { // AC11
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	state := filepath.Join(root, "STATE.json")
	good, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	before := plain(m)
	if err := os.WriteFile(state, []byte("{\x1b[31m broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, c := m.Update(watchBatch{})
	run(m, c)
	if m.reloadErr == nil || m.err != nil || !m.good {
		t.Fatalf("reloadErr %v, err %v, good %v", m.reloadErr, m.err, m.good)
	}
	// The status line now shows the error; the rest of the screen must not change.
	body := func(s string) string { return s[:strings.LastIndex(strings.TrimRight(s, "\n"), "\n")] }
	if after := plain(m); body(after) != body(before) {
		t.Error("the screen changed on a failed reload")
	} else if !strings.Contains(after, "reload failed: ") {
		t.Error("the status line does not show the reload error")
	}
	if err := os.WriteFile(state, good, 0o644); err != nil {
		t.Fatal(err)
	}
	_, c = m.Update(watchBatch{})
	run(m, c)
	if m.reloadErr != nil || m.err != nil {
		t.Errorf("a good reload left reloadErr %v, err %v", m.reloadErr, m.err)
	}
}

func TestFirstLoadFailedThenGoodReplaces(t *testing.T) { // AC11
	root := copyFixture(t, "next-mixed")
	state := filepath.Join(root, "STATE.json")
	good, _ := os.ReadFile(state)
	if err := os.WriteFile(state, []byte("{ broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := open(t, root, 120, 40)
	if m.err == nil || m.good || !m.done {
		t.Fatalf("err %v, good %v, done %v", m.err, m.good, m.done)
	}
	if err := os.WriteFile(state, good, 0o644); err != nil {
		t.Fatal(err)
	}
	_, c := m.Update(watchBatch{})
	run(m, c)
	if m.err != nil || !m.good || m.reloadErr != nil {
		t.Fatalf("err %v, good %v, reloadErr %v", m.err, m.good, m.reloadErr)
	}
	if m.tabs[tabBuild].sel == "" || !strings.Contains(plain(m), "N-0001") {
		t.Error("the good view did not replace the error")
	}
}

func TestWatchEndedStillReads(t *testing.T) { // AC12 model half
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 120, 40)
	m.Update(watchEnded{})
	if !m.liveOff {
		t.Fatal("watchEnded did not set liveOff")
	}
	makeReady(t, root)
	_, c := m.Update(keyMsg("r"))
	run(m, c)
	if !inColumn(m, "ready") {
		t.Error("r did not read after watchEnded")
	}
	writeFile(t, root, bigDraft, strings.Replace(mustRead(t, root, bigDraft), "status: ready", "status: draft", 1))
	_, c = m.Update(reloadTick{})
	run(m, c)
	if !inColumn(m, "draft") {
		t.Error("the tick did not read after watchEnded")
	}
}

func mustRead(t *testing.T, root, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTriggersDuringReadStartOneMore(t *testing.T) { // AC13 model half
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	_, first := m.Update(watchBatch{})
	if first == nil || !m.viewBusy {
		t.Fatal("no read started")
	}
	for i := 0; i < 10; i++ {
		var c tea.Cmd
		if i%2 == 0 {
			_, c = m.Update(watchBatch{all: i%4 == 0})
		} else {
			_, c = m.Update(keyMsg("r"))
		}
		if c != nil {
			t.Fatalf("trigger %d started a read while one was in flight", i)
		}
	}
	msg := first()
	_, next := m.Update(msg)
	if next == nil {
		t.Fatal("no queued read after the first landed")
	}
	if m.viewAgain || !m.viewBusy {
		t.Errorf("viewAgain %v, viewBusy %v", m.viewAgain, m.viewBusy)
	}
	_, last := m.Update(next())
	if last != nil || m.viewBusy {
		t.Error("a third read started")
	}
}

func TestWatchBatchAllReadsAgain(t *testing.T) { // AC14 model half
	root := copyFixture(t, "next-mixed")
	m := New(root, testEnv())
	init := flatten(m.Init())
	if loadedCount(init) != 1 || !m.viewBusy {
		t.Fatal("Init did not start one read")
	}
	// A reloadAll during the first read is queued, not lost.
	if _, c := m.Update(watchBatch{all: true}); c != nil {
		t.Fatal("started a second read in parallel")
	}
	_, next := m.Update(init[indexOfLoaded(init)])
	if loadedCount(flatten(next)) != 1 {
		t.Fatal("the queued reloadAll did not read again")
	}
	m.viewBusy = false
	if _, c := m.Update(watchBatch{all: true}); loadedCount(flatten(c)) != 1 {
		t.Error("a reloadAll after the read did not read")
	}
}

func indexOfLoaded(msgs []tea.Msg) int {
	for i, m := range msgs {
		if _, ok := m.(loaded); ok {
			return i
		}
	}
	return -1
}

func TestTickAgesNudge(t *testing.T) { // AC6
	root := copyFixture(t, "next-mixed")
	editState(t, root, func(ch map[string]map[string]any) {
		ch["3-billing"]["updatedAt"] = "2026-01-19T12:05:00.000Z"
	})
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	e := testEnv()
	e.Now = func() time.Time { return now }
	m := New(root, e)
	var armed []time.Duration
	for _, msg := range flatten(m.Init()) {
		switch v := msg.(type) {
		case tickArmed:
			armed = append(armed, v.d)
		case loaded:
			m.Update(v)
		}
	}
	if len(armed) != 1 || armed[0] != 10*time.Minute {
		t.Fatalf("Init armed %v, want one 10m tick", armed)
	}
	if strings.HasSuffix(m.view.Next.Nudge.Long, "h") {
		t.Fatalf("nudge %q already has an age", m.view.Next.Nudge.Long)
	}
	now = now.Add(10 * time.Minute)
	_, c := m.Update(reloadTick{})
	armed = nil
	for _, msg := range run(m, c) {
		if v, ok := msg.(tickArmed); ok {
			armed = append(armed, v.d)
		}
	}
	if len(armed) != 1 || armed[0] != reloadEvery {
		t.Errorf("the tick armed %v, want another", armed)
	}
	if !strings.HasSuffix(m.view.Next.Nudge.Long, " \u00b7 24h") {
		t.Errorf("nudge %q", m.view.Next.Nudge.Long)
	}
}

func TestReloadKeyIgnoredInHelpAndTooSmall(t *testing.T) { // AC18
	m := open(t, copyFixture(t, "next-mixed"), 120, 40)
	press(m, "?")
	if _, c := m.Update(keyMsg("r")); c != nil || m.viewBusy {
		t.Error("r acted with help open")
	}
	press(m, "?")
	m.Update(tea.WindowSizeMsg{Width: 30, Height: 10})
	if _, c := m.Update(keyMsg("r")); c != nil || m.viewBusy {
		t.Error("r acted in the too-small window")
	}
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if _, c := m.Update(keyMsg("r")); c == nil || !m.viewBusy {
		t.Error("r did not read")
	}
}

func TestHelpListsReloadAfterEnter(t *testing.T) { // AC18
	var all []string
	for _, l := range helpLines() {
		all = append(all, text(l, 80))
	}
	at := func(s string) int {
		for i, l := range all {
			if strings.Contains(l, s) {
				return i
			}
		}
		return -1
	}
	if e, r := at("Enter"), at("re-read everything"); e < 0 || r != e+1 {
		t.Errorf("Enter at %d, r at %d", e, r)
	}
}

func TestReloadKeepsHelpAndDetail(t *testing.T) { // AC21
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 40, 20)
	press(m, "?")
	makeReady(t, root)
	_, c := m.Update(watchBatch{})
	run(m, c)
	if !m.help || !inColumn(m, "ready") {
		t.Fatalf("help %v, ready %v", m.help, inColumn(m, "ready"))
	}
	press(m, "?")
	openList(m, key(doneBuild))
	if len(m.stack) == 0 {
		t.Fatal("no level opened")
	}
	before := plain(m)
	_, c = m.Update(watchBatch{})
	run(m, c)
	if len(m.stack) != 1 || plain(m) != before {
		t.Error("a reload changed the open level")
	}
}

func TestReloadKeyInDetail(t *testing.T) { // R15: r works with a level open
	root := copyFixture(t, "next-mixed")
	m := open(t, root, 100, 30)
	openList(m, key(doneBuild))
	if len(m.stack) == 0 {
		t.Fatal("no level opened")
	}
	makeReady(t, root)
	_, c := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	if n := loadedCount(run(m, c)); n != 1 {
		t.Fatalf("view reads %d, want 1", n)
	}
	if !inColumn(m, "ready") {
		t.Error("the reload did not land")
	}
}
