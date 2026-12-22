package estimate

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/forecast"
)

// D9: for each basis, the first given version that was compared teaches.
func TestLessons(t *testing.T) {
	past := func(v Version) Version {
		v.Calculated.Basis = forecast.BasisHistory
		return v
	}
	over := func(v Version, likely int) Version {
		v.Override = &Override{Range: Range{1, likely, 40}, Reason: "r"}
		return v
	}
	draft := func(v Version) Version {
		v.GivenAt, v.Hash = "", ""
		return v
	}
	judged := func(version, actual, likely int) Lesson {
		return Lesson{Estimate: 7, Version: version, Actual: actual, Likely: likely, basis: forecast.BasisJudgment}
	}
	worked := func(version, actual, likely int) Lesson {
		return Lesson{Estimate: 7, Version: version, Actual: actual, Likely: likely, basis: forecast.BasisHistory}
	}
	corrected := func(v Version, likely int) Version {
		v.Correction = &Correction{Likely: likely}
		return v
	}
	both := []int{1, 2}
	for _, c := range []struct {
		name     string
		versions []Version
		compared []int // version numbers; nil is no comparison
		days     int
		active   int
		want     []Lesson
	}{
		{"no comparison", []Version{givenVersion(1, 1, 10, 20)}, nil, 0, 0, nil},
		{"work days", []Version{givenVersion(1, 1, 10, 20)}, []int{1}, 12, 13, []Lesson{judged(1, 12, 10)}},
		{"active days", []Version{givenVersion(1, 1, 10, 20)}, []int{1}, 0, 13, []Lesson{judged(1, 13, 10)}},
		{"neither", []Version{givenVersion(1, 1, 10, 20)}, []int{1}, 0, 0, nil},
		{"negative days", []Version{givenVersion(1, 1, 10, 20)}, []int{1}, -2, 13, nil},
		{"a likely below 1", []Version{givenVersion(1, 1, 0, 20)}, []int{1}, 12, 0, nil},
		{"days over the limit", []Version{givenVersion(1, 1, 10, 20)}, []int{1}, maxDays + 1, 0, nil},
		{"a likely over the limit", []Version{givenVersion(1, 1, maxDays+1, maxDays+1)}, []int{1}, 12, 0, nil},
		{"both at the limit", []Version{givenVersion(1, 1, maxDays, maxDays)}, []int{1}, maxDays, 0,
			[]Lesson{judged(1, maxDays, maxDays)}},
		{"one basis twice", []Version{givenVersion(1, 1, 10, 20), givenVersion(2, 1, 11, 20)}, both, 12, 0,
			[]Lesson{judged(1, 12, 10)}},
		{"both bases", []Version{givenVersion(1, 1, 10, 20), past(givenVersion(2, 1, 8, 20))}, both, 12, 0,
			[]Lesson{judged(1, 12, 10), worked(2, 12, 8)}},
		{"a draft", []Version{draft(givenVersion(1, 1, 10, 20)), givenVersion(2, 1, 11, 20)}, both, 12, 0,
			[]Lesson{judged(2, 12, 11)}},
		{"given after the comparison", []Version{givenVersion(1, 1, 10, 20), past(givenVersion(2, 1, 8, 20))}, []int{1}, 12, 0,
			[]Lesson{judged(1, 12, 10)}},
		{"an override teaches judgment", []Version{over(past(givenVersion(1, 1, 8, 20)), 9)}, []int{1}, 12, 0,
			[]Lesson{judged(1, 12, 9)}},
		{"an override after judgment", []Version{givenVersion(1, 1, 10, 20), over(past(givenVersion(2, 1, 8, 20)), 9)}, both, 12, 0,
			[]Lesson{judged(1, 12, 10)}},
		{"the likely days before a correction", []Version{corrected(givenVersion(1, 1, 7, 20), 10)}, []int{1}, 12, 0,
			[]Lesson{judged(1, 12, 10)}},
		{"a corrected version overridden", []Version{over(corrected(givenVersion(1, 1, 7, 20), 10), 9)}, []int{1}, 12, 0,
			[]Lesson{judged(1, 12, 9)}},
		{"no calculated range", []Version{{Version: 1, GivenAt: today}}, []int{1}, 12, 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := Estimate{ID: 7, Versions: c.versions}
			if c.compared != nil {
				e.Comparison = &Comparison{Days: c.days, ActiveDays: c.active}
				for _, n := range c.compared {
					e.Comparison.Versions = append(e.Comparison.Versions, ComparedVersion{Version: n})
				}
			}
			if got := Lessons(e); !reflect.DeepEqual(got, c.want) {
				t.Errorf("lessons = %+v, want %+v", got, c.want)
			}
		})
	}
}

// taught writes estimate id, compared, with one given version on basis whose
// likely days were likely and whose work took actual.
func taught(t *testing.T, root string, id int, basis forecast.Basis, likely, actual int) {
	t.Helper()
	v := givenVersion(1, 1, likely, likely)
	v.Calculated.Basis = basis
	e := Estimate{
		Schema: schema, ID: id, Title: "Past", Versions: []Version{v},
		Comparison: &Comparison{Plan: portal, Compared: compareDay, Days: actual, Versions: []ComparedVersion{{Version: 1}}},
		Dir:        fmt.Sprintf("%s/%d-past", Dir, id),
	}
	write(t, root, e.Dir+"/note.md", "x")
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
}

func lesson(id, actual, likely int) Lesson {
	return Lesson{Estimate: id, Version: 1, Actual: actual, Likely: likely}
}

func wantCorrected(t *testing.T, v Version, want Calculated, c *Correction) {
	t.Helper()
	if v.Calculated == nil || *v.Calculated != want {
		t.Errorf("calculated = %+v, want %+v", v.Calculated, want)
	}
	// The basis isn't stored.
	got := v.Correction
	if got != nil {
		got = &Correction{Likely: got.Likely}
		for _, l := range v.Correction.From {
			l.basis = ""
			got.From = append(got.From, l)
		}
	}
	if !reflect.DeepEqual(got, c) {
		t.Errorf("correction = %+v, want %+v", got, c)
	}
}

// AC15, AC18, AC21, R23, D10, D12: each comparison on the basis scales the
// uncorrected range, the same way every time.
func TestSetCorrectsARange(t *testing.T) {
	root := setUp(t)
	// Written out of order: lessons are gathered by estimate id.
	for _, id := range []int{4, 2, 3} {
		taught(t, root, id, forecast.BasisJudgment, 24, 12)
	}
	taught(t, root, 5, forecast.BasisHistory, 1, 30) // the other basis
	res := set(t, root, Change{Days: ptr(20)})
	three := &Correction{Likely: 20, From: []Lesson{lesson(2, 12, 24), lesson(3, 12, 24), lesson(4, 12, 24)}}
	wantCorrected(t, version(t, root), Calculated{Range{7, 14, 29}, forecast.BasisJudgment}, three)
	if res.Warnings != nil || !version(t, root).Correction.High() {
		t.Errorf("result = %+v", res)
	}
	if record := readFile(t, root, recordPath); !strings.Contains(record, `"correction": {`) || strings.Contains(record, "basis\": \"\"") {
		t.Errorf("record:\n%s", record)
	}

	before := tree(t, root)
	set(t, root, Change{})
	set(t, root, Change{Days: ptr(20)})
	if !maps.Equal(tree(t, root), before) {
		t.Error("the same inputs gave different files")
	}

	// A new comparison changes the next set, from the uncorrected range.
	taught(t, root, 6, forecast.BasisJudgment, 24, 12)
	if version(t, root).Correction.Likely != 20 {
		t.Error("a comparison changed a range by itself")
	}
	set(t, root, Change{})
	v := version(t, root)
	if v.Correction.Likely != 20 || len(v.Correction.From) != 4 || v.Calculated.Likely != 13 {
		t.Errorf("version = %+v, correction %+v", v, v.Correction)
	}

	// With no comparisons left, the range is uncorrected.
	for _, dir := range []string{"2-past", "3-past", "4-past", "6-past"} {
		change := readFile(t, root, Dir+"/"+dir+"/"+recordFile)
		write(t, root, Dir+"/"+dir+"/"+recordFile, strings.Replace(change, `"comparison"`, `"was"`, 1))
	}
	set(t, root, Change{})
	wantCorrected(t, version(t, root), Calculated{Range{10, 20, 40}, forecast.BasisJudgment}, nil)
}

// AC16, D11: above 1, at 1 and very near it.
func TestSetCorrectionUpAndNone(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 10, 20)
	set(t, root, Change{Days: ptr(20)})
	wantCorrected(t, version(t, root), Calculated{Range{11, 24, 48}, forecast.BasisJudgment},
		&Correction{Likely: 20, From: []Lesson{lesson(2, 20, 10)}})
	if version(t, root).Correction.High() {
		t.Error("ran high")
	}

	// 1/19 and 19/1 cancel, but not to the last bit.
	for _, c := range [][2]int{{10, 10}, {19, 1}} {
		taught(t, root, 2, forecast.BasisJudgment, c[0], c[1])
		taught(t, root, 3, forecast.BasisJudgment, c[1], c[0])
		set(t, root, Change{})
		wantCorrected(t, version(t, root), Calculated{Range{10, 20, 40}, forecast.BasisJudgment}, nil)
		if strings.Contains(readFile(t, root, recordPath), "correction") {
			t.Error("the record holds a correction of 1")
		}
	}
}

// AC19, AC21, D13: what can't teach is left out, and what can't be read is named
// once.
func TestSetLeavesOutLessons(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 24, 0)     // no days
	taught(t, root, 3, forecast.BasisJudgment, 0, 12)     // a damaged likely
	taught(t, root, 4, forecast.BasisJudgment, 24, -1)    // damaged days
	taught(t, root, 7, forecast.BasisJudgment, 1, 1<<62)  // days far over the limit
	taught(t, root, 8, forecast.BasisJudgment, 1<<62, 12) // a likely far over it
	write(t, root, "estimates/6-broken/estimate.json", "{")
	write(t, root, "estimates/5-broken/estimate.json", "[")
	res := set(t, root, Change{Days: ptr(20)})
	wantCorrected(t, version(t, root), Calculated{Range{10, 20, 40}, forecast.BasisJudgment}, nil)
	if len(res.Warnings) != 2 || !strings.Contains(res.Warnings[0].Message, "5-broken") || !strings.Contains(res.Warnings[1].Message, "6-broken") {
		t.Errorf("warnings = %+v", res.Warnings)
	}
}

// AC20, R22, R28: an override isn't scaled. The calculated range beside it is.
func TestSetNeverScalesAnOverride(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 20, 10)
	set(t, root, Change{Days: ptr(20), Range: &Range{3, 6, 9}, Reason: ptr("Known")})
	v := version(t, root)
	if work, _ := v.inUse(); work != (forecast.Range{Low: 3, Likely: 6, High: 9}) || v.Correction == nil || v.Calculated.Likely != 17 {
		t.Errorf("version = %+v", v)
	}
}

// AC17: past work learns from past work, over one repo's history.
func TestSetCorrectsPastWork(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 1, 30) // the other basis
	set(t, root, Change{PieceCount: &PieceCount{5, 10}})
	wantCorrected(t, version(t, root), Calculated{Range{5, 8, 11}, forecast.BasisHistory}, nil)
	for _, id := range []int{3, 4, 5} {
		taught(t, root, id, forecast.BasisHistory, 24, 12)
	}
	set(t, root, Change{})
	wantCorrected(t, version(t, root), Calculated{Range{3, 6, 8}, forecast.BasisHistory},
		&Correction{Likely: 8, From: []Lesson{lesson(3, 12, 24), lesson(4, 12, 24), lesson(5, 12, 24)}})
}

// R17, R25, R26: a planned range and its road map are corrected, and a given
// version never changes.
func TestSetCorrectsAPlannedRange(t *testing.T) {
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	set(t, root, Change{Pieces: []Piece{signIn, pay}})
	plain := last(t, root)
	first := loaded(t, root).Versions[0]
	for _, id := range []int{2, 3, 4} {
		taught(t, root, id, forecast.BasisHistory, 24, 72)
	}
	set(t, root, Change{})
	v := last(t, root)
	ratios := []float64{3, 3, 3}
	two, err := forecast.FromHistory(2, 12, portalDaily, ratios)
	if err != nil {
		t.Fatal(err)
	}
	one, err := forecast.FromHistory(1, 20, webDaily, ratios)
	if err != nil {
		t.Fatal(err)
	}
	wantCorrected(t, v, Calculated{Range{two.Low + one.Low, two.Likely + one.Likely, two.High + one.High}, forecast.BasisHistory},
		&Correction{Likely: plain.Calculated.Likely, From: []Lesson{lesson(2, 72, 24), lesson(3, 72, 24), lesson(4, 72, 24)}})
	want := []string{fmt.Sprintf("Sign in %d-%d", two.Low, two.High), fmt.Sprintf("Pay %d-%d", v.Weekdays.Low, v.Weekdays.High)}
	if got := windowsOf(t, root); !slices.Equal(got, want) || two.High <= plain.Pieces[0].Weekdays.High {
		t.Errorf("windows = %q, want %q", got, want)
	}
	if !reflect.DeepEqual(loaded(t, root).Versions[0], first) {
		t.Error("the first version changed")
	}

	// On judgment, the same.
	for _, id := range []int{2, 3, 4} {
		taught(t, root, id, forecast.BasisJudgment, 24, 12)
	}
	ticketIn(t, root, portal, "S-9004", "story")
	revise(t, root, portal)
	if v := last(t, root); v.Correction != nil {
		t.Errorf("a new version carries %+v", v.Correction)
	}
	set(t, root, Change{Days: ptr(20)})
	if v := last(t, root); v.Calculated.Likely != 14 || v.Correction == nil || v.Correction.Likely != 20 {
		t.Errorf("version = %+v", v)
	}
}

// A given version keeps its correction, and revise doesn't copy it.
func TestReviseCarriesNoCorrection(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 20, 10)
	set(t, root, Change{Days: ptr(20)})
	change(t, root, func(e *Estimate) { e.Versions[0].GivenAt, e.Versions[0].Hash = today, "x" })
	first := loaded(t, root).Versions[0]
	revise(t, root, "")
	if v := last(t, root); v.Correction != nil || !reflect.DeepEqual(loaded(t, root).Versions[0], first) {
		t.Errorf("versions = %+v", loaded(t, root).Versions)
	}
}

// AC22, R29, R30: the reader's document and page say nothing about past
// estimates.
func TestCorrectedDocumentSaysNothing(t *testing.T) {
	root := filled(t)
	for _, id := range []int{2, 3, 4} {
		taught(t, root, id, forecast.BasisJudgment, 24, 12)
		taught(t, root, id+3, forecast.BasisHistory, 24, 12)
	}
	set(t, root, Change{})
	if version(t, root).Correction == nil {
		t.Fatal("not corrected")
	}
	_, page := exported(t, root, "")
	start, end := strings.Index(page, "<style"), strings.Index(page, "</style>")
	page = page[:start] + page[end:]
	for _, text := range []string{readFile(t, root, docPath), page} {
		for _, s := range []string{"%", "past estimate", "Past estimate", "ran high", "ran low", "correction", "compared"} {
			if strings.Contains(text, s) {
				t.Errorf("holds %q:\n%s", s, text)
			}
		}
	}
}

// AC25, N1: set, corrected by past comparisons, changes no file outside
// estimates/.
func TestSetChangesNothingOutsideEstimates(t *testing.T) {
	root := setUp(t)
	taught(t, root, 2, forecast.BasisJudgment, 24, 12)
	before := outside(t, root)
	set(t, root, Change{Days: ptr(20)})
	if version(t, root).Correction == nil {
		t.Fatal("not corrected")
	}
	if got := outside(t, root); !maps.Equal(got, before) {
		t.Error("set changed a file outside estimates/")
	}
}
