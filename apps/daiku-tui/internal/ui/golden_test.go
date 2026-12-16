package ui

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/artifacts"
	"github.com/btdstudio/daiku/internal/core/views"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// open returns a model on the workspace at root, read and sized.
func open(t *testing.T, root string, w, h int) *Model {
	t.Helper()
	m := New(root, testEnv())
	var tm tea.Model = m
	for _, msg := range flatten(m.Init()) {
		if _, ok := msg.(loaded); ok {
			tm, _ = tm.Update(msg)
		}
	}
	tm, _ = tm.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return tm.(*Model)
}

func send(m *Model, msgs ...tea.Msg) {
	for _, msg := range msgs {
		m.Update(msg)
	}
}

// keyMsg builds the KeyPressMsg whose String() is k.
func keyMsg(k key) tea.KeyPressMsg {
	switch k {
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case "space":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "ctrl+c":
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	r := []rune(string(k))[0]
	return tea.KeyPressMsg{Code: r, Text: string(k)}
}

func press(m *Model, ks ...key) {
	for _, k := range ks {
		m.Update(keyMsg(k))
	}
}

func plain(m *Model) string { return shown.Plain(m.View().Content) }

func checkGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".txt")
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update)", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden; run with -update and review the diff\n--- got\n%s", name, got)
	}
}

func checkWidths(t *testing.T, name, s string, w, h int) {
	t.Helper()
	lines := strings.Split(s, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d lines, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if n := shown.Width(shown.Show(l)); n > w {
			t.Errorf("%s line %d: width %d > %d: %q", name, i, n, w, l)
		}
		if !utf8.ValidString(l) {
			t.Errorf("%s line %d: invalid UTF-8", name, i)
		}
	}
}

type size struct{ w, h int }

var sizes = []size{{40, 20}, {120, 40}}

type goldenCase struct {
	ws   string
	tabs []string
}

func goldenCases() []goldenCase {
	return []goldenCase{
		{"build-implement", []string{"build"}},
		{"build-ship", []string{"build"}},
		{"build-ticket-draft", []string{"build"}},
		{"build-two-in-repo", []string{"build"}},
		{"next-mixed", []string{"build", "plan"}},
		{"plan-intake-draft", []string{"plan"}},
		{"plan-spec-ready", []string{"plan"}},
		{"plan-architecture-approved", []string{"plan"}},
		{"plan-breakdown-approved", []string{"plan"}},
		{"plan-publish-in-progress", []string{"plan"}},
		{"plan-published", []string{"plan"}},
		{"plan-closed-change", []string{"plan"}},
		{"ideas", []string{"plan"}},
		{"adrs", []string{"plan"}},
	}
}

func TestGoldens(t *testing.T) {
	for _, c := range goldenCases() {
		for _, tab := range c.tabs {
			for _, sz := range sizes {
				name := fmt.Sprintf("%s-%s-%dx%d", c.ws, tab, sz.w, sz.h)
				t.Run(name, func(t *testing.T) {
					m := open(t, copyFixture(t, c.ws), sz.w, sz.h)
					if tab == "plan" {
						press(m, "tab")
					}
					got := plain(m)
					checkWidths(t, name, got, sz.w, sz.h)
					checkGolden(t, name, got)
				})
			}
		}
	}
}

// boardCases are the workspaces whose boards have goldens.
func boardCases() []goldenCase {
	var out []goldenCase
	for _, c := range goldenCases() {
		if strings.HasPrefix(c.ws, "plan-") {
			out = append(out, c)
		}
	}
	return append([]goldenCase{
		{"next-mixed", []string{"build", "plan"}},
		{"build-implement", []string{"build"}},
		{"build-two-in-repo", []string{"build"}},
		{"build-ticket-draft", []string{"build"}},
		{"build-ship", []string{"build"}},
	}, out...)
}

func TestBoardGoldens(t *testing.T) {
	for _, c := range boardCases() {
		for _, tab := range c.tabs {
			for _, sz := range sizes {
				name := fmt.Sprintf("%s-%s-board-%dx%d", c.ws, tab, sz.w, sz.h)
				t.Run(name, func(t *testing.T) {
					m := open(t, copyFixture(t, c.ws), sz.w, sz.h)
					if tab == "plan" {
						press(m, "tab")
					}
					press(m, "v")
					got := plain(m)
					checkWidths(t, name, got, sz.w, sz.h)
					checkGolden(t, name, got)
				})
			}
		}
	}
}

// TestBoardGoldenFocusAndWindow covers a focused column at 40 wide (AC16) and
// the Plan window sliding past the fifth column (AC15).
func TestBoardGoldenFocusAndWindow(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "v", "l")
	got := plain(m)
	checkWidths(t, "focus", got, 40, 20)
	checkGolden(t, "next-mixed-build-board-focus-40x20", got)

	m = open(t, copyFixture(t, "next-mixed"), 120, 40)
	press(m, "tab", "v", "h", "h", "h", "h", "h", "h", "h", "l", "l", "l", "l", "l", "l")
	got = plain(m)
	checkWidths(t, "window", got, 120, 40)
	if !strings.Contains(got, "< ") || !strings.Contains(got, "/8") {
		t.Errorf("no nav line after sliding:\n%s", got)
	}
	checkGolden(t, "next-mixed-plan-board-window-120x40", got)
}

func TestGoldenHelp(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 40, 20)
	press(m, "?")
	got := plain(m)
	checkWidths(t, "help", got, 40, 20)
	checkGolden(t, "next-mixed-help-40x20", got)

	press(m, "G")
	got = plain(m)
	checkWidths(t, "help end", got, 40, 20)
	checkGolden(t, "next-mixed-help-end-40x20", got)

	m = open(t, copyFixture(t, "next-mixed"), 80, 24)
	press(m, "?")
	got = plain(m)
	checkWidths(t, "help 80", got, 80, 24)
	checkGolden(t, "next-mixed-help-80x24", got)
}

func TestGoldenTooSmall(t *testing.T) {
	m := open(t, copyFixture(t, "next-mixed"), 30, 10)
	got := plain(m)
	checkWidths(t, "small", got, 30, 10)
	checkGolden(t, "next-mixed-build-30x10", got)
}

func TestGoldenHostile(t *testing.T) {
	m := open(t, hostileWorkspace(t), 120, 40)
	for _, tab := range []string{"build", "plan"} {
		if tab == "plan" {
			press(m, "tab")
		}
		name := "hostile-" + tab + "-120x40"
		got := plain(m)
		checkWidths(t, name, got, 120, 40)
		checkGolden(t, name, got)
	}
}

func TestGoldenHostileBoard(t *testing.T) {
	m := open(t, hostileBoardWorkspace(t), 120, 40)
	for _, tab := range []string{"build", "plan"} {
		if tab == "plan" {
			press(m, "tab")
		}
		press(m, "v", "h", "h", "h", "h", "h", "h", "h", "h")
		name := "hostile-" + tab + "-board-120x40"
		got := plain(m)
		checkWidths(t, name, got, 120, 40)
		checkGolden(t, name, got)
		press(m, "v")
	}
}

// TestBuildRowsFollowView checks the Build rows' order against ListOrder and
// Columns, field by field (AC4).
func TestBuildRowsFollowView(t *testing.T) {
	for _, ws := range []string{"next-mixed", "build-two-in-repo", "build-implement"} {
		m := open(t, copyFixture(t, ws), 120, 40)
		var want []key
		for _, g := range m.view.Build.ListOrder {
			for _, r := range columnRows(m.view.Build.Columns, group(g)) {
				want = append(want, key(r.Ticket))
			}
		}
		var got []key
		var headers int
		for _, l := range m.tabs[tabBuild].lines {
			switch {
			case l.kind == kindRow:
				got = append(got, l.key)
			case l.kind == kindHeader:
				headers++
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %d rows, want %d", ws, len(got), len(want))
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s row %d: %q, want %q", ws, i, got[i], want[i])
			}
		}
		if headers != len(m.view.Build.ListOrder) {
			t.Errorf("%s: %d headers, want %d (count 0 groups keep theirs)", ws, headers, len(m.view.Build.ListOrder))
		}
	}
}

var detailSizes = []size{{40, 20}, {80, 24}, {100, 30}}

// detailCase opens one detail frame: a workspace, a tab and what Enter opens.
type detailCase struct {
	ws, tab, what string
	open          func(t *testing.T, root string, m *Model)
}

func detailCases() []detailCase {
	planStrip := func(t *testing.T, root string, m *Model) { openList(m, "1-auth-flow") }
	return []detailCase{
		{"next-mixed", "plan", "strip", planStrip},
		{"next-mixed", "build", "strip", func(t *testing.T, root string, m *Model) { openList(m, doneBuild) }},
		{"ideas", "plan", "file", func(t *testing.T, root string, m *Model) { openList(m, keyWith(t, m, tabPlan, "idea:")) }},
		{"adrs", "plan", "file", func(t *testing.T, root string, m *Model) { openList(m, keyWith(t, m, tabPlan, "adr:")) }},
		{"next-mixed", "build", "nopreview", func(t *testing.T, root string, m *Model) {
			writeFile(t, root, draftFile, strings.Repeat("a", 2<<20))
			openList(m, draftFile)
		}},
		{"next-mixed", "build", "error", func(t *testing.T, root string, m *Model) {
			m.tabs[tabBuild].targets[draftFile] = target{path: "../outside.md"}
			openList(m, draftFile)
		}},
	}
}

// TestDetailGoldens: <ws>-<tab>-detail-<what>-<WxH> (R36 to R39).
func TestDetailGoldens(t *testing.T) {
	for _, c := range detailCases() {
		for _, sz := range detailSizes {
			name := fmt.Sprintf("%s-%s-detail-%s-%dx%d", c.ws, c.tab, c.what, sz.w, sz.h)
			t.Run(name, func(t *testing.T) {
				root := copyFixture(t, c.ws)
				m := open(t, root, sz.w, sz.h)
				if c.tab == "plan" {
					press(m, "tab")
				}
				c.open(t, root, m)
				if len(m.stack) == 0 || m.top().kind == lvReading {
					t.Fatal("nothing opened")
				}
				got := plain(m)
				checkWidths(t, name, got, sz.w, sz.h)
				checkGolden(t, name, got)
			})
		}
	}
}

// TestGoldenHostileDetail: the hostile plan's strip and file at 80x24 (AC14).
func TestGoldenHostileDetail(t *testing.T) {
	m := open(t, hostileDetailWorkspace(t), 80, 24)
	press(m, "tab")
	openList(m, hostilePlan)
	got := plain(m)
	checkWidths(t, "strip", got, 80, 24)
	checkGolden(t, "hostile-plan-detail-strip-80x24", got)
	feed(m, enter(m))
	got = plain(m)
	checkWidths(t, "file", got, 80, 24)
	checkGolden(t, "hostile-plan-detail-file-80x24", got)
}

// TestStripMatchesArtifacts is AC1's reference: a strip's header phase, gate
// and current mark, and its file rows in order, come from artifacts.List.
func TestStripMatchesArtifacts(t *testing.T) {
	checked := 0
	for _, ws := range []string{"next-mixed", "build-implement", "build-ship", "build-two-in-repo", "plan-spec-ready", "plan-published", "plan-closed-change"} {
		root := copyFixture(t, ws)
		m := open(t, root, 120, 40)
		for tab := range m.tabs {
			for k, tg := range m.tabs[tab].targets {
				if !tg.strip {
					continue
				}
				list, _, err := artifacts.List(root, testEnv(), string(tg.change))
				if err != nil {
					continue
				}
				var want []key
				for _, s := range list.Strip {
					if tg.ticket != "" && s.Phase == "ticket" && !contains(list, string(tg.ticket)) {
						want = append(want, tg.ticket)
					}
					for _, f := range s.Files {
						want = append(want, key(f))
					}
				}
				for _, f := range list.Other {
					want = append(want, key(f))
				}
				m.tab = tabID(tab)
				m.stack = nil
				m.tabs[tab].sel = k
				feed(m, enter(m))
				l := m.top()
				if l == nil || l.kind != lvStrip {
					t.Fatalf("%s %s: no strip", ws, k)
				}
				var got []key
				var heads []string
				for _, ln := range l.strip.lines {
					if ln.selectable {
						got = append(got, ln.key)
					}
					if ln.kind == kindHeader {
						heads = append(heads, text(ln.head, 300))
					}
				}
				if fmt.Sprint(got) != fmt.Sprint(want) {
					t.Errorf("%s %s: rows %v, want %v", ws, k, got, want)
				}
				checked++
				for i, s := range list.Strip {
					if i >= len(heads) {
						t.Errorf("%s %s: %d headers for %d phases", ws, k, len(heads), len(list.Strip))
						break
					}
					gate := s.Gate
					if s.Skipped {
						gate = "skipped"
					}
					if h := heads[i]; !strings.Contains(h, s.Phase) || !strings.HasSuffix(h, gate) || strings.Contains(h, "(current)") != s.Current {
						t.Errorf("%s %s: header %q, want %s %s current=%v", ws, k, h, s.Phase, gate, s.Current)
					}
				}
			}
		}
	}
	if checked < 6 {
		t.Errorf("only %d strips checked", checked)
	}
}

func contains(list views.ArtifactList, f string) bool {
	for _, s := range list.Strip {
		for _, x := range s.Files {
			if x == f {
				return true
			}
		}
	}
	for _, x := range list.Other {
		if x == f {
			return true
		}
	}
	return false
}

// warnWorkspace is next-mixed plus an idea and a ticket with no frontmatter, so the view
// carries two content-based warnings.
func warnWorkspace(t *testing.T) string {
	t.Helper()
	root := copyFixture(t, "next-mixed")
	writeFile(t, root, "ideas/2-bad/summary.md", "no frontmatter\n")
	writeFile(t, root, "build/tickets/N-0900.md", "no frontmatter\n")
	return root
}

// TestLiveGoldens: the warnings block and count, live updates off, a reload
// error (hostile text, escaped) and the removed-file and vanished-strip notes
// (AC17 to AC20 of the live-updates build).
func TestLiveGoldens(t *testing.T) {
	for _, sz := range detailSizes {
		suffix := fmt.Sprintf("%dx%d", sz.w, sz.h)
		t.Run("warnings-"+suffix, func(t *testing.T) {
			m := open(t, warnWorkspace(t), sz.w, sz.h)
			if len(m.warns) != 2 {
				t.Fatalf("warns %d, want 2", len(m.warns))
			}
			got := plain(m)
			checkWidths(t, "warnings", got, sz.w, sz.h)
			checkGolden(t, "next-mixed-warnings-build-"+suffix, got)
		})
		t.Run("live-off-"+suffix, func(t *testing.T) {
			if sz.w < 80 {
				t.Skip("no room for the alert at 40 wide")
			}
			m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
			m.Update(watchEnded{})
			got := plain(m)
			checkWidths(t, "live off", got, sz.w, sz.h)
			checkGolden(t, "next-mixed-live-off-build-"+suffix, got)
		})
		t.Run("reload-error-"+suffix, func(t *testing.T) {
			m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
			m.Update(loaded{err: errors.New("read STATE.json: bad \x1b[31m byte \xff rlo \u202e nl\nend")})
			if m.reloadErr == nil {
				t.Fatal("no reload error")
			}
			got := plain(m)
			checkWidths(t, "reload error", got, sz.w, sz.h)
			checkGolden(t, "next-mixed-reload-error-build-"+suffix, got)
		})
		t.Run("removed-"+suffix, func(t *testing.T) {
			root := copyFixture(t, "next-mixed")
			m := open(t, root, sz.w, sz.h)
			press(m, "tab")
			openList(m, "1-auth-flow")
			press(m, "j")
			feed(m, enter(m))
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(string(m.top().path)))); err != nil {
				t.Fatal(err)
			}
			batch(m)
			if m.top().kind != lvNote {
				t.Fatalf("kind %v", m.top().kind)
			}
			got := plain(m)
			checkWidths(t, "removed", got, sz.w, sz.h)
			checkGolden(t, "next-mixed-plan-detail-removed-"+suffix, got)
		})
		t.Run("vanished-"+suffix, func(t *testing.T) {
			root := closedWorkspace(t)
			m := open(t, root, sz.w, sz.h)
			m.stack = nil
			m.seq++
			m.stack = append(m.stack, level{kind: lvReading, tok: m.seq, title: shown.Lit("S-0002"), ticket: doneBuild, change: "S-0002"})
			feed(m, m.readStrip("S-0002", m.seq))
			if m.top() == nil || m.top().kind != lvStrip {
				t.Fatal("no strip")
			}
			editState(t, root, func(ch map[string]map[string]any) { delete(ch, "S-0002") })
			batch(m)
			if m.top().kind != lvNote || !m.top().errFirst {
				t.Fatalf("kind %v", m.top().kind)
			}
			got := plain(m)
			checkWidths(t, "vanished", got, sz.w, sz.h)
			checkGolden(t, "closed-build-detail-vanished-"+suffix, got)
		})
	}
}

// TestBoardGoldenFiltered covers the Build board with a plan filter (the status
// segment shown) and one that leaves every column empty, at 40x20 and 80x24.
func TestBoardGoldenFiltered(t *testing.T) {
	for _, c := range []struct {
		name string
		keys []key
	}{
		{"plan", []key{"p"}},
		{"plan-repo", []key{"p", "f"}},
		{"empty", []key{"p", "p", "f", "f"}},
	} {
		for _, sz := range []struct{ w, h int }{{40, 20}, {80, 24}} {
			name := fmt.Sprintf("next-mixed-build-board-filter-%s-%dx%d", c.name, sz.w, sz.h)
			t.Run(name, func(t *testing.T) {
				m := open(t, copyFixture(t, "next-mixed"), sz.w, sz.h)
				press(m, "v")
				press(m, c.keys...)
				got := plain(m)
				checkWidths(t, name, got, sz.w, sz.h)
				checkGolden(t, name, got)
			})
		}
	}
}
