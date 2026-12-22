package estimate

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/history"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/text"
)

// The values of Answers.RepoChoice; "" is no choice yet.
const (
	repoNamed  = "named"
	repoPicked = "picked"
	repoNone   = "none"
)

// Change is the answers one Set names. A nil field isn't named, and keeps what
// is saved.
type Change struct {
	Repo        *string
	NoRepo      bool // no repo's history applies
	PieceCount  *PieceCount
	Days        *int
	DaysPerWeek *int
	Start       *string // YYYY-MM-DD
	NoStart     bool
	Waits       []Wait // replaces the whole list
	NoWaits     bool
	Buffer      *int
	Range       *Range // the person's own range, with Reason
	Reason      *string
}

// SetResult is what Set did.
type SetResult struct {
	Estimate        Estimate
	HistoryRepo     string // whose history the range used; "" is none
	Picked          bool   // daiku chose HistoryRepo itself
	DroppedOverride bool   // a saved range no longer holds
}

// Set merges c into the answers of estimate id's last version, calculates the
// range again, and writes the record and daiku's blocks. Everything is checked
// before either file is written (D13).
func Set(root string, id int, c Change, loc *time.Location) (SetResult, error) {
	e, err := Load(root, id)
	if err != nil {
		return SetResult{}, err
	}
	v := &e.Versions[len(e.Versions)-1]
	if v.GivenAt != "" {
		return SetResult{}, errs.New("EstimateGiven", fmt.Sprintf(
			"daiku: estimate %d is locked: version %d was given on %s; make a new one with `daiku estimate new <title>`", id, v.Version, v.GivenAt))
	}
	rel := e.Document(*v)
	doc, err := readDocument(root, rel)
	if err != nil {
		return SetResult{}, err
	}
	a, err := merge(v.Answers, c)
	if err != nil {
		return SetResult{}, err
	}

	var reg repos.Registry
	if c.Repo != nil || a.PieceCount != nil {
		if reg, err = repos.Load(root, "daiku"); err != nil {
			return SetResult{}, errs.WrapMsg("EstimateRepo", err.Error()+"; fix it, then run the command again", err)
		}
	}
	if c.Repo != nil {
		if _, ok := reg.Repos[*c.Repo]; !ok {
			return SetResult{}, errs.New("EstimateRepo", fmt.Sprintf("daiku: --repo %q isn't registered; pass a name from `daiku repo list`", *c.Repo))
		}
	}

	res := SetResult{}
	var calc forecast.Result
	var sample *Sample
	if p := a.PieceCount; p != nil {
		if err := chooseRepo(&a, reg); err != nil {
			return SetResult{}, err
		}
		h, err := history.Load(root, a.Repo, loc)
		if err != nil {
			return SetResult{}, err
		}
		if !forecast.Enough(h.Shipped, h.Daily) {
			return SetResult{}, errs.New("EstimateHistory", fmt.Sprintf(
				"daiku: --pieces %s: repo %q has %d finished builds over %d active days, and past work needs at least 10 of each; give --days instead",
				p, a.Repo, h.Shipped, len(h.Daily)))
		}
		if calc, err = forecast.FromPieces(p.Low, p.High, h.Shipped, h.Daily, nil); err != nil {
			return SetResult{}, err
		}
		sample = &Sample{Shipped: h.Shipped, DaysByShips: map[int]int{}}
		for _, ships := range h.Daily {
			sample.DaysByShips[ships]++
		}
		res.HistoryRepo, res.Picked = a.Repo, a.RepoChoice == repoPicked
	} else if calc, err = forecast.FromJudgment(a.Days, nil); err != nil {
		return SetResult{}, err
	}

	// A range the person gave holds for the size and repo it was given for.
	switch {
	case c.Range != nil:
		v.Override = &Override{Range: *c.Range, Reason: *c.Reason}
	case v.Override != nil && (c.PieceCount != nil || c.Days != nil || c.Repo != nil || c.NoRepo):
		v.Override, res.DroppedOverride = nil, true
	}
	v.Answers, v.Sample = a, sample
	v.Calculated = &Calculated{Range: Range(calc.Range), Basis: calc.Basis}

	cal := forecast.Calendar{DaysPerWeek: a.DaysPerWeek, Buffer: a.Buffer}
	if a.Start != "" {
		if cal.Start, err = parseStart(a.Start); err != nil {
			return SetResult{}, err
		}
	}
	for _, w := range a.Waits {
		cal.Waits = append(cal.Waits, forecast.Wait(w))
	}
	work, _ := v.inUse()
	length, finish, err := Lengths(work, cal)
	if err != nil {
		return SetResult{}, err
	}
	weekdays := Range(length)
	v.Weekdays, v.Finish = &weekdays, nil
	if a.Start != "" {
		v.Finish = &Finish{
			Low:    finish.Low.Format(time.DateOnly),
			Likely: finish.Likely.Format(time.DateOnly),
			High:   finish.High.Format(time.DateOnly),
		}
	}

	r, ok := v.Reading()
	if !ok {
		return SetResult{}, errs.New("EstimateDate", fmt.Sprintf("daiku: --start %q ends past the year 9999; give an earlier date", a.Start))
	}
	doc, err = replaceBlocks(rel, doc, Answer(r), Timeline(r))
	if err != nil {
		return SetResult{}, err
	}
	docFile := filepath.Join(root, filepath.FromSlash(rel))
	for _, p := range []string{filepath.Join(root, filepath.FromSlash(e.Dir), recordFile), docFile} {
		if err := workspace.CheckPath(root, p); err != nil {
			return SetResult{}, errs.WrapMsg("EstimatePath", err.Error()+"; replace the link with a real folder or file", err)
		}
	}
	if err := save(root, e); err != nil {
		return SetResult{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s/%s: %s; make it writable",
			e.Dir, recordFile, text.ShownPathErrorText(err)), err)
	}
	if err := workspace.WriteFile(root, docFile, doc, 0o644); err != nil {
		return SetResult{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s: %s; make it writable, then run `daiku estimate set %d` again",
			rel, text.ShownPathErrorText(err), id), err)
	}
	res.Estimate = e
	return res, nil
}

// merge is saved with what c names over it, or a refusal of what is wrong with
// either. The repo's own checks need the registry, and are Set's.
func merge(saved Answers, c Change) (Answers, error) {
	a := saved
	refuse := func(format string, args ...any) (Answers, error) {
		return Answers{}, errs.New("EstimateAnswer", "daiku: "+fmt.Sprintf(format, args...))
	}
	switch {
	case c.PieceCount != nil && c.Days != nil:
		return refuse("--pieces %s and --days %d are both sizes; give one of them", c.PieceCount, *c.Days)
	case c.Repo != nil && c.NoRepo:
		return refuse("--repo %q and --no-repo contradict each other; give one of them", *c.Repo)
	case c.Start != nil && c.NoStart:
		return refuse("--start %q and --no-start contradict each other; give one of them", *c.Start)
	case c.Waits != nil && c.NoWaits:
		return refuse("--wait %q and --no-wait contradict each other; give one of them", waitNames(c.Waits))
	case c.Range != nil && (c.Reason == nil || strings.TrimSpace(*c.Reason) == ""):
		return refuse("--range %d/%d/%d has no reason; add --reason <r>", c.Range.Low, c.Range.Likely, c.Range.High)
	case c.Range == nil && c.Reason != nil:
		return refuse("--reason %q has no range; add --range <low>/<likely>/<high>", *c.Reason)
	}
	if r := c.Range; r != nil && (r.Low < 1 || r.Likely < r.Low || r.High < r.Likely) {
		return refuse("--range is %d/%d/%d; give days of 1 or more, in the order low/likely/high", r.Low, r.Likely, r.High)
	}

	if c.PieceCount != nil {
		p := *c.PieceCount
		a.PieceCount, a.Days = &p, 0
	}
	if c.Days != nil {
		a.PieceCount, a.Days = nil, *c.Days
	}
	switch p := a.PieceCount; {
	case p != nil:
		if p.Low < 1 || p.High < p.Low {
			return refuse("--pieces is %s; give counts of 1 or more, smaller first", p)
		}
	case a.Days == 0 && c.Days == nil:
		return refuse("the estimate has no size; give --pieces <n|low-high> or --days <n>")
	case a.Days < 1:
		return refuse("--days is %d; give a whole number of 1 or more", a.Days)
	}

	if c.DaysPerWeek != nil {
		a.DaysPerWeek = *c.DaysPerWeek
	}
	if a.DaysPerWeek < 1 || a.DaysPerWeek > 7 {
		return refuse("--days-per-week is %d; give 1 to 7", a.DaysPerWeek)
	}
	if c.Buffer != nil {
		a.Buffer = *c.Buffer
	}
	if a.Buffer < 0 {
		return refuse("--buffer is %d; give 0 or more days", a.Buffer)
	}
	if c.Waits != nil {
		a.Waits = c.Waits
	}
	if c.NoWaits {
		a.Waits = nil
	}
	a.Waits = append([]Wait{}, a.Waits...) // [] in the record, never null
	for _, w := range a.Waits {
		if strings.TrimSpace(w.Name) == "" {
			return refuse("--wait name is %q; say what is being waited on", w.Name)
		}
		if w.Days < 0 {
			return refuse("--wait %q is %d days; give 0 or more", w.Name, w.Days)
		}
	}
	if c.Start != nil {
		if _, err := parseStart(*c.Start); err != nil {
			return Answers{}, err
		}
		a.Start = *c.Start
	}
	if c.NoStart {
		a.Start = ""
	}
	if c.Repo != nil {
		a.Repo, a.RepoChoice = *c.Repo, repoNamed
	}
	if c.NoRepo {
		a.Repo, a.RepoChoice = "", repoNone
	}
	return a, nil
}

// parseStart refuses the zero date too, which would read as no start date.
func parseStart(s string) (time.Time, error) {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil || t.IsZero() {
		return time.Time{}, errs.New("EstimateAnswer", fmt.Sprintf("daiku: --start is %q; give a date as YYYY-MM-DD", s))
	}
	return t, nil
}

func waitNames(waits []Wait) string {
	var names []string
	for _, w := range waits {
		names = append(names, w.Name)
	}
	return strings.Join(names, ", ")
}

// String is the count as --pieces takes it.
func (p PieceCount) String() string {
	if p.Low == p.High {
		return fmt.Sprint(p.Low)
	}
	return fmt.Sprintf("%d-%d", p.Low, p.High)
}

// chooseRepo settles whose history a piece count uses: the named or saved repo,
// else the only one that isn't archived, which daiku remembers (D9, D10).
func chooseRepo(a *Answers, reg repos.Registry) error {
	refuse := func(format string, args ...any) error {
		return errs.New("EstimateRepo", fmt.Sprintf("daiku: --pieces %s: ", a.PieceCount)+fmt.Sprintf(format, args...))
	}
	switch {
	case a.RepoChoice == repoNone:
		return refuse("no repo applies, so there is no past work to use; give --days instead")
	case a.Repo == "":
		live := slices.DeleteFunc(reg.Names(), reg.IsArchived)
		if len(live) != 1 {
			return refuse("there are %d active repos, so none is picked; name one with --repo <name>, or give --days", len(live))
		}
		a.Repo, a.RepoChoice = live[0], repoPicked
	default:
		if _, ok := reg.Repos[a.Repo]; !ok {
			return refuse("repo %q is no longer registered; name another with --repo <name>, or give --days", a.Repo)
		}
	}
	return nil
}

// inUse is the range the reader is told about, and its basis: the person's, on
// judgment, else the calculated one. v.Calculated must be set.
func (v Version) inUse() (forecast.Range, forecast.Basis) {
	if o := v.Override; o != nil {
		return forecast.Range(o.Range), forecast.BasisJudgment
	}
	return forecast.Range(v.Calculated.Range), v.Calculated.Basis
}

// Reading is what the reader is told about v, from what the record stores (D7).
// It is false with no range yet, or with stored dates that can't be read.
func (v Version) Reading() (Reading, bool) {
	if v.Calculated == nil || v.Weekdays == nil {
		return Reading{}, false
	}
	work, basis := v.inUse()
	r := Reading{Work: work, Weekdays: forecast.Range(*v.Weekdays), Basis: basis}
	if v.Sample != nil {
		r.Shipped = v.Sample.Shipped
	}
	if v.Answers.Start == "" {
		return r, true
	}
	if v.Finish == nil {
		return Reading{}, false
	}
	for _, d := range []struct {
		from string
		to   *time.Time
	}{
		{v.Answers.Start, &r.Start},
		{v.Finish.Low, &r.Finish.Low},
		{v.Finish.Likely, &r.Finish.Likely},
		{v.Finish.High, &r.Finish.High},
	} {
		t, err := time.Parse(time.DateOnly, d.from)
		if err != nil {
			return Reading{}, false
		}
		*d.to = t
	}
	return r, true
}
