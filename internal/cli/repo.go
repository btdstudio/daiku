package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/text"
)

func repoUsage() int {
	fmt.Fprint(Stderr, usageText("repo"))
	return 1
}

// runRepo handles `daiku repo`. The registry loads before the verb is read, so a
// corrupt REPOS.json or paths.json is reported first.
func runRepo(root string, args []string) int {
	if len(args) == 0 {
		return repoUsage()
	}
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	verb, args := args[0], args[1:]
	switch verb {
	case "add":
		return repoAdd(&reg, args)
	case "list":
		return repoList(reg)
	case "path":
		if len(args) != 2 {
			return repoUsage()
		}
		if err := reg.SetPath(args[0], args[1]); err != nil {
			return repoFail(err)
		}
		return repoSaved(&reg, func() { fmt.Fprintf(Stdout, "%s: %s\n", args[0], reg.Paths[args[0]]) })
	case "doctor":
		return repoDoctor(&reg, args)
	case "archive":
		return repoArchive(&reg, args)
	case "unarchive":
		if len(args) != 1 || strings.HasPrefix(args[0], "--") {
			return repoUsage()
		}
		if err := reg.Unarchive(args[0]); err != nil {
			return repoFail(err)
		}
		return repoSaved(&reg, func() { fmt.Fprintf(Stdout, "%s: unarchived\n", args[0]) })
	}
	return repoUsage()
}

func repoFail(err error) int {
	fmt.Fprintln(Stderr, err)
	return 1
}

// repoSaved saves the registry and, once that worked, prints the result.
func repoSaved(reg *repos.Registry, print func()) int {
	if err := reg.Save(); err != nil {
		return repoFail(err)
	}
	print()
	return 0
}

func repoAdd(reg *repos.Registry, args []string) int {
	var pos []string
	var path, branch string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--path" && i+1 < len(args):
			i++
			path = args[i]
		case a == "--branch" && i+1 < len(args):
			i++
			branch = args[i]
		case strings.HasPrefix(a, "--"):
			return repoUsage()
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) != 2 {
		return repoUsage()
	}
	if err := reg.Add(pos[0], pos[1], branch); err != nil {
		return repoFail(err)
	}
	if path != "" {
		if err := reg.SetPath(pos[0], path); err != nil {
			return repoFail(err)
		}
	}
	return repoSaved(reg, func() { fmt.Fprintf(Stdout, "added %s; commit REPOS.json to share it\n", pos[0]) })
}

func repoArchive(reg *repos.Registry, args []string) int {
	var pos []string
	reason := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--reason" && i+1 < len(args):
			i++
			reason = args[i]
		case strings.HasPrefix(a, "--"):
			return repoUsage()
		default:
			pos = append(pos, a)
		}
	}
	if len(pos) != 1 {
		return repoUsage()
	}
	if err := reg.Archive(pos[0], reason); err != nil {
		return repoFail(err)
	}
	return repoSaved(reg, func() { fmt.Fprintf(Stdout, "%s: archived\n", pos[0]) })
}

// repoList prints one row per repo. Every field is free text from REPOS.json or
// paths.json, so each goes through Field mode (ADR-0008), and the remote is masked.
func repoList(reg repos.Registry) int {
	field := func(s string) string { return text.Display(s, text.Field) }
	for _, name := range reg.Names() {
		repo := reg.Repos[name]
		path, ok := reg.Paths[name]
		if ok {
			path = field(path)
		} else {
			path = "(no local path)"
		}
		suffix := ""
		switch {
		case !repo.Archived:
		case repo.ArchivedReason == "":
			suffix = "  (archived)"
		default:
			suffix = "  (archived: " + field(repo.ArchivedReason) + ")"
		}
		fmt.Fprintf(Stdout, "%s  %s  %s  %s%s\n", name, field(repos.RedactRemote(repo.Remote)), field(repo.DefaultBranch), path, suffix)
	}
	return 0
}

func repoDoctor(reg *repos.Registry, args []string) int {
	clone := false
	into := ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--clone":
			clone = true
		case a == "--into" && i+1 < len(args):
			i++
			into = args[i]
		default:
			return repoUsage()
		}
	}
	if clone {
		for _, name := range reg.Names() {
			// An archived repo is never cloned.
			if reg.IsArchived(name) {
				continue
			}
			dest, recorded := reg.Paths[name]
			if path, err := reg.Resolve(name, Env.Dirs); err == nil && dirExists(path) {
				continue
			}
			if !recorded {
				if into == "" {
					fmt.Fprintf(Stderr, "%s: no local path; pass --into <dir> or run `daiku repo path %s <path>`\n", name, name)
					continue
				}
				dest = filepath.Join(into, name)
			}
			if err := reg.Clone(name, dest, Env.Dirs, Env.Process); err != nil {
				fmt.Fprintln(Stderr, err)
				continue
			}
			if err := reg.Save(); err != nil {
				fmt.Fprintln(Stderr, err)
				return 1
			}
			fmt.Fprintf(Stdout, "cloned %s to %s\n", name, text.Display(reg.Paths[name], text.Field))
		}
	}
	problems := reg.Doctor(Env.Dirs, Env.Process)
	for _, p := range problems {
		fmt.Fprintf(Stdout, "✗ %s: %s\n", p.Repo, p.Detail)
	}
	if len(problems) > 0 {
		return 1
	}
	fmt.Fprintf(Stdout, "%d repos ok\n", reg.LiveCount())
	return 0
}

// runRepoEnv prints the harness flags for a change's repos.
func runRepoEnv(root string, names []string) int {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return repoFail(err)
	}
	flags, err := reg.EnvFlags(names, Env.Dirs)
	if err != nil {
		return repoFail(err)
	}
	if flags != "" {
		fmt.Fprintln(Stdout, flags)
	}
	return 0
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// archivedRepoError refuses new work on an archived repo.
func archivedRepoError(name string) error {
	return fmt.Errorf("daiku: repo %q is archived; run `daiku repo unarchive %s` to work on it", name, name)
}
