package ptyx

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a Pty that records call order and timing. TreeAlive reports true
// until aliveFor has passed since Hangup (forever when aliveFor < 0).
type fake struct {
	mu       sync.Mutex
	calls    []string
	hangupAt time.Time
	aliveFor time.Duration
}

func (f *fake) rec(s string) { f.mu.Lock(); f.calls = append(f.calls, s); f.mu.Unlock() }
func (f *fake) order() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.calls, ",")
}

func (f *fake) Read([]byte) (int, error)    { return 0, nil }
func (f *fake) Write(b []byte) (int, error) { return len(b), nil }
func (f *fake) Close() error                { f.rec("Close"); return nil }
func (f *fake) Resize(uint16, uint16) error { return nil }
func (f *fake) Redraw() error               { return nil }
func (f *fake) Hangup() error {
	f.mu.Lock()
	f.hangupAt = time.Now()
	f.calls = append(f.calls, "Hangup")
	f.mu.Unlock()
	return nil
}
func (f *fake) Kill() error { f.rec("Kill"); return nil }
func (f *fake) TreeAlive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.aliveFor < 0 || time.Since(f.hangupAt) < f.aliveFor
}
func (f *fake) Wait() (Exit, error) { f.rec("Wait"); return Exit{}, nil }
func (f *fake) Pid() int            { return 1 }

func TestEndGrace(t *testing.T) {
	if EndGrace != 400*time.Millisecond {
		t.Fatalf("EndGrace = %v, want 400ms", EndGrace)
	}
}

func TestEndStopsWhenTheTreeIsGone(t *testing.T) {
	f := &fake{aliveFor: 0}
	start := time.Now()
	End(f, 2*time.Second)
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Fatalf("End took %v with the tree already gone", d)
	}
	if got, want := f.order(), "Hangup,Kill,Wait,Close"; got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

func TestEndKillsAfterTheGrace(t *testing.T) {
	grace := 200 * time.Millisecond
	f := &fake{aliveFor: -1}
	start := time.Now()
	End(f, grace)
	d := time.Since(start)
	if d < grace-50*time.Millisecond || d > time.Second {
		t.Fatalf("End took %v, want about %v", d, grace)
	}
	if got, want := f.order(), "Hangup,Kill,Wait,Close"; got != want {
		t.Fatalf("calls = %s, want %s", got, want)
	}
}

func TestEndAllSharesOneGrace(t *testing.T) {
	grace := 300 * time.Millisecond
	gone, stuck := &fake{aliveFor: 0}, &fake{aliveFor: -1}
	start := time.Now()
	EndAll([]Pty{gone, stuck}, grace)
	d := time.Since(start)
	if d < grace-50*time.Millisecond || d > grace+250*time.Millisecond {
		t.Fatalf("EndAll took %v, want about one grace (%v)", d, grace)
	}
	for i, f := range []*fake{gone, stuck} {
		if got, want := f.order(), "Hangup,Kill,Wait,Close"; got != want {
			t.Fatalf("fake %d calls = %s, want %s", i, got, want)
		}
	}
}

func TestSharedFilesHaveNoUnixCalls(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	banned := []string{"creack/pty", "syscall.Kill", "Killpg", "TIOCGPGRP"}
	checked := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_unix.go") || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		for _, s := range banned {
			if strings.Contains(string(b), s) {
				t.Errorf("%s mentions %q", f, s)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no shared files checked")
	}
}
