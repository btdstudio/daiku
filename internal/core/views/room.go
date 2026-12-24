package views

import (
	"path/filepath"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/plan/adr"
	"github.com/btdstudio/daiku/internal/plan/idea"
	"github.com/btdstudio/daiku/internal/plan/reference"
	"github.com/btdstudio/daiku/internal/plan/source"
	"github.com/btdstudio/daiku/internal/settings"
)

// Source is one intake file (Source.json). Path is relative to the root.
type Source = source.Source

// AdrRecord is one ADR (AdrRecord.json).
type AdrRecord struct {
	Number   int    `json:"number"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Status   string `json:"status"`
	Date     string `json:"date"`
	Deciders string `json:"deciders"`
	Path     string `json:"path"`
	File     string `json:"file"`
	Raw      string `json:"raw"`
}

// Idea is one idea (Idea.json).
type Idea struct {
	ID      int      `json:"id"`
	Slug    string   `json:"slug"`
	Title   string   `json:"title"`
	Status  string   `json:"status"`
	Reason  string   `json:"reason"`
	Updated string   `json:"updated"`
	Changes []string `json:"changes"`
	Dir     string   `json:"dir"`
	Body    string   `json:"body"`
}

// IdeaSummary is an idea's summary.md.
type IdeaSummary struct {
	Summary string `json:"summary"`
}

// Finding is one thing `references check` warns about.
type Finding struct {
	Message string `json:"message"`
}

// Check is what `references check` found. Present is false with no references/
// folder.
type Check struct {
	Present  bool      `json:"present"`
	Files    int       `json:"files"`
	Indexed  int       `json:"indexed"`
	Findings []Finding `json:"findings"`
}

func slash(root, p string) string { return relTo(root, p) }

func sourceView(root string, s source.Source) Source {
	s.Path = slash(root, s.Path)
	return s
}

func adrView(root string, r adr.Record) AdrRecord {
	return AdrRecord{
		Number: r.Number, Slug: r.Slug, Title: r.Title, Status: r.Status, Date: r.Date,
		Deciders: r.Deciders, Path: slash(root, r.Path), File: filepath.Base(r.Path), Raw: r.Raw,
	}
}

func ideaView(i idea.Idea) Idea {
	return Idea{
		ID: i.ID, Slug: i.Slug, Title: i.Title, Status: i.Status, Reason: i.Reason,
		Updated: i.Updated, Changes: strs(i.Changes), Dir: i.Dir, Body: i.Body,
	}
}

// SourceList lists the intake files by id.
func SourceList(root string, _ env.Env) ([]Source, []outcome.Warning, error) {
	l, err := settings.LoadSettings(root)
	if err != nil {
		return nil, nil, err
	}
	out := []Source{}
	for _, s := range source.ListSources(root, l.Effective.SourceDir) {
		out = append(out, sourceView(root, s))
	}
	return out, nil, nil
}

// SourceShow reads one intake file.
func SourceShow(root string, _ env.Env, id int) (Source, []outcome.Warning, error) {
	l, err := settings.LoadSettings(root)
	if err != nil {
		return Source{}, nil, err
	}
	s, err := source.ReadSource(root, l.Effective.SourceDir, id)
	if err != nil {
		return Source{}, nil, err
	}
	return sourceView(root, s), nil, nil
}

// AdrList lists the ADRs by number.
func AdrList(root string, _ env.Env) ([]AdrRecord, []outcome.Warning, error) {
	l, err := settings.LoadSettings(root)
	if err != nil {
		return nil, nil, err
	}
	out := []AdrRecord{}
	for _, r := range adr.List(root, l.Effective.AdrDir) {
		out = append(out, adrView(root, r))
	}
	return out, nil, nil
}

// AdrShow reads one ADR.
func AdrShow(root string, _ env.Env, number int) (AdrRecord, []outcome.Warning, error) {
	l, err := settings.LoadSettings(root)
	if err != nil {
		return AdrRecord{}, nil, err
	}
	r, err := adr.Show(root, l.Effective.AdrDir, number)
	if err != nil {
		return AdrRecord{}, nil, err
	}
	return adrView(root, r), nil, nil
}

// IdeaList lists the ideas by id.
func IdeaList(root string, _ env.Env) ([]Idea, []outcome.Warning, error) {
	ideas, err := idea.List(root)
	if err != nil {
		return nil, nil, err
	}
	out := []Idea{}
	for _, i := range ideas {
		out = append(out, ideaView(i))
	}
	return out, nil, nil
}

// IdeaSummaryOf reads an idea's summary.md as written.
func IdeaSummaryOf(root string, _ env.Env, id int) (IdeaSummary, []outcome.Warning, error) {
	i, err := idea.Load(root, id)
	if err != nil {
		return IdeaSummary{}, nil, err
	}
	data, err := workspace.ReadFile(filepath.Join(root, filepath.FromSlash(i.Dir), "summary.md"))
	if err != nil {
		return IdeaSummary{}, nil, errs.Wrap("Io", err)
	}
	return IdeaSummary{Summary: string(data)}, nil, nil
}

// ReferencesCheck compares references/ with its index.
func ReferencesCheck(root string, _ env.Env) (Check, []outcome.Warning, error) {
	res, err := reference.Check(root)
	if err != nil {
		return Check{}, nil, err
	}
	out := Check{Present: res.Present, Files: res.Files, Indexed: res.Indexed, Findings: []Finding{}}
	for _, f := range res.Findings {
		out.Findings = append(out.Findings, Finding{Message: f.Message})
	}
	return out, nil, nil
}
