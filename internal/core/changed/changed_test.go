package changed

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func tk(id string, change *string) *Changed {
	return &Changed{Kind: "ticket", ID: id, Change: change}
}
func pa(c string) *Changed { return &Changed{Kind: "planArtifact", Change: str(c)} }
func ba(r, c string) *Changed {
	return &Changed{Kind: "buildArtifact", Repo: r, Change: str(c)}
}
func idea(n int64) *Changed { return &Changed{Kind: "idea", Idea: n} }
func k(s string) *Changed   { c := kind(s); return &c }

type row struct {
	path string
	want *Changed
}

func cases() []row {
	state, repos, scaffold := k("state"), k("repos"), k("scaffold")
	v := []row{
		{"STATE.json", state}, {"LOG.md", state}, {".daiku/active", state},
		{"REPOS.json", repos}, {".daiku/paths.json", repos},
		{".daiku/settings.json", k("settings")},
		{".daiku/manifest.json", nil},
		{"plan/04_architecture/adr/0003-x.md", k("adr")},
		{"ideas/6-app-ui/summary.md", idea(6)},
		{"AGENTS.md", scaffold},
		{"plan/03_spec/personas/analyst.md", scaffold},
		{"build/01_design/templates/requirements.md", scaffold},
		{"ideas/context.md", scaffold},
		{"ideas/personas/facilitator.md", scaffold},
		{"CLAUDE.md", nil}, {"README.md", nil}, {"sync.md", nil},
		{"sync-examples/x.md", nil}, {"target/foo", nil}, {"src/main.rs", nil},
		{"plan/STATE.json", nil}, {"build/LOG.md", nil},
		{"plan/specs/4-daiku-app-phase-one/tickets/S-0014.md", tk("S-0014", str("4-daiku-app-phase-one"))},
		{"build/tickets/N-0012.md", tk("N-0012", nil)},
		{"plan/specs/4-x/tickets/notes.txt", pa("4-x")},
		{"plan/specs/4-x/tickets/sub/S-1.md", pa("4-x")},
		{"build/tickets/x.txt", nil},
		{"plan/00_intake/3.md", pa("3")},
		{"plan/02_explore/1-rust-conversion/notes.md", pa("1-rust-conversion")},
		{"plan/02_explore/context.md", scaffold},
		{"plan/04_architecture/adr", k("adr")},
		{"plan/03_spec/personas", scaffold},
		{"plan/04_architecture/4-x/notes.md", pa("4-x")},
		{"plan/00_intake/context.md", scaffold},
		{"plan/00_intake/abc.md", nil},
		{"plan/specs", nil},
		{"plan/02_explore/notes.md", nil},
		{"references/index.md", k("reference")},
		{"references/context.md", k("reference")},
		{"references/chats/x.md", k("reference")},
		{"build/daiku/changes/S-0014/requirements.md", ba("daiku", "S-0014")},
		{"build/daiku/changes/S-0014", ba("daiku", "S-0014")},
		{"build/daiku", nil},
		{"build/daiku/changes", nil},
		{"build/01_design/context.md", scaffold},
		{"ideas/7-x", idea(7)},
		{"ideas/7", nil},
		{"ideas/notes/summary.md", nil},
		{"ideas/99999999999999999999-x/a.md", nil},
		{"plan/specs/4-x", pa("4-x")},
		{"/plan/x.md", nil},
		{"./plan/x.md", nil},
		{"plan/../x.md", nil},
		{`..\plan\x.md`, nil},
		{`C:\plan\x.md`, nil},
		{"", nil},
		{`plan//specs\\4-x/a.md`, pa("4-x")},
	}
	for _, p := range []string{
		".git/HEAD", "plan/.git/x", ".DS_Store", "plan/.DS_Store", "._x",
		"plan/x.md.swp", "x.swo", "plan/x.md~", ".#x.md", "#x.md#", "4913",
		"plan/x.tmp", "references/.DS_Store", "references/x.swp",
	} {
		v = append(v, row{p, nil})
	}
	return v
}

func check(t *testing.T, p string, want *Changed) {
	t.Helper()
	got, ok := Classify(p)
	if want == nil {
		if ok {
			t.Errorf("%q: got %+v, want none", p, got)
		}
		return
	}
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(*want)
	if !ok || string(a) != string(b) {
		t.Errorf("%q: got %s (ok=%v), want %s", p, a, ok, b)
	}
}

func TestClassifyTable(t *testing.T) {
	for _, c := range cases() {
		check(t, c.path, c.want)
	}
}

func TestClassifyTableWithBackslashes(t *testing.T) {
	for _, c := range cases() {
		check(t, strings.ReplaceAll(c.path, "/", `\`), c.want)
	}
}

func TestClassifyNonUTF8(t *testing.T) {
	if _, ok := Classify("plan/\xff.md"); ok {
		t.Error("non-UTF-8 path classified")
	}
}

func TestWatchPaths(t *testing.T) {
	for _, root := range []string{t.TempDir(), "/nonexistent/daiku-ws"} {
		got := WatchPaths(root)
		if len(got) != 6 || got[0] != (WatchPath{Path: root}) {
			t.Fatalf("got %+v", got)
		}
		for i, n := range []string{".daiku", "plan", "build", "ideas", "references"} {
			if want := (WatchPath{Path: filepath.Join(root, n), Recursive: true}); got[i+1] != want {
				t.Errorf("got %+v, want %+v", got[i+1], want)
			}
		}
	}
}

func TestChangedJSON(t *testing.T) {
	for _, c := range []struct {
		c    Changed
		want string
	}{
		{kind("state"), `{"kind":"state"}`},
		{*tk("S-1", nil), `{"kind":"ticket","id":"S-1","change":null}`},
		{*tk("S-1", str("4-x")), `{"kind":"ticket","id":"S-1","change":"4-x"}`},
		{*pa("4-x"), `{"kind":"planArtifact","change":"4-x"}`},
		{*ba("daiku", "S-1"), `{"kind":"buildArtifact","repo":"daiku","change":"S-1"}`},
		{*idea(6), `{"kind":"idea","id":6}`},
		{kind("adr"), `{"kind":"adr"}`},
		{kind("repos"), `{"kind":"repos"}`},
		{kind("settings"), `{"kind":"settings"}`},
		{kind("reference"), `{"kind":"reference"}`},
		{kind("scaffold"), `{"kind":"scaffold"}`},
	} {
		b, err := json.Marshal(c.c)
		if err != nil || string(b) != c.want {
			t.Errorf("got %s, want %s", b, c.want)
		}
	}
}
