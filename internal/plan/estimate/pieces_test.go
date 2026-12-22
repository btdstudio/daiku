package estimate

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
)

func piece(name string, tickets ...string) Piece { return Piece{Name: name, Tickets: tickets} }

// R16, R17, AC4, AC18: each refusal names the ticket or piece and writes nothing.
func TestSetRefusesPieces(t *testing.T) {
	root := planned(t)
	ticketIn(t, root, portal, "E-9004", "epic")
	ticketIn(t, root, portal, "F-9005", "feature", "parent: E-9004")
	ticketIn(t, root, portal, "S-9006", "story", "repo: web")
	ticketIn(t, root, portal, "S-9007", "story", "repo: web", "supersedes: S-9006")
	ticketIn(t, root, "4-other", "S-9008", "story", "repo: web")
	revise(t, root, portal)
	set(t, root, Change{Days: ptr(10)})
	rest := piece("Rest", "T-9003", "S-9007")
	both := piece("Sign in", "S-9001", "S-9002")

	for _, tc := range []struct {
		name   string
		pieces []Piece
		has    []string
	}{
		{"missing", []Piece{both, piece("Rest", "T-9003")}, []string{"S-9007", "no piece"}},
		{"all missing", []Piece{both}, []string{"S-9007, T-9003", "no piece"}},
		{"no pieces at all", []Piece{}, []string{"S-9001", "no piece"}},
		{"in two pieces", []Piece{both, rest, piece("Again", "S-9001")}, []string{"S-9001", `"Again"`, `"Sign in"`}},
		{"twice in one", []Piece{piece("Sign in", "S-9001", "S-9001", "S-9002"), rest}, []string{"S-9001", "twice", `"Sign in"`}},
		{"unknown", []Piece{both, rest, piece("More", "S-9999")}, []string{"S-9999", `"More"`, "isn't one of"}},
		{"another plan's", []Piece{both, rest, piece("More", "S-9008")}, []string{"S-9008", "isn't one of"}},
		{"superseded", []Piece{both, rest, piece("More", "S-9006")}, []string{"S-9006", "superseded by S-9007"}},
		{"epic", []Piece{both, rest, piece("More", "E-9004")}, []string{"E-9004", "epic"}},
		{"feature", []Piece{both, rest, piece("More", "F-9005")}, []string{"F-9005", "feature"}},
		{"before its dependency", []Piece{piece("Profile", "S-9002"), piece("Sign in", "S-9001"), rest},
			[]string{"S-9002", "S-9001", `"Profile"`, `"Sign in"`, "depends on"}},
		{"empty name", []Piece{piece("", "S-9001"), rest}, []string{"no name"}},
		{"blank name", []Piece{piece(" \t ", "S-9001"), rest}, []string{"no name"}},
		{"repeated name", []Piece{piece("Sign in", "S-9001"), piece(" Sign  in", "S-9002"), rest}, []string{`"Sign in"`, "twice"}},
		{"no tickets", []Piece{both, rest, piece("Empty")}, []string{`"Empty"`, "no tickets"}},
		{"only blank tickets", []Piece{both, rest, piece("Empty", "", " ")}, []string{`"Empty"`, "no tickets"}},
		{"control character", []Piece{piece("Sign\x1bin", "S-9001", "S-9002"), rest}, []string{`"Sign\x1bin"`, "control character"}},
		{"planned id in the name", []Piece{piece("Sign in (S-1234)", "S-9001", "S-9002"), rest}, []string{"S-1234", "ticket id"}},
		{"workspace id in the name", []Piece{piece("Sign in T-9003", "S-9001", "S-9002"), rest}, []string{"T-9003", "ticket id"}},
		{"daiku in the name", []Piece{piece("The Daiku bit", "S-9001", "S-9002"), rest}, []string{`"The Daiku bit"`, "daiku"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refused(t, root, Change{Pieces: tc.pieces, Buffer: ptr(1)}, "EstimatePiece", append(tc.has, "--piece")...)
		})
	}

	// A ticket and its dependency may share a piece, and spaces around ids don't count.
	set(t, root, Change{Pieces: []Piece{piece("Sign in", " S-9002 ", "S-9001", ""), rest}})
	if got := last(t, root).Pieces[0].Tickets; !slices.Equal(got, []string{"S-9002", "S-9001"}) {
		t.Errorf("tickets = %q", got)
	}
}

// D16: runs of spaces become one.
func TestSetPieceNames(t *testing.T) {
	root := plannedVersion(t)
	set(t, root, Change{Days: ptr(10), Pieces: []Piece{piece("  Sign\t \nin  ", "S-9001", "S-9002", "T-9003")}})
	if got := last(t, root).Pieces[0].Name; got != "Sign in" {
		t.Errorf("name = %q", got)
	}
	if doc := readFile(t, root, planDoc); !strings.Contains(doc, "| Sign in | ") {
		t.Errorf("v2.md:\n%s", doc)
	}
}

func TestSetPiecesNeedAPlannedVersion(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(8)})
	refused(t, root, Change{Pieces: []Piece{piece("Sign in", "S-9001")}}, "EstimatePiece", "--piece", `"Sign in"`, "revise 1 --plan")
}

var (
	rowRe       = regexp.MustCompile(`(?m)^\| P\d+ \| (.*) \|$`)
	rowLengthRe = regexp.MustCompile(`^about (?:(\d+) to )?(\d+) (?:working day|week|month)s? from when we start$`)
)

// rowEnds is the two ends a row of the road map states, as numbers that sort:
// counts of the unit, or the date each one starts on.
func rowEnds(t *testing.T, row string, dated bool) (low, high int64) {
	t.Helper()
	if !dated {
		m := rowLengthRe.FindStringSubmatch(row)
		if m == nil {
			t.Fatalf("row %q isn't a length", row)
		}
		h, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if m[1] == "" {
			return h, h
		}
		l, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return l, h
	}
	date := func(s string) int64 {
		s = strings.TrimPrefix(s, "the week of ")
		for _, layout := range []string{"2 January 2006", "January 2006"} {
			if d, err := time.Parse(layout, s); err == nil {
				return d.Unix()
			}
		}
		t.Fatalf("row %q isn't a date", row)
		return 0
	}
	from, to, ranged := strings.Cut(strings.TrimPrefix(row, "between "), " and ")
	if !ranged {
		to = from
	}
	return date(from), date(to)
}

// R20, AC5: over random road maps, no window goes backwards, in numbers or in
// words, and the last one matches the headline.
func TestWindowsNeverGoBackwards(t *testing.T) {
	r := rand.New(rand.NewPCG(9001, 72))
	units := map[unit]bool{}
	for n := range 5000 {
		repos := 1 + r.IntN(3)
		v := Version{Plan: portal}
		counts := map[string]int{}
		var ids []string
		for i := range 1 + r.IntN(30) {
			repo := fmt.Sprintf("repo%d", r.IntN(repos))
			counts[repo]++
			ids = append(ids, fmt.Sprintf("S-%d", 9001+i))
			v.Tickets = append(v.Tickets, PlanTicket{ID: ids[i], Repo: repo})
		}
		for i := 0; i < len(ids); {
			j := i + 1 + r.IntN(min(8, len(ids)-i))
			v.Pieces = append(v.Pieces, piece(fmt.Sprintf("P%d", len(v.Pieces)), ids[i:j]...))
			i = j
		}

		// Past comparisons, sometimes none: the range and its windows are scaled
		// by the same ones (S-0073 R25).
		var correction *Correction
		var ratios []float64
		if k := r.IntN(6); k > 0 {
			correction = &Correction{Likely: 1}
			for range k {
				l := Lesson{Actual: 1 + r.IntN(60), Likely: 1 + r.IntN(60)}
				correction.From = append(correction.From, l)
				ratios = append(ratios, float64(l.Actual)/float64(l.Likely))
			}
		}
		v.Correction = correction
		var work forecast.Range
		for _, repo := range slices.Sorted(maps.Keys(counts)) {
			daily := []int{3, 3, 3, 3}
			for range 6 + r.IntN(20) {
				daily = append(daily, r.IntN(4))
			}
			shipped := 0
			for _, d := range daily {
				shipped += d
			}
			res, err := forecast.FromHistory(counts[repo], shipped, daily, ratios)
			if err != nil {
				t.Fatal(err)
			}
			work.Low, work.Likely, work.High = work.Low+res.Low, work.Likely+res.Likely, work.High+res.High
			s := Sample{Shipped: shipped, DaysByShips: map[int]int{}}
			for _, d := range daily {
				s.DaysByShips[d]++
			}
			v.Samples = append(v.Samples, RepoSample{Repo: repo, Tickets: counts[repo], Sample: s})
		}
		v.Calculated = &Calculated{Range(work), forecast.BasisHistory}
		switch r.IntN(3) {
		case 0:
			res, err := forecast.FromJudgment(1+r.IntN(200), ratios)
			if err != nil {
				t.Fatal(err)
			}
			v.Samples, v.Calculated = nil, &Calculated{Range(res.Range), forecast.BasisJudgment}
		case 1:
			low := 1 + r.IntN(40)
			likely := low + r.IntN(40)
			v.Override = &Override{Range{low, likely, likely + r.IntN(100)}, "Known"}
		}

		cal := forecast.Calendar{DaysPerWeek: 1 + r.IntN(7)}
		if r.IntN(2) == 0 {
			cal.Buffer = r.IntN(10)
		}
		if r.IntN(2) == 0 {
			cal.Waits = []forecast.Wait{{Name: "Review", Days: r.IntN(15)}}
		}
		if r.IntN(2) == 0 {
			cal.Start = time.Date(2027, 1, 1+r.IntN(400), 0, 0, 0, 0, time.UTC)
		}

		inUse, _ := v.inUse()
		length, finish, err := Lengths(inUse, cal)
		if err != nil {
			t.Fatal(err)
		}
		pieces, err := windows(v, cal)
		if err != nil {
			t.Fatalf("case %d: %v", n, err)
		}
		reading := Reading{Work: inUse, Weekdays: length, Start: cal.Start, Finish: finish}
		dated := !cal.Start.IsZero()
		units[spanOf(length).unit] = true
		rows := rowRe.FindAllStringSubmatch(Roadmap(reading, pieces), -1)
		if len(rows) != len(v.Pieces) {
			t.Fatalf("case %d: rows = %q", n, rows)
		}
		var was Piece
		var wasLow, wasHigh int64
		for i, p := range pieces {
			low, high := rowEnds(t, rows[i][1], dated)
			if p.Weekdays.Low > p.Weekdays.High || p.Weekdays.Low < was.Weekdays.Low || p.Weekdays.High < was.Weekdays.High ||
				low > high || low < wasLow || high < wasHigh || (p.Finish != nil) != dated {
				t.Fatalf("case %d, piece %d: %+v after %+v: %q", n, i, p, was, rows)
			}
			if dated && i > 0 && (p.Finish.Low < was.Finish.Low || p.Finish.High < was.Finish.High) {
				t.Fatalf("case %d, piece %d: %+v after %+v", n, i, p.Finish, was.Finish)
			}
			was, wasLow, wasHigh = p, low, high
		}
		if was.Weekdays != (Window{length.Low, length.High}) {
			t.Fatalf("case %d: last = %+v, headline %+v", n, was.Weekdays, length)
		}
		row := rows[len(rows)-1][1]
		if dated && *was.Finish != (WindowDates{finish.Low.Format(time.DateOnly), finish.High.Format(time.DateOnly)}) {
			t.Fatalf("case %d: last = %+v, headline %+v", n, was.Finish, finish)
		}
		want := row
		if !dated {
			want = "**A" + strings.TrimPrefix(row, "a")
			want = strings.TrimSuffix(want, " from when we start")
		}
		if answer := Answer(reading); !strings.Contains(answer, want) {
			t.Fatalf("case %d: the last row %q isn't the headline:\n%s", n, row, answer)
		}
	}
	if len(units) != 3 {
		t.Errorf("units covered = %v", units)
	}
}
