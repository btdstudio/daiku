package estimate

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/plan"
)

// checkPieces is named, the pieces as --piece gave them, made ready to save for
// v, a planned version: names and ids tidied, and every ticket of v in exactly
// one piece, none before a piece it depends on (R16, R17).
func checkPieces(root string, v Version, named []Piece) ([]Piece, error) {
	refuse := func(format string, args ...any) ([]Piece, error) {
		return nil, errs.New("EstimatePiece", "daiku: --piece"+fmt.Sprintf(format, args...))
	}
	ids, err := ticketIDs(root)
	if err != nil {
		return nil, err
	}
	counted := map[string]bool{}
	for _, t := range v.Tickets {
		counted[t.ID] = true
	}

	var out []Piece
	in := map[string]int{} // the piece each ticket is in
	names := map[string]bool{}
	for _, p := range named {
		name := strings.Join(strings.Fields(p.Name), " ")
		switch {
		case name == "":
			return refuse(" %q has no name; give it a plain name before the =", strings.Join(p.Tickets, ","))
		case strings.ContainsFunc(name, unicode.IsControl):
			return refuse(" %q: the name holds a control character; type it again", name)
		case ticketRe.MatchString(name) || ids != nil && ids.MatchString(name):
			return refuse(" %q: the name holds a ticket id, which the reader mustn't see; use plain words", name)
		case daikuRe.MatchString(name):
			return refuse(" %q: the name holds the word daiku, which the reader mustn't see; use other words", name)
		case names[name]:
			return refuse(" %q is named twice; give each piece its own name, with all its tickets", name)
		}
		names[name] = true
		piece := Piece{Name: name}
		for _, id := range p.Tickets {
			if id = strings.TrimSpace(id); id == "" {
				continue
			}
			if !counted[id] {
				return refuse(" %q: ticket %q %s", name, id, whyNotCounted(root, v, id))
			}
			if i, ok := in[id]; ok {
				if i == len(out) {
					return refuse(" %q: ticket %s is listed twice; name it once", name, id)
				}
				return refuse(" %q: ticket %s is already in %q; keep it in one piece", name, id, out[i].Name)
			}
			in[id], piece.Tickets = len(out), append(piece.Tickets, id)
		}
		if piece.Tickets == nil {
			return refuse(" %q has no tickets; list them after the =, or leave the piece out", name)
		}
		out = append(out, piece)
	}

	var missing []string
	for _, t := range v.Tickets {
		if _, ok := in[t.ID]; !ok {
			missing = append(missing, t.ID)
		}
	}
	if missing != nil {
		return refuse(": no piece holds %s; put every ticket in one", strings.Join(missing, ", "))
	}
	for _, t := range v.Tickets {
		for _, dep := range t.DependsOn {
			if i, ok := in[dep]; ok && i > in[t.ID] {
				return refuse(" %q: ticket %s depends on %s, which is in the later piece %q; move one of them",
					out[in[t.ID]].Name, t.ID, dep, out[i].Name)
			}
		}
	}
	return out, nil
}

// whyNotCounted says why id isn't one of v's tickets, as far as the plan's files
// tell, and what to do.
func whyNotCounted(root string, v Version, id string) string {
	// A plan that can't be read leaves only the general reason.
	if m, err := plan.Load(root, v.Plan); err == nil {
		if i := slices.IndexFunc(m.Tickets, func(t *ticket.Ticket) bool { return t.Supersedes == id && t.ID != id }); i >= 0 {
			return fmt.Sprintf("is superseded by %s; name that one if it's counted, or leave this out", m.Tickets[i].ID)
		}
		if i := slices.IndexFunc(m.Tickets, func(t *ticket.Ticket) bool { return t.ID == id && group(t) }); i >= 0 {
			article := "a"
			if m.Tickets[i].Type == ticket.Epic {
				article = "an"
			}
			return fmt.Sprintf("is %s %s, which only groups tickets; name the tickets under it", article, m.Tickets[i].Type)
		}
	}
	return fmt.Sprintf("isn't one of version %d's tickets; name one that is", v.Version)
}

// windows is v's pieces, each with the window for finishing everything up to and
// including it on cal (D10 to D12). v has a range. A window's low end has no
// waits or buffer and its high end has all of them, but the last one has them at
// both ends, so it is the headline.
func windows(v Version, cal forecast.Calendar) ([]Piece, error) {
	bare := cal
	bare.Buffer, bare.Waits = 0, nil
	upTo := rangesUpTo(v)
	out := slices.Clone(v.Pieces)
	for i := range out {
		work, err := upTo(out[i])
		if err != nil {
			return nil, err
		}
		from := bare
		if i == len(out)-1 {
			from = cal
		}
		low, first, err := Lengths(work, from)
		if err != nil {
			return nil, err
		}
		high, last, err := Lengths(work, cal)
		if err != nil {
			return nil, err
		}
		out[i].Weekdays, out[i].Finish = Window{low.Low, high.High}, nil
		if !cal.Start.IsZero() {
			out[i].Finish = &WindowDates{first.Low.Format(time.DateOnly), last.High.Format(time.DateOnly)}
		}
	}
	return out, nil
}

// rangesUpTo gives the days of work for everything up to each piece, called for
// the pieces in order. From past work it is each repo's range for its tickets so
// far, added up and scaled by v's correction. On judgment, or with an override,
// it is a share of the range by ticket count, low rounded down and high up.
func rangesUpTo(v Version) func(Piece) (forecast.Range, error) {
	work, basis := v.inUse()
	repoOf := map[string]string{}
	for _, t := range v.Tickets {
		repoOf[t.ID] = t.Repo
	}
	done, soFar := 0, map[string]int{}
	return func(p Piece) (forecast.Range, error) {
		for _, id := range p.Tickets {
			done++
			soFar[repoOf[id]]++
		}
		if basis != forecast.BasisHistory {
			low := max(1, work.Low*done/len(v.Tickets))
			// Only the ends are read; likely just has to be a valid number.
			return forecast.Range{Low: low, Likely: low, High: (work.High*done + len(v.Tickets) - 1) / len(v.Tickets)}, nil
		}
		var sum forecast.Range
		for _, s := range v.Samples {
			if soFar[s.Repo] == 0 {
				continue
			}
			// The record keeps the days by count, and their order doesn't matter.
			var daily []int
			for ships, days := range s.DaysByShips {
				daily = append(daily, slices.Repeat([]int{ships}, days)...)
			}
			r, err := forecast.FromHistory(soFar[s.Repo], s.Shipped, daily, v.Correction.ratios())
			if err != nil {
				return forecast.Range{}, err
			}
			sum.Low, sum.Likely, sum.High = sum.Low+r.Low, sum.Likely+r.Likely, sum.High+r.High
		}
		return sum, nil
	}
}
