// Package estimate keeps first estimates. It words a range of work days for the
// person who asked for it, and writes those words into daiku's blocks of the
// document.
package estimate

import (
	"fmt"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
)

// standIn is the Monday lengths count from when there is no start date (D15).
// It is never stored or shown.
var standIn = time.Date(2001, time.January, 1, 0, 0, 0, 0, time.UTC)

// Lengths is how long each value of work takes on cal, in weekdays (Monday to
// Friday, at least 1), and the date it ends on. With no cal.Start the dates are
// zero.
func Lengths(work forecast.Range, cal forecast.Calendar) (forecast.Range, forecast.Dates, error) {
	dated := !cal.Start.IsZero()
	if !dated {
		cal.Start = standIn
	}
	finish, err := cal.Finish(work)
	if err != nil {
		return forecast.Range{}, forecast.Dates{}, err
	}
	y, m, d := cal.Start.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	length := forecast.Range{
		Low:    weekdays(start, finish.Low),
		Likely: weekdays(start, finish.Likely),
		High:   weekdays(start, finish.High),
	}
	if !dated {
		finish = forecast.Dates{}
	}
	return length, finish, nil
}

// weekdays counts the Mondays to Fridays from start to end inclusive, and is at
// least 1, for work that only falls on a weekend.
func weekdays(start, end time.Time) int {
	n := 0
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		if d.Weekday() != time.Saturday && d.Weekday() != time.Sunday {
			n++
		}
	}
	return max(1, n)
}

// unit is what the reader counts in. It is mul/div of a weekday: a week is 5
// weekdays, and a month is 65/3.
type unit struct {
	name     string
	mul, div int
}

var (
	days   = unit{"working day", 1, 1}
	weeks  = unit{"week", 1, 5}
	months = unit{"month", 3, 65}
)

// span is a range of weekdays in the reader's unit.
type span struct {
	unit              unit
	low, likely, high int
}

// spanOf picks the unit from the high value.
func spanOf(length forecast.Range) span {
	u := months
	switch {
	case length.High < 10:
		u = days
	case length.High < 65:
		u = weeks
	}
	return spanIn(u, length)
}

// spanIn is length in u: low rounded down, likely to the nearest with halves up
// and high up, none below 1.
func spanIn(u unit, length forecast.Range) span {
	return span{
		unit:   u,
		low:    max(1, length.Low*u.mul/u.div),
		likely: max(1, (2*length.Likely*u.mul+u.div)/(2*u.div)),
		high:   max(1, (length.High*u.mul+u.div-1)/u.div),
	}
}

func (s span) value(n int) string {
	if n == 1 {
		return "1 " + s.unit.name
	}
	return fmt.Sprintf("%d %ss", n, s.unit.name)
}

// ends is the range as one value when its ends are equal.
func (s span) ends() string {
	if s.low == s.high {
		return s.value(s.high)
	}
	return fmt.Sprintf("%d to %s", s.low, s.value(s.high))
}

// dateText is a date at the grain of u.
func dateText(d time.Time, u unit) string {
	switch u {
	case weeks:
		monday := d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
		return "the week of " + monday.Format("2 January 2006")
	case months:
		return d.Format("January 2006")
	}
	return d.Format("2 January 2006")
}

// Reading is what the reader is told about one estimate.
type Reading struct {
	Work     forecast.Range // days of work
	Weekdays forecast.Range // length, from Lengths
	Start    time.Time      // zero with no start date
	Finish   forecast.Dates // read only with a start date
	Basis    forecast.Basis
	Shipped  int // finished builds, for BasisHistory
}

// Answer is the text of the answer block.
func Answer(r Reading) string {
	s := spanOf(r.Weekdays)
	text := "**About " + s.ends() + " from when we start"
	if s.low != s.high {
		text += ", most likely about " + s.value(s.likely)
	}
	text += ".**\n\n"
	if r.Basis == forecast.BasisHistory {
		text += fmt.Sprintf("Based on %d finished pieces of past work.\n", r.Shipped)
	} else {
		text += "Based on judgment, not on past work.\n"
	}
	if r.Start.IsZero() {
		return text
	}
	return text + "\nStarting " + dateText(r.Start, days) + ", we expect to finish " + finishText(r.Finish, s.unit) + ".\n"
}

func finishText(f forecast.Dates, u unit) string {
	// The words before one date, and before the likely one of a range.
	one, likely := "on ", "on "
	switch u {
	case weeks:
		one, likely = "in ", ""
	case months:
		one, likely = "in ", "in "
	}
	low, high := dateText(f.Low, u), dateText(f.High, u)
	if low == high {
		return one + high
	}
	return "between " + low + " and " + high + ", most likely " + likely + dateText(f.Likely, u)
}

// Timeline is the text of the timeline block.
func Timeline(r Reading) string {
	s := spanOf(r.Weekdays)
	row := func(name, low, likely, high string) string {
		return "| " + name + " | " + low + " | " + likely + " | " + high + " |\n"
	}
	text := "| | Shortest | Most likely | Longest |\n| --- | --- | --- | --- |\n" +
		row("Days of work", fmt.Sprint(r.Work.Low), fmt.Sprint(r.Work.Likely), fmt.Sprint(r.Work.High)) +
		row("Start to finish", s.value(s.low), s.value(s.likely), s.value(s.high))
	if !r.Start.IsZero() {
		text += row("Finish", dateText(r.Finish.Low, s.unit), dateText(r.Finish.Likely, s.unit), dateText(r.Finish.High, s.unit))
	}
	return text
}

// PieceWords is when the reader is told each piece and everything above it are
// finished, in the headline's unit (D13). It is nil when a start date has no
// window dates that can be read.
func PieceWords(r Reading, pieces []Piece) []string {
	u := spanOf(r.Weekdays).unit
	var out []string
	for _, p := range pieces {
		var when string
		if r.Start.IsZero() {
			s := spanIn(u, forecast.Range{Low: p.Weekdays.Low, High: p.Weekdays.High})
			when = "about " + s.ends() + " from when we start"
		} else {
			if p.Finish == nil {
				return nil
			}
			low, lowErr := time.Parse(time.DateOnly, p.Finish.Low)
			high, highErr := time.Parse(time.DateOnly, p.Finish.High)
			if lowErr != nil || highErr != nil {
				return nil
			}
			when = dateText(low, u)
			if to := dateText(high, u); to != when {
				when = "between " + when + " and " + to
			}
		}
		out = append(out, when)
	}
	return out
}

// Roadmap is the text of the road map block: each piece, and when it and
// everything above it are finished.
func Roadmap(r Reading, pieces []Piece) string {
	words := PieceWords(r, pieces)
	if words == nil {
		return "Not calculated yet.\n"
	}
	text := "| Piece | Finished |\n| --- | --- |\n"
	for i, p := range pieces {
		text += "| " + escapeName.Replace(p.Name) + " | " + words[i] + " |\n"
	}
	return text
}

// escapeName keeps a piece's name as typed inside a table cell: no markdown, no
// comment, and no second line that could pass as a marker (D15).
var escapeName = strings.NewReplacer(
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`, "<", `\<`, ">", `\>`,
	"|", `\|`, "&", `\&`, "~", `\~`, "\r", " ", "\n", " ",
)
