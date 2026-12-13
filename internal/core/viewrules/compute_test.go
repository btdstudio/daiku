package viewrules

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/next"
)

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

const since = "2026-01-15T00:00:00.000Z"

// workspace has plan 1-p with an approved intake (so research is next to start),
// a ready ticket S-1 in it, an inbox draft N-0001, a build for S-2, an idea
// and an ADR.
func workspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", "{\"overview\": \"manual\", \"vcs\": \"none\"}\n")
	put(t, root, "STATE.json", `{"schema":1,"changes":{`+
		`"1-p":{"loop":"plan","phase":"intake","status":"approved","gates":{"intake":"approved"},"sources":[],"repos":["app"],"updatedAt":"`+since+`"},`+
		`"S-2":{"loop":"build","phase":"implement","status":"in-progress","gates":{},"sources":[],"repos":["app"],"updatedAt":"`+since+`"}`+
		`}}`)
	put(t, root, "REPOS.json", `{"schema": 1, "repos": {"app": {"remote": "https://example.com/app.git"}}}`+"\n")
	tk := func(id, typ, status, extra string) string {
		return "---\nschema: 1\nid: " + id + "\ntype: " + typ + "\ntitle: Ticket " + id + "\nrepo: app\nstatus: " + status + "\n" + extra + "---\nBody\n"
	}
	put(t, root, "plan/specs/1-p/tickets/S-1.md", tk("S-1", "story", "ready", ""))
	put(t, root, "plan/specs/1-p/tickets/S-2.md", tk("S-2", "story", "ready", ""))
	put(t, root, "build/tickets/N-0001.md", tk("N-0001", "task", "draft", ""))
	put(t, root, "ideas/1-first/summary.md", "---\ntitle: First\nstatus: open\nupdated: 2026-01-15\n---\nBody\n")
	put(t, root, "plan/04_architecture/adr/0001-one.md", "# 1. One\n\n- Status: accepted\n")
	return root
}

func clock(at string) env.Env {
	n, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		panic(err)
	}
	return env.Env{Now: func() time.Time { return n }}
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestComputePlacesAndNudges(t *testing.T) {
	root := workspace(t)
	v, warns, err := Compute(root, clock("2026-01-15T12:00:00Z"))
	if err != nil || len(warns) != 0 {
		t.Fatalf("%v %v", warns, err)
	}
	if got := ids(v.Build.Columns.Ready); !eq(got, []string{"S-1"}) {
		t.Errorf("ready %v", got)
	}
	if got := ids(v.Build.Columns.InBuild); !eq(got, []string{"S-2"}) {
		t.Errorf("inBuild %v", got)
	}
	if got := ids(v.Build.Columns.Draft); !eq(got, []string{"N-0001"}) {
		t.Errorf("draft %v", got)
	}
	// The first build item in next's order is the marked ticket.
	items, _, _ := next.Next(root, env.Env{})
	var first string
	for _, it := range items.Items {
		if it.Kind == "build" {
			first = it.Ticket
			break
		}
	}
	if first == "" || v.Next.Plan != "1-p" || !strings.HasSuffix(v.Next.Ticket, "/"+first+".md") {
		t.Errorf("first build %q, next %+v", first, v.Next)
	}
	if v.Next.Nudge.Long != "Next: start research for 1-p" || v.Next.Nudge.Short != "Next: 1-p · start research" {
		t.Errorf("nudge %+v", v.Next.Nudge)
	}
	if tg := v.Next.Nudge.Target; tg == nil || tg.Kind != "plan" || tg.Name != "1-p" || tg.Phase != "research" {
		t.Errorf("target %+v", tg)
	}
	if len(v.Plan.Plans) != 1 || v.Plan.Plans[0].Name != "1-p" || len(v.Plan.Ideas) != 1 || len(v.Plan.Adrs) != 1 {
		t.Errorf("plan %+v", v.Plan)
	}
	if v.Plan.Ideas[0].Path != "ideas/1-first/summary.md" {
		t.Errorf("idea path %q", v.Plan.Ideas[0].Path)
	}
	if v.Build.Columns.InBuild[0].Phase != "implement" || v.Build.Columns.InBuild[0].BuildRepo != "app" {
		t.Errorf("build row %+v", v.Build.Columns.InBuild[0])
	}
}

// AC11: the same clock gives the same output; 25h, 49h and 72h after since give
// the age suffixes.
func TestComputeIsDeterministicAndAges(t *testing.T) {
	root := workspace(t)
	a, _, err := Compute(root, clock("2026-01-15T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := Compute(root, clock("2026-01-15T12:00:00Z"))
	if !reflect.DeepEqual(a, b) || marshal(t, a) != marshal(t, b) {
		t.Error("two runs differ")
	}
	for _, c := range []struct{ now, suffix string }{
		{"2026-01-16T01:00:00Z", " · 25h"},
		{"2026-01-17T01:00:00Z", " · 2d"},
		{"2026-01-18T00:00:00Z", " · 3d"},
	} {
		v, _, err := Compute(root, clock(c.now))
		if err != nil {
			t.Fatal(err)
		}
		n := v.Next.Nudge
		if !strings.HasSuffix(n.Long, c.suffix) || !strings.HasSuffix(n.Short, c.suffix) {
			t.Errorf("%s: %+v", c.now, n)
		}
	}
}

// Compute reads the clock exactly once.
func TestComputeReadsTheClockOnce(t *testing.T) {
	root := workspace(t)
	calls := 0
	e := env.Env{Now: func() time.Time { calls++; return time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC) }}
	if _, _, err := Compute(root, e); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("Now called %d times", calls)
	}
}

// AC12 (R7, D7): an ideas read error is a warning and an empty list; the Build
// tab is complete. An ADR read has no error path today beyond settings, which
// fail status first.
func TestComputeIdeasErrorIsAWarning(t *testing.T) {
	root := workspace(t)
	put(t, root, "ideas/2-bad/summary.md", "no frontmatter\n")
	v, warns, err := Compute(root, clock("2026-01-15T12:00:00Z"))
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 1 || !strings.Contains(warns[0].Message, "ideas/2-bad/summary.md has no frontmatter") {
		t.Errorf("warnings %+v", warns)
	}
	if v.Plan.Ideas == nil || len(v.Plan.Ideas) != 0 || len(v.Plan.Adrs) != 1 {
		t.Errorf("plan %+v", v.Plan)
	}
	if len(v.Build.Columns.Ready) != 1 {
		t.Errorf("build %+v", v.Build.Columns)
	}
}

// R7: status, tickets and next errors fail the read.
func TestComputeCoreErrorsFail(t *testing.T) {
	root := workspace(t)
	put(t, root, "STATE.json", "{not json")
	if _, _, err := Compute(root, clock("2026-01-15T12:00:00Z")); err == nil {
		t.Error("a corrupt STATE.json did not fail")
	}
}

// R6, AC10: outside a workspace the result is empty, with the phases present.
func TestComputeOutsideAWorkspace(t *testing.T) {
	v, warns, err := Compute(t.TempDir(), clock("2026-01-15T12:00:00Z"))
	if err != nil || len(warns) != 0 {
		t.Fatalf("%v %v", warns, err)
	}
	if len(v.Build.Columns.All()) != 0 || v.Next.Ticket != "" || v.Next.Plan != "" {
		t.Errorf("not empty: %+v", v)
	}
	if v.Next.Nudge.Long != "Nothing is waiting on you" || v.Next.Nudge.Short != "Nothing is waiting on you" {
		t.Errorf("nudge %+v", v.Next.Nudge)
	}
	if len(v.Plan.Phases) != 8 || v.Plan.Phases[0] != "intake" || len(v.Plan.Plans) != 0 {
		t.Errorf("plan %+v", v.Plan)
	}
	out := marshal(t, v)
	for _, want := range []string{`"draft":[]`, `"ready":[]`, `"inBuild":[]`, `"done":[]`, `"closed":[]`, `"unreadable":[]`, `"ideas":[]`, `"adrs":[]`} {
		if !strings.Contains(out, want) {
			t.Errorf("%s missing from %s", want, out)
		}
	}
}

// D4: the five columns marshal in board order, and optional members are omitted.
func TestMarshalKeyOrder(t *testing.T) {
	out := marshal(t, Columns{Draft: []Row{}, Ready: []Row{}, InBuild: []Row{}, Done: []Row{}, Closed: []Row{}})
	if out != `{"draft":[],"ready":[],"inBuild":[],"done":[],"closed":[]}` {
		t.Error(out)
	}
	n := marshal(t, NextView{Nudge: Nudge{Long: "a", Short: "b"}})
	if n != `{"nudge":{"long":"a","short":"b"}}` {
		t.Error(n)
	}
}
