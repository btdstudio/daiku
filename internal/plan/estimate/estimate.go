package estimate

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/outcome"
	kiso "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/idea"
	"github.com/btdstudio/daiku/internal/scaffold"
	"github.com/btdstudio/daiku/internal/text"
)

// Dir is the estimates room, relative to the workspace root.
const Dir = icm.EstimatesRoom

const (
	schema     = 1
	recordFile = "estimate.json"
	// templatePath is the built-in first document (D3), and refinedPath the one
	// for a planned version.
	templatePath = "templates/first.md"
	refinedPath  = "templates/refined.md"
)

// folderRe matches an estimate's folder. The room also holds context.md and
// other folders, which aren't estimates.
var folderRe = regexp.MustCompile(`^(\d+)-`)

// Estimate is estimate.json.
type Estimate struct {
	Schema   int       `json:"schema"`
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	Idea     int       `json:"idea,omitempty"` // 0 is none
	Versions []Version `json:"versions"`
	// Comparison is what Compare saved, or nil.
	Comparison *Comparison `json:"comparison,omitempty"`
	Dir        string      `json:"-"` // estimates/<n>-<slug>, slash-separated, relative to the root
}

// Version is one version of an estimate. Dates are YYYY-MM-DD.
type Version struct {
	Version    int          `json:"version"`
	Created    string       `json:"created"`
	Reason     string       `json:"reason,omitempty"` // why Revise made it
	Plan       string       `json:"plan,omitempty"`   // a planned version's plan change
	Tickets    []PlanTicket `json:"tickets,omitempty"`
	Answers    Answers      `json:"answers"`
	Sample     *Sample      `json:"sample,omitempty"`  // a first estimate's past work
	Samples    []RepoSample `json:"samples,omitempty"` // a planned version's
	Calculated *Calculated  `json:"calculated,omitempty"`
	Correction *Correction  `json:"correction,omitempty"` // what scaled Calculated
	Override   *Override    `json:"override,omitempty"`
	Weekdays   *Range       `json:"weekdays,omitempty"`
	Finish     *Finish      `json:"finish,omitempty"`
	Pieces     []Piece      `json:"pieces,omitempty"`
	GivenAt    string       `json:"given_at"`
	Hash       string       `json:"hash"`
}

// RepoSample is the past work one repo's part of a planned range used.
type RepoSample struct {
	Repo    string `json:"repo"`
	Tickets int    `json:"tickets"`
	Sample
}

// Piece is a named group of a planned version's tickets, in road map order, and
// its window: when everything up to and including it is finished.
type Piece struct {
	Name     string       `json:"name"`
	Tickets  []string     `json:"tickets"`
	Weekdays Window       `json:"weekdays"`         // length from the start
	Finish   *WindowDates `json:"finish,omitempty"` // nil with no start date
}

// Window is a low and high number of weekdays.
type Window struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

// WindowDates is the date each end of a window falls on.
type WindowDates struct {
	Low  string `json:"low"`
	High string `json:"high"`
}

// Answers is what the person said.
type Answers struct {
	Repo        string      `json:"repo"`
	RepoChoice  string      `json:"repo_choice"` // named, picked, none or ""
	PieceCount  *PieceCount `json:"piece_count,omitempty"`
	Days        int         `json:"days,omitempty"` // likely days of work
	DaysPerWeek int         `json:"days_per_week"`
	Start       string      `json:"start"`
	Waits       []Wait      `json:"waits"`
	Buffer      int         `json:"buffer"`
}

// PieceCount is a number of pieces known as low to high.
type PieceCount struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

// Wait is time spent waiting on someone, in weekdays.
type Wait struct {
	Name string `json:"name"`
	Days int    `json:"days"`
}

// Sample is the past work a range used: how many days shipped each number of
// builds (D6).
type Sample struct {
	Shipped     int         `json:"shipped"`
	DaysByShips map[int]int `json:"days_by_ships"`
}

// Range is a low, likely and high number of days.
type Range struct {
	Low    int `json:"low"`
	Likely int `json:"likely"`
	High   int `json:"high"`
}

// Calculated is the range daiku worked out.
type Calculated struct {
	Range
	Basis forecast.Basis `json:"basis"`
}

// Override is the range the person gave instead.
type Override struct {
	Range
	Reason string `json:"reason"`
}

// Finish is the date each value of the range ends on.
type Finish struct {
	Low    string `json:"low"`
	Likely string `json:"likely"`
	High   string `json:"high"`
}

// Created is what New did.
type Created struct {
	Estimate    Estimate
	RoomCreated bool
	Earlier     []Estimate // the idea's other estimates, by id
	Warnings    []outcome.Warning
}

// New creates estimates/<n>-<slug>/ with a record and the first document, and
// the room if it's missing. An ideaID of 0 is no idea. Everything is checked
// before anything is written (D2).
func New(root, title string, ideaID int, today string) (Created, error) {
	if err := checkWorkspace(root); err != nil {
		return Created{}, err
	}
	title = strings.Join(strings.Fields(title), " ")
	if title == "" {
		return Created{}, errs.New("EstimateTitle", "daiku: the title is empty; give the estimate a title")
	}
	date, err := time.Parse(time.DateOnly, today)
	if err != nil {
		return Created{}, errs.New("EstimateDate", fmt.Sprintf("daiku: today's date is %q; pass it as YYYY-MM-DD", today))
	}
	if ideaID != 0 {
		if err := checkIdea(root, ideaID); err != nil {
			return Created{}, err
		}
	}
	existing, err := folders(root)
	if err != nil {
		return Created{}, err
	}
	highest := 0
	if len(existing) > 0 {
		highest = existing[len(existing)-1].id
	}
	if highest >= math.MaxInt {
		return Created{}, errs.New("EstimateId", "daiku: the highest estimate id leaves no next id; renumber that folder")
	}
	var c Created
	if ideaID != 0 {
		all, warnings := readAll(root, existing)
		c.Earlier = slices.DeleteFunc(all, func(e Estimate) bool { return e.Idea != ideaID })
		c.Warnings = warnings
	}
	tmpl, err := fs.ReadFile(scaffold.EstimatesFS, templatePath)
	if err != nil {
		return Created{}, errs.Wrap("EstimateTemplate", err)
	}
	doc := strings.NewReplacer("<title>", title, "<date>", date.Format("2 January 2006")).Replace(string(tmpl))

	room, err := icm.EnsureRoom(root, icm.EstimatesRoom)
	if err != nil {
		return Created{}, errs.Wrap("EstimateRoom", err)
	}
	c.RoomCreated = room.Created
	slug := kiso.Slugify(title)
	if slug == "" {
		slug = "estimate"
	}
	e := Estimate{
		Schema: schema,
		ID:     highest + 1,
		Title:  title,
		Idea:   ideaID,
		Dir:    fmt.Sprintf("%s/%d-%s", Dir, highest+1, slug),
		Versions: []Version{{
			Version: 1,
			Created: today,
			Answers: Answers{DaysPerWeek: 5, Waits: []Wait{}},
		}},
	}
	dir := filepath.Join(root, filepath.FromSlash(e.Dir))
	if err := workspace.MkdirAll(root, filepath.Dir(dir), 0o755); err != nil {
		return Created{}, errs.Wrap("EstimateWrite", err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Created{}, errs.New("EstimateExists", fmt.Sprintf("daiku: %s already exists; run the command again", e.Dir))
		}
		return Created{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot create %s: %s; make %s/ writable", e.Dir, text.ShownPathErrorText(err), Dir), err)
	}
	err = workspace.WriteFile(root, filepath.Join(dir, "v1.md"), []byte(doc), 0o644)
	if err == nil {
		err = save(root, e)
	}
	if err != nil {
		os.RemoveAll(dir) // ours: the Mkdir above just made it
		return Created{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s: %s; make %s/ writable", e.Dir, text.ShownPathErrorText(err), Dir), err)
	}
	c.Estimate = e
	return c, nil
}

// Load reads estimate id.
func Load(root string, id int) (Estimate, error) {
	if err := checkWorkspace(root); err != nil {
		return Estimate{}, err
	}
	all, err := folders(root)
	if err != nil {
		return Estimate{}, err
	}
	all = slices.DeleteFunc(all, func(f folder) bool { return f.id != id })
	switch len(all) {
	case 0:
		return Estimate{}, errs.New("EstimateNotFound", fmt.Sprintf("daiku: estimate %d not found; pass an id from `daiku estimate list`", id))
	case 1:
		return load(root, all[0])
	}
	return Estimate{}, errs.New("EstimateAmbiguous", fmt.Sprintf("daiku: estimate %d is ambiguous; keep one folder in %s/ that starts with %d-", id, Dir, id))
}

// List returns every estimate that can be read, by id, and a warning for each
// one that can't.
func List(root string) ([]Estimate, []outcome.Warning, error) {
	if err := checkWorkspace(root); err != nil {
		return nil, nil, err
	}
	all, err := folders(root)
	if err != nil {
		return nil, nil, err
	}
	out, warnings := readAll(root, all)
	return out, warnings, nil
}

func readAll(root string, all []folder) ([]Estimate, []outcome.Warning) {
	var out []Estimate
	var warnings []outcome.Warning
	for _, f := range all {
		e, err := load(root, f)
		if err != nil {
			warnings = append(warnings, outcome.Warning{Message: err.Error()})
			continue
		}
		out = append(out, e)
	}
	return out, warnings
}

// save writes e's record into its folder.
func save(root string, e Estimate) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(e); err != nil {
		return err
	}
	return workspace.WriteFile(root, filepath.Join(root, filepath.FromSlash(e.Dir), recordFile), b.Bytes(), 0o644)
}

func load(root string, f folder) (Estimate, error) {
	dir := Dir + "/" + f.name
	rel := dir + "/" + recordFile
	refuse := func(kind, problem, remedy string) (Estimate, error) {
		return Estimate{}, errs.New(kind, "daiku: "+rel+": "+problem+"; "+remedy)
	}
	if workspace.ThroughSymlink(root, rel) != "" {
		return refuse("EstimatePath", "it is reached through a symlink", "replace the link with a real folder or file")
	}
	data, err := workspace.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return refuse("EstimateUnreadable", "cannot read it: "+text.ShownPathErrorText(err), "make it a readable file")
	}
	// The schema first: a newer record may not decode at all.
	var head struct {
		Schema int `json:"schema"`
	}
	if err := json.Unmarshal(data, &head); err == nil && head.Schema > schema {
		return refuse("EstimateSchema", fmt.Sprintf("its schema is %d and this daiku reads %d", head.Schema, schema), "upgrade daiku")
	}
	var e Estimate
	if err := json.Unmarshal(data, &e); err != nil {
		return refuse("EstimateInvalid", "invalid JSON: "+err.Error(), "fix the file or restore it")
	}
	if e.ID != f.id {
		return refuse("EstimateInvalid", fmt.Sprintf("it has id %d in folder %s", e.ID, f.name), fmt.Sprintf("set its id to %d", f.id))
	}
	if len(e.Versions) == 0 {
		return refuse("EstimateInvalid", "it has no versions", "restore the file")
	}
	for _, v := range e.Versions {
		if v.Plan != "" && len(v.Tickets) == 0 { // D18: there is nothing to make pieces from
			return refuse("EstimateInvalid", fmt.Sprintf("version %d has a plan and no tickets", v.Version), "restore the file")
		}
	}
	e.Dir = dir
	return e, nil
}

type folder struct {
	id   int
	name string
}

// folders lists the estimate folders in the room, by id. A missing room is
// empty. Links are listed, so their ids aren't reused and load refuses them.
func folders(root string) ([]folder, error) {
	if workspace.ThroughSymlink(root, Dir) != "" {
		return nil, errs.New("EstimatePath", fmt.Sprintf("daiku: %s/ is a symlink; replace it with a folder", Dir))
	}
	entries, err := os.ReadDir(filepath.Join(root, Dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errs.WrapMsg("EstimateUnreadable", fmt.Sprintf("daiku: cannot read %s/: %s; make it a readable folder", Dir, text.ShownPathErrorText(err)), err)
	}
	var out []folder
	for _, e := range entries {
		m := folderRe.FindStringSubmatch(e.Name())
		if m == nil || !e.IsDir() && e.Type()&(fs.ModeSymlink|fs.ModeIrregular) == 0 {
			continue
		}
		if id, err := strconv.Atoi(m[1]); err == nil {
			out = append(out, folder{id, e.Name()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out, nil
}

func checkWorkspace(root string) error {
	if workspace.Is(root, "daiku") {
		return nil
	}
	return errs.New("EstimateNoWorkspace", fmt.Sprintf("daiku: %s is not a daiku workspace (run `daiku init`)", filepath.ToSlash(root)))
}

// checkIdea accepts an open, parked or promoted idea. It only reads.
func checkIdea(root string, id int) error {
	refuse := func(format string, args ...any) error {
		return errs.New("EstimateIdea", "daiku: "+fmt.Sprintf(format, args...))
	}
	i, err := idea.Load(root, id)
	if kind, _ := errs.KindOf(err); kind == "IdeaNotFound" {
		return refuse("idea %d not found; pass an id from `daiku idea list`", id)
	}
	if err != nil {
		return errs.WrapMsg("EstimateIdea", err.Error()+"; fix it, then run the command again", err)
	}
	switch i.Status {
	case idea.Open, idea.Parked, idea.Promoted:
		return nil
	case idea.Dropped:
		return refuse("idea %d is dropped; run `daiku idea reopen %d --reason <r>` first", id, id)
	}
	return refuse("idea %d has status %q; set it to open, parked or promoted", id, i.Status)
}
