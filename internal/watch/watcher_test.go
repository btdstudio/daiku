package watch

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const wait = 20 * time.Second // per expected line

// quiet is how long a test watches for a line that must not come.
const quiet = 800 * time.Millisecond

// run starts the loop on root and returns its lines.
type running struct {
	t      *testing.T
	ch     chan Event
	stop   chan struct{}
	done   chan error
	inject chan error
	once   sync.Once
}

func start(t *testing.T, root string) *running {
	t.Helper()
	// Keep the machine's own settings out of the test.
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	r := &running{t: t, ch: make(chan Event, 100), stop: make(chan struct{}), done: make(chan error, 1), inject: make(chan error, 1)}
	go func() {
		r.done <- run(root, func(e Event) error { r.ch <- e; return nil }, r.stop, r.inject)
	}()
	t.Cleanup(func() { r.close() })
	return r
}

func (r *running) close() error {
	r.once.Do(func() { close(r.stop) })
	select {
	case err := <-r.done:
		r.done <- err
		return err
	case <-time.After(wait):
		r.t.Error("Run did not return after stop")
		return nil
	}
}

func (r *running) next() Event {
	r.t.Helper()
	select {
	case e := <-r.ch:
		return e
	case <-time.After(wait):
		r.t.Fatal("no line")
		return Event{}
	}
}

// until reads lines until one satisfies ok, for up to wait per line.
func (r *running) until(desc string, ok func(Event) bool) Event {
	r.t.Helper()
	var seen []string
	for {
		select {
		case e := <-r.ch:
			if ok(e) {
				return e
			}
			b, _ := json.Marshal(e)
			seen = append(seen, string(b))
		case <-time.After(wait):
			r.t.Fatalf("no line with %s; saw %v", desc, seen)
		}
	}
}

func (r *running) silent(d time.Duration) {
	r.t.Helper()
	select {
	case e := <-r.ch:
		b, _ := json.Marshal(e)
		r.t.Fatalf("unexpected line %s", b)
	case <-time.After(d):
	}
}

// burst reads lines until none comes for quiet. It returns how many came and
// what they name, in the order first named.
func (r *running) burst() (lines int, named []string) {
	r.t.Helper()
	e := r.next()
	for {
		if e.ReloadAll {
			r.t.Fatal("unexpected reload line")
		}
		lines++
		for _, k := range kinds(e) {
			if !slices.Contains(named, k) {
				named = append(named, k)
			}
		}
		select {
		case e = <-r.ch:
		case <-time.After(quiet):
			return lines, named
		}
	}
}

func (r *running) first() {
	r.t.Helper()
	if e := r.next(); !e.ReloadAll || e.Changed == nil || len(e.Changed) != 0 {
		r.t.Fatalf("first line %+v", e)
	}
}

func kinds(e Event) []string {
	out := []string{}
	for _, c := range e.Changed {
		b, _ := json.Marshal(c)
		out = append(out, string(b))
	}
	return out
}

func has(e Event, want string) bool {
	for _, k := range kinds(e) {
		if k == want {
			return true
		}
	}
	return false
}

const (
	stateLine  = `{"kind":"state"}`
	adrLine    = `{"kind":"adr"}`
	ticketLine = `{"kind":"ticket","id":"S-1","change":"1-x"}`
)

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, root, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(rel)), 0o755); err != nil {
		t.Fatal(err)
	}
}

// workspace is a root holding only settings. t.TempDir is under a symlink on
// macOS, which the loop must resolve.
func workspace(t *testing.T, settings string) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".daiku/settings.json", settings)
	return root
}

func TestFirstLineIsReloadAll(t *testing.T) {
	r := start(t, workspace(t, "{}"))
	r.first()
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
}

func TestFolderCreatedAfterStartAndFileWrittenAtOnce(t *testing.T) {
	root := workspace(t, "{}")
	mkdir(t, root, "plan/specs")
	r := start(t, root)
	r.first()
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	r.until("the ticket", func(e Event) bool { return has(e, ticketLine) })
	// And what is written later in the new folder is seen.
	put(t, root, "plan/specs/1-x/tickets/S-2.md", "x")
	r.until("S-2", func(e Event) bool { return has(e, `{"kind":"ticket","id":"S-2","change":"1-x"}`) })
}

func TestRoomCreatedRemovedRenamedReloadsAll(t *testing.T) {
	root := workspace(t, "{}")
	r := start(t, root)
	r.first()
	reload := func(e Event) bool { return e.ReloadAll }

	mkdir(t, root, "plan/specs")
	r.until("plan created", reload)
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	r.until("a ticket in the new room", func(e Event) bool { return has(e, ticketLine) })

	if err := os.Rename(filepath.Join(root, "plan"), filepath.Join(root, "plan2")); err != nil {
		t.Fatal(err)
	}
	r.until("plan renamed", reload)

	if err := os.Rename(filepath.Join(root, "plan2"), filepath.Join(root, "plan")); err != nil {
		t.Fatal(err)
	}
	r.until("plan back", reload)
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "y")
	r.until("a ticket after the rename", func(e Event) bool { return has(e, ticketLine) })

	if err := os.RemoveAll(filepath.Join(root, "plan")); err != nil {
		t.Fatal(err)
	}
	r.until("plan removed", reload)
}

func TestNestedFolderRenamedWhileWatching(t *testing.T) {
	root := workspace(t, "{}")
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	r := start(t, root)
	r.first()
	anyLine := func(Event) bool { return true }
	specs := filepath.Join(root, "plan", "specs")

	if err := os.Rename(filepath.Join(specs, "1-x"), filepath.Join(specs, "1-y")); err != nil {
		t.Fatal(err)
	}
	r.until("any line", anyLine)
	if err := os.Rename(filepath.Join(specs, "1-y"), filepath.Join(specs, "1-x")); err != nil {
		t.Fatal(err)
	}
	// Wait for a line here: a write sent too early can fold into a reloadAll.
	r.until("any line", anyLine)
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "y")
	r.until("the ticket", func(e Event) bool { return has(e, ticketLine) })
}

func TestStopReleasesFolders(t *testing.T) {
	root := workspace(t, "{}")
	mkdir(t, root, "plan/specs/1-x/tickets")
	r := start(t, root)
	r.first()
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "plan"), filepath.Join(root, "plan2")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(root, "plan2")); err != nil {
		t.Fatal(err)
	}
}

func TestAllIgnoredBatchSaysNothing(t *testing.T) {
	root := workspace(t, "{}")
	r := start(t, root)
	r.first()
	put(t, root, ".DS_Store", "x")
	put(t, root, "README.md", "x")
	r.silent(quiet)
	// The watch still works afterwards.
	put(t, root, "STATE.json", "{}")
	r.until("state", func(e Event) bool { return has(e, stateLine) })
}

// Quick writes come as one line. A slow machine can pause between them, which
// rightly splits the line, so a split burst is tried again.
func TestBurstIsOneLineInFirstSeenOrder(t *testing.T) {
	root := workspace(t, "{}")
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	put(t, root, "STATE.json", "{}")
	r := start(t, root)
	r.first()
	unpaused := 0 // bursts split although their writes didn't pause
	for try := range 5 {
		var pause time.Duration // the longest one between writes
		last := time.Now()
		for i := range 3 {
			text := strings.Repeat("a", 3*try+i+1)
			for _, p := range []string{"STATE.json", "plan/specs/1-x/tickets/S-1.md"} {
				put(t, root, p, text)
				pause = max(pause, time.Since(last))
				last = time.Now()
			}
		}
		lines, named := r.burst()
		if want := []string{stateLine, ticketLine}; !reflect.DeepEqual(named, want) {
			t.Fatalf("got %v want %v", named, want)
		}
		if lines == 1 {
			return
		}
		// Not Debounce: a watcher that doesn't group must not look like a slow machine.
		if pause < 100*time.Millisecond {
			unpaused++
		}
	}
	if unpaused > 0 {
		t.Fatalf("no burst came as one line, and %d of 5 had no pause", unpaused)
	}
	t.Skip("can't tell: the writes paused in all 5 bursts")
}

func TestAStreamStillFlushesWithinMaxWait(t *testing.T) {
	root := workspace(t, "{}")
	r := start(t, root)
	r.first()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			case <-time.After(50 * time.Millisecond):
				_ = os.WriteFile(filepath.Join(root, "STATE.json"), []byte{byte('a' + i%26)}, 0o644)
			}
		}
	}()
	defer func() { close(stop); wg.Wait() }()
	begin := time.Now()
	r.until("state", func(e Event) bool { return has(e, stateLine) })
	if d := time.Since(begin); d > MaxWait+time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestTicketStateAndADRInANonDefaultFolder(t *testing.T) {
	root := workspace(t, `{"adrDir": "docs/adr"}`)
	mkdir(t, root, "docs/adr")
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "x")
	r := start(t, root)
	r.first()
	put(t, root, "docs/adr/0001-x.md", "x")
	r.until("adr", func(e Event) bool { return has(e, adrLine) })
	put(t, root, "docs/adr/0001-x.md", "y")
	put(t, root, "STATE.json", "{}")
	put(t, root, "plan/specs/1-x/tickets/S-1.md", "y")
	e := r.until("all three", func(e Event) bool { return has(e, stateLine) })
	_ = e
	// The three may arrive in one batch or two; together they name all three.
	seen := map[string]bool{}
	for _, k := range kinds(e) {
		seen[k] = true
	}
	deadline := time.After(wait)
	for !(seen[adrLine] && seen[stateLine] && seen[ticketLine]) {
		select {
		case e := <-r.ch:
			for _, k := range kinds(e) {
				seen[k] = true
			}
		case <-deadline:
			t.Fatalf("saw only %v", seen)
		}
	}
}

func TestADRFolderFollowsTheSettingsLive(t *testing.T) {
	root := workspace(t, `{"adrDir": "docs/adr"}`)
	mkdir(t, root, "docs/adr")
	r := start(t, root)
	r.first()
	put(t, root, "docs/adr/0001-x.md", "x")
	r.until("adr in the first folder", func(e Event) bool { return has(e, adrLine) })

	put(t, root, ".daiku/settings.json", `{"adrDir": "docs/decisions"}`)
	r.until("settings", func(e Event) bool { return has(e, `{"kind":"settings"}`) })
	mkdir(t, root, "docs/decisions")
	r.until("the new folder registered", func(e Event) bool { return e.ReloadAll })
	put(t, root, "docs/decisions/0002-y.md", "y")
	r.until("adr in the new folder", func(e Event) bool { return has(e, adrLine) })

	// The old folder is no longer watched.
	put(t, root, "docs/adr/0003-z.md", "z")
	r.silent(quiet)
}

func TestLostEventsReloadAll(t *testing.T) {
	r := start(t, workspace(t, "{}"))
	r.first()
	r.inject <- errors.New("overflow")
	if e := r.next(); !e.ReloadAll || len(e.Changed) != 0 {
		t.Fatalf("got %+v", e)
	}
}

func TestEmitErrorEndsTheLoop(t *testing.T) {
	boom := errors.New("boom")
	err := run(workspace(t, "{}"), func(Event) error { return boom }, make(chan struct{}), nil)
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
}

func TestNothingAfterStop(t *testing.T) {
	root := workspace(t, "{}")
	r := start(t, root)
	r.first()
	if err := r.close(); err != nil {
		t.Fatal(err)
	}
	put(t, root, "STATE.json", "{}")
	r.silent(quiet)
}

func TestStopClosedAtStartWritesOnlyTheFirstLine(t *testing.T) {
	stop := make(chan struct{})
	close(stop)
	n := 0
	err := run(workspace(t, "{}"), func(Event) error { n++; return nil }, stop, nil)
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
}

func TestMissingRootIsAnError(t *testing.T) {
	err := Run(filepath.Join(t.TempDir(), "nope"), func(Event) error { return nil }, make(chan struct{}))
	if err == nil {
		t.Fatal("want an error")
	}
}

// fakeBackend records remove calls and watches nothing.
type fakeBackend struct {
	removed []string
	sub     bool
}

func (f *fakeBackend) add(string, bool) error { return nil }
func (f *fakeBackend) remove(d string) error  { f.removed = append(f.removed, d); return nil }
func (f *fakeBackend) subtree() bool          { return f.sub }
func (f *fakeBackend) events() <-chan fsEvent { return nil }
func (f *fakeBackend) errors() <-chan error   { return nil }
func (f *fakeBackend) close() error           { return nil }

func TestRootRemoveKeepsRoomWatches(t *testing.T) {
	root := t.TempDir()
	room := filepath.Join(root, "plan")
	newLoop := func() (*loop, *fakeBackend) {
		f := &fakeBackend{}
		return &loop{
			root: root, b: f, plan: newPlan(nil),
			dirs: map[string]bool{root: true, room: true},
		}, f
	}

	l, f := newLoop()
	l.onEvent(fsEvent{name: root, op: opRemove})
	if len(f.removed) != 0 || !l.dirs[room] {
		t.Fatalf("root event dropped watches: removed=%v dirs=%v", f.removed, l.dirs)
	}
	if len(l.pending) != 1 || !l.pending[0].root {
		t.Fatalf("pending = %+v, want one root event", l.pending)
	}

	l, f = newLoop()
	l.onEvent(fsEvent{name: room, op: opRename})
	if !reflect.DeepEqual(f.removed, []string{room}) || l.dirs[room] {
		t.Fatalf("room event: removed=%v dirs=%v", f.removed, l.dirs)
	}
}
