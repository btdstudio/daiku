package estimate

import (
	"html"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/printhtml"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func judgment(t *testing.T, days int) forecast.Range {
	t.Helper()
	r, err := forecast.FromJudgment(days, nil)
	if err != nil {
		t.Fatal(err)
	}
	return r.Range
}

// read builds what the reader sees for a range of work days.
func read(t *testing.T, work forecast.Range, c forecast.Calendar) Reading {
	t.Helper()
	weekdays, finish, err := Lengths(work, c)
	if err != nil {
		t.Fatal(err)
	}
	return Reading{Work: work, Weekdays: weekdays, Start: c.Start, Finish: finish, Basis: forecast.BasisJudgment}
}

func TestLengths(t *testing.T) {
	cases := []struct {
		name string
		work forecast.Range
		cal  forecast.Calendar
		want forecast.Range
	}{
		{"8 days", forecast.Range{Low: 4, Likely: 8, High: 16}, forecast.Calendar{DaysPerWeek: 5},
			forecast.Range{Low: 4, Likely: 8, High: 16}},
		{"2 days a week", forecast.Range{Low: 2, Likely: 5, High: 10}, forecast.Calendar{DaysPerWeek: 2},
			forecast.Range{Low: 2, Likely: 11, High: 22}},
		{"wait", forecast.Range{Low: 2, Likely: 5, High: 10},
			forecast.Calendar{DaysPerWeek: 5, Waits: []forecast.Wait{{Name: "Legal", Days: 3}}},
			forecast.Range{Low: 5, Likely: 8, High: 13}},
		{"buffer", forecast.Range{Low: 2, Likely: 5, High: 10}, forecast.Calendar{DaysPerWeek: 5, Buffer: 2},
			forecast.Range{Low: 4, Likely: 7, High: 12}},
	}
	for _, c := range cases {
		got, finish, err := Lengths(c.work, c.cal)
		if err != nil || got != c.want || finish != (forecast.Dates{}) {
			t.Errorf("%s: got %v %v %v, want %v and no dates", c.name, got, finish, err, c.want)
		}
	}
}

func TestLengthsDaysPerWeek(t *testing.T) {
	// 10 work days from a Monday, for 1 to 7 days a week.
	for i, want := range []int{46, 22, 16, 12, 10, 9, 8} {
		got, _, err := Lengths(forecast.Range{Low: 10, Likely: 10, High: 10}, forecast.Calendar{DaysPerWeek: i + 1})
		if err != nil || got.Likely != want {
			t.Errorf("%d days a week: got %d %v, want %d", i+1, got.Likely, err, want)
		}
	}
}

func TestLengthsFromAStart(t *testing.T) {
	cases := []struct {
		name, start   string
		perWeek, days int
		finish        string
		weekdays      int
	}{
		{"Monday", "2027-01-04", 5, 5, "2027-01-08", 5},
		{"Saturday", "2027-01-09", 5, 1, "2027-01-11", 1},
		{"Sunday", "2027-01-10", 5, 6, "2027-01-18", 6},
		// Weekend days only, so there are no weekdays to count.
		{"weekend work", "2027-01-09", 7, 2, "2027-01-10", 1},
	}
	for _, c := range cases {
		r := forecast.Range{Low: c.days, Likely: c.days, High: c.days}
		got, finish, err := Lengths(r, forecast.Calendar{Start: day(c.start), DaysPerWeek: c.perWeek})
		if err != nil || got.Likely != c.weekdays || !finish.Likely.Equal(day(c.finish)) {
			t.Errorf("%s: got %d %v %v, want %d ending %s", c.name, got.Likely, finish.Likely, err, c.weekdays, c.finish)
		}
	}
}

func TestLengthsRefusesABadCalendar(t *testing.T) {
	if _, _, err := Lengths(forecast.Range{Low: 1, Likely: 1, High: 1}, forecast.Calendar{}); err == nil {
		t.Fatal("got no error with 0 days a week")
	}
}

func TestSpan(t *testing.T) {
	cases := []struct {
		low, likely, high int
		want              string
		likelyWant        string
	}{
		{4, 8, 16, "1 to 4 weeks", "2 weeks"},
		{2, 11, 22, "1 to 5 weeks", "2 weeks"},
		{5, 8, 13, "1 to 3 weeks", "2 weeks"},
		{2, 4, 8, "2 to 8 working days", "4 working days"},
		{20, 40, 80, "1 to 4 months", "2 months"},
		{1, 1, 1, "1 working day", "1 working day"},
		{1, 2, 9, "1 to 9 working days", "2 working days"},
		{1, 2, 10, "1 to 2 weeks", "1 week"},
		{10, 10, 10, "2 weeks", "2 weeks"},
		{7, 8, 10, "1 to 2 weeks", "2 weeks"},
		{5, 5, 5, "5 working days", "5 working days"},
		{10, 33, 64, "2 to 13 weeks", "7 weeks"},
		{10, 33, 65, "1 to 3 months", "2 months"},
		{65, 65, 65, "3 months", "3 months"},
		{21, 32, 66, "1 to 4 months", "1 month"},
		{43, 76, 87, "1 to 5 months", "4 months"},
	}
	for _, c := range cases {
		s := spanOf(forecast.Range{Low: c.low, Likely: c.likely, High: c.high})
		if got, likely := s.ends(), s.value(s.likely); got != c.want || likely != c.likelyWant {
			t.Errorf("%d/%d/%d: got %q, %q; want %q, %q", c.low, c.likely, c.high, got, likely, c.want, c.likelyWant)
		}
	}
}

func TestAnswerWithNoStart(t *testing.T) {
	r := read(t, judgment(t, 8), forecast.Calendar{DaysPerWeek: 5})
	want := "**About 1 to 4 weeks from when we start, most likely about 2 weeks.**\n\n" +
		"Based on judgment, not on past work.\n"
	if got := Answer(r); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	r.Basis, r.Shipped = forecast.BasisHistory, 163
	if got := Answer(r); !strings.Contains(got, "\n\nBased on 163 finished pieces of past work.\n") {
		t.Errorf("got %q", got)
	}
}

func TestAnswerEqualEnds(t *testing.T) {
	r := read(t, forecast.Range{Low: 10, Likely: 10, High: 10}, forecast.Calendar{DaysPerWeek: 5})
	want := "**About 2 weeks from when we start.**\n\n"
	if got := Answer(r); !strings.HasPrefix(got, want) {
		t.Errorf("got %q, want it to start %q", got, want)
	}
}

func TestAnswerDates(t *testing.T) {
	cases := []struct {
		name string
		work forecast.Range
		want string
	}{
		{"days", forecast.Range{Low: 2, Likely: 4, High: 8},
			"Starting 4 January 2027, we expect to finish between 5 January 2027 and 13 January 2027, most likely on 7 January 2027."},
		{"one day", forecast.Range{Low: 3, Likely: 3, High: 3},
			"Starting 4 January 2027, we expect to finish on 6 January 2027."},
		{"weeks", forecast.Range{Low: 4, Likely: 8, High: 16},
			"Starting 4 January 2027, we expect to finish between the week of 4 January 2027 and the week of 25 January 2027, most likely the week of 11 January 2027."},
		{"one week", forecast.Range{Low: 10, Likely: 10, High: 10},
			"Starting 4 January 2027, we expect to finish in the week of 11 January 2027."},
		{"months", forecast.Range{Low: 20, Likely: 40, High: 80},
			"Starting 4 January 2027, we expect to finish between January 2027 and April 2027, most likely in February 2027."},
		{"one month", forecast.Range{Low: 70, Likely: 70, High: 70},
			"Starting 4 January 2027, we expect to finish in April 2027."},
	}
	for _, c := range cases {
		r := read(t, c.work, forecast.Calendar{Start: day("2027-01-04"), DaysPerWeek: 5})
		if got := Answer(r); !strings.HasSuffix(got, "\n\n"+c.want+"\n") {
			t.Errorf("%s: got %q, want it to end %q", c.name, got, c.want)
		}
	}
}

func TestWeekOfAWeekendFinish(t *testing.T) {
	if got := dateText(day("2027-01-17"), weeks); got != "the week of 11 January 2027" {
		t.Errorf("got %q", got)
	}
}

func TestTimeline(t *testing.T) {
	r := read(t, judgment(t, 8), forecast.Calendar{DaysPerWeek: 5})
	want := "| | Shortest | Most likely | Longest |\n" +
		"| --- | --- | --- | --- |\n" +
		"| Days of work | 4 | 8 | 16 |\n" +
		"| Start to finish | 1 week | 2 weeks | 4 weeks |\n"
	if got := Timeline(r); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	r = read(t, judgment(t, 8), forecast.Calendar{Start: day("2027-01-04"), DaysPerWeek: 5})
	want += "| Finish | the week of 4 January 2027 | the week of 11 January 2027 | the week of 25 January 2027 |\n"
	if got := Timeline(r); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBlocksKeepTheStandInAndJargonOut(t *testing.T) {
	for _, days := range []int{1, 4, 8, 40, 4000} {
		r := read(t, judgment(t, days), forecast.Calendar{DaysPerWeek: 1})
		out := strings.ToLower(Answer(r) + Timeline(r))
		for _, bad := range []string{"2001", "%", "daiku", "gate", "phase", "intake", "breakdown", "ticket", "room", "build"} {
			if strings.Contains(out, bad) {
				t.Errorf("%d days: %q holds %q", days, out, bad)
			}
		}
	}
}

// pieced is a piece with a window of low to high weekdays, and the dates given.
func pieced(name string, low, high int, dates ...string) Piece {
	p := Piece{Name: name, Weekdays: Window{low, high}}
	switch len(dates) {
	case 1:
		p.Finish = &WindowDates{dates[0], dates[0]}
	case 2:
		p.Finish = &WindowDates{dates[0], dates[1]}
	}
	return p
}

func TestRoadmap(t *testing.T) {
	head := "| Piece | Finished |\n| --- | --- |\n"
	length := func(s string) string { return "about " + s + " from when we start" }
	between := func(a, b string) string { return "between " + a + " and " + b }
	cases := []struct {
		name  string
		high  int // the headline's, which sets the unit
		start string
		piece Piece
		want  string
	}{
		{"days", 9, "", pieced("A", 2, 5), length("2 to 5 working days")},
		{"one day", 9, "", pieced("A", 1, 1), length("1 working day")},
		{"weeks, rounded out", 25, "", pieced("A", 4, 9), length("1 to 2 weeks")},
		{"one week", 25, "", pieced("A", 5, 5), length("1 week")},
		{"months", 130, "", pieced("A", 4, 44), length("1 to 3 months")},
		{"one month", 130, "", pieced("A", 1, 21), length("1 month")},
		{"dated days", 9, "2027-01-04", pieced("A", 2, 5, "2027-01-05", "2027-01-08"), between("5 January 2027", "8 January 2027")},
		{"one date", 9, "2027-01-04", pieced("A", 2, 2, "2027-01-05"), "5 January 2027"},
		{"dated weeks", 25, "2027-01-04", pieced("A", 4, 9, "2027-01-07", "2027-01-14"),
			between("the week of 4 January 2027", "the week of 11 January 2027")},
		{"the same week", 25, "2027-01-04", pieced("A", 4, 5, "2027-01-07", "2027-01-08"), "the week of 4 January 2027"},
		{"dated months", 130, "2027-01-04", pieced("A", 4, 44, "2027-01-07", "2027-03-05"), between("January 2027", "March 2027")},
		{"one dated month", 130, "2027-01-04", pieced("A", 4, 9, "2027-01-07", "2027-01-14"), "January 2027"},
	}
	for _, c := range cases {
		r := Reading{Weekdays: forecast.Range{Low: 1, Likely: 2, High: c.high}}
		if c.start != "" {
			r.Start = day(c.start)
		}
		if got, want := Roadmap(r, []Piece{c.piece}), head+"| A | "+c.want+" |\n"; got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
	}
}

func TestRoadmapRowsAndNone(t *testing.T) {
	r := Reading{Weekdays: forecast.Range{Low: 8, Likely: 15, High: 25}}
	// Every row uses the headline's unit, though the first is only days long.
	got := Roadmap(r, []Piece{pieced("Sign in", 2, 5), pieced("Orders", 8, 25)})
	want := "| Piece | Finished |\n| --- | --- |\n" +
		"| Sign in | about 1 week from when we start |\n" +
		"| Orders | about 1 to 5 weeks from when we start |\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for name, got := range map[string]string{
		"no pieces": Roadmap(r, nil),
		"a start date and no dates": Roadmap(Reading{Weekdays: r.Weekdays, Start: day("2027-01-04")},
			[]Piece{pieced("Sign in", 2, 5)}),
		"a date that can't be read": Roadmap(Reading{Weekdays: r.Weekdays, Start: day("2027-01-04")},
			[]Piece{pieced("Sign in", 2, 5, "soon")}),
	} {
		if got != "Not calculated yet.\n" {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

// D15: a name comes out of the page as it was typed.
func TestRoadmapNamesComeOutAsTyped(t *testing.T) {
	names := []string{
		`a \ b`, "a ` b `c`", "*em* **strong**", "_em_ snake_case", "[text](https://example.com)", "![image](x.png)",
		"<b>bold</b> <https://example.com>", "a | b \\| c", "x & y &nbsp; &#38;", "~~gone~~",
		"<!-- a comment -->", "<!-- open", "closed -->", "<!-- daiku:answer -->", "<!-- /daiku:roadmap -->",
		"# heading", "- item", "1. item", `ends in \`,
	}
	var pieces []Piece
	for _, name := range names {
		pieces = append(pieces, pieced(name, 5, 10))
	}
	r := Reading{Weekdays: forecast.Range{Low: 5, Likely: 10, High: 20}}
	block := Roadmap(r, pieces)
	doc := "# T\n\n" + block + "\nAfter.\n"
	res := printhtml.Render(printhtml.Page{Source: doc})
	if res.HTML == nil || res.Warned != nil {
		t.Fatalf("result = %+v\n%s", res, block)
	}
	for _, name := range names {
		if !strings.Contains(string(res.HTML), "<td>"+html.EscapeString(name)+"</td>") {
			t.Errorf("%q isn't on the page:\n%s", name, res.HTML)
		}
	}
	// No name opens a comment or forms a marker line.
	full := "<!-- daiku:answer -->\n<!-- /daiku:answer -->\n<!-- daiku:timeline -->\n<!-- /daiku:timeline -->\n" +
		"<!-- daiku:roadmap -->\n" + block + "<!-- /daiku:roadmap -->\n"
	lines, at, err := findBlocks("v2.md", []byte(full), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := openComments(lines, at); got != nil {
		t.Errorf("open comments = %+v", got)
	}
}
