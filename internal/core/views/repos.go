package views

import (
	"github.com/btdstudio/daiku/internal/build/ship"
	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/ticket"
)

// RepoRow is one registered repo. Archived and its reason are always present
// (RepoRow.json requires them; the omitempty in Rust is on the registry file).
type RepoRow struct {
	Name           string  `json:"name"`
	Remote         string  `json:"remote"`
	Branch         string  `json:"branch"`
	Path           *string `json:"path"`
	Archived       bool    `json:"archived"`
	ArchivedReason string  `json:"archivedReason"`
}

// RepoList lists the registered repos by name. The remote is masked.
func RepoList(root string, _ env.Env) ([]RepoRow, []outcome.Warning, error) {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return nil, nil, err
	}
	out := []RepoRow{}
	for _, name := range reg.Names() {
		r := reg.Repos[name]
		row := RepoRow{
			Name: name, Remote: repos.RedactRemote(r.Remote), Branch: r.DefaultBranch,
			Archived: r.Archived, ArchivedReason: r.ArchivedReason,
		}
		if p, ok := reg.Paths[name]; ok {
			row.Path = &p
		}
		out = append(out, row)
	}
	return out, nil, nil
}

// PRTemplate is the chosen pull request template, with the links filled in.
// Origin is "workspace" or "repo"; Path is relative to the repo for a repo
// template and to the workspace otherwise.
type PRTemplate struct {
	Origin string `json:"origin"`
	Path   string `json:"path"`
	Body   string `json:"body"`
}

// PRTemplateOf picks the template for a build in repoDir. t is its ticket, nil
// when there is none.
func PRTemplateOf(root, repoDir string, t *ticket.Ticket, planFolder string) (PRTemplate, []outcome.Warning, error) {
	tpl, warns, err := ship.PRTemplate(root, repoDir, t, planFolder)
	var ws []outcome.Warning
	for _, w := range warns {
		ws = append(ws, outcome.Warning{Message: w})
	}
	if err != nil {
		return PRTemplate{}, ws, err
	}
	return PRTemplate{Origin: tpl.Origin, Path: tpl.Path, Body: tpl.Text}, ws, nil
}
