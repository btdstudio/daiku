package ui

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

var update = flag.Bool("update", false, "rewrite the golden files")

// open returns a model on the workspace at root, read and sized.
func open(t *testing.T, root string, w, h int) *Model {
	t.Helper()
	m := New(root, testEnv())
	var tm tea.Model = m
	msg := m.Init()()
	tm, _ = tm.Update(msg)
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
