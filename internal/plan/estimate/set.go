package estimate

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/history"
	"github.com/btdstudio/daiku/internal/core/outcome"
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
	Pieces      []Piece // the whole road map, in order; only names and tickets are read
}

// SetResult is what Set did.
type SetResult struct {
	Estimate        Estimate
	HistoryRepo     string // whose history the range used; "" is none
	Picked          bool   // daiku chose HistoryRepo itself
	DroppedOverride bool   // a saved range no longer holds
	ClearedDays     int    // saved --days that past work replaced; 0 is none
	Warnings        []outcome.Warning
}

// Set merges c into the answers of estimate id's last version, calculates the
// range again, and writes the record and daiku's blocks. A planned version's
// range comes from its tickets. Everything is checked before either file is
// written (D13).
func Set(root string, id int, c Change, loc *time.Location) (SetResult, error) {
	e, err := Load(root, id)
	if err != nil {
		return SetResult{}, err
	}
	v := &e.Versions[len(e.Versions)-1]
	if v.GivenAt != "" {
		return SetResult{}, errs.New("EstimateGiven", fmt.Sprintf(
			"daiku: estimate %d is locked: version %d was given on %s; start a new version with `daiku estimate revise %d --reason <r>`", id, v.Version, v.GivenAt, id))
	}
	rel := e.Document(*v)
	doc, err := readDocument(root, rel)
	if err != nil {
		return SetResult{}, err
	}
	planned := v.Plan != ""
	if planned {
		if err := refuseSizes(v.Version, c); err != nil {
			return SetResult{}, err
		}
	} else if len(c.Pieces) > 0 {
		return SetResult{}, errs.New("EstimatePiece", fmt.Sprintf(
			"daiku: --piece %q: only a planned version has pieces; run `daiku estimate revise %d --plan <change> --reason <r>` first", c.Pieces[0].Name, id))
	}
	a, err := merge(v.Answers, c, planned)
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

	lessons, warnings, err := pastLessons(root)
	if err != nil {
		return SetResult{}, err
	}
	res := SetResult{}
	var calc forecast.Result
	var correction *Correction
	var sample *Sample
	var samples []RepoSample
	if planned {
		if calc, correction, samples, err = planRange(root, *v, &a, c.Days, lessons, loc, &res); err != nil {
			return SetResult{}, err
		}
	} else if p := a.PieceCount; p != nil {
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
		if calc, correction, err = corrected(lessons, func(ratios []float64) (forecast.Result, error) {
			return forecast.FromPieces(p.Low, p.High, h.Shipped, h.Daily, ratios)
		}); err != nil {
			return SetResult{}, err
		}
		s := sampleOf(h)
		sample = &s
		res.HistoryRepo, res.Picked = a.Repo, a.RepoChoice == repoPicked
	} else if calc, correction, err = corrected(lessons, judged(a.Days)); err != nil {
		return SetResult{}, err
	}

	// A range the person gave holds for the size and repo it was given for.
	switch {
	case c.Range != nil:
		v.Override = &Override{Range: *c.Range, Reason: *c.Reason}
	case v.Override != nil && (c.PieceCount != nil || c.Days != nil || c.Repo != nil || c.NoRepo):
		v.Override, res.DroppedOverride = nil, true
	}
	v.Answers, v.Sample, v.Samples = a, sample, samples
	v.Calculated, v.Correction = &Calculated{Range: Range(calc.Range), Basis: calc.Basis}, correction

	cal := forecast.Calendar{DaysPerWeek: a.DaysPerWeek, Buffer: a.Buffer}
	if a.Start != "" {
		if cal.Start, err = parseStart(a.Start); err != nil {
			return SetResult{}, err
		}
	}
	for _, w := range a.Waits {
		cal.Waits = append(cal.Waits, forecast.Wait(w))
	}
	if c.Pieces != nil {
		if v.Pieces, err = checkPieces(root, *v, c.Pieces); err != nil {
			return SetResult{}, err
		}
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
	if v.Pieces != nil {
		if v.Pieces, err = windows(*v, cal); err != nil {
			return SetResult{}, err
		}
	}

	r, ok := v.Reading()
	if !ok {
		return SetResult{}, errs.New("EstimateDate", fmt.Sprintf("daiku: --start %q ends past the year 9999; give an earlier date", a.Start))
	}
	doc, err = replaceBlocks(rel, doc, blockTexts(*v, r)...)
	if err != nil {
		return SetResult{}, err
	}
	docFile := filepath.Join(root, filepath.FromSlash(rel))
	for _, p := range []string{filepath.Join(root, filepath.FromSlash(e.Dir), recordFile), docFile} {
		if err := workspace.CheckPath(root, p); err != nil {
			return SetResult{}, errs.WrapMsg("EstimatePath", err.Error()+"; replace the link with a real folder or file", err)
		}
	}
	res.Warnings = warnings
	if planned {
		res.Warnings = append(res.Warnings, planWarnings(root, id, *v)...)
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

// judged is the range on judgment for days, as corrected takes it.
func judged(days int) func([]float64) (forecast.Result, error) {
	return func(ratios []float64) (forecast.Result, error) { return forecast.FromJudgment(days, ratios) }
}

// repoTickets counts tickets by repo, "" for those with none, and lists the
// repos by name (D20).
func repoTickets(tickets []PlanTicket) (map[string]int, []string) {
	counts := map[string]int{}
	for _, t := range tickets {
		counts[t.Repo]++
	}
	return counts, slices.Sorted(maps.Keys(counts))
}

// sampleOf is the past work in h, as the record keeps it.
func sampleOf(h history.History) Sample {
	s := Sample{Shipped: h.Shipped, DaysByShips: map[int]int{}}
	for _, ships := range h.Daily {
		s.DaysByShips[ships]++
	}
	return s
}

// refuseSizes refuses what a planned version takes from its tickets (R10).
func refuseSizes(version int, c Change) error {
	var flag, what string
	switch {
	case c.PieceCount != nil:
		flag, what = "--pieces "+c.PieceCount.String(), "count"
	case c.Repo != nil:
		flag, what = fmt.Sprintf("--repo %q", *c.Repo), "repos"
	case c.NoRepo:
		flag, what = "--no-repo", "repos"
	default:
		return nil
	}
	return errs.New("EstimateAnswer", fmt.Sprintf(
		"daiku: %s: version %d is planned, so its tickets set the %s; leave the flag out", flag, version, what))
}

// planRange is the range of v, a planned version, from its tickets as recorded
// (D7). With enough past work for every ticket, each repo's range for its own
// tickets is added up, with a sample each. Otherwise it is judgment on a.Days.
// days is what --days named. The range is corrected by the lessons on its basis.
func planRange(root string, v Version, a *Answers, days *int, lessons []Lesson, loc *time.Location, res *SetResult) (forecast.Result, *Correction, []RepoSample, error) {
	none := func(err error) (forecast.Result, *Correction, []RepoSample, error) {
		return forecast.Result{}, nil, nil, err
	}
	histories, err := history.LoadAll(root, loc)
	if err != nil {
		return none(err)
	}
	counts, repos := repoTickets(v.Tickets)
	var short []string
	for _, repo := range repos {
		if h := histories[repo]; repo != "" && !forecast.Enough(h.Shipped, h.Daily) {
			short = append(short, fmt.Sprintf("repo %q has %d finished builds over %d active days", repo, h.Shipped, len(h.Daily)))
		}
	}
	switch n := counts[""]; {
	case n == 1:
		short = append(short, "1 ticket has no repo")
	case n > 1:
		short = append(short, fmt.Sprintf("%d tickets have no repo", n))
	}

	if short != nil {
		if a.Days == 0 {
			return none(errs.New("EstimateHistory", fmt.Sprintf(
				"daiku: version %d: past work needs at least 10 finished builds over 10 active days in each repo, and %s; give --days <n>, the likely days for the whole plan",
				v.Version, strings.Join(short, ", "))))
		}
		calc, correction, err := corrected(lessons, judged(a.Days))
		if err != nil {
			return none(err)
		}
		return calc, correction, nil, nil
	}

	if days != nil {
		return none(errs.New("EstimateAnswer", fmt.Sprintf(
			"daiku: --days %d: every repo in the plan has enough past work, which sets the range; leave --days out", *days)))
	}
	res.ClearedDays, a.Days = a.Days, 0
	var samples []RepoSample
	for _, repo := range repos {
		samples = append(samples, RepoSample{Repo: repo, Tickets: counts[repo], Sample: sampleOf(histories[repo])})
	}
	calc, correction, err := corrected(lessons, func(ratios []float64) (forecast.Result, error) {
		sum := forecast.Result{Basis: forecast.BasisHistory}
		for _, repo := range repos {
			h := histories[repo]
			r, err := forecast.FromHistory(counts[repo], h.Shipped, h.Daily, ratios)
			if err != nil {
				return forecast.Result{}, err
			}
			sum.Low, sum.Likely, sum.High, sum.Scale = sum.Low+r.Low, sum.Likely+r.Likely, sum.High+r.High, r.Scale
		}
		return sum, nil
	})
	if err != nil {
		return none(err)
	}
	return calc, correction, samples, nil
}

// planWarnings says how the plan of v, a planned version of estimate id, has
// moved on from the tickets v records (D8). It never stops the caller.
func planWarnings(root string, id int, v Version) []outcome.Warning {
	d := diffPlan(root, v.Plan, v.Tickets)
	var found []string
	for _, c := range []struct {
		what string
		ids  []string
	}{{"added", d.Added}, {"removed", d.Removed}, {"changed", d.Changed}} {
		if c.ids != nil {
			found = append(found, fmt.Sprintf("tickets %s (%s)", c.what, strings.Join(c.ids, ", ")))
		}
	}
	if d.Unapproved {
		found = append(found, "its breakdown isn't approved")
	}
	if d.Problem != "" {
		found = append(found, "it can't be read ("+strings.TrimPrefix(d.Problem, "daiku: ")+")")
	}
	if found == nil {
		return nil
	}
	name := "<change>"
	if !d.Unknown {
		name = commandName(v.Plan)
	}
	return []outcome.Warning{{Message: fmt.Sprintf(
		"daiku: plan %q no longer matches version %d: %s; to use the plan as it is now, run `daiku estimate revise %d --plan %s --reason <r>`",
		v.Plan, v.Version, strings.Join(found, ", "), id, name)}}
}

// merge is saved with what c names over it, or a refusal of what is wrong with
// either. A planned version needs no size. The repo's own checks need the
// registry, and are Set's.
func merge(saved Answers, c Change, planned bool) (Answers, error) {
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
	case planned:
		if c.Days != nil && a.Days < 1 {
			return refuse("--days is %d; give a whole number of 1 or more", a.Days)
		}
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
	for _, s := range v.Samples {
		r.Shipped += s.Shipped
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
