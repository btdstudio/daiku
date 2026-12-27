package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/internal/testws"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/sidecar"
	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/viewstate"
)

const capBytes = 1_048_576

// realDesktop is a Desktop over the real daiku and an isolated store that allows root.
func realDesktop(root string) *Desktop {
	s := viewstate.Isolated()
	s.Allow(root)
	return NewDesktop(&sidecar.Sidecar{Path: testws.Daiku()}, s)
}

// rig is a workspace and a Desktop that may read it.
type rig struct {
	*testws.Workspace
	d *Desktop
}

func newRig(t *testing.T) *rig {
	t.Helper()
	ws := testws.New(t)
	return &rig{Workspace: ws, d: realDesktop(ws.Root())}
}

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, raw)
	}
	return v
}

// get walks keys (strings into maps, ints into slices); nil when absent.
func get(v any, keys ...any) any {
	for _, k := range keys {
		switch k := k.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

func has(v map[string]any, key string) bool { _, ok := v[key]; return ok }

func (r *rig) readText(t *testing.T, rel string) map[string]any {
	return decode(t, r.d.ReadText(r.Root(), rel))
}

func (r *rig) readArtifact(t *testing.T, change, path string) map[string]any {
	return decode(t, r.d.ReadArtifact(r.Root(), change, path))
}

func (r *rig) readTicket(t *testing.T, path string) map[string]any {
	return decode(t, r.d.ReadTicket(r.Root(), path))
}

func (r *rig) tickets(t *testing.T) map[string]any {
	return decode(t, r.d.TicketsList(r.Root()))
}

func (r *rig) artifacts(t *testing.T, change string) map[string]any {
	return decode(t, r.d.Artifacts(r.Root(), change))
}

// withTicket is a workspace with one inbox ticket and its path as the listing
// shows it.
func withTicket(t *testing.T, title string) (*rig, string) {
	t.Helper()
	r := newRig(t)
	r.RepoAdd("api")
	r.TicketNew(title, "api")
	path, _ := get(r.tickets(t), "data", "tickets", 0, "path").(string)
	if path == "" {
		t.Fatal("no ticket path")
	}
	return r, path
}

// putSparse writes head, then extends the file to 64 MiB.
func putSparse(t *testing.T, r *rig, rel string, head []byte) {
	t.Helper()
	r.Put(rel, head)
	if err := os.Truncate(filepath.Join(r.Path(), rel), 64*1024*1024); err != nil {
		t.Fatal(err)
	}
}

func message(v map[string]any) string {
	m, _ := get(v, "error", "message").(string)
	return m
}

func TestReadTextEscapesAndKeepsNewlinesAndTabs(t *testing.T) {
	r := newRig(t)
	r.Put("a.md", []byte("x\x1b[31m\n\ty\n"))
	if got := r.readText(t, "a.md")["data"]; got != "x\\x1b[31m\n\ty\n" {
		t.Fatalf("got %q", got)
	}
}

func TestReadTextCapIsInclusive(t *testing.T) {
	r := newRig(t)
	r.Put("ok.md", []byte(strings.Repeat("a", capBytes)))
	if s, _ := r.readText(t, "ok.md")["data"].(string); len(s) != capBytes {
		t.Fatalf("len %d", len(s))
	}
	r.Put("big.md", []byte(strings.Repeat("a", capBytes+1)))
	v := r.readText(t, "big.md")
	if get(v, "error", "kind") != "TooLarge" {
		t.Fatalf("%v", v)
	}
	if !strings.Contains(message(v), "1.0 MiB") {
		t.Fatalf("message %q", message(v))
	}
	if get(v, "error", "bytes") != float64(capBytes+1) {
		t.Fatalf("bytes %v", get(v, "error", "bytes"))
	}
	if has(v, "data") {
		t.Fatal("data present")
	}
}

func TestReadTextRefusesNonUTF8AndKeepsBOMAndEmpty(t *testing.T) {
	r := newRig(t)
	r.Put("bin.dat", []byte("\xff\xfe a"))
	v := r.readText(t, "bin.dat")
	if get(v, "error", "kind") != "NotText" || has(v, "data") {
		t.Fatalf("%v", v)
	}
	r.Put("bom.md", []byte("\xef\xbb\xbfhi"))
	if _, ok := r.readText(t, "bom.md")["data"].(string); !ok {
		t.Fatal("bom not text")
	}
	r.Put("empty.md", nil)
	if got := r.readText(t, "empty.md")["data"]; got != "" {
		t.Fatalf("empty: %v", got)
	}
}

func TestReadTextRefusesOutsidePaths(t *testing.T) {
	r := newRig(t)
	if got := get(r.readText(t, "../outside"), "error", "kind"); got != "ReadOutside" {
		t.Fatalf("%v", got)
	}
}

func TestArtifactsListsTheIntakeAndRefusesUnknownChanges(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	v := r.artifacts(t, change)
	list, _ := get(v, "data", "artifacts").([]any)
	found := false
	var paths []string
	for _, a := range list {
		p, _ := get(a, "path").(string)
		paths = append(paths, p)
		found = found || strings.HasPrefix(p, "plan/00_intake/")
	}
	if !found {
		t.Fatalf("%v", paths)
	}
	if got := get(r.artifacts(t, "nope"), "error", "kind"); got != "UnknownChange" {
		t.Fatalf("%v", got)
	}
}

func TestStatusTicketsNextIdeaAndAdrListsAnswer(t *testing.T) {
	r := newRig(t)
	root := r.Root()
	if _, ok := decode(t, r.d.Status(root))["data"].(map[string]any); !ok {
		t.Fatal("status data")
	}
	v := r.tickets(t)
	if l, _ := get(v, "data", "tickets").([]any); l == nil || len(l) != 0 {
		t.Fatalf("%v", v)
	}
	v = decode(t, r.d.Next(root))
	if l, _ := get(v, "data", "items").([]any); l == nil || len(l) != 0 {
		t.Fatalf("%v", v)
	}
	r.ChangeNew("Auth")
	r.Gate("intake", "await-approval")
	v = decode(t, r.d.Next(root))
	if get(v, "data", "items", 0, "kind") != "approve" || get(v, "data", "items", 0, "phase") != "intake" {
		t.Fatalf("%v", v)
	}
	for name, raw := range map[string]json.RawMessage{"idea": r.d.IdeaList(root), "adr": r.d.AdrList(root)} {
		v = decode(t, raw)
		if l, ok := v["data"].([]any); !ok || len(l) != 0 {
			t.Fatalf("%s: %v", name, v)
		}
	}
}

func TestViewAnswersWithTheColumnsAndTheNudge(t *testing.T) {
	r := newRig(t)
	v := decode(t, r.d.View(r.Root()))
	if _, ok := get(v, "data", "build", "columns").(map[string]any); !ok {
		t.Fatalf("%v", v)
	}
	if _, ok := get(v, "data", "next", "nudge").(map[string]any); !ok {
		t.Fatalf("%v", v)
	}
	if get(v, "data", "build", "columnKinds", "closed", "kind") != "done" {
		t.Fatalf("%v", v)
	}
}

func TestTicketsListShowsATicket(t *testing.T) {
	r, _ := withTicket(t, "Fix typo")
	v := r.tickets(t)
	if get(v, "data", "tickets", 0, "title") != "Fix typo" || get(v, "data", "tickets", 0, "inbox") != true {
		t.Fatalf("%v", v)
	}
}

// An ESC in a title lists as the four characters \x1b.
func TestATicketTitleWithESCIsEscapedOnce(t *testing.T) {
	r, _ := withTicket(t, "a\x1bb")
	v := r.tickets(t)
	if got := get(v, "data", "tickets", 0, "title"); got != `a\x1bb` {
		t.Fatalf("%v", v)
	}
}

func TestReadArtifactOpensAnESCNamedFileByItsEscapedPath(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	r.Put(fmt.Sprintf("plan/01_research/%s/a\x1bb.md", change), []byte("x\x1b[31m\nbody\n"))
	v := r.readArtifact(t, change, fmt.Sprintf(`plan/01_research/%s/a\x1bb.md`, change))
	if v["data"] != "x\\x1b[31m\nbody\n" {
		t.Fatalf("%v", v)
	}
	list, _ := get(r.artifacts(t, change), "data", "artifacts").([]any)
	var intake string
	for _, a := range list {
		if get(a, "phase") == "intake" {
			intake, _ = get(a, "path").(string)
			break
		}
	}
	if intake == "" {
		t.Fatal("no intake artifact")
	}
	body := r.readArtifact(t, change, intake)
	if s, _ := body["data"].(string); !strings.HasSuffix(s, "goal\n") {
		t.Fatalf("%v", body)
	}
}

func TestReadArtifactRefusesAnUnlistedPath(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	r.Put("secret.md", []byte("no"))
	for _, p := range []string{"secret.md", "../secret.md", "STATE.json", "", "plan/00_intake"} {
		v := r.readArtifact(t, change, p)
		if get(v, "error", "kind") != "NotAnArtifact" || has(v, "data") {
			t.Fatalf("%q: %v", p, v)
		}
	}
}

func TestReadArtifactReadsAnOtherFileButNotADotfile(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	spec := "plan/specs/" + change
	r.Put(spec+"/make-tile.py", []byte("print(1)\n"))
	r.Put(spec+"/.scratch", []byte("no"))
	if v := r.readArtifact(t, change, spec+"/make-tile.py"); v["data"] != "print(1)\n" {
		t.Fatalf("%v", v)
	}
	if v := r.readArtifact(t, change, spec+"/.scratch"); get(v, "error", "kind") != "NotAnArtifact" {
		t.Fatalf("%v", v)
	}
}

func TestReadArtifactKeepsTheCapAndUnknownChanges(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	big := fmt.Sprintf("plan/01_research/%s/big.md", change)
	r.Put(big, []byte(strings.Repeat("a", capBytes+1)))
	if get(r.readArtifact(t, change, big), "error", "kind") != "TooLarge" {
		t.Fatal("big not TooLarge")
	}
	bin := fmt.Sprintf("plan/01_research/%s/bin.md", change)
	r.Put(bin, []byte("\xff\xfe a"))
	v := r.readArtifact(t, change, bin)
	if get(v, "error", "kind") != "NotText" || has(v, "data") {
		t.Fatalf("%v", v)
	}
	if get(r.readArtifact(t, "nope", "x"), "error", "kind") != "UnknownChange" {
		t.Fatal("nope not UnknownChange")
	}
}

func TestReadArtifactRefusesAnOverCapOtherFileByItsSize(t *testing.T) {
	r := newRig(t)
	change := r.ChangeNew("Auth")
	rel := fmt.Sprintf("plan/01_research/%s/huge.bin", change)
	putSparse(t, r, rel, []byte("x"))
	list := r.artifacts(t, change)
	if other, _ := get(list, "data", "other").([]any); len(other) != 1 || other[0] != rel {
		t.Fatalf("%v", list)
	}
	v := r.readArtifact(t, change, rel)
	if get(v, "error", "kind") != "TooLarge" || !strings.Contains(message(v), "64.0 MiB") || has(v, "data") {
		t.Fatalf("%v", v)
	}
}

func TestReadTicketOpensAListedTicketAndRefusesUnlistedOnes(t *testing.T) {
	r, path := withTicket(t, "Fix typo")
	v := r.readTicket(t, path)
	if s, _ := v["data"].(string); !strings.Contains(s, "Fix typo") {
		t.Fatalf("%v", v)
	}
	r.Put("a.md", []byte("not a ticket"))
	for _, p := range []string{"a.md", "../a.md", ""} {
		if v := r.readTicket(t, p); get(v, "error", "kind") != "NotATicket" {
			t.Fatalf("%q: %v", p, v)
		}
	}
	if m := message(r.readTicket(t, "a.md")); !strings.HasPrefix(m, "daiku:") {
		t.Fatalf("%q", m)
	}
}

func TestReadTicketAnswersTooLargeAndNotText(t *testing.T) {
	r, path := withTicket(t, "Fix typo")
	head, err := os.ReadFile(filepath.Join(r.Path(), path))
	if err != nil {
		t.Fatal(err)
	}
	r.Put(path, append(slices.Clone(head), []byte("\xff\xfe a")...))
	v := r.readTicket(t, path)
	if get(v, "error", "kind") != "NotText" || has(v, "data") {
		t.Fatalf("%v", v)
	}
	putSparse(t, r, path, head)
	v = r.readTicket(t, path)
	if get(v, "error", "kind") != "TooLarge" || !strings.Contains(message(v), "64.0 MiB") {
		t.Fatalf("%v", v)
	}
}

// An unopened root is refused before anything runs.
func TestAnUnopenedRootIsTheNotOpenFailure(t *testing.T) {
	runs := new(atomic.Int32)
	store := viewstate.Isolated()
	d := NewDesktop(countingRunner{runs}, store)
	check := func(d *Desktop, root string) {
		t.Helper()
		v := decode(t, d.Status(root))
		if get(v, "error", "kind") != "NotOpen" || has(v, "data") {
			t.Fatalf("%v", v)
		}
	}
	check(d, "/somewhere/else")
	check(NewDesktop(countingRunner{runs}, nil), "/somewhere/else")
	if runs.Load() != 0 {
		t.Fatalf("Run called %d times", runs.Load())
	}
	store.Allow("/somewhere/else")
	d.Status("/somewhere/else")
	if runs.Load() != 1 {
		t.Fatalf("Run called %d times after Allow", runs.Load())
	}
}

type countingRunner struct{ n *atomic.Int32 }

func (c countingRunner) Run(string, []string) json.RawMessage {
	c.n.Add(1)
	return json.RawMessage(`{"schema":1,"data":{}}`)
}

// A leading-dash path never makes the page see Usage.
func TestADashPathIsNeverUsage(t *testing.T) {
	r := newRig(t)
	for _, p := range []string{"-x", "--json", "--escape"} {
		if v := r.readText(t, p); get(v, "error", "kind") == "Usage" {
			t.Fatalf("%q: %v", p, v)
		}
	}
}

func TestProbeWorkspaceAllowsAWorkspaceForReads(t *testing.T) {
	ws := testws.New(t)
	d := NewDesktop(&sidecar.Sidecar{Path: testws.Daiku()}, viewstate.Isolated())
	if get(decode(t, d.Status(ws.Root())), "error", "kind") != "NotOpen" {
		t.Fatal("read before probe")
	}
	ref, err := d.ProbeWorkspace(ws.Root())
	if err != nil || !ref.IsWorkspace || ref.Root != ws.Root() {
		t.Fatalf("%+v %v", ref, err)
	}
	if _, ok := decode(t, d.Status(ws.Root()))["data"].(map[string]any); !ok {
		t.Fatal("read after probe")
	}
	// The page's state goes through the store and comes back.
	state := viewstate.Default()
	state.Open = []string{ws.Root()}
	d.ViewStateSave(state)
	if open := d.ViewStateLoad().State.Open; !slices.Equal(open, state.Open) {
		t.Fatalf("saved %v, loaded %v", state.Open, open)
	}
	// A folder that isn't a workspace stays closed.
	plain := t.TempDir()
	ref, err = d.ProbeWorkspace(plain)
	if err != nil || ref.IsWorkspace {
		t.Fatalf("%+v %v", ref, err)
	}
	if get(decode(t, d.Status(plain)), "error", "kind") != "NotOpen" {
		t.Fatal("plain folder opened")
	}
}

// A root that is saved but still held (not probed yet) is refused.
func TestAHeldRootIsNotOpen(t *testing.T) {
	ws := testws.New(t)
	cfg := t.TempDir()
	saved := viewstate.Default()
	saved.Open = []string{ws.Root()}
	b, err := json.Marshal(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfg, "view-state.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	runs := new(atomic.Int32)
	d := NewDesktop(countingRunner{runs}, viewstate.Load(cfg))
	if get(decode(t, d.Status(ws.Root())), "error", "kind") != "NotOpen" {
		t.Fatal("held root was read")
	}
	if runs.Load() != 0 {
		t.Fatal("Run called for a held root")
	}
}

func TestDesktopExportsOnlyPageMethods(t *testing.T) {
	typ := reflect.TypeOf(&Desktop{})
	var got []string
	for i := range typ.NumMethod() {
		got = append(got, typ.Method(i).Name)
	}
	want := []string{
		"AdrList", "Artifacts", "ClipboardRead", "ClipboardWrite", "FontFace", "FontFaces", "IdeaList", "MeasureRoot", "Next", "OpenFolder",
		"OpenURL", "ProbeWorkspace", "ReadArtifact", "ReadText", "ReadTicket", "SettingsLoad", "Status", "SyncSessions", "SyncWatchers", "TermAck", "TermResize", "TermSetHidden",
		"TermStart", "TermWrite", "TermWriteBytes", "TicketsList", "View", "ViewStateLoad",
		"ViewStateSave",
	}
	want = append(want, measureOnlyMethods...)
	sort.Strings(want)
	sort.Strings(got)
	if !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}

// A panic in a runner becomes an Internal envelope.
func TestAPanicInARunnerIsInternal(t *testing.T) {
	s := viewstate.Isolated()
	s.Allow("/r")
	v := decode(t, NewDesktop(panicRunner{}, s).Status("/r"))
	if get(v, "error", "kind") != "Internal" || !strings.Contains(message(v), "boom") {
		t.Fatalf("%v", v)
	}
}

type panicRunner struct{}

func (panicRunner) Run(string, []string) json.RawMessage { panic("boom") }
