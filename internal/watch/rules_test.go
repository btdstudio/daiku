package watch

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/btdstudio/daiku/internal/core/changed"
)

const defaultADR = "plan/04_architecture/adr"

func mod(rel string) event { return event{rel: rel} }

func lines(t *testing.T, ev Event) []string {
	t.Helper()
	out := []string{}
	for _, c := range ev.Changed {
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, string(b))
	}
	return out
}

func batch(t *testing.T, adr string, evs ...event) []string {
	t.Helper()
	ev, ok := classifyBatch(adr, evs, false)
	if !ok {
		return nil
	}
	if ev.ReloadAll {
		return []string{"reloadAll"}
	}
	return lines(t, ev)
}

func TestClassifyStateAndTicket(t *testing.T) {
	got := batch(t, defaultADR, mod("STATE.json"), mod("plan/specs/4-x/tickets/S-1.md"))
	want := []string{`{"kind":"state"}`, `{"kind":"ticket","id":"S-1","change":"4-x"}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestDedupKeepsFirstSeenOrder(t *testing.T) {
	got := batch(t, defaultADR, mod("STATE.json"), mod("plan/specs/4-x/tickets/S-1.md"), mod("STATE.json"))
	want := []string{`{"kind":"state"}`, `{"kind":"ticket","id":"S-1","change":"4-x"}`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if got := batch(t, defaultADR, mod("STATE.json"), mod("STATE.json")); len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	// Same ticket id in two changes, and a build ticket with no change.
	got = batch(t, defaultADR, mod("plan/specs/1-a/tickets/S-1.md"), mod("plan/specs/2-b/tickets/S-1.md"), mod("build/tickets/S-1.md"))
	if len(got) != 3 {
		t.Fatalf("got %v", got)
	}
}

func TestIgnoredOnlyBatchesSayNothing(t *testing.T) {
	if got := batch(t, defaultADR, mod("CLAUDE.md"), mod("README.md"), mod(".DS_Store")); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestReloadAllCases(t *testing.T) {
	if ev, ok := classifyBatch(defaultADR, nil, true); !ok || !ev.ReloadAll || ev.Changed == nil || len(ev.Changed) != 0 {
		t.Fatalf("failed batch: %+v %v", ev, ok)
	}
	if ev, ok := classifyBatch(defaultADR, []event{mod("STATE.json"), {root: true}}, false); !ok || !ev.ReloadAll {
		t.Fatalf("root: %+v", ev)
	}
	if ev, ok := classifyBatch(defaultADR, []event{mod("STATE.json"), {outside: true}}, false); !ok || !ev.ReloadAll {
		t.Fatalf("outside: %+v", ev)
	}
}

func TestContainerStructuralChangeReloadsAll(t *testing.T) {
	for _, rel := range containers {
		ev, ok := classifyBatch(defaultADR, []event{{rel: rel, structural: true}}, false)
		if !ok || !ev.ReloadAll {
			t.Errorf("%s: %+v %v", rel, ev, ok)
		}
	}
	// A change to what's in one is left to the paths inside it.
	if got := batch(t, defaultADR, mod("build/tickets")); got != nil {
		t.Fatalf("got %v", got)
	}
}

func TestCustomADRFolder(t *testing.T) {
	const adr = "docs/adr"
	adrOnly := []string{`{"kind":"adr"}`}
	for rel, want := range map[string][]string{
		"docs/adr/0001-x.md":     adrOnly,
		"docs/adr":               adrOnly,
		"docs/adr/0001-x.md.swp": nil,
		"docs/other.md":          nil,
		"docs":                   nil,
		"docs/adr/sub/0001.md":   nil,
		"docs/adr/.md":           nil,
	} {
		if got := batch(t, adr, mod(rel)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %v want %v", rel, got, want)
		}
	}
	// An ancestor created, removed or renamed.
	if got := batch(t, adr, event{rel: "docs", structural: true}); !reflect.DeepEqual(got, adrOnly) {
		t.Errorf("ancestor: %v", got)
	}
	// "docs/adr2" is not under "docs/adr/", and "do" is not an ancestor.
	if got := batch(t, adr, event{rel: "do", structural: true}); got != nil {
		t.Errorf("prefix: %v", got)
	}
	// Inside a room: Classify's adr and ours are one value, after Classify's.
	got := batch(t, "plan/decisions/log", mod("plan/decisions/log/0001-x.md"))
	want := []string{`{"kind":"planArtifact","change":"log"}`, `{"kind":"adr"}`}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("room: %v", got)
	}
	// The default folder gives Adr once, not twice.
	if got := batch(t, defaultADR, mod(defaultADR+"/0001-x.md")); !reflect.DeepEqual(got, adrOnly) {
		t.Errorf("default: %v", got)
	}
	// The root as the ADR folder.
	if got := batch(t, "", mod("0001-x.md")); !reflect.DeepEqual(got, adrOnly) {
		t.Errorf("root: %v", got)
	}
}

func TestAdrDir(t *testing.T) {
	for in, want := range map[string]string{
		"":              defaultADR,
		"./docs/adr/":   "docs/adr",
		"docs//adr":     "docs/adr",
		".":             "",
		"plan/../docs/": "docs",
	} {
		if got := adrDir(in); got != want {
			t.Errorf("adrDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestAdrWatches(t *testing.T) {
	root := t.TempDir()
	rooms := changed.WatchPaths(root)
	if got := adrWatches(root, rooms, defaultADR); got != nil {
		t.Errorf("inside a room: %v", got)
	}
	if got := adrWatches(root, rooms, ""); got != nil {
		t.Errorf("root: %v", got)
	}
	got := adrWatches(root, rooms, "docs/adr")
	if len(got) != 2 || got[0].Path != filepath.Join(root, "docs") || got[1].Path != filepath.Join(root, "docs", "adr") || got[0].Recursive || got[1].Recursive {
		t.Errorf("docs/adr: %v", got)
	}
	// A folder in the root watched as a room.
	if got := adrWatches(root, rooms, "references/adr"); got != nil {
		t.Errorf("references/adr: %v", got)
	}
}
