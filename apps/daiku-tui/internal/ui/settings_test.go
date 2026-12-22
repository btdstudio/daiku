package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/env"
)

func writeTUISettings(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func openWithDirs(t *testing.T, root string, dirs env.Dirs, w, h int) *Model {
	t.Helper()
	e := testEnv()
	e.Dirs = dirs
	m := New(root, e)
	send(m, tea.WindowSizeMsg{Width: w, Height: h})
	send(m, m.readView()())
	return m
}

func TestSettingsLayeredAndFallback(t *testing.T) {
	// AC1: missing tui.json defaults to layoutLeft with no warning.
	root := copyFixture(t, "next-mixed")
	cfg := t.TempDir()
	m := openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutLeft || shown.Width(m.note) != 0 {
		t.Fatalf("default: layout=%v note=%q", m.layout, plainNote(m))
	}

	// Global tui.json sets layout: right.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"layout":"right"}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutRight || shown.Width(m.note) != 0 {
		t.Fatalf("global right: layout=%v note=%q", m.layout, plainNote(m))
	}

	// AC4: project .daiku/tui.json overrides global tui.json.
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{"layout":"top"}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutTop || shown.Width(m.note) != 0 {
		t.Fatalf("project override top: layout=%v note=%q", m.layout, plainNote(m))
	}

	// AC6: an unknown layout is skipped with a status warning, keeping the
	// global value.
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{"layout":"diagonal"}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutRight || !strings.Contains(plainNote(m), "unknown layout") {
		t.Fatalf("unknown layout: layout=%v note=%q", m.layout, plainNote(m))
	}
	if !strings.Contains(plain(m), "unknown layout") {
		t.Errorf("status bar missing warning:\n%s", plain(m))
	}

	// AC6: invalid JSON is skipped with a status warning, keeping the global
	// value.
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutRight || !strings.Contains(plainNote(m), "invalid JSON") {
		t.Fatalf("invalid JSON: layout=%v note=%q", m.layout, plainNote(m))
	}
}

func TestSettingsBadValueKeepsReading(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	cfg := t.TempDir()

	// A broken global file does not stop the workspace file.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{`)
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{"layout":"top"}`)
	m := openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutTop || !strings.Contains(plainNote(m), "invalid JSON") {
		t.Fatalf("bad global JSON: layout=%v note=%q", m.layout, plainNote(m))
	}

	// A bad global editor does not stop the workspace layout.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"editor":123}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutTop || m.editor != "" || !strings.Contains(plainNote(m), "editor must be a string") {
		t.Fatalf("bad global editor: layout=%v editor=%q note=%q", m.layout, m.editor, plainNote(m))
	}

	// A bad layout does not drop the editor in the same file.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"layout":"diagonal","editor":"zed --wait"}`)
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.layout != layoutLeft || m.editor != envValue("zed --wait") || !strings.Contains(plainNote(m), "unknown layout") {
		t.Fatalf("bad layout: layout=%v editor=%q note=%q", m.layout, m.editor, plainNote(m))
	}
}

func TestSettingsEditor(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	cfg := t.TempDir()

	// AC2: global editor is loaded.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"editor":"zed --wait"}`)
	m := openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.editor != envValue("zed --wait") || shown.Width(m.note) != 0 {
		t.Fatalf("global editor: editor=%q note=%q", m.editor, plainNote(m))
	}

	// A workspace editor is ignored with a warning: the workspace may be
	// someone else's repo. The global editor stays.
	writeTUISettings(t, filepath.Join(root, ".daiku", "tui.json"), `{"editor":"code --wait"}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.editor != envValue("zed --wait") || !strings.Contains(plainNote(m), "read only from the global") {
		t.Fatalf("workspace editor: editor=%q note=%q", m.editor, plainNote(m))
	}
	if err := os.Remove(filepath.Join(root, ".daiku", "tui.json")); err != nil {
		t.Fatal(err)
	}

	// AC4: invalid editor type warns and leaves editor unset.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"editor":123}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.editor != "" || !strings.Contains(plainNote(m), "editor must be a string") {
		t.Fatalf("invalid editor type: editor=%q note=%q", m.editor, plainNote(m))
	}

	// AC4: unreadable quoting warns and leaves editor unset.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"editor":"\"zed"}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.editor != "" || !strings.Contains(plainNote(m), "editor must be a command string") {
		t.Fatalf("bad editor quoting: editor=%q note=%q", m.editor, plainNote(m))
	}

	// AC4: empty editor warns and leaves editor unset.
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"editor":"   "}`)
	m = openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
	if m.editor != "" || !strings.Contains(plainNote(m), "editor must be a command string") {
		t.Fatalf("empty editor: editor=%q note=%q", m.editor, plainNote(m))
	}
}

func plainNote(m *Model) string {
	return strings.TrimSpace(text(m.note, 200))
}

func TestLayoutRightTopCycleAndZoom(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	cfg := t.TempDir()
	writeTUISettings(t, filepath.Join(cfg, "daiku", "tui.json"), `{"layout":"right"}`)
	m := openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)

	// AC2: right layout places viewer on left (rw) and list/board on right (lw).
	lw, rw, _ := m.panes(m.w)
	rows := bodyRows(m)
	at := strings.Index(rows[0], paneSep)
	if at < 0 {
		t.Fatalf("right layout missing separator: %q", rows[0])
	}
	leftPart, rightPart := rows[0][:at], rows[0][at+len(paneSep):]
	if w := shown.Width(shown.Show(leftPart)); w != rw {
		t.Errorf("right layout left width=%d, want rw=%d", w, rw)
	}
	if w := shown.Width(shown.Show(rightPart)); w > lw {
		t.Errorf("right layout right width=%d > lw=%d", w, lw)
	}
	if !strings.Contains(leftPart, strings.TrimSpace(placeholder)) {
		t.Errorf("right layout left pane missing viewer placeholder: %q", leftPart)
	}

	// AC5: L cycles right -> top -> left -> right.
	press(m, "L")
	if m.layout != layoutTop {
		t.Fatalf("after L: layout=%v, want layoutTop", m.layout)
	}

	// AC3: top layout stacks list/board on top, ─ rule, viewer underneath.
	topH, _ := m.splitV()
	rows = bodyRows(m)
	if len(rows) != m.bodyH() {
		t.Fatalf("top layout body rows=%d, want %d", len(rows), m.bodyH())
	}
	if !strings.Contains(rows[topH], "────") {
		t.Errorf("top layout missing horizontal divider at row %d: %q", topH, rows[topH])
	}
	if !strings.Contains(rows[topH+1], strings.TrimSpace(placeholder)) {
		t.Errorf("top layout viewer placeholder missing below divider: %q", rows[topH+1])
	}

	// Zoom works in top layout, and L works in detail too.
	press(m, "z")
	if !m.zoom || m.listH() != m.bodyH() {
		t.Fatalf("zoom in top layout: zoom=%v listH=%d bodyH=%d", m.zoom, m.listH(), m.bodyH())
	}
	press(m, "z", "enter")
	if len(m.stack) == 0 {
		t.Fatal("failed to open detail")
	}
	press(m, "L")
	if m.layout != layoutLeft {
		t.Fatalf("after L in detail: layout=%v, want layoutLeft", m.layout)
	}
	press(m, "L")
	if m.layout != layoutRight {
		t.Fatalf("after second L in detail: layout=%v, want layoutRight", m.layout)
	}
}

func TestSettingsMaxWidth(t *testing.T) {
	root := copyFixture(t, "next-mixed")
	cfg := t.TempDir()
	global := filepath.Join(cfg, "daiku", "tui.json")
	local := filepath.Join(root, ".daiku", "tui.json")
	for _, c := range []struct {
		global, local string
		want          int
		warns         bool
	}{
		{`{}`, `{}`, defaultMaxWidth, false},
		{`{"maxWidth":72}`, `{}`, 72, false},
		{`{"maxWidth":72}`, `{"maxWidth":0}`, 0, false},
		{`{"maxWidth":72}`, `{"maxWidth":null}`, 72, false},
		{`{"maxWidth":72}`, `{"maxWidth":19}`, 72, true},
		{`{"maxWidth":-1}`, `{}`, defaultMaxWidth, true},
		{`{"maxWidth":80.5}`, `{}`, defaultMaxWidth, true},
		{`{"maxWidth":"80"}`, `{"maxWidth":20}`, 20, true},
	} {
		writeTUISettings(t, global, c.global)
		writeTUISettings(t, local, c.local)
		m := openWithDirs(t, root, env.Dirs{Config: cfg}, 120, 40)
		if m.maxWidth != c.want || strings.Contains(plainNote(m), "maxWidth") != c.warns {
			t.Errorf("%s then %s: maxWidth %d, note %q", c.global, c.local, m.maxWidth, plainNote(m))
		}
	}
}
