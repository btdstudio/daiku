package cli

import (
	"fmt"
	"os"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/btdstudio/daiku/internal/build/ship"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/plan/layout"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// activeBuild is the active build change and its repo's local path. commit and pr
// act only on a build (design D8), and only in its registered git checkout.
func activeBuild(root string) (state.State, string, error) {
	st, err := state.LoadState(root)
	if err != nil {
		return state.State{}, "", err
	}
	if st.Name == "" || st.Loop != state.BuildLoop || len(st.Repos) == 0 {
		return state.State{}, "", errs.New("NoActiveBuild", "daiku: commit and pr need an active build; run `daiku build new <ticket-id>`")
	}
	dir, err := ship.RepoDir(root, st.Repos[0], Env)
	if err != nil {
		return state.State{}, "", err
	}
	return st, dir, nil
}

// runCommit commits what's staged in the active build's repo, as tomo's did: it
// refuses when nothing is staged, so each commit is one reviewed group.
func runCommit(root string, args []string) int {
	_, dir, err := activeBuild(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	// `git diff --cached --quiet` exits 0 when nothing is staged.
	if !ship.Staged(Env.Process, dir) {
		fmt.Fprintln(Stderr, "daiku commit: nothing staged; stage one logical change with `git add`, then commit it")
		return 1
	}
	if err := ship.Run(Env.Process, dir, "git", append([]string{"commit"}, args...)...); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	return 0
}

// prArgs is what `daiku pr`'s arguments ask for.
type prArgs struct {
	template bool
	title    string
	hasTitle bool
	bodyFile *string
}

// parsePR parses pr's arguments: --template, --body-file <path> (or
// --body-file=<path>) and at most one title. ok is false for a usage error.
func parsePR(args []string) (a prArgs, ok bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--template":
			a.template = true
		case arg == "--body-file":
			if i+1 >= len(args) || a.bodyFile != nil {
				return prArgs{}, false
			}
			i++
			p := args[i]
			a.bodyFile = &p
		case strings.HasPrefix(arg, "--body-file="):
			if a.bodyFile != nil {
				return prArgs{}, false
			}
			p := strings.TrimPrefix(arg, "--body-file=")
			a.bodyFile = &p
		case strings.HasPrefix(arg, "-") || a.hasTitle:
			return prArgs{}, false
		default:
			a.title, a.hasTitle = arg, true
		}
	}
	if a.bodyFile != nil && *a.bodyFile == "" {
		return prArgs{}, false
	}
	if a.template && (a.hasTitle || a.bodyFile != nil) {
		return prArgs{}, false
	}
	return a, true
}

// runPR opens a pull request from the active build's repo, linking its ticket.
// --template prints the body's starting text and opens nothing. The warnings
// reach stderr before gh takes the terminal.
func runPR(root string, args []string) int {
	a, ok := parsePR(args)
	if !ok {
		fmt.Fprintln(Stderr, usageLine("pr"))
		return 1
	}
	field := func(s string) string { return text.Display(s, text.Field) }
	var body *string
	if a.bodyFile != nil {
		data, err := os.ReadFile(*a.bodyFile)
		if err != nil {
			fmt.Fprintf(Stderr, "daiku: cannot read %s: %s\n", field(*a.bodyFile), text.PathErrorText(err))
			return 1
		}
		if !utf8.Valid(data) {
			fmt.Fprintf(Stderr, "daiku: cannot read %s: not valid UTF-8\n", field(*a.bodyFile))
			return 1
		}
		s := string(data)
		body = &s
	}
	st, dir, err := activeBuild(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	t := changeTicket(root, st)
	if a.template {
		tpl, warnings, err := views.PRTemplateOf(root, dir, t, planFolder(st))
		printWarnings(views.Messages(warnings))
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		fmt.Fprint(Stdout, tpl.Body)
		fmt.Fprintf(Stderr, "template: %s %s\n", tpl.Origin, field(tpl.Path))
		return 0
	}
	cmd, warnings, err := ship.PRCommand(Env.Process, root, dir, t, planFolder(st), ship.PROptions{Title: a.title, Body: body})
	printWarnings(warnings)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	if err := ship.Run(Env.Process, cmd.Dir, cmd.Program, cmd.Args...); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	return 0
}

func printWarnings(warnings []string) {
	for _, w := range warnings {
		fmt.Fprintf(Stderr, "warning: %s\n", w)
	}
}

// planFolder is the plan change folder of a build whose ticket is planned, read
// in place from plan/specs/<change>/tickets/, or "" for an inbox ticket.
func planFolder(st state.State) string {
	for _, src := range st.Sources {
		if strings.HasPrefix(src, layout.SpecsDir+"/") && path.Base(path.Dir(src)) == "tickets" {
			return path.Dir(path.Dir(src))
		}
	}
	return ""
}
