package history

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
)

// The workspace in testdata/invented is made up. The numbers below come from one
// run of the Python backtest of the estimation method, which is not part of this
// repo: its samples, dist and pct functions, unchanged, on the events of the app
// repo's builds, with days two hours east of UTC. No cumulative probability
// there is within 0.0003 of 0.10, 0.50 or 0.90, so its lack of a tolerance does
// not matter.
var (
	backtestShipped = 17
	backtestDaily   = []int{1, 2, 0, 0, 1, 3, 1, 0, 2, 0, 1, 2, 1, 2, 0, 1}
	backtestRanges  = map[int]forecast.Range{ // by tickets
		1:  {Low: 1, Likely: 1, High: 2},
		5:  {Low: 3, Likely: 5, High: 8},
		10: {Low: 7, Likely: 9, High: 13},
		20: {Low: 15, Likely: 19, High: 24},
		40: {Low: 32, Likely: 38, High: 45},
	}
)

func TestAgreesWithTheBacktest(t *testing.T) {
	h := load(t, "testdata/invented", "app", time.FixedZone("UTC+2", 2*60*60))
	if h.Shipped != backtestShipped || !reflect.DeepEqual(h.Daily, backtestDaily) {
		t.Fatalf("Shipped %d, Daily %v; want %d, %v", h.Shipped, h.Daily, backtestShipped, backtestDaily)
	}
	for tickets, want := range backtestRanges {
		got, err := forecast.Percentiles(tickets, h.Daily)
		if err != nil || got != want {
			t.Errorf("%d tickets: %v, %v, want %v", tickets, got, err, want)
		}
		r, err := forecast.FromHistory(tickets, h.Shipped, h.Daily, nil)
		want.High++
		if err != nil || r.Range != want || r.Basis != "history" || r.Shipped != backtestShipped {
			t.Errorf("%d tickets from history: %+v, %v, want %v", tickets, r, err, want)
		}
	}
}

// TestEstimateIgnoresOtherRepos checks AC3 and AC11 through the two packages: a
// repo with 9 shipped builds gets judgment, whatever the other repo holds.
func TestEstimateIgnoresOtherRepos(t *testing.T) {
	var state, log strings.Builder
	state.WriteString(`{"changes":{`)
	// app: 9 shipped builds over 10 active days (the last one a created line).
	for i := range 9 {
		fmt.Fprintf(&state, `"S-%d":{"loop":"build","repos":["app"]},`, 9100+i)
		fmt.Fprintf(&log, "- 2001-03-%02dT10:00:00.000Z S-%d: ship → complete\n", 1+i, 9100+i)
	}
	state.WriteString(`"S-9109":{"loop":"build","repos":["app"]},`)
	log.WriteString("- 2001-03-10T10:00:00.000Z S-9109: created\n")
	// web: 20 shipped builds over 20 active days.
	for i := range 20 {
		fmt.Fprintf(&state, `"S-%d":{"loop":"build","repos":["web"]},`, 9200+i)
		fmt.Fprintf(&log, "- 2001-03-%02dT10:00:00.000Z S-%d: ship → complete\n", 1+i, 9200+i)
	}
	state.WriteString(`"1-plan":{"loop":"plan","repos":["app"]}}}`)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "STATE.json"), []byte(state.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "LOG.md"), []byte(log.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		repo    string
		basis   forecast.Basis
		shipped int
	}{
		{"app", "judgment", 0},
		{"web", "history", 20},
	} {
		h := load(t, root, c.repo, time.UTC)
		r, err := forecast.Estimate(forecast.Request{
			Tickets: 3, LikelyDays: 8, Shipped: h.Shipped, Daily: h.Daily,
		})
		if err != nil || r.Basis != c.basis || r.Shipped != c.shipped {
			t.Errorf("%s: %+v, %v, want basis %s with %d shipped", c.repo, r, err, c.basis, c.shipped)
		}
	}
	if h := load(t, root, "app", time.UTC); h.Shipped != 9 || len(h.Daily) != 10 {
		t.Errorf("app: Shipped %d, Daily %v; want 9 shipped over 10 days", h.Shipped, h.Daily)
	}
}
