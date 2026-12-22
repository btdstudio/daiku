package forecast

import (
	"math"
	"math/rand/v2"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// days is a daily sample of active days, of which ships shipped one build each.
func days(active, ships int) []int {
	d := make([]int, active)
	for i := range ships {
		d[i] = 1
	}
	return d
}

func ok(t *testing.T) func(Result, error) Result {
	return func(r Result, err error) Result {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
}

func wantError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want one naming %q", parts)
		return
	}
	if kind, _ := errs.KindOf(err); kind != "Forecast" {
		t.Errorf("error %v has kind %q, want Forecast", err, kind)
	}
	for _, p := range append(parts, "; ") {
		if !strings.Contains(err.Error(), p) {
			t.Errorf("error %q lacks %q", err, p)
		}
	}
}

func TestWorkedExamples(t *testing.T) {
	for _, c := range []struct {
		name string
		got  Result
		want Result
	}{
		{"likely 8", ok(t)(FromJudgment(8, nil)),
			Result{Range: Range{4, 8, 16}, Basis: BasisJudgment, Scale: 1}},
		{"likely 5", ok(t)(FromJudgment(5, nil)),
			Result{Range: Range{2, 5, 10}, Basis: BasisJudgment, Scale: 1}},
		{"one a day, 3 tickets", ok(t)(FromHistory(3, 10, days(10, 10), nil)),
			Result{Range: Range{3, 3, 4}, Basis: BasisHistory, Shipped: 10, Scale: 1}},
	} {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, c.got, c.want)
		}
	}
}

func TestRatios(t *testing.T) {
	scale := math.Exp(2 * math.Log(0.5) / 5)
	r := ok(t)(FromJudgment(8, []float64{0.5, 0.5}))
	if r.Range != (Range{3, 6, 13}) || math.Abs(r.Scale-scale) > 1e-12 || math.Abs(r.Scale-0.758) > 0.001 {
		t.Errorf("ratios of 0.5: %+v", r)
	}
	// 16^(4/(4+3)) = 4.87..., so 4, 8 and 16 become 19.50, 39.01 and 78.02.
	r = ok(t)(FromJudgment(8, []float64{16, 16, 16, 16}))
	if r.Range != (Range{19, 39, 79}) {
		t.Errorf("ratios above 1: %+v", r)
	}
	// History scales after the extra day: 3, 3, 4 times 2.
	r = ok(t)(FromHistory(3, 10, days(10, 10), []float64{16}))
	if r.Range != (Range{6, 6, 8}) || math.Abs(r.Scale-2) > 1e-12 {
		t.Errorf("history with a ratio: %+v", r)
	}
	// Whole results a hair off by floating point stay whole: 4, 8, 16 times 0.5.
	if r = ok(t)(FromJudgment(8, []float64{1.0 / 16})); r.Range != (Range{2, 4, 8}) {
		t.Errorf("ratio of 1/16: %+v", r)
	}
	// Nothing goes below 1 day.
	for _, ratios := range [][]float64{nil, {1e-300}, {math.SmallestNonzeroFloat64}} {
		r = ok(t)(FromJudgment(1, ratios))
		if r.Low != 1 || r.Likely != 1 || r.High < 1 {
			t.Errorf("ratios %v: %+v", ratios, r)
		}
	}
}

func TestEnough(t *testing.T) {
	for _, c := range []struct {
		shipped, active int
		want            bool
	}{{10, 10, true}, {9, 10, false}, {10, 9, false}, {11, 11, true}} {
		if got := Enough(c.shipped, days(c.active, c.shipped-1)); got != c.want {
			t.Errorf("Enough(%d, %d days) = %v", c.shipped, c.active, got)
		}
	}
}

func TestEstimatePicksTheBasis(t *testing.T) {
	req := Request{
		Tickets: 3, LikelyDays: 8, Shipped: 10, Daily: days(10, 10),
		HistoryRatios: []float64{16}, JudgmentRatios: []float64{1.0 / 16},
	}
	want := Result{Range: Range{6, 6, 8}, Basis: BasisHistory, Shipped: 10}
	got := ok(t)(Estimate(req))
	got.Scale = 0
	if got != want {
		t.Errorf("10 and 10: %+v, want %+v", got, want)
	}
	for name, change := range map[string]func(*Request){
		"9 builds": func(r *Request) { r.Shipped = 9 },
		"9 days":   func(r *Request) { r.Daily = days(9, 9) },
	} {
		r := req
		change(&r)
		got := ok(t)(Estimate(r))
		got.Scale = 0
		if want := (Result{Range: Range{2, 4, 8}, Basis: BasisJudgment}); got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
		_, err := FromHistory(r.Tickets, r.Shipped, r.Daily, nil)
		wantError(t, err, "shipped", "active days")
	}
	// The other basis's ratios and inputs aren't looked at.
	r := req
	r.LikelyDays, r.JudgmentRatios = 0, []float64{-1}
	ok(t)(Estimate(r))
	r = req
	r.Shipped, r.Tickets, r.HistoryRatios = 9, 0, []float64{-1}
	ok(t)(Estimate(r))
	// Judgment with no likely days is an error.
	_, err := Estimate(Request{Tickets: 3})
	wantError(t, err, "likely days", "0")
}

func TestPercentilesByHand(t *testing.T) {
	// Half the days ship one build, so one ticket is done after d days with
	// probability 1 - 0.5^d.
	got, err := Percentiles(1, []int{0, 1})
	if err != nil || got != (Range{1, 1, 4}) {
		t.Errorf("Percentiles = %+v, %v, want {1 1 4}", got, err)
	}
	// A day can ship more than is left.
	got, err = Percentiles(3, []int{math.MaxInt})
	if err != nil || got != (Range{1, 1, 1}) {
		t.Errorf("Percentiles = %+v, %v, want {1 1 1}", got, err)
	}
}

func TestInputErrors(t *testing.T) {
	sample := days(10, 10)
	for _, c := range []struct {
		tickets int
		daily   []int
		parts   []string
	}{
		{0, sample, []string{"tickets", "0"}},
		{-2, sample, []string{"tickets", "-2"}},
		{1001, sample, []string{"tickets", "1001", "1000"}},
		{1, make([]int, 10), []string{"every", "nothing"}},
		{1, nil, []string{"nothing"}},
		{1, []int{1, -3}, []string{"daily", "-3"}},
	} {
		_, err := Percentiles(c.tickets, c.daily)
		wantError(t, err, c.parts...)
		if len(c.daily) == 10 {
			_, err = FromHistory(c.tickets, 10, c.daily, nil)
			wantError(t, err, c.parts...)
		}
	}
	for _, likely := range []int{0, -1, 10001} {
		_, err := FromJudgment(likely, nil)
		wantError(t, err, "likely days")
	}
	for name, bad := range map[string]float64{"0": 0, "-0.5": -0.5, "+Inf": math.Inf(1), "-Inf": math.Inf(-1), "NaN": math.NaN()} {
		_, err := FromJudgment(8, []float64{1, bad})
		wantError(t, err, "ratio", name)
		_, err = FromHistory(3, 10, sample, []float64{bad})
		wantError(t, err, "ratio", name)
	}
}

func TestLimits(t *testing.T) {
	// 1000 tickets at one a day: 1000, 1000 and 1001.
	if r := ok(t)(FromHistory(1000, 10, days(10, 10), nil)); r.Range != (Range{1000, 1000, 1001}) {
		t.Errorf("1000 tickets: %+v", r)
	}
	// High is 200% of likely, so 5000 is the most with no ratios.
	if r := ok(t)(FromJudgment(5000, nil)); r.High != 10000 {
		t.Errorf("likely 5000: %+v", r)
	}
	_, err := FromJudgment(5001, nil)
	wantError(t, err, "10002", "10000")
	// Scaled down by a half, the largest likely days fits.
	if r := ok(t)(FromJudgment(10000, []float64{1.0 / 16})); r.Range != (Range{2500, 5000, 10000}) {
		t.Errorf("likely 10000, halved: %+v", r)
	}
	_, err = FromJudgment(10001, []float64{1.0 / 16})
	wantError(t, err, "likely days", "10001", "10000")
	// A scale too large to turn into days.
	huge := []float64{math.MaxFloat64, math.MaxFloat64, math.MaxFloat64}
	_, err = FromJudgment(8, huge)
	wantError(t, err, "10000")
	_, err = FromHistory(3, 10, days(10, 10), huge)
	wantError(t, err, "10000")
}

func TestFromPieces(t *testing.T) {
	// One build a day on half the days, so each count has its own range.
	daily, ratios := days(20, 10), []float64{1.5}
	for _, c := range []struct{ low, mid, high int }{{5, 8, 10}, {5, 6, 6}, {7, 7, 7}, {1, 501, 1000}} {
		one := func(tickets int) Result { return ok(t)(FromHistory(tickets, 12, daily, ratios)) }
		low, mid, high := one(c.low), one(c.mid), one(c.high)
		want := Result{
			Range: Range{low.Low, mid.Likely, high.High},
			Basis: BasisHistory, Shipped: 12, Scale: low.Scale,
		}
		if got := ok(t)(FromPieces(c.low, c.high, 12, daily, ratios)); got != want {
			t.Errorf("%d-%d: %+v, want %+v", c.low, c.high, got, want)
		}
	}
}

func TestFromPiecesErrors(t *testing.T) {
	for _, c := range []struct {
		low, high int
		parts     []string
	}{
		{10, 5, []string{"piece", "10-5"}},
		{0, 5, []string{"piece", "0-5"}},
		{-3, -3, []string{"piece", "-3--3"}},
		{5, 1001, []string{"1001", "1000"}},
	} {
		_, err := FromPieces(c.low, c.high, 10, days(10, 10), nil)
		wantError(t, err, c.parts...)
	}
	_, err := FromPieces(5, 10, 9, days(10, 9), nil)
	wantError(t, err, "shipped", "active days")
}

func TestRepeats(t *testing.T) {
	daily := []int{0, 0, 3, 1, 0, 2, 1, 1, 0, 5, 0, 2}
	req := Request{Tickets: 25, Shipped: 15, Daily: daily, HistoryRatios: []float64{0.7, 1.9, 1.1}}
	want := ok(t)(Estimate(req))
	plain, err := Percentiles(25, daily)
	if err != nil {
		t.Fatal(err)
	}
	rnd := rand.New(rand.NewPCG(1, 2))
	for range 100 {
		req.Daily = slices.Clone(daily)
		rnd.Shuffle(len(req.Daily), func(i, j int) { req.Daily[i], req.Daily[j] = req.Daily[j], req.Daily[i] })
		before := slices.Clone(req.Daily)
		if got := ok(t)(Estimate(req)); got != want {
			t.Fatalf("Daily %v: %+v, want %+v", before, got, want)
		}
		if got, err := Percentiles(25, req.Daily); err != nil || got != plain {
			t.Fatalf("Daily %v: %+v, %v, want %+v", before, got, err, plain)
		}
		if !reflect.DeepEqual(req.Daily, before) {
			t.Fatal("Daily was changed")
		}
	}
}

// underRace reports whether the test binary was built with -race, which makes
// arithmetic many times slower.
func underRace() bool {
	info, ok := debug.ReadBuildInfo()
	return ok && slices.Contains(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"})
}

func TestSpeed(t *testing.T) {
	if testing.Short() || underRace() {
		t.Skip("timed without -short and -race")
	}
	start := time.Now()
	if _, err := Percentiles(1000, days(1000, 10)); err != nil {
		t.Fatal(err)
	}
	took := time.Since(start)
	t.Logf("took %v", took)
	if took > 2*time.Second {
		t.Errorf("took %v, want under 2s", took)
	}
}
