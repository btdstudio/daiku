// Package forecast turns past work, or a person's judgment, into a range of work
// days, and work days into dates. It is pure arithmetic: it reads no clock and
// no files, and the same inputs give the same results.
package forecast

import (
	"fmt"
	"math"
	"slices"

	"github.com/btdstudio/daiku/internal/core/errs"
)

// Basis is what a range rests on.
type Basis string

const (
	BasisHistory  Basis = "history"
	BasisJudgment Basis = "judgment"
)

// Range is a low, likely and high number of work days.
type Range struct{ Low, Likely, High int }

// Request holds what Estimate picks a basis from.
type Request struct {
	Tickets                       int       // for history
	LikelyDays                    int       // for judgment
	Shipped                       int       // from history.History
	Daily                         []int     // from history.History
	HistoryRatios, JudgmentRatios []float64 // past actual / likely, by basis
}

// Result is a range and what it rests on.
type Result struct {
	Range
	Basis   Basis
	Shipped int     // builds the range rests on; 0 for judgment
	Scale   float64 // 1 with no ratios
}

const (
	minShipped    = 10
	minActiveDays = 10
	maxTickets    = 1000
	maxDays       = 10000
	// tolerance absorbs the last digits, which differ between processors.
	tolerance = 1e-9
	// negligible is skipped, so the table never holds subnormal numbers, which
	// are very slow on some processors. It is far below the tolerance.
	negligible = 1e-300
)

func invalid(format string, args ...any) error {
	return errs.New("Forecast", "daiku: "+fmt.Sprintf(format, args...))
}

// Enough reports whether there is enough past work to estimate from: daily holds
// one count for each active day.
func Enough(shipped int, daily []int) bool {
	return shipped >= minShipped && len(daily) >= minActiveDays
}

// Estimate works from history when there is enough of it, and from judgment
// otherwise. Only the inputs and ratios of that basis are used.
func Estimate(r Request) (Result, error) {
	if Enough(r.Shipped, r.Daily) {
		return FromHistory(r.Tickets, r.Shipped, r.Daily, r.HistoryRatios)
	}
	return FromJudgment(r.LikelyDays, r.JudgmentRatios)
}

// FromHistory is the range for tickets from past work, with one day added to
// high and then scaled by past ratios.
func FromHistory(tickets, shipped int, daily []int, ratios []float64) (Result, error) {
	if !Enough(shipped, daily) {
		return Result{}, invalid("history has %d shipped builds and %d active days; it needs %d and %d, so give likely days instead",
			shipped, len(daily), minShipped, minActiveDays)
	}
	scale, err := scaleOf(ratios)
	if err != nil {
		return Result{}, err
	}
	p, err := Percentiles(tickets, daily)
	if err != nil {
		return Result{}, err
	}
	r, err := rounded(float64(p.Low), float64(p.Likely), float64(p.High)+1, scale)
	if err != nil {
		return Result{}, err
	}
	return Result{Range: r, Basis: BasisHistory, Shipped: shipped, Scale: scale}, nil
}

// FromPieces is FromHistory for a piece count known only as low to high: low
// comes from low pieces, high from high pieces, and likely from the midpoint,
// rounded up. Equal counts give the FromHistory range for that count.
func FromPieces(low, high, shipped int, daily []int, ratios []float64) (Result, error) {
	if low < 1 || high < low {
		return Result{}, invalid("piece count is %d-%d; give counts of 1 or more, smaller first", low, high)
	}
	var r [3]Result
	for i, tickets := range []int{low, low + (high-low+1)/2, high} {
		var err error
		if r[i], err = FromHistory(tickets, shipped, daily, ratios); err != nil {
			return Result{}, err
		}
	}
	res := r[1]
	res.Low, res.High = r[0].Low, r[2].High
	return res, nil
}

// FromJudgment is the range around a person's likely number of days: half,
// likely and double, scaled by past ratios.
func FromJudgment(likelyDays int, ratios []float64) (Result, error) {
	if likelyDays < 1 || likelyDays > maxDays {
		return Result{}, invalid("likely days is %d; give 1 to %d", likelyDays, maxDays)
	}
	scale, err := scaleOf(ratios)
	if err != nil {
		return Result{}, err
	}
	d := float64(likelyDays)
	r, err := rounded(d/2, d, 2*d, scale)
	if err != nil {
		return Result{}, err
	}
	return Result{Range: r, Basis: BasisJudgment, Scale: scale}, nil
}

// scaleOf is exp(sum(ln(ratio)) / (n + 3)), which is 1 with no ratios.
func scaleOf(ratios []float64) (float64, error) {
	sum := 0.0
	for _, r := range ratios {
		if !(r > 0) || math.IsInf(r, 1) {
			return 0, invalid("past ratio is %v; pass finite ratios above 0", r)
		}
		sum += math.Log(r)
	}
	return math.Exp(sum / float64(len(ratios)+3)), nil
}

// rounded scales the three values and rounds each once: low down, likely to the
// nearest with halves up, high up, and none below 1.
func rounded(low, likely, high, scale float64) (Range, error) {
	low = max(1, math.Floor(low*scale+tolerance))
	likely = max(1, math.Floor(likely*scale+0.5+tolerance))
	high = max(1, math.Ceil(high*scale-tolerance))
	// Checked before converting: a huge float doesn't fit an int.
	if high > maxDays {
		return Range{}, invalid("range reaches %g work days; the limit is %d, so estimate a smaller piece of work", high, maxDays)
	}
	return Range{int(low), int(likely), int(high)}, nil
}

// Percentiles is the plain calculation: no extra day, scale or rounding. Each
// future day ships a count drawn from daily, and each value is the first day the
// chance that all the tickets are done reaches 0.10, 0.50 and 0.90.
func Percentiles(tickets int, daily []int) (Range, error) {
	if tickets < 1 || tickets > maxTickets {
		return Range{}, invalid("tickets is %d; give 1 to %d", tickets, maxTickets)
	}
	sorted := slices.Sorted(slices.Values(daily))
	if len(sorted) > 0 && sorted[0] < 0 {
		return Range{}, invalid("daily count is %d; pass counts of 0 or more", sorted[0])
	}
	if len(sorted) == 0 || sorted[len(sorted)-1] == 0 {
		return Range{}, invalid("every day in the history shipped nothing; give likely days instead")
	}

	// A slice in count order, so sums are added in the same order on every run.
	type draw struct {
		count int
		share float64
	}
	var draws []draw
	for i, j := 0, 0; i < len(sorted); i = j {
		for j = i; j < len(sorted) && sorted[j] == sorted[i]; j++ {
		}
		draws = append(draws, draw{sorted[i], float64(j-i) / float64(len(sorted))})
	}

	// now[n] is the chance that n tickets are left; now[0] is done.
	now, next := make([]float64, tickets+1), make([]float64, tickets+1)
	now[tickets] = 1
	var r Range
	// The loop ends: some day ships, so the chance of being done tends to 1.
	for day := 1; r.High == 0; day++ {
		clear(next)
		next[0] = now[0]
		for left := 1; left <= tickets; left++ {
			p := now[left]
			if p < negligible {
				continue
			}
			for _, d := range draws {
				next[left-min(d.count, left)] += p * d.share
			}
		}
		now, next = next, now
		done := now[0]
		if r.Low == 0 && done >= 0.10-tolerance {
			r.Low = day
		}
		if r.Likely == 0 && done >= 0.50-tolerance {
			r.Likely = day
		}
		if done >= 0.90-tolerance {
			r.High = day
		}
	}
	return r, nil
}
