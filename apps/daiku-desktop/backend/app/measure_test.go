//go:build measure

package app

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakes struct {
	out, err bytes.Buffer
	exits    []int
	after    func()
}

// measureOnlyMethods are the Desktop methods only a measure build has.
var measureOnlyMethods = []string{"MeasureFailed", "MeasureReady", "MeasureReport", "MeasureShown"}

// swap replaces the seams and resets the run state. The test's cleanup restores them.
func swap(t *testing.T, stay bool) *fakes {
	t.Helper()
	f := &fakes{}
	oOut, oErr, oIn, oExit, oNow, oAfter, oStay := measureOut, measureErr, measureStdin, measureExit, measureNow, measureAfter, stayMode
	measureOut, measureErr = &f.out, &f.err
	measureExit = func(c int) { f.exits = append(f.exits, c) }
	measureNow = func() time.Time { return time.UnixMilli(42) }
	measureAfter = func(_ time.Duration, fn func()) *time.Timer { f.after = fn; return nil }
	stayMode = func() bool { return stay }
	finished.Store(false)
	t.Cleanup(func() {
		measureOut, measureErr, measureStdin, measureExit, measureNow, measureAfter, stayMode = oOut, oErr, oIn, oExit, oNow, oAfter, oStay
		finished.Store(false)
	})
	return f
}

func TestReadyLine(t *testing.T) {
	if got := readyLine(42, "raf"); got != "ready 42 raf" {
		t.Errorf("got %q", got)
	}
	if got := readyLine(42, "timer"); got != "ready 42 timer" {
		t.Errorf("got %q", got)
	}
}

func TestFailedLineEscapes(t *testing.T) {
	got := failedLine("bad\x1b[31m\u202e")
	if !strings.HasPrefix(got, "measure: ") {
		t.Errorf("prefix: %q", got)
	}
	if strings.ContainsAny(got, "\x1b\u202e") {
		t.Errorf("not escaped: %q", got)
	}
}

func TestReportLines(t *testing.T) {
	got := reportLines("probe a\r\nprobe b\n")
	if want := []string{"probe a", "probe b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	got = reportLines("a\nbad\x1b[31m")
	if len(got) != 2 || strings.Contains(got[1], "\x1b") {
		t.Errorf("got %q", got)
	}
	if got := reportLines(""); len(got) != 0 {
		t.Errorf("empty: %q", got)
	}
}

func TestStays(t *testing.T) {
	if !stays("1", true) {
		t.Error(`"1" must stay`)
	}
	for _, v := range []string{"", "true", "01", "0"} {
		if stays(v, true) {
			t.Errorf("%q must not stay", v)
		}
	}
	if stays("1", false) {
		t.Error("unset must not stay")
	}
}

func TestClaimOnce(t *testing.T) {
	var f atomic.Bool
	if !claim(&f) || claim(&f) {
		t.Error("claim must succeed once")
	}
}

func TestReadyExits(t *testing.T) {
	f := swap(t, false)
	(&Desktop{}).MeasureReady()
	if f.out.String() != "ready 42 raf\n" {
		t.Errorf("out = %q", f.out.String())
	}
	if !reflect.DeepEqual(f.exits, []int{0}) {
		t.Errorf("exits = %v", f.exits)
	}
}

func TestReadyStaysUp(t *testing.T) {
	f := swap(t, true)
	(&Desktop{}).MeasureReady()
	if f.out.String() != "ready 42 raf\n" || len(f.exits) != 0 {
		t.Errorf("out = %q, exits = %v", f.out.String(), f.exits)
	}
}

func TestTimerPath(t *testing.T) {
	f := swap(t, false)
	d := &Desktop{}
	d.MeasureShown()
	if f.after == nil {
		t.Fatal("MeasureShown must arm the timer")
	}
	if f.out.Len() != 0 {
		t.Error("nothing prints before the timer fires")
	}
	f.after()
	if f.out.String() != "ready 42 timer\n" || !reflect.DeepEqual(f.exits, []int{0}) {
		t.Errorf("out = %q, exits = %v", f.out.String(), f.exits)
	}
	d.MeasureReady()
	if len(f.exits) != 1 {
		t.Errorf("a second finish must do nothing: %v", f.exits)
	}
}

func TestFailedExits(t *testing.T) {
	f := swap(t, false)
	(&Desktop{}).MeasureFailed("boom\x1b")
	if !strings.HasPrefix(f.err.String(), "measure: boom") || strings.Contains(f.err.String(), "\x1b") {
		t.Errorf("err = %q", f.err.String())
	}
	if !reflect.DeepEqual(f.exits, []int{1}) {
		t.Errorf("exits = %v", f.exits)
	}
}

func TestReadyAfterFailedDoesNothing(t *testing.T) {
	f := swap(t, false)
	d := &Desktop{}
	d.MeasureFailed("x")
	d.MeasureReady()
	if f.out.Len() != 0 || len(f.exits) != 1 {
		t.Errorf("out = %q, exits = %v", f.out.String(), f.exits)
	}
}

func TestReportPrints(t *testing.T) {
	f := swap(t, false)
	(&Desktop{}).MeasureReport("a\nb\x1b\n")
	lines := strings.Split(strings.TrimSuffix(f.out.String(), "\n"), "\n")
	if len(lines) != 2 || lines[0] != "a" || strings.Contains(f.out.String(), "\x1b") {
		t.Errorf("out = %q", f.out.String())
	}
}

func TestMeasureRoot(t *testing.T) {
	d := &Desktop{}
	t.Setenv("DAIKU_APP_MEASURE_ROOT", "/ws")
	if got := d.MeasureRoot(); got == nil || *got != "/ws" {
		t.Errorf("got %v", got)
	}
	// Setenv above restores the variable when the test ends.
	os.Unsetenv("DAIKU_APP_MEASURE_ROOT")
	if got := d.MeasureRoot(); got != nil {
		t.Errorf("unset: got %q, want nil", *got)
	}
}

func TestStartMeasureStay(t *testing.T) {
	swap(t, true)
	measureStdin = strings.NewReader("a\nb\n")
	var mu sync.Mutex
	var names []string
	done := make(chan struct{})
	d := &Desktop{emit: func(name string, _ ...any) bool {
		mu.Lock()
		defer mu.Unlock()
		names = append(names, name)
		if len(names) == 2 {
			close(done)
		}
		return true
	}}
	StartMeasure(d)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for two events")
	}
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(names, []string{"measure-probe", "measure-probe"}) {
		t.Errorf("names = %v", names)
	}
}

func TestStartMeasureNilEmit(t *testing.T) {
	swap(t, true)
	measureStdin = strings.NewReader("a\n")
	StartMeasure(&Desktop{})
	measureStdin = strings.NewReader("a\n")
	StartMeasure(nil)
}

type countReader struct{ n atomic.Int32 }

func (r *countReader) Read([]byte) (int, error) { r.n.Add(1); return 0, nil }

func TestStartMeasureNoStayReadsNothing(t *testing.T) {
	swap(t, false)
	r := &countReader{}
	measureStdin = r
	StartMeasure(&Desktop{emit: func(string, ...any) bool { return true }})
	time.Sleep(20 * time.Millisecond)
	if r.n.Load() != 0 {
		t.Error("stdin must not be read without stay mode")
	}
}
