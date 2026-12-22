package views

import (
	"path"
	"slices"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/plan/estimate"
	planlayout "github.com/btdstudio/daiku/internal/plan/layout"
)

// An estimate's status.
const (
	EstimateDraft = "draft"
	EstimateGiven = "given"
)

// Whether an estimate can be compared with what happened, or has been.
const (
	EstimateReady    = "ready"
	EstimateCompared = "compared"
)

// EstimateCorrection is what past comparisons did to the range: whether past
// estimates ran "high" or "low", how many were used, and the likely days before.
type EstimateCorrection struct {
	Direction string `json:"direction"`
	Count     int    `json:"count"`
	Likely    int    `json:"likely"`
}

// EstimateRange is a low, likely and high number of days of work.
type EstimateRange struct {
	Low    int `json:"low"`
	Likely int `json:"likely"`
	High   int `json:"high"`
}

// EstimateRow is one estimate's last version (EstimateRow.json). Range and Basis
// are null until there is a range: the one the reader is told. Shipped is the
// number of finished builds, null unless the basis is past work. CompareState is
// null unless the estimate is ready to compare or compared.
type EstimateRow struct {
	ID      int            `json:"id"`
	Title   string         `json:"title"`
	Status  string         `json:"status"`
	Range   *EstimateRange `json:"range"`
	Basis   *string        `json:"basis"`
	Shipped *int           `json:"shipped"`

	CompareState *string `json:"compareState"`
}

// EstimateCalculated is the range daiku worked out, and what it rests on.
type EstimateCalculated struct {
	EstimateRange
	Basis   string `json:"basis"`
	Shipped *int   `json:"shipped"`
}

// EstimateOverride is the range the person gave instead.
type EstimateOverride struct {
	EstimateRange
	Reason string `json:"reason"`
}

// EstimatePieces is a number of pieces known as low to high.
type EstimatePieces struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

// EstimateWait is time spent waiting on someone, in weekdays.
type EstimateWait struct {
	Name string `json:"name"`
	Days int    `json:"days"`
}

// EstimateAnswers is what the person said. Waits is never null.
type EstimateAnswers struct {
	Repo        *string         `json:"repo"`
	RepoChoice  *string         `json:"repoChoice"`
	PieceCount  *EstimatePieces `json:"pieceCount"`
	Days        *int            `json:"days"`
	DaysPerWeek int             `json:"daysPerWeek"`
	Start       *string         `json:"start"`
	Waits       []EstimateWait  `json:"waits"`
	Buffer      int             `json:"buffer"`
}

// EstimateTicket is one ticket of a planned version. Path is relative to the
// root.
type EstimateTicket struct {
	ID   string  `json:"id"`
	Repo *string `json:"repo"`
	Path string  `json:"path"`
}

// EstimateWindow is a low and high number of weekdays from the start.
type EstimateWindow struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

// EstimateDates is the date each end of a window falls on.
type EstimateDates struct {
	Low  string `json:"low"`
	High string `json:"high"`
}

// EstimateRoadmapPiece is a group of tickets, and when it and everything above
// it are finished. Words is that as the document has it. Finish is null with no
// start date.
type EstimateRoadmapPiece struct {
	Name     string         `json:"name"`
	Tickets  []string       `json:"tickets"`
	Weekdays EstimateWindow `json:"weekdays"`
	Finish   *EstimateDates `json:"finish"`
	Words    string         `json:"words"`
}

// EstimateVersion is one version's history.
type EstimateVersion struct {
	Version int     `json:"version"`
	Created string  `json:"created"`
	Reason  *string `json:"reason"`
	Given   *string `json:"given"`
}

// Estimate is one estimate's last version in full (Estimate.json), with every
// version's history. Wording is the answer as the document has it, in markdown.
// DocumentState is null for a draft. Plan is null, and Tickets and Pieces are
// empty, for a version that isn't planned. Correction is null unless past
// comparisons scaled the range the reader is told. Comparison is null until
// compared. No list is null.
type Estimate struct {
	EstimateRow
	Idea          *int                `json:"idea"`
	Version       int                 `json:"version"`
	Given         *string             `json:"given"`
	Answers       EstimateAnswers     `json:"answers"`
	Calculated    *EstimateCalculated `json:"calculated"`
	Correction    *EstimateCorrection `json:"correction"`
	Override      *EstimateOverride   `json:"override"`
	Wording       *string             `json:"wording"`
	Document      string              `json:"document"`
	DocumentState *string             `json:"documentState"`

	Plan     *string                `json:"plan"`
	Tickets  []EstimateTicket       `json:"tickets"`
	Pieces   []EstimateRoadmapPiece `json:"pieces"`
	Versions []EstimateVersion      `json:"versions"`

	Comparison *EstimateComparison `json:"comparison"`
}

// EstimateComparison is what the estimate's comparison found. Tickets is how
// many were counted, Days what the person gave, and ActiveDays what the log
// shows; each is null when not recorded. LearnsFrom names the one later estimates learn from, "days" or
// "activeDays", and is null when they learn nothing.
type EstimateComparison struct {
	Plan       string                    `json:"plan"`
	Compared   string                    `json:"compared"`
	Tickets    *int                      `json:"tickets"`
	Days       *int                      `json:"days"`
	ActiveDays *int                      `json:"activeDays"`
	LearnsFrom *string                   `json:"learnsFrom"`
	Versions   []EstimateComparedVersion `json:"versions"`
}

// EstimateComparedVersion is what happened against one given version. Plan is
// null for a first estimate. From, To, Weekdays and Result are null when the
// time wasn't recorded. Scope is null when the version kept no ticket list.
type EstimateComparedVersion struct {
	Version  int            `json:"version"`
	Plan     *string        `json:"plan"`
	Given    string         `json:"given"`
	Basis    string         `json:"basis"`
	Shipped  *int           `json:"shipped"`
	Range    EstimateWindow `json:"range"` // weekdays from start to finish
	From     *string        `json:"from"`
	To       *string        `json:"to"`
	Weekdays *int           `json:"weekdays"`
	Result   *string        `json:"result"` // inside, shorter or longer
	Scope    *EstimateScope `json:"scope"`
	Teaches  bool           `json:"teaches"`
}

// EstimateScope is how the plan's tickets differ from a version's list. Neither
// list is null.
type EstimateScope struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
}

func ptrIf[T comparable](v T) *T {
	var zero T
	if v == zero {
		return nil
	}
	return &v
}

// NewEstimateRow is e's last version as a row. It reads no workspace, so it
// doesn't say that an estimate is ready to compare: EstimateList and
// EstimateShow do.
func NewEstimateRow(e estimate.Estimate) EstimateRow {
	v := e.Versions[len(e.Versions)-1]
	row := EstimateRow{ID: e.ID, Title: e.Title, Status: EstimateDraft}
	if v.GivenAt != "" {
		row.Status = EstimateGiven
	}
	if r, ok := v.Reading(); ok {
		basis := string(r.Basis)
		row.Range, row.Basis = &EstimateRange{r.Work.Low, r.Work.Likely, r.Work.High}, &basis
		if r.Basis == forecast.BasisHistory {
			row.Shipped = &r.Shipped
		}
	}
	if e.Comparison != nil {
		row.CompareState = ptrIf(EstimateCompared)
	}
	return row
}

// NewEstimate is e's last version in full, with no document state.
func NewEstimate(e estimate.Estimate) Estimate {
	v := e.Versions[len(e.Versions)-1]
	a := v.Answers
	out := Estimate{
		EstimateRow: NewEstimateRow(e),
		Idea:        ptrIf(e.Idea),
		Version:     v.Version,
		Given:       ptrIf(v.GivenAt),
		Answers: EstimateAnswers{
			Repo: ptrIf(a.Repo), RepoChoice: ptrIf(a.RepoChoice), Days: ptrIf(a.Days),
			DaysPerWeek: a.DaysPerWeek, Start: ptrIf(a.Start), Waits: []EstimateWait{}, Buffer: a.Buffer,
		},
		Document: e.Document(v),
		Plan:     ptrIf(v.Plan),
		Tickets:  []EstimateTicket{},
		Pieces:   []EstimateRoadmapPiece{},
		Versions: []EstimateVersion{},

		Comparison: newEstimateComparison(e),
	}
	for _, t := range v.Tickets {
		out.Tickets = append(out.Tickets, EstimateTicket{
			ID: t.ID, Repo: ptrIf(t.Repo), Path: path.Join(planlayout.SpecsDir, v.Plan, "tickets", t.ID+".md"),
		})
	}
	for _, old := range e.Versions {
		out.Versions = append(out.Versions, EstimateVersion{old.Version, old.Created, ptrIf(old.Reason), ptrIf(old.GivenAt)})
	}
	if p := a.PieceCount; p != nil {
		out.Answers.PieceCount = &EstimatePieces{p.Low, p.High}
	}
	for _, w := range a.Waits {
		out.Answers.Waits = append(out.Answers.Waits, EstimateWait(w))
	}
	if c := v.Calculated; c != nil {
		out.Calculated = &EstimateCalculated{EstimateRange: EstimateRange(c.Range), Basis: string(c.Basis)}
		if c.Basis == forecast.BasisHistory {
			shipped := 0
			if v.Sample != nil {
				shipped = v.Sample.Shipped
			}
			for _, s := range v.Samples {
				shipped += s.Shipped
			}
			if v.Sample != nil || v.Samples != nil {
				out.Calculated.Shipped = &shipped
			}
		}
	}
	if c := v.Correction; c != nil && v.Override == nil { // an override isn't scaled
		direction := "low"
		if c.High() {
			direction = "high"
		}
		out.Correction = &EstimateCorrection{direction, len(c.From), c.Likely}
	}
	if o := v.Override; o != nil {
		out.Override = &EstimateOverride{EstimateRange(o.Range), o.Reason}
	}
	if r, ok := v.Reading(); ok {
		answer := estimate.Answer(r)
		out.Wording = &answer
		words := estimate.PieceWords(r, v.Pieces)
		for i, p := range v.Pieces {
			piece := EstimateRoadmapPiece{Name: p.Name, Tickets: append([]string{}, p.Tickets...), Weekdays: EstimateWindow(p.Weekdays)}
			if p.Finish != nil {
				piece.Finish = &EstimateDates{p.Finish.Low, p.Finish.High}
			}
			if words != nil {
				piece.Words = words[i]
			}
			out.Pieces = append(out.Pieces, piece)
		}
	}
	return out
}

// newEstimateComparison is e's comparison with each version it holds, or nil.
// The result is worked out here, not stored (S-0073 D7).
func newEstimateComparison(e estimate.Estimate) *EstimateComparison {
	c := e.Comparison
	if c == nil {
		return nil
	}
	out := &EstimateComparison{
		Plan: c.Plan, Compared: c.Compared, Tickets: ptrIf(c.Tickets), Days: ptrIf(c.Days), ActiveDays: ptrIf(c.ActiveDays),
		Versions: []EstimateComparedVersion{},
	}
	teaches := map[int]bool{}
	for _, l := range estimate.Lessons(e) {
		teaches[l.Version] = true
		out.LearnsFrom = ptrIf("activeDays")
		if c.Days != 0 {
			out.LearnsFrom = ptrIf("days")
		}
	}
	for _, cv := range c.Versions {
		i := slices.IndexFunc(e.Versions, func(v estimate.Version) bool { return v.Version == cv.Version })
		if i < 0 {
			continue // a hand-edited record
		}
		v := e.Versions[i]
		r, ok := v.Reading()
		if !ok {
			continue
		}
		row := EstimateComparedVersion{
			Version: v.Version, Plan: ptrIf(v.Plan), Given: v.GivenAt, Basis: string(r.Basis),
			Range: EstimateWindow{r.Weekdays.Low, r.Weekdays.High},
			From:  ptrIf(cv.From), To: ptrIf(cv.To), Weekdays: ptrIf(cv.Weekdays),
			Teaches: teaches[v.Version],
		}
		if r.Basis == forecast.BasisHistory {
			row.Shipped = &r.Shipped
		}
		if n := cv.Weekdays; n != 0 {
			result := "inside"
			switch {
			case n < r.Weekdays.Low:
				result = "shorter"
			case n > r.Weekdays.High:
				result = "longer"
			}
			row.Result = &result
		}
		if v.Plan != "" { // only a planned version has a ticket list
			row.Scope = &EstimateScope{append([]string{}, cv.Added...), append([]string{}, cv.Removed...)}
		}
		out.Versions = append(out.Versions, row)
	}
	return out
}

// markReady says which rows are ready to compare, from one call to Ready, which
// never names a compared one.
func markReady(root string, rows []*EstimateRow) {
	ids := estimate.Ready(root)
	for _, r := range rows {
		if slices.Contains(ids, r.ID) {
			r.CompareState = ptrIf(EstimateReady)
		}
	}
}

// EstimateProject is a finished plan. ActiveDays is null when unknown.
type EstimateProject struct {
	Change     string `json:"change"`
	Tickets    int    `json:"tickets"`
	ActiveDays *int   `json:"activeDays"`
}

// EstimateRepo is one repo's past work. Enough says whether it gives a range.
type EstimateRepo struct {
	Repo       string `json:"repo"`
	Archived   bool   `json:"archived"`
	Shipped    int    `json:"shipped"`
	ActiveDays int    `json:"activeDays"`
	Enough     bool   `json:"enough"`
}

// EstimateHistory is the workspace's past work (EstimateHistory.json). Neither
// list is null.
type EstimateHistory struct {
	Projects []EstimateProject `json:"projects"`
	Repos    []EstimateRepo    `json:"repos"`
}

// EstimateHistoryOf reads the finished projects and each repo's totals, counting
// days in the zone of e's clock.
func EstimateHistoryOf(root string, e env.Env) (EstimateHistory, []outcome.Warning, error) {
	past, err := estimate.Projects(root, e.Now().Location())
	if err != nil {
		return EstimateHistory{}, nil, err
	}
	out := EstimateHistory{Projects: []EstimateProject{}, Repos: []EstimateRepo{}}
	for _, p := range past.Projects {
		out.Projects = append(out.Projects, EstimateProject(p))
	}
	for _, r := range past.Repos {
		out.Repos = append(out.Repos, EstimateRepo(r))
	}
	return out, nil, nil
}

// EstimateList lists the estimates by id, with a warning for each one that
// can't be read.
func EstimateList(root string, _ env.Env) ([]EstimateRow, []outcome.Warning, error) {
	list, warnings, err := estimate.List(root)
	if err != nil {
		return nil, nil, err
	}
	out := []EstimateRow{}
	for _, e := range list {
		out = append(out, NewEstimateRow(e))
	}
	rows := make([]*EstimateRow, len(out))
	for i := range out {
		rows[i] = &out[i]
	}
	markReady(root, rows)
	return out, warnings, nil
}

// EstimateShow reads one estimate, and for a given version compares its document
// with what was locked.
func EstimateShow(root string, _ env.Env, id int) (Estimate, []outcome.Warning, error) {
	e, err := estimate.Load(root, id)
	if err != nil {
		return Estimate{}, nil, err
	}
	out := NewEstimate(e)
	markReady(root, []*EstimateRow{&out.EstimateRow})
	if v := e.Versions[len(e.Versions)-1]; v.GivenAt != "" {
		state, err := estimate.CheckDocument(root, e, v)
		if err != nil {
			return Estimate{}, nil, err
		}
		s := string(state)
		out.DocumentState = &s
	}
	return out, nil, nil
}
