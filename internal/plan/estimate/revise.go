package estimate

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/history"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/scaffold"
	"github.com/btdstudio/daiku/internal/text"
)

// changedHeading starts the section of refinedPath that says what changed.
const changedHeading = "## What changed and why\n"

// Revised is what Revise did.
type Revised struct {
	Estimate Estimate
	Repos    []RepoCount // a planned version's tickets by repo, by name
	Warnings []outcome.Warning
}

// RepoCount is one repo's part of a planned version, and its past work. Repo ""
// is the tickets with no repo, which have none.
type RepoCount struct {
	Repo       string
	Tickets    int
	Shipped    int
	ActiveDays int
	Enough     bool // enough for a range from past work
}

// Revise adds a version to estimate id, with its document. plan names the plan
// change to take its tickets from. Empty, the new version is the same kind as the
// last one, which must have been given. Everything is checked before anything is
// written, and no earlier version changes. Days of history are days in loc.
func Revise(root string, id int, plan, reason, today string, loc *time.Location) (Revised, error) {
	if strings.TrimSpace(reason) == "" {
		return Revised{}, errs.New("EstimateReason", fmt.Sprintf("daiku: the reason is %q; say why with --reason <r>", reason))
	}
	e, err := Load(root, id)
	if err != nil {
		return Revised{}, err
	}
	date, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return Revised{}, errs.New("EstimateDate", fmt.Sprintf("daiku: today's date is %q; pass it as YYYY-MM-DD", today))
	}
	last := e.Versions[len(e.Versions)-1]
	switch {
	case plan == "" && last.GivenAt == "":
		return Revised{}, errs.New("EstimateDraft", fmt.Sprintf(
			"daiku: estimate %d: version %d isn't given yet; change it with `daiku estimate set %d`, or pass --plan <change>", id, last.Version, id))
	case plan == "":
		plan = last.Plan
	case last.Plan != "" && plan != last.Plan:
		return Revised{}, errs.New("EstimatePlan", fmt.Sprintf(
			"daiku: --plan %q: estimate %d is for plan %q; pass that one, or start another with `daiku estimate new <title>`", plan, id, last.Plan))
	}

	var res Revised
	a := last.Answers
	a.Waits = append([]Wait{}, a.Waits...)
	v := Version{Version: last.Version + 1, Created: today, Reason: reason, Plan: plan, Answers: a, Override: last.Override}
	if plan != "" {
		if v.Tickets, err = planSnapshot(root, plan); err != nil {
			return Revised{}, err
		}
		if res.Repos, err = repoCounts(root, v.Tickets, loc); err != nil {
			return Revised{}, err
		}
		// The tickets alone size a planned version (R9).
		v.Answers = Answers{DaysPerWeek: a.DaysPerWeek, Start: a.Start, Waits: a.Waits, Buffer: a.Buffer}
		v.Override = nil
	}

	given := slices.DeleteFunc(slices.Clone(e.Versions), func(v Version) bool { return v.GivenAt == "" })
	tmpl, err := revisedTemplate(plan != "", len(given) > 0)
	if err != nil {
		return Revised{}, err
	}
	doc := strings.NewReplacer("<title>", e.Title, "<date>", date.Format("2 January 2006")).Replace(tmpl)
	if len(given) > 0 {
		res.Warnings = documentWarnings(root, e, given[len(given)-1])
	}

	e.Versions = append(e.Versions, v)
	if err := writeVersion(root, e, []byte(doc)); err != nil {
		return Revised{}, err
	}
	res.Estimate = e
	return res, nil
}

// writeVersion writes the document of e's last version, never over a file, and
// then the record. The document is removed if the record can't be written (D4).
func writeVersion(root string, e Estimate, doc []byte) error {
	rel := e.Document(e.Versions[len(e.Versions)-1])
	docFile := filepath.Join(root, filepath.FromSlash(rel))
	for _, p := range []string{filepath.Join(root, filepath.FromSlash(e.Dir), recordFile), docFile} {
		if err := workspace.CheckPath(root, p); err != nil {
			return errs.WrapMsg("EstimatePath", err.Error()+"; replace the link with a real folder or file", err)
		}
	}
	fail := func(path string, err error) error {
		return errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s: %s; make it writable", path, text.ShownPathErrorText(err)), err)
	}
	f, err := workspace.OpenFile(root, docFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return errs.New("EstimateExists", fmt.Sprintf("daiku: %s already exists; move or delete it, then run the command again", rel))
	}
	if err != nil {
		return fail(rel, err)
	}
	_, err = f.Write(doc)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	failed := rel
	if err == nil {
		failed, err = e.Dir+"/"+recordFile, save(root, e)
	}
	if err != nil {
		os.Remove(docFile) // ours: the exclusive open above made it
		return fail(failed, err)
	}
	return nil
}

// revisedTemplate is the document a new version starts from. changed adds the
// section on what changed, which only refinedPath holds (D3).
func revisedTemplate(planned, changed bool) (string, error) {
	read := func(rel string) (string, error) {
		data, err := fs.ReadFile(scaffold.EstimatesFS, rel)
		if err != nil {
			return "", errs.Wrap("EstimateTemplate", err)
		}
		return string(data), nil
	}
	refined, err := read(refinedPath)
	if err != nil {
		return "", err
	}
	before, rest, _ := strings.Cut(refined, changedHeading)
	section, after, _ := strings.Cut(rest, "\n## ")
	section, after = changedHeading+section+"\n", "## "+after
	switch {
	case planned && changed:
		return refined, nil
	case planned:
		return before + after, nil
	}
	first, err := read(templatePath)
	if err != nil || !changed {
		return first, err
	}
	return strings.Replace(first, "## Scope\n", section+"## Scope\n", 1), nil
}

// documentWarnings says what is wrong with the document of v, a given version
// that Revise goes on without (D2).
func documentWarnings(root string, e Estimate, v Version) []outcome.Warning {
	rel := e.Document(v)
	state, err := CheckDocument(root, e, v)
	var msg string
	switch {
	case err != nil:
		msg = err.Error()
	case state == Edited:
		msg = fmt.Sprintf("daiku: %s has changed since it was given on %s; restore the text the reader has", rel, v.GivenAt)
	case state == Missing:
		msg = fmt.Sprintf("daiku: %s, given on %s, is missing; restore it to keep what the reader has", rel, v.GivenAt)
	default:
		return nil
	}
	return []outcome.Warning{{Message: msg}}
}

// repoCounts counts tickets by repo, with each repo's past work.
func repoCounts(root string, tickets []PlanTicket, loc *time.Location) ([]RepoCount, error) {
	histories, err := history.LoadAll(root, loc)
	if err != nil {
		return nil, err
	}
	n := map[string]int{}
	for _, t := range tickets {
		n[t.Repo]++
	}
	var out []RepoCount
	for _, repo := range slices.Sorted(maps.Keys(n)) {
		c := RepoCount{Repo: repo, Tickets: n[repo]}
		if repo != "" {
			h := histories[repo]
			c.Shipped, c.ActiveDays, c.Enough = h.Shipped, len(h.Daily), forecast.Enough(h.Shipped, h.Daily)
		}
		out = append(out, c)
	}
	return out, nil
}
