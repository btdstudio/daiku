package forecast

import (
	"slices"
	"testing"
	"time"
)

// jan is a day of January 2027 at midnight UTC. The 4th is a Monday.
func jan(day int) time.Time { return time.Date(2027, time.January, day, 0, 0, 0, 0, time.UTC) }

func TestFinish(t *testing.T) {
	wait := func(days ...int) []Wait {
		var w []Wait
		for _, d := range days {
			w = append(w, Wait{Name: "legal review", Days: d})
		}
		return w
	}
	for _, c := range []struct {
		name string
		cal  Calendar
		days int
		want int // of January 2027
	}{
		{"no wait", Calendar{Start: jan(4), DaysPerWeek: 5}, 5, 8},
		{"3-day wait", Calendar{Start: jan(4), DaysPerWeek: 5, Waits: wait(3)}, 5, 13},
		{"2 days a week", Calendar{Start: jan(4), DaysPerWeek: 2}, 5, 18},
		{"2 days a week, 3-day wait", Calendar{Start: jan(4), DaysPerWeek: 2, Waits: wait(3)}, 5, 21},
		{"start on a Saturday", Calendar{Start: jan(9), DaysPerWeek: 5}, 1, 11},
		{"start off a work day", Calendar{Start: jan(7), DaysPerWeek: 2}, 1, 11},
		{"start off a work day, 3 days", Calendar{Start: jan(7), DaysPerWeek: 2}, 3, 18},
		{"7 days a week", Calendar{Start: jan(9), DaysPerWeek: 7}, 3, 11},
		{"1 day a week", Calendar{Start: jan(4), DaysPerWeek: 1}, 3, 18},
		{"wait over a weekend", Calendar{Start: jan(7), DaysPerWeek: 5, Waits: wait(2)}, 1, 11},
		{"wait from a Saturday", Calendar{Start: jan(9), DaysPerWeek: 7, Waits: wait(1)}, 1, 11},
		{"two waits", Calendar{Start: jan(4), DaysPerWeek: 5, Waits: wait(2, 3)}, 1, 11},
		{"buffer", Calendar{Start: jan(4), DaysPerWeek: 5, Buffer: 2}, 3, 8},
		{"buffer at 2 days a week", Calendar{Start: jan(4), DaysPerWeek: 2, Buffer: 2}, 1, 11},
		{"buffer, then wait", Calendar{Start: jan(4), DaysPerWeek: 2, Buffer: 1, Waits: wait(1)}, 2, 12},
		{"zero buffer and wait", Calendar{Start: jan(9), DaysPerWeek: 7, Waits: wait(0)}, 1, 9},
	} {
		got, err := c.cal.Finish(Range{c.days, c.days, c.days})
		if want := (Dates{jan(c.want), jan(c.want), jan(c.want)}); err != nil || got != want {
			t.Errorf("%s: %v, %v, want January %d", c.name, got, err, c.want)
		}
	}
}

func TestFinishEachValue(t *testing.T) {
	cal := Calendar{Start: jan(4), DaysPerWeek: 5, Waits: []Wait{{"legal review", 3}}}
	waits := slices.Clone(cal.Waits)
	r := Range{1, 5, 6}
	got, err := cal.Finish(r)
	if want := (Dates{jan(7), jan(13), jan(14)}); err != nil || got != want {
		t.Errorf("Finish = %v, %v, want %v", got, err, want)
	}
	if r != (Range{1, 5, 6}) || !slices.Equal(cal.Waits, waits) {
		t.Errorf("inputs changed: %v, %v", r, cal.Waits)
	}
	if again, err := cal.Finish(r); err != nil || again != got {
		t.Errorf("again = %v, %v, want %v", again, err, got)
	}
}

func TestFinishKeepsTheStartsOwnDate(t *testing.T) {
	for _, start := range []time.Time{
		time.Date(2027, time.January, 4, 0, 30, 0, 0, time.FixedZone("east", 14*60*60)),
		time.Date(2027, time.January, 4, 23, 30, 0, 0, time.FixedZone("west", -12*60*60)),
	} {
		got, err := Calendar{Start: start, DaysPerWeek: 5}.Finish(Range{1, 1, 1})
		if err != nil || got != (Dates{jan(4), jan(4), jan(4)}) {
			t.Errorf("start %v: %v, %v", start, got, err)
		}
	}
}

func TestFinishErrors(t *testing.T) {
	good := Calendar{Start: jan(4), DaysPerWeek: 5}
	one := Range{1, 1, 1}
	for _, c := range []struct {
		change func(*Calendar, *Range)
		parts  []string
	}{
		{func(c *Calendar, _ *Range) { c.DaysPerWeek = 0 }, []string{"days per week", "0"}},
		{func(c *Calendar, _ *Range) { c.DaysPerWeek = -1 }, []string{"days per week", "-1"}},
		{func(c *Calendar, _ *Range) { c.DaysPerWeek = 8 }, []string{"days per week", "8"}},
		{func(c *Calendar, _ *Range) { c.Buffer = -1 }, []string{"buffer", "-1"}},
		{func(c *Calendar, _ *Range) { c.Buffer = 10001 }, []string{"buffer", "10001"}},
		{func(c *Calendar, _ *Range) { c.Waits = []Wait{{"legal", -1}} }, []string{`"legal"`, "-1"}},
		{func(c *Calendar, _ *Range) { c.Waits = []Wait{{"legal", 10001}} }, []string{`"legal"`, "10001"}},
		{func(c *Calendar, _ *Range) { c.Waits = []Wait{{"", 2}} }, []string{"wait", `""`}},
		{func(c *Calendar, _ *Range) { c.Waits = []Wait{{"legal", 1}, {" ", 2}} }, []string{"wait", `" "`}},
		{func(c *Calendar, _ *Range) { c.Start = time.Time{} }, []string{"start date"}},
		{func(_ *Calendar, r *Range) { r.Low = 0 }, []string{"low", "0"}},
		{func(_ *Calendar, r *Range) { r.Likely = -4 }, []string{"likely", "-4"}},
		{func(_ *Calendar, r *Range) { r.High = 0 }, []string{"high", "0"}},
		{func(_ *Calendar, r *Range) { r.High = 10001 }, []string{"high", "10001"}},
	} {
		cal, r := good, one
		c.change(&cal, &r)
		got, err := cal.Finish(r)
		wantError(t, err, c.parts...)
		if got != (Dates{}) {
			t.Errorf("%v: dates %v with an error", c.parts, got)
		}
	}
	edge := Calendar{Start: jan(4), DaysPerWeek: 1, Buffer: 10000, Waits: []Wait{{"legal", 10000}}}
	if _, err := edge.Finish(Range{10000, 10000, 10000}); err != nil {
		t.Errorf("at the limits: %v", err)
	}
}
