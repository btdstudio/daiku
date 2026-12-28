package viewstate

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// workspace makes <parent>/<name>/.daiku/settings.json and returns the root.
func workspace(t *testing.T, parent, name string) string {
	t.Helper()
	root := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(root, ".daiku"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".daiku", "settings.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// names lists a dir's entries, sorted.
func names(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range es {
		out = append(out, e.Name())
	}
	slices.Sort(out)
	return out
}

func writeFile(t *testing.T, cfg string, b []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(cfg, file), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeView(t *testing.T, cfg string, v ViewState) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, cfg, b)
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestMissingFileGivesDefaultsAndWritesNothing(t *testing.T) {
	cfg := t.TempDir()
	equal(t, Load(cfg).Current(), Default())
	equal(t, names(t, cfg), []string{})
}

func TestCorruptFileGivesDefaultsAndIsUntouched(t *testing.T) {
	cfg := t.TempDir()
	bytes0 := []byte("{ not json \xff\xfe")
	writeFile(t, cfg, bytes0)
	equal(t, Load(cfg).Current(), Default())
	got, err := os.ReadFile(filepath.Join(cfg, file))
	if err != nil || !bytes.Equal(got, bytes0) {
		t.Fatalf("file = %q, %v", got, err)
	}
}

func TestRoundTripKeepsEverything(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a, b := workspace(t, ws, "a"), workspace(t, ws, "b")
	store := Load(cfg)
	// Save keeps only allowed or trusted roots, so allow them first.
	store.Allow(a)
	store.Allow(b)
	store.SetWindow(Size{Width: 1100, Height: 700})
	v := Default()
	v.Open, v.Recents, v.Selected = []string{a, b}, []string{b, a}, &b
	v.Tab, v.Focus, v.Pane = TabPlan, FocusBoard, PaneList
	v.CollapsedGroups = []string{"draft", "ADRs"}
	store.Save(v)
	want := store.Current()
	equal(t, want.CollapsedGroups, v.CollapsedGroups)
	equal(t, want.Window, &Size{Width: 1100, Height: 700})
	equal(t, Load(cfg).Current(), want)
	equal(t, names(t, cfg), []string{file})
}

func TestTerminalValuesRoundTripWithSchemaOne(t *testing.T) {
	cfg := t.TempDir()
	store := Load(cfg)
	v := Default()
	v.Focus, v.Pane = FocusTerminal, PaneTerminal
	store.Save(v)
	want := store.Current()
	if want.Focus != FocusTerminal || want.Pane != PaneTerminal || want.Schema != 1 {
		t.Fatalf("got %+v", want)
	}
	b, err := os.ReadFile(filepath.Join(cfg, file))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"focus": "terminal"`) && !strings.Contains(s, `"focus":"terminal"`) {
		t.Fatalf("file = %s", s)
	}
	equal(t, Load(cfg).Current(), want)
}

func TestUnknownValuesCostOnlyTheirField(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	b, _ := json.Marshal(map[string]any{
		"schema": 1, "open": []string{a}, "recents": []string{a}, "selected": a,
		"tab": "plan", "focus": "sideways", "pane": 7, "collapsedGroups": []any{"draft", 1},
	})
	writeFile(t, cfg, b)
	got := Load(cfg).Current()
	equal(t, got.Focus, FocusSplit)
	equal(t, got.Pane, PaneViewer)
	equal(t, got.Tab, TabPlan)
	equal(t, got.Open, []string{a})
	equal(t, got.Recents, []string{a})
	equal(t, got.Selected, &a)
	equal(t, got.CollapsedGroups, []string{})
}

func TestAFileWithoutTheTerminalValuesLoadsAsBefore(t *testing.T) {
	cfg := t.TempDir()
	writeFile(t, cfg, []byte(`{"schema":1,"open":[],"recents":[],"selected":null,"tab":"build","focus":"board","pane":"list","window":null}`))
	got := Load(cfg).Current()
	if got.Focus != FocusBoard || got.Pane != PaneList {
		t.Fatalf("got %q %q", got.Focus, got.Pane)
	}
}

func TestSavedSplitAndViewerFocusStillLoad(t *testing.T) {
	cfg := t.TempDir()
	for saved, want := range map[string]Focus{"split": FocusSplit, "viewer": FocusViewer} {
		writeFile(t, cfg, []byte(fmt.Sprintf(`{"schema":1,"open":[],"recents":[],"selected":null,"tab":"build","focus":%q,"pane":"viewer","window":null}`, saved)))
		got := Load(cfg).Current()
		if got.Focus != want || !got.Panes.Board.Collapsed {
			t.Fatalf("%s: got %q board %+v", saved, got.Focus, got.Panes.Board)
		}
	}
}

func TestSaveKeepsTheStoredWindow(t *testing.T) {
	cfg := t.TempDir()
	store := Load(cfg)
	store.SetWindow(Size{Width: 900, Height: 600})
	v := Default()
	v.Window = &Size{Width: 1, Height: 2}
	store.Save(v)
	want := &Size{Width: 900, Height: 600}
	equal(t, store.Current().Window, want)
	equal(t, Load(cfg).Current().Window, want)
}

func TestSaveWritesNothingUnderAWorkspace(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	before, beforeDaiku := names(t, a), names(t, filepath.Join(a, ".daiku"))
	store := Load(cfg)
	store.Allow(a) // save filters to allowed or trusted roots
	v := Default()
	v.Open, v.Recents, v.Selected = []string{a}, []string{a}, &a
	store.Save(v)
	store.Flush()
	equal(t, names(t, a), before)
	equal(t, names(t, filepath.Join(a, ".daiku")), beforeDaiku)
	equal(t, names(t, ws), []string{"a"})
}

func TestAllowsOnlyOpenOrOpenedRoots(t *testing.T) {
	dir := t.TempDir()
	ws := workspace(t, dir, "ws")
	store := Load(filepath.Join(dir, "cfg"))
	if store.Allows(ws) || store.Allows("/") {
		t.Fatal("allowed before Allow")
	}
	store.Allow(ws)
	if !store.Allows(ws) || store.Allows("/") {
		t.Fatal("Allow didn't allow exactly ws")
	}
	store.LoadReply()
	other := workspace(t, dir, "other")
	v := store.Current()
	v.Open = []string{other}
	store.Save(v)
	// The page can't add trust by saving.
	if store.Allows(other) || slices.Contains(store.Current().Open, other) {
		t.Fatal("save added trust")
	}
}

func TestOpenCapTruncatesToThirtyTwo(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	v := Default()
	for i := 0; i < 40; i++ {
		v.Open = append(v.Open, workspace(t, ws, fmt.Sprintf("ws%d", i)))
	}
	writeView(t, cfg, v)
	got := Load(cfg).Current().Open
	equal(t, got, v.Open[:32])
	if n := len(Load(cfg).LoadReply().State.Open); n != 32 {
		t.Fatalf("open after a reply = %d", n)
	}
}

// Added for AC17: 40 open and 15 recent keep 32 and 10, in order, deduped.
func TestRecentsCapAndDedupe(t *testing.T) {
	cfg := t.TempDir()
	v := Default()
	for i := 0; i < 40; i++ {
		v.Open = append(v.Open, fmt.Sprintf("/o/%d", i%35))
	}
	for i := 0; i < 15; i++ {
		v.Recents = append(v.Recents, fmt.Sprintf("/r/%d", i))
	}
	writeView(t, cfg, v)
	got := Load(cfg).Current()
	if len(got.Open) != 32 || got.Open[0] != "/o/0" || got.Open[31] != "/o/31" {
		t.Fatalf("open = %v", got.Open)
	}
	equal(t, got.Recents, v.Recents[:10])
	equal(t, got.Selected, ptr("/o/0"))
}

func TestLoadDoesNotProbeFilesystem(t *testing.T) {
	cfg := t.TempDir()
	v := Default()
	v.Open = []string{"/non/existent/path/ws"}
	writeView(t, cfg, v)
	store := Load(cfg)
	equal(t, store.Current().Open, []string{"/non/existent/path/ws"})
	if got := store.LoadReply().State.Open; len(got) != 0 {
		t.Fatalf("open after a reply = %v", got)
	}
}

func TestIsolatedStoreNeverReadsOrWritesFile(t *testing.T) {
	store := Isolated()
	equal(t, store.Current(), Default())
	store.SetWindow(Size{Width: 1000, Height: 600})
	store.Allow("/some/root") // save filters to allowed or trusted roots
	v := Default()
	v.Open = []string{"/some/root"}
	store.Save(v)
	store.Flush()
	equal(t, store.Current().Open, []string{"/some/root"})
}

func TestMissingPanesLoadAsDefaults(t *testing.T) {
	cfg := t.TempDir()
	writeFile(t, cfg, []byte(`{"schema":1,"tab":"plan"}`))
	got := Load(cfg).Current()
	equal(t, got.Panes, DefaultPanes())
	if got.Tab != TabPlan || got.Schema != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestPanesRoundTripThroughSaveAndLoad(t *testing.T) {
	cfg := t.TempDir()
	store := Load(cfg)
	panes := Panes{
		Terminal: WidthPane{Width: ptr(620)},
		List:     WidthPane{Width: ptr(300), Collapsed: true},
		Viewer:   Collapsed{},
		Board:    WidthPane{Width: ptr(700)},
	}
	v := Default()
	v.Panes = panes
	store.Save(v)
	equal(t, store.Current().Panes, panes)
	again := Load(cfg).Current()
	equal(t, again.Panes, panes)
	equal(t, again.Schema, 1)
	b, _ := os.ReadFile(filepath.Join(cfg, file))
	if !strings.Contains(string(b), `"panes"`) {
		t.Fatalf("file = %s", b)
	}
}

func TestSaveValidatesPanesLikeLoad(t *testing.T) {
	store := Load(t.TempDir())
	var v ViewState
	err := json.Unmarshal([]byte(`{"panes":{"terminal":{"width":10},"list":{"width":280,"collapsed":true}}}`), &v)
	if err != nil {
		t.Fatal(err)
	}
	store.Save(v)
	p := store.Current().Panes
	if p.Terminal.Width != nil || p.List.Width == nil || *p.List.Width != 280 || !p.List.Collapsed {
		t.Fatalf("panes = %+v", p)
	}
}

// fixture is a file as serde_json::to_vec_pretty wrote it, floats and all.
const fixture = `{
  "schema": 1,
  "open": [
    "/a"
  ],
  "recents": [],
  "selected": "/a",
  "tab": "plan",
  "focus": "board",
  "pane": "list",
  "window": {
    "width": 1100.0,
    "height": 700.0
  },
  "panes": {
    "terminal": {
      "width": 620,
      "collapsed": false
    },
    "list": {
      "width": null,
      "collapsed": true
    },
    "viewer": {
      "collapsed": false
    },
    "board": {
      "width": 700,
      "collapsed": false
    }
  }
}`

// Added for AC14 and AC18.
func TestAFileTheTauriAppSavedLoads(t *testing.T) {
	cfg := t.TempDir()
	writeFile(t, cfg, []byte(fixture))
	store := Load(cfg)
	equal(t, store.Current(), ViewState{
		Schema: 1, Open: []string{"/a"}, Recents: []string{}, Selected: ptr("/a"),
		Tab: TabPlan, Focus: FocusBoard, Pane: PaneList,
		Window: &Size{Width: 1100, Height: 700},
		Panes: Panes{
			Terminal: WidthPane{Width: ptr(620)},
			List:     WidthPane{Collapsed: true},
			Board:    WidthPane{Width: ptr(700)},
		},
		CollapsedGroups: []string{},
	})
	// Go writes the same bytes, except 1100 for 1100.0 and the new last field.
	store.Flush()
	got, err := os.ReadFile(filepath.Join(cfg, file))
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer("1100.0", "1100", "700.0", "700",
		"\n  }\n}", "\n  },\n  \"collapsedGroups\": []\n}").Replace(fixture)
	if string(got) != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

// Added: a stale temp file is replaced, and a failed write logs and keeps the old file.
func TestWritesAreAtomic(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, file+".tmp"), []byte("stale"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := Load(cfg)
	v := Default()
	v.Tab = TabPlan
	store.Save(v)
	equal(t, names(t, cfg), []string{file})
	if Load(cfg).Current().Tab != TabPlan {
		t.Fatal("saved tab lost")
	}

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("a read-only dir needs a non-root unix user")
	}
	var logged []string
	store.logf = func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	if err := os.Chmod(cfg, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cfg, 0o755) })
	v.Tab = TabBuild
	store.Save(v)
	if len(logged) != 1 || !strings.HasPrefix(logged[0], "daiku-desktop: couldn't write "+filepath.Join(cfg, file)+": ") {
		t.Fatalf("logged = %q", logged)
	}
	if Load(cfg).Current().Tab != TabPlan {
		t.Fatal("old file was not kept")
	}
}

func TestDirIsTheAppConfigDir(t *testing.T) {
	d, err := Dir()
	if err != nil {
		t.Skip(err)
	}
	base, _ := os.UserConfigDir()
	equal(t, d, filepath.Join(base, "com.btdstudio.daiku"))
}

// Added: held roots keep their slots through a save.
func TestMergeHeld(t *testing.T) {
	held := []string{"h"}
	equal(t, mergeHeld([]string{"h", "a"}, held, []string{"b", "a"}, 32), []string{"h", "b", "a"})
	equal(t, mergeHeld([]string{"h"}, held, []string{"h", "x", "y", "z"}, 3), []string{"h", "x", "y"})
	equal(t, mergeHeld([]string{"h1", "h2", "h3"}, []string{"h1", "h2", "h3"}, []string{"p"}, 2), []string{"h1", "h2"})
	equal(t, mergeHeld(nil, nil, nil, 5), []string{})
}
