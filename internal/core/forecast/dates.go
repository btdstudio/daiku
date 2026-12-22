package forecast

import (
	"strings"
	"time"
)

// Wait is time spent on someone else.
type Wait struct {
	Name string
	Days int // Monday to Friday
}

// Calendar is what turns work days into dates. The caller keeps the waits and
// the buffer, to list them as assumptions.
type Calendar struct {
	Start       time.Time // only its date is used
	DaysPerWeek int       // 1 to 7, counted from Monday
	Buffer      int       // the person's work days
	Waits       []Wait
}

// Dates is when the work of a Range ends, each at midnight UTC.
type Dates struct{ Low, Likely, High time.Time }

// Finish returns the date each value of r ends on: its work days and the buffer
// from the start date, which counts if it is a work day, then the waits.
func (c Calendar) Finish(r Range) (Dates, error) {
	if err := c.check(r); err != nil {
		return Dates{}, err
	}
	return Dates{c.end(r.Low), c.end(r.Likely), c.end(r.High)}, nil
}

func (c Calendar) check(r Range) error {
	if c.Start.IsZero() {
		return invalid("start date is not set; pass the date the work starts")
	}
	if c.DaysPerWeek < 1 || c.DaysPerWeek > 7 {
		return invalid("days per week is %d; give 1 to 7", c.DaysPerWeek)
	}
	if c.Buffer < 0 || c.Buffer > maxDays {
		return invalid("buffer is %d days; give 0 to %d", c.Buffer, maxDays)
	}
	for _, w := range c.Waits {
		if strings.TrimSpace(w.Name) == "" {
			return invalid("wait name is %q; say what is being waited on", w.Name)
		}
		if w.Days < 0 || w.Days > maxDays {
			return invalid("wait %q is %d days; give 0 to %d", w.Name, w.Days, maxDays)
		}
	}
	for _, v := range []struct {
		name string
		days int
	}{{"low", r.Low}, {"likely", r.Likely}, {"high", r.High}} {
		if v.days < 1 || v.days > maxDays {
			return invalid("%s work days is %d; give 1 to %d", v.name, v.days, maxDays)
		}
	}
	return nil
}

func (c Calendar) end(days int) time.Time {
	y, m, d := c.Start.Date()
	// The day before the start, so the start itself can count.
	date := time.Date(y, m, d-1, 0, 0, 0, 0, time.UTC)
	date = advance(date, days+c.Buffer, c.DaysPerWeek)
	for _, w := range c.Waits {
		date = advance(date, w.Days, 5)
	}
	return date
}

// advance is the nth day after date among the first perWeek days of each week,
// counted from Monday. With n of 0 it is date.
func advance(date time.Time, n, perWeek int) time.Time {
	for n > 0 {
		date = date.AddDate(0, 0, 1)
		if (int(date.Weekday())+6)%7 < perWeek {
			n--
		}
	}
	return date
}
