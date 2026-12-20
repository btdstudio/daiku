package viewstate

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode"
)

const deadlineSlack = 250 * time.Millisecond

// stored is a store whose saved state has open and recents, with a 300 ms probe deadline.
func stored(t *testing.T, cfg string, open, recents []string) *Store {
	t.Helper()
	v := Default()
	v.Open, v.Recents = open, recents
	writeView(t, cfg, v)
	s := Load(cfg)
	s.deadline = 300 * time.Millisecond
	return s
}

func heldOf(s *Store) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.held)
}

func isHeld(s *Store, root string) bool { return slices.Contains(heldOf(s), root) }

func inAllowed(s *Store, root string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.allowed, root)
}

// hanging is a probe that blocks on the returned release for hung and answers
// normally otherwise. Calling release frees every blocked goroutine. calls
// counts the probes of hung.
func hanging(hung string) (f probeFunc, release func(), calls *atomic.Int32) {
	gate := make(chan struct{})
	calls = new(atomic.Int32)
	var once sync.Once
	f = func(r string) WorkspaceRef {
		if r == hung {
			calls.Add(1)
			<-gate
		}
		return Probe(r)
	}
	return f, func() { once.Do(func() { close(gate) }) }, calls
}

// gated is a probe that blocks every call until release. It records the roots
// it was called for, in call order.
func gated() (f probeFunc, release func(), called func() []string) {
	gate := make(chan struct{})
	var mu sync.Mutex
	var roots []string
	var once sync.Once
	f = func(r string) WorkspaceRef {
		mu.Lock()
		roots = append(roots, r)
		mu.Unlock()
		<-gate
		return Probe(r)
	}
	called = func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(roots)
	}
	return f, func() { once.Do(func() { close(gate) }) }, called
}

// drained waits until no probe is in flight, so no goroutine outlives the test.
func drained(t *testing.T, s *Store) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for s.probing.len() > 0 {
		if time.Now().After(end) {
			t.Fatal("probe goroutines didn't finish")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func rootsOf(refs []WorkspaceRef) []string {
	out := []string{}
	for _, r := range refs {
		out = append(out, r.Root)
	}
	return out
}

func TestLoadReplyDropsGoneAndNonWorkspacesAndMovesSelected(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	gone := workspace(t, ws, "gone")
	real := workspace(t, ws, "real")
	plain := filepath.Join(ws, "plain")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	v := Default()
	v.Open = []string{gone, plain, real, real}
	v.Recents = []string{gone, real, plain}
	v.Selected = &gone
	writeView(t, cfg, v)
	got := Load(cfg).LoadReply()
	equal(t, rootsOf(got.Refs), []string{real})
	equal(t, got.State.Open, []string{real})
	equal(t, got.State.Recents, []string{real})
	equal(t, got.State.Selected, &real)
}

func TestLoadReplyLeavesNoSelectionWhenNothingIsOpen(t *testing.T) {
	cfg := t.TempDir()
	v := Default()
	v.Open = []string{"/no/such/folder"}
	v.Selected = ptr("/no/such/folder")
	writeView(t, cfg, v)
	got := Load(cfg).LoadReply()
	if len(got.State.Open) != 0 || got.State.Selected != nil {
		t.Fatalf("got %+v", got.State)
	}
	if got.Refs == nil {
		t.Fatal("refs is nil, want []")
	}
}

func TestProbeShowsAVisibleEscapeAndKeepsTheRoot(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, "we\x1bird")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Skipf("can't make the folder: %v", err)
	}
	got := Probe(root)
	if got.Root != root || got.Name != `we\x1bird` {
		t.Fatalf("got %+v", got)
	}
	if !strings.HasSuffix(got.Shown, `we\x1bird`) || strings.ContainsRune(got.Shown, 0x1b) || got.IsWorkspace {
		t.Fatalf("got %+v", got)
	}
}

func TestProbeOfAWorkspaceAndAPlainFolder(t *testing.T) {
	ws := t.TempDir()
	real := workspace(t, ws, "real")
	if !Probe(real).IsWorkspace || Probe(real).Name != "real" {
		t.Fatalf("got %+v", Probe(real))
	}
	if Probe(ws).IsWorkspace {
		t.Fatal("a plain folder is a workspace")
	}
}

func TestLoadReplyProbesEachRootOnce(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a, b := workspace(t, ws, "a"), workspace(t, ws, "b")
	v := Default()
	v.Open, v.Recents = []string{a, b, a}, []string{b, a}
	writeView(t, cfg, v)
	store := Load(cfg)
	var n atomic.Int32
	store.probe = func(r string) WorkspaceRef {
		n.Add(1)
		return Probe(r)
	}
	got := store.LoadReply()
	if n.Load() != 2 {
		t.Fatalf("probed %d times", n.Load())
	}
	equal(t, rootsOf(got.Refs), []string{a, b})
	equal(t, got.State.Open, []string{a, b})
}

func TestAllowsRefusesASavedRootUntilLoadReply(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "cfg")
	ws := workspace(t, dir, "ws")
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	v := Default()
	v.Open = []string{ws}
	writeView(t, cfg, v)
	store := Load(cfg)
	if store.Allows(ws) {
		t.Fatal("allowed before the reply")
	}
	store.LoadReply()
	if !store.Allows(ws) {
		t.Fatal("refused after the reply")
	}
}

func TestApplyKeepsARootSavedAfterTheProbe(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	late := "/saved/after/the/probe"
	store := Load(cfg)
	res := []settled{{ref: Probe(a), done: true}}
	// The picker allowed the late root, so save keeps it.
	store.Allow(a)
	store.Allow(late)
	v := Default()
	v.Open, v.Selected = []string{a, late}, &late
	store.Save(v)
	got := store.apply(res)
	equal(t, got.Open, []string{a, late})
	equal(t, got.Selected, &late)
	equal(t, store.Current(), got)
}

func TestASavedRootIsHeldUntilLoadReplyFindsAWorkspace(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	store := stored(t, cfg, []string{a}, nil)
	equal(t, heldOf(store), []string{a})
	if store.Allows(a) {
		t.Fatal("allowed while held")
	}
	store.LoadReply()
	if len(heldOf(store)) != 0 || !store.Allows(a) || inAllowed(store, a) {
		t.Fatal("not released into trusted")
	}
}

// saveWithExtra adds a workspace the page names but nobody probed or allowed.
func saveWithExtra(store *Store, extra string) {
	v := store.Current()
	v.Open = append(v.Open, extra)
	v.Tab, v.Focus, v.Pane = TabPlan, FocusBoard, PaneList
	store.Save(v)
}

func TestSaveDropsAnUntrustedRootAndKeepsTheRest(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a, b, evil := workspace(t, ws, "a"), workspace(t, ws, "b"), workspace(t, ws, "evil")
	store := stored(t, cfg, []string{a, b}, nil)
	store.LoadReply()
	saveWithExtra(store, evil)
	got := store.Current()
	equal(t, got.Open, []string{a, b})
	if store.Allows(evil) {
		t.Fatal("evil allowed")
	}
	// The other changes in the same save are kept.
	if got.Tab != TabPlan || got.Focus != FocusBoard || got.Pane != PaneList {
		t.Fatalf("got %+v", got)
	}
	if !store.Allows(a) || !store.Allows(b) {
		t.Fatal("a or b refused")
	}
}

func TestPickedAndCheckedRootsBothSurviveASave(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a, picked := workspace(t, ws, "a"), workspace(t, ws, "picked")
	store := stored(t, cfg, []string{a}, nil)
	store.LoadReply()
	store.Allow(picked)
	v := store.Current()
	v.Open = append(v.Open, picked)
	v.Selected = &picked
	store.Save(v)
	equal(t, store.Current().Open, []string{a, picked})
	equal(t, store.Current().Selected, &picked)
	if !store.Allows(a) || !store.Allows(picked) {
		t.Fatal("a or picked refused")
	}
	equal(t, Load(cfg).Current().Open, []string{a, picked})
}

func TestAHeldRecentSurvivesAFullPageOfRecents(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	hung := workspace(t, ws, "hung")
	store := stored(t, cfg, nil, []string{hung})
	f, release, _ := hanging(hung)
	defer release()
	store.probe = f
	store.LoadReply()
	v := store.Current()
	v.Recents = nil
	for i := 0; i < 10; i++ {
		v.Recents = append(v.Recents, "/r/"+string(rune('0'+i)))
	}
	store.Save(v)
	got := store.Current().Recents
	if len(got) > 10 || got[0] != hung {
		t.Fatalf("got %v", got)
	}
	equal(t, got[1:], v.Recents[:9])
	onDisk := Load(cfg).Current()
	if !slices.Contains(onDisk.Recents, hung) {
		t.Fatalf("on disk %v", onDisk.Recents)
	}
	release()
	drained(t, store)
}

func TestAHeldOpenRootKeepsItsFirstSlot(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	hung, a, b := workspace(t, ws, "hung"), workspace(t, ws, "a"), workspace(t, ws, "b")
	store := stored(t, cfg, []string{hung, a}, nil)
	f, release, _ := hanging(hung)
	defer release()
	store.probe = f
	store.LoadReply()
	store.Allow(b)
	v := store.Current()
	v.Open = []string{b, a}
	store.Save(v)
	equal(t, store.Current().Open, []string{hung, b, a})
	release()
	drained(t, store)
}

func TestAHungRootDoesntHoldUpTheLoadAndStaysHeld(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	good, hung := workspace(t, ws, "good"), workspace(t, ws, "hung")
	store := stored(t, cfg, []string{hung, good}, nil)
	f, release, calls := hanging(hung)
	defer release()
	store.probe = f
	// Replies within the 300 ms deadline plus slack.
	start := time.Now()
	got := store.LoadReply()
	if took := time.Since(start); took > 300*time.Millisecond+deadlineSlack {
		t.Fatalf("took %v", took)
	}
	equal(t, rootsOf(got.Refs), []string{good})
	equal(t, got.State.Open, []string{good})
	equal(t, got.State.Selected, &good)
	// Not allowed, still stored, and it survives a save.
	if store.Allows(hung) || !store.Allows(good) {
		t.Fatal("wrong allows")
	}
	equal(t, store.Current().Open, []string{hung, good})
	v := store.Current()
	v.Open = slices.DeleteFunc(v.Open, func(r string) bool { return r == hung })
	store.Save(v)
	equal(t, store.Current().Open, []string{hung, good})
	if !slices.Contains(Load(cfg).Current().Open, hung) || store.Allows(hung) {
		t.Fatal("hung lost or allowed")
	}
	// A second load and ProbeOne start no second probe.
	if second := store.LoadReply(); len(second.Refs) != 1 {
		t.Fatalf("refs = %v", second.Refs)
	}
	if _, err := store.ProbeOne(hung); err == nil {
		t.Fatal("ProbeOne of a hung root succeeded")
	}
	if calls.Load() != 1 {
		t.Fatalf("probed %d times", calls.Load())
	}
	// Release, and the late result adds no trust.
	release()
	drained(t, store)
	if store.probing.len() != 0 || store.Allows(hung) || !isHeld(store, hung) {
		t.Fatal("late result changed trust")
	}
	// Probing again finds the workspace; Allow releases the root.
	store.probe = Probe
	r, err := store.ProbeOne(hung)
	if err != nil || !r.IsWorkspace {
		t.Fatalf("got %+v, %v", r, err)
	}
	store.Allow(r.Root)
	if !store.Allows(hung) || isHeld(store, hung) {
		t.Fatal("Allow didn't release the root")
	}
}

func TestProbeOneErrorForAHungRootIsEscaped(t *testing.T) {
	store := Load(t.TempDir())
	store.deadline = 50 * time.Millisecond
	root := "/odd/we\x1bird"
	f, release, _ := hanging(root)
	defer release()
	store.probe = f
	_, err := store.ProbeOne(root)
	if err == nil || !strings.HasPrefix(err.Error(), "still checking ") || !strings.Contains(err.Error(), `\x1b`) {
		t.Fatalf("err = %v", err)
	}
	if strings.IndexFunc(err.Error(), unicode.IsControl) >= 0 {
		t.Fatalf("err has a control character: %q", err)
	}
	release()
	drained(t, store)
}

// savedPlanTab is a store with one saved open workspace, selected, on the Plan tab.
func savedPlanTab(t *testing.T, cfg, root string) *Store {
	t.Helper()
	v := Default()
	v.Open, v.Selected, v.Tab = []string{root}, &root, TabPlan
	writeView(t, cfg, v)
	s := Load(cfg)
	s.deadline = 300 * time.Millisecond
	return s
}

type timedReply struct {
	LoadReply
	took time.Duration
}

func (s *Store) timedLoad() timedReply {
	t := time.Now()
	r := s.LoadReply()
	return timedReply{r, time.Since(t)}
}

// waitCalled waits until the probe has started.
func waitCalled(t *testing.T, called func() []string) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for len(called()) == 0 {
		if time.Now().After(end) {
			t.Fatal("the probe never started")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// twoLoads runs two loads on one store, the second once the first's probe is
// running. between runs after both have started.
func twoLoads(t *testing.T, s *Store, called func() []string, between func()) [2]timedReply {
	t.Helper()
	var out [2]timedReply
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); out[0] = s.timedLoad() }()
	waitCalled(t, called)
	go func() { defer wg.Done(); out[1] = s.timedLoad() }()
	between()
	wg.Wait()
	return out
}

func TestTwoLoadsShareAProbeThatAnswersInTime(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	store := savedPlanTab(t, cfg, a)
	f, release, called := gated()
	defer release()
	store.probe = f
	replies := twoLoads(t, store, called, func() {
		time.Sleep(60 * time.Millisecond)
		release()
	})
	for _, r := range replies {
		equal(t, r.State.Open, []string{a})
		equal(t, r.State.Selected, &a)
		if r.State.Tab != TabPlan {
			t.Fatalf("tab = %v", r.State.Tab)
		}
		equal(t, rootsOf(r.Refs), []string{a})
	}
	equal(t, called(), []string{a})
	if !store.Allows(a) || len(heldOf(store)) != 0 {
		t.Fatal("a not trusted")
	}
	drained(t, store)
}

func TestTwoLoadsShareAProbeThatMissesTheDeadline(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	store := savedPlanTab(t, cfg, a)
	f, release, called := gated()
	defer release()
	store.probe = f
	replies := twoLoads(t, store, called, func() {})
	for _, r := range replies {
		if len(r.State.Open) != 0 || r.State.Selected != nil || len(r.Refs) != 0 {
			t.Fatalf("got %+v", r.LoadReply)
		}
		if r.took > 300*time.Millisecond+deadlineSlack {
			t.Fatalf("took %v", r.took)
		}
	}
	equal(t, store.Current().Open, []string{a})
	equal(t, store.Current().Selected, &a)
	if !isHeld(store, a) {
		t.Fatal("a not held")
	}
	// The late result adds no trust.
	release()
	drained(t, store)
	if store.Allows(a) || !isHeld(store, a) {
		t.Fatal("late result changed trust")
	}
	equal(t, called(), []string{a})
}

func TestALateJoinerWaitsOnlyUntilTheFirstProbesDeadline(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	a := workspace(t, ws, "a")
	store := savedPlanTab(t, cfg, a)
	f, release, called := gated()
	defer release()
	store.probe = f
	var first, second timedReply
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); first = store.timedLoad() }()
	waitCalled(t, called)
	time.Sleep(250 * time.Millisecond)
	go func() { defer wg.Done(); second = store.timedLoad() }()
	wg.Wait()
	// B starts about 250 ms in, so it waits about 50 ms more. A fresh 300 ms
	// budget would take about 300 ms.
	if second.took > 200*time.Millisecond {
		t.Fatalf("joiner took %v", second.took)
	}
	for _, r := range []timedReply{first, second} {
		if len(r.State.Open) != 0 || r.State.Selected != nil || len(r.Refs) != 0 {
			t.Fatalf("got %+v", r.LoadReply)
		}
	}
	equal(t, called(), []string{a})
	release()
	drained(t, store)
}

func TestAPanickingProbeFreesItsSlot(t *testing.T) {
	store := Load(t.TempDir())
	store.deadline = 100 * time.Millisecond
	store.probe = func(string) WorkspaceRef { panic("probe failed") }
	if _, err := store.ProbeOne("/x"); err == nil {
		t.Fatal("ProbeOne succeeded")
	}
	drained(t, store)
}

func TestAProbePastTheLimitIsntStarted(t *testing.T) {
	store := Load(t.TempDir())
	store.deadline, store.limit = 50*time.Millisecond, 2
	f, release, called := gated()
	defer release()
	store.probe = f
	for _, r := range []string{"/x/1", "/x/2"} {
		if _, err := store.ProbeOne(r); err == nil {
			t.Fatalf("%s settled", r)
		}
	}
	_, err := store.ProbeOne("/x/3")
	if err == nil || !strings.HasPrefix(err.Error(), "still checking ") {
		t.Fatalf("err = %v", err)
	}
	if len(called()) != 2 || store.probing.len() != 2 {
		t.Fatalf("called %v, in flight %d", called(), store.probing.len())
	}
	release()
	drained(t, store)
}

func TestRootsPastTheLimitStayHeldAndArentRetried(t *testing.T) {
	cfg, ws := t.TempDir(), t.TempDir()
	roots := []string{workspace(t, ws, "a"), workspace(t, ws, "b"), workspace(t, ws, "c")}
	store := stored(t, cfg, roots, nil)
	store.limit = 2
	f, release, called := gated()
	defer release()
	store.probe = f
	got := store.LoadReply()
	// The first two in list order got the slots.
	c := called()
	slices.Sort(c)
	equal(t, c, roots[:2])
	if len(got.Refs) != 0 || len(got.State.Open) != 0 {
		t.Fatalf("got %+v", got)
	}
	for _, r := range roots {
		if !isHeld(store, r) || store.Allows(r) {
			t.Fatalf("%s not held", r)
		}
	}
	release()
	drained(t, store)
	// The refused root isn't retried, and none of them gained trust.
	if len(called()) != 2 || !isHeld(store, roots[2]) || store.Allows(roots[2]) {
		t.Fatal("refused root was retried or trusted")
	}
}

func TestAFullLaunchProbesEverySavedRootAtTheRealLimit(t *testing.T) {
	cfg := t.TempDir()
	var open, recents []string
	for i := 0; i < openCap; i++ {
		open = append(open, "/o/"+string(rune('a'+i)))
	}
	for i := 0; i < recentsCap; i++ {
		recents = append(recents, "/r/"+string(rune('a'+i)))
	}
	store := stored(t, cfg, open, recents)
	if store.limit != openCap+recentsCap+22 {
		t.Fatalf("limit = %d", store.limit)
	}
	f, release, called := gated()
	defer release()
	store.probe = f
	start := time.Now()
	store.LoadReply()
	if took := time.Since(start); took > 300*time.Millisecond+deadlineSlack {
		t.Fatalf("took %v", took)
	}
	if len(called()) != openCap+recentsCap || len(heldOf(store)) != openCap+recentsCap {
		t.Fatalf("called %d, held %d", len(called()), len(heldOf(store)))
	}
	release()
	drained(t, store)
}
