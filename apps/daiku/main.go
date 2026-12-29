// Command daiku plans and builds changes in one workspace: scaffold a root-only
// workspace (`init`), refresh its managed files (`update`), validate the
// embedded scaffold (`check`), and every workspace command (internal/cli).
package main

import (
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/btdstudio/daiku/internal/cli"
	"github.com/btdstudio/daiku/internal/core/version"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/settings"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	defer cli.Flush()
	if len(args) > 0 && args[0] == "tui" {
		return cli.Run(args)
	}
	if code, ok := cli.Help(args, cli.Stdout); ok {
		return code
	}
	if len(args) == 0 {
		cli.PrintUsage(cli.Stderr)
		return 1
	}
	switch args[0] {
	case "version", "--version", "-v":
		if code, ok := cli.RunJSON(args[0], args[1:]); ok {
			return code
		}
		fmt.Fprintf(cli.Stdout, "daiku %s\n", version.String())
		return 0
	case "init":
		return runInit(args[1:])
	case "update":
		return runUpdate()
	case "check":
		return runCheck()
	default:
		return cli.Run(args)
	}
}

// nextSteps takes ", in <dir>", or "" for the current folder.
const nextSteps = `
next steps%s:
  add a repo     daiku repo add <name> <remote> --path <folder>
  edit           AGENTS.md: <project>, <FILL IN>; sync.md: a PM tool (optional)
  idea or plan   daiku idea new "Title", or daiku change new "Title" for a plan
  or build       daiku tickets new task "Title" --repo <name> --inbox
`

func runInit(args []string) int {
	dir := "."
	noGit := false
	force := false
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--no-git":
			noGit = true
		case a == "--force":
			force = true
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(cli.Stderr, "daiku init: unknown flag %s\n", a)
			return 1
		default:
			dir = a
		}
	}
	vcs, err := settings.InitVCS(noGit)
	if err != nil {
		fmt.Fprintln(cli.Stderr, err)
		return 1
	}
	rep, err := icm.Scaffold(dir, icm.Options{NoGit: noGit, Force: force}, vcs)
	if err != nil {
		fmt.Fprintln(cli.Stderr, err)
		return 1
	}
	for _, rel := range rep.Written {
		fmt.Fprintln(cli.Stdout, "wrote", rel)
	}
	for rel, reason := range rep.NotMerged {
		fmt.Fprintf(cli.Stdout, "skipped (edited) %s: can't merge: %s\n", rel, reason)
	}
	if rep.GitInit {
		fmt.Fprintln(cli.Stdout, "git init")
	}
	fmt.Fprintf(cli.Stdout, "scaffolded daiku workspace in %s\n", dir)
	// init never replaces the settings file, so writing it means a new workspace.
	if slices.Contains(rep.Written, icm.WorkspaceDir+"/settings.json") {
		in := ""
		if dir != "." {
			in = ", in " + dir
		}
		fmt.Fprintf(cli.Stdout, nextSteps, in)
	}
	return 0
}

func runUpdate() int {
	rep, err := icm.Update(".")
	if err != nil {
		fmt.Fprintln(cli.Stderr, err)
		return 1
	}
	for _, rel := range rep.Updated {
		fmt.Fprintln(cli.Stdout, "updated", rel)
	}
	for _, rel := range rep.Merged {
		fmt.Fprintf(cli.Stdout, "merged %s (daiku's ## sections updated; your sections and the text under the title kept)\n", rel)
	}
	for _, rel := range rep.Skipped {
		if reason, ok := rep.NotMerged[rel]; ok {
			fmt.Fprintf(cli.Stdout, "skipped (edited) %s: can't merge: %s\n", rel, reason)
			continue
		}
		fmt.Fprintln(cli.Stdout, "skipped (edited)", rel)
	}
	fmt.Fprintf(cli.Stdout, "update complete (%d updated, %d skipped, %d unchanged, %d merged)\n",
		len(rep.Updated), len(rep.Skipped), len(rep.Unchanged), len(rep.Merged))
	return 0
}

func runCheck() int {
	problems := icm.Check()
	for _, p := range problems {
		fmt.Fprintln(cli.Stderr, p)
	}
	if len(problems) > 0 {
		return 1
	}
	fmt.Fprintln(cli.Stdout, "scaffold is clean")
	return 0
}
