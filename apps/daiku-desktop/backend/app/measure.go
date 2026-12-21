//go:build measure

package app

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/btdstudio/daiku/internal/text"
)

// Measuring is true in a measure build: isolated stores and a real close.
const Measuring = true

// measureFallback is how long after the first status data the app waits for a
// painted frame before it reports "ready <ms> timer". scripts/cold-start.sh caps
// a run at 10 s: keep that cap well above this plus start-up.
const measureFallback = 3 * time.Second

// Seams, swapped by tests.
var (
	measureOut   io.Writer = os.Stdout
	measureErr   io.Writer = os.Stderr
	measureExit            = os.Exit
	measureNow             = time.Now
	measureAfter           = time.AfterFunc
	measureStdin io.Reader = os.Stdin
)

// finished is set by whichever of ready or failed ends the run first.
var finished atomic.Bool

// stayMode reports whether this run stays up after ready, read once. A var so
// tests can swap it.
var stayMode = sync.OnceValue(func() bool {
	v, ok := os.LookupEnv("DAIKU_APP_MEASURE_STAY")
	return stays(v, ok)
})

// readyLine is "ready <epoch-ms> <source>", where source is raf or timer.
func readyLine(ms int64, source string) string {
	return fmt.Sprintf("ready %d %s", ms, source)
}

// failedLine is the stderr line for a failed ready. The reason comes from the
// page, so it is escaped.
func failedLine(reason string) string {
	return "measure: " + text.Display(reason, text.Document)
}

// reportLines splits page text into stdout lines, each escaped.
func reportLines(s string) []string {
	var out []string
	for line := range strings.Lines(s) {
		line = strings.TrimSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\r")
		out = append(out, text.Display(line, text.Document))
	}
	return out
}

// stays is true for DAIKU_APP_MEASURE_STAY set to exactly "1".
func stays(v string, ok bool) bool { return ok && v == "1" }

// claim is true for the first caller on f only.
func claim(f *atomic.Bool) bool { return f.CompareAndSwap(false, true) }

// finish prints the ready line and exits, unless the run already finished or
// stays up.
func finish(source string) {
	if !claim(&finished) {
		return
	}
	fmt.Fprintln(measureOut, readyLine(measureNow().UnixMilli(), source))
	if !stayMode() {
		measureExit(0)
	}
}

// MeasureRoot returns the workspace to open at start: the value of
// DAIKU_APP_MEASURE_ROOT, or nil when unset.
func (d *Desktop) MeasureRoot() *string {
	v, ok := os.LookupEnv("DAIKU_APP_MEASURE_ROOT")
	if !ok {
		return nil
	}
	return &v
}

// MeasureShown is called when the first status data is on screen. It starts the
// fallback: if no frame paints within measureFallback, it reports ready from the
// timer. It runs in Go because the webview may throttle page timers.
func (d *Desktop) MeasureShown() {
	measureAfter(measureFallback, func() { finish("timer") })
}

// MeasureReady is called once a painted frame shows the workspace: it prints
// "ready <epoch-ms> raf" and exits.
func (d *Desktop) MeasureReady() { finish("raf") }

// MeasureFailed is called when the page can't signal ready: it writes the
// reason to stderr and exits 1.
func (d *Desktop) MeasureFailed(reason string) {
	if !claim(&finished) {
		return
	}
	fmt.Fprintln(measureErr, failedLine(reason))
	measureExit(1)
}

// MeasureReport prints a probe report to stdout, one escaped line each.
func (d *Desktop) MeasureReport(s string) {
	for _, line := range reportLines(s) {
		fmt.Fprintln(measureOut, line)
	}
}

// StartMeasure, in stay mode, emits "measure-probe" for each line on stdin until
// EOF or a read error. It carries frame-time statistics only, never terminal
// data.
func StartMeasure(d *Desktop) {
	if !stayMode() {
		return
	}
	in := measureStdin
	go func() {
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			if d != nil && d.emit != nil {
				d.emit("measure-probe")
			}
		}
	}()
}
