package estimate

import (
	"math"
	"slices"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/outcome"
)

// none is how near 1 a correction's factor is when it is no correction (D11).
const none = 1e-9

// Lesson is what one given version teaches later ranges on its basis: the days
// the work took over the days it was likely to (S-0073 D9).
type Lesson struct {
	Estimate int `json:"estimate"`
	Version  int `json:"version"`
	Actual   int `json:"actual"` // days of work, else active days
	Likely   int `json:"likely"` // days of work
	basis    forecast.Basis
}

// Correction is what past comparisons did to a version's calculated range (D10).
type Correction struct {
	Likely int      `json:"likely"` // the likely days before it
	From   []Lesson `json:"from"`
}

// High says whether past estimates ran high, which scales a range down.
func (c Correction) High() bool {
	sum := 0.0
	for _, r := range c.ratios() {
		sum += math.Log(r)
	}
	return sum < 0
}

// ratios is actual over likely for each lesson; none for a nil c.
func (c *Correction) ratios() []float64 {
	if c == nil {
		return nil
	}
	var out []float64
	for _, l := range c.From {
		out = append(out, float64(l.Actual)/float64(l.Likely))
	}
	return out
}

// pastLessons is what every estimate's comparison teaches, by estimate and then
// version (D12), and a warning for each estimate that can't be read (D13).
func pastLessons(root string) ([]Lesson, []outcome.Warning, error) {
	all, err := folders(root)
	if err != nil {
		return nil, nil, err
	}
	list, warnings := readAll(root, all)
	var out []Lesson
	for _, e := range list {
		out = append(out, Lessons(e)...)
	}
	return out, warnings, nil
}

// corrected is the range calc works out, scaled by the lessons on its basis, and
// what to record of that, or nil. calc is always called with no ratios first, so
// a correction is never applied to a corrected number.
func corrected(lessons []Lesson, calc func(ratios []float64) (forecast.Result, error)) (forecast.Result, *Correction, error) {
	plain, err := calc(nil)
	if err != nil {
		return forecast.Result{}, nil, err
	}
	c := &Correction{Likely: plain.Likely}
	for _, l := range lessons {
		if l.basis == plain.Basis {
			c.From = append(c.From, l)
		}
	}
	if c.From == nil {
		return plain, nil, nil
	}
	scaled, err := calc(c.ratios())
	if err != nil {
		return forecast.Result{}, nil, err
	}
	if math.Abs(scaled.Scale-1) <= none {
		return plain, nil, nil
	}
	return scaled, c, nil
}

// Lessons is what e's comparison teaches, in version order: for each basis, the
// first given version that was compared. With no days of work and no active
// days, or a number below 1 or above maxDays, a version teaches nothing: such a
// record is damaged, and its ratio could stop Set.
func Lessons(e Estimate) []Lesson {
	c := e.Comparison
	if c == nil {
		return nil
	}
	actual := c.Days
	if actual == 0 {
		actual = c.ActiveDays
	}
	var out []Lesson
	taught := map[forecast.Basis]bool{}
	for _, v := range givenVersions(e) {
		if v.Calculated == nil || !slices.ContainsFunc(c.Versions, func(cv ComparedVersion) bool { return cv.Version == v.Version }) {
			continue
		}
		used, basis := v.inUse()
		if taught[basis] {
			continue
		}
		taught[basis] = true
		likely := used.Likely
		if v.Override == nil && v.Correction != nil {
			likely = v.Correction.Likely
		}
		if actual >= 1 && actual <= maxDays && likely >= 1 && likely <= maxDays {
			out = append(out, Lesson{Estimate: e.ID, Version: v.Version, Actual: actual, Likely: likely, basis: basis})
		}
	}
	return out
}
