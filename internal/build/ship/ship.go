// Package ship is the build loop's last step, ported from tomo (af54ad2): the
// branch name and pull-request body for a build's ticket, and running git and gh
// in the build's repo. Commands run without a shell, through an env.Process.
package ship

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/repos"
	core "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/ticket"
)

// probe runs a command in dir and returns its trimmed standard output. A
// non-zero exit is an error, as exec's was.
func probe(p env.Process, dir, name string, args ...string) (string, error) {
	out, err := p.Output(env.Cmd{Program: name, Args: args, Dir: dir})
	if err != nil {
		return "", err
	}
	if out.Code != 0 {
		return "", fmt.Errorf("exit status %d", out.Code)
	}
	return strings.TrimSpace(string(out.Stdout)), nil
}

// Run runs a command in dir with the person's terminal attached, never through a
// shell. A non-zero exit is an error.
func Run(p env.Process, dir, name string, args ...string) error {
	code, err := p.RunAttached(env.Cmd{Program: name, Args: args, Dir: dir})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("exit status %d", code)
	}
	return nil
}

// Staged reports whether anything is staged in dir.
func Staged(p env.Process, dir string) bool {
	_, err := probe(p, dir, "git", "diff", "--cached", "--quiet")
	return err != nil
}

// RepoDir is repo's local path from .daiku/paths.json. It must be a directory
// inside a git work tree, so commit and pr never run anywhere else.
func RepoDir(root, repo string, e env.Env) (string, error) {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return "", err
	}
	dir, err := reg.Resolve(repo, e.Dirs)
	if err != nil {
		return "", err
	}
	unusable := errs.New("NoUsablePath", fmt.Sprintf("daiku: %s has no usable local path (%s); run `daiku repo path %s <dir>`", repo, dir, repo))
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return "", unusable
	}
	if out, err := probe(e.Process, dir, "git", "rev-parse", "--is-inside-work-tree"); err != nil || out != "true" {
		return "", errs.New("NotACheckout", fmt.Sprintf("daiku: %s's local path %s isn't a git checkout; run `daiku repo path %s <dir>`", repo, dir, repo))
	}
	return dir, nil
}

// BranchName is the ship branch for a ticket: its lower-cased id and the title's
// slug.
func BranchName(t *ticket.Ticket) string {
	name := strings.ToLower(t.ID)
	if slug := core.Slugify(t.Title); slug != "" {
		name += "-" + slug
	}
	return name
}

// PRBody links a pull request to its ticket: id and title, each external item,
// where it was planned, the plan change's folder for a planned ticket read in
// place, the spec and the ADRs.
func PRBody(t *ticket.Ticket, planFolder string) string {
	lines := []string{fmt.Sprintf("Implements %s: %s", t.ID, t.Title), ""}
	tools := make([]string, 0, len(t.External))
	for tool := range t.External {
		tools = append(tools, tool)
	}
	sort.Strings(tools)
	for _, tool := range tools {
		lines = append(lines, fmt.Sprintf("- **%s:** %s", tool, t.External[tool]))
	}
	if t.Origin.Workspace != "" {
		lines = append(lines, fmt.Sprintf("- **Planned in:** %s (`%s`)", t.Origin.Workspace, t.Origin.Path))
	}
	if planFolder != "" {
		lines = append(lines, fmt.Sprintf("- **Plan:** `%s/`", strings.TrimSuffix(planFolder, "/")))
	}
	if t.Spec != "" {
		lines = append(lines, fmt.Sprintf("- **Spec:** `%s`", t.Spec))
	}
	if len(t.ADRs) > 0 {
		lines = append(lines, "- **ADRs:** "+strings.Join(t.ADRs, ", "))
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

// PROptions are what the person asked of `daiku pr`. A nil Body means no body
// file; a pointer to "" is a body file that is empty.
type PROptions struct {
	Title string
	Body  *string
}

// Command is a program to run in Dir.
type Command struct {
	Dir, Program string
	Args         []string
}

// PRCommand builds the `gh pr create` command, run in dir, and the warnings to
// show before it runs. With a ticket the pull request links it, takes its body
// from o.Body or else the chosen template, and is titled "[ID] Title" unless
// o.Title says otherwise. A branch without the ticket's id is a warning.
func PRCommand(p env.Process, root, dir string, t *ticket.Ticket, planFolder string, o PROptions) (Command, []string, error) {
	args := []string{"pr", "create"}
	title := o.Title
	var warnings []string
	if t != nil {
		if title == "" {
			title = "[" + t.ID + "] " + t.Title
		}
		var body string
		if o.Body != nil {
			body = *o.Body
		} else {
			tpl, w, err := TemplateSource(root, dir)
			warnings = append(warnings, w...)
			if err != nil {
				return Command{}, warnings, err
			}
			body = tpl.Text
		}
		args = append(args, "--body", RenderBody(body, PRBody(t, planFolder)))
		if branch, err := probe(p, dir, "git", "branch", "--show-current"); err == nil && !strings.Contains(strings.ToLower(branch), strings.ToLower(t.ID)) {
			warnings = append(warnings, fmt.Sprintf("branch %s doesn't include %s; `daiku status` shows the suggested name", branch, t.ID))
		}
	} else if o.Body != nil {
		args = append(args, "--body", *o.Body)
	}
	if title != "" {
		args = append(args, "--title", title)
	}
	return Command{Dir: dir, Program: "gh", Args: args}, warnings, nil
}
