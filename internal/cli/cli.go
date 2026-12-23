// Package cli implements the daiku workspace helpers: status, settings, switch,
// source, adr, help.
package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/internal/build/lock"
	"github.com/btdstudio/daiku/internal/core/repos"
	kiso "github.com/btdstudio/daiku/internal/core/state"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/adr"
	"github.com/btdstudio/daiku/internal/plan/source"
	"github.com/btdstudio/daiku/internal/settings"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// Run dispatches a helper subcommand and returns a process exit code.
func Run(args []string) int {
	defer Flush()
	if len(args) > 0 && args[0] == "tui" {
		return runTUI(args[1:])
	}
	if code, ok := Help(args, Stdout); ok {
		return code
	}
	if len(args) == 0 {
		PrintUsage(Stderr)
		return 1
	}
	if code, ok := RunJSON(args[0], args[1:]); ok {
		return code
	}
	run, ok := handlers[args[0]]
	if !ok {
		fmt.Fprintf(Stderr, "daiku: unknown command %q\n", args[0])
		PrintUsage(Stderr)
		return 1
	}
	return run(".", args[1:])
}

// handlers are the commands Run dispatches; main dispatches init, update, check
// and version itself.
var handlers = map[string]func(root string, args []string) int{
	"status":     runStatus,
	"artifacts":  runArtifacts,
	"next":       runNext,
	"read":       runRead,
	"watch":      runWatch,
	"view":       runView,
	"settings":   func(root string, _ []string) int { return runSettings(root) },
	"switch":     runSwitch,
	"source":     runSource,
	"adr":        runAdr,
	"build":      runBuild,
	"change":     runChange,
	"gate":       runGate,
	"reopen":     runReopen,
	"tickets":    runTickets,
	"overview":   runOverview,
	"idea":       runIdea,
	"estimate":   runEstimate,
	"references": runReferences,
	"repo":       runRepo,
	"env":        func(root string, _ []string) int { return runEnv(root) },
	"commit":     runCommit,
	"pr":         runPR,
}

func runSettings(root string) int {
	loaded, _, err := views.Settings(root, Env)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	e := loaded.Effective
	fmt.Fprintf(Stdout, "baseSource:  %s\n", e.BaseSource)
	fmt.Fprintf(Stdout, "gates:       %s\n", e.Gates)
	fmt.Fprintf(Stdout, "sourceDir:   %s\n", e.SourceDir)
	fmt.Fprintf(Stdout, "adrDir:      %s\n", e.AdrDir)
	fmt.Fprintf(Stdout, "syncFile:    %s\n", e.SyncFile)
	fmt.Fprintf(Stdout, "overview:    %s\n", e.Overview)
	return 0
}

func runSwitch(root string, args []string) int {
	all := len(args) > 0 && args[0] == "--all"
	if all {
		args = args[1:]
	}
	if len(args) == 0 {
		changes, _, err := views.KnownChanges(root, Env)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		if len(changes) == 0 {
			fmt.Fprintln(Stdout, "no changes yet; run `daiku change new <title>` first")
			return 0
		}
		// A loop column only once a build change exists, so a plan-only list
		// reads as it always has.
		showLoop := false
		for _, c := range changes {
			showLoop = showLoop || c.Loop == state.BuildLoop
		}
		for _, c := range views.Listed(changes, all) {
			if showLoop {
				fmt.Fprintf(Stdout, "%s  %s  %s %s\n", c.Name, c.Loop, c.Phase, c.Status)
				continue
			}
			fmt.Fprintf(Stdout, "%s  %s %s\n", c.Name, c.Phase, c.Status)
		}
		return 0
	}
	st, err := state.SwitchTo(root, args[0])
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "switched to %s\n", st.Name)
	return 0
}

// gatePolicy decides whether a gate violation stops the command: "block" refuses
// it unless forced; "prompt", "auto" and a forced run warn and proceed.
func gatePolicy(root string, violation error, force bool) error {
	return gatePolicyAll(root, []string{violation.Error()}, force)
}

// gatePolicyAll applies the gates setting to several violations at once.
// Under block without --force it refuses with all of them, so the author sees
// everything to fix; otherwise each one is a warning.
func gatePolicyAll(root string, violations []string, force bool) error {
	loaded, err := settings.LoadSettings(root)
	if err != nil {
		return err
	}
	if loaded.Effective.Gates == "block" && !force {
		msg := strings.Join(violations, "\n")
		if strings.Contains(msg, "\n") {
			return errors.New(msg + "\n(pass --force to override)")
		}
		return errors.New(msg + " (pass --force to override)")
	}
	for _, v := range violations {
		fmt.Fprintf(Stderr, "warning: %s\n", v)
	}
	return nil
}

func runChange(root string, args []string) int {
	if len(args) > 0 && args[0] == "close" {
		return runChangeClose(root, args[1:])
	}
	if len(args) == 0 || args[0] != "new" {
		fmt.Fprint(Stderr, usageText("change"))
		return 1
	}
	args = args[1:]
	var title, rev, body string
	var repoArgs []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--repo" && i+1 < len(args):
			i++
			repoArgs = append(repoArgs, args[i])
		case a == "--rev" && i+1 < len(args):
			i++
			rev = args[i]
		case a == "--body" && i+1 < len(args):
			i++
			body = args[i]
		case strings.HasPrefix(a, "-"):
			fmt.Fprintf(Stderr, "daiku change new: unknown flag %q\n", a)
			return 1
		case title != "":
			fmt.Fprintf(Stderr, "daiku change new: unexpected argument %q (quote a multi-word title)\n", a)
			return 1
		default:
			title = a
		}
	}
	if title == "" {
		fmt.Fprintln(Stderr, usageLine("change", "new"))
		return 1
	}
	st, sourceID, room, err := newChange(root, changeSpec{Title: title, Rev: rev, Body: body, Repos: repoArgs})
	printRoom(room)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	printCreatedChange(st, sourceID)
	warnAgentsLeft(room)
	return 0
}

// changeSpec is what newChange needs: the title, an optional pin and body, the
// --repo arguments, and the idea the change comes from (0 for none).
type changeSpec struct {
	Title, Rev, Body string
	Repos            []string
	Idea             int
	// Files and Saved go to state.With: more to commit, and a step to run before
	// the commit, given the change's name.
	Files []string
	Saved func(change string)
}

// newChange writes a change's intake and seeds the change, which `change new` and
// `idea promote` share. It checks and allocates everything before the first write,
// so a failure there leaves no intake or spec folder behind, and removes the intake
// if seeding then fails. The first write adds the plan room if the workspace
// doesn't have it yet; room reports that. It prints nothing.
func newChange(root string, spec changeSpec) (st state.State, sourceID int, room newRoom, err error) {
	registered, err := changeRepos(root, spec.Repos)
	if err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	repo := ""
	if len(spec.Repos) > 0 {
		repo = spec.Repos[0]
	}
	if _, err := state.LoadState(root); err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	loaded, err := settings.LoadSettings(root)
	if err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	sourceDir := loaded.Effective.SourceDir
	floor, err := intakeFloor(root, sourceDir)
	if err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	id, err := state.NextChangeId(root)
	if err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	slug := state.Slugify(spec.Title)
	if slug == "" {
		slug = "change"
	}
	name := fmt.Sprintf("%d-%s", id, slug)
	src := source.SOURCE_ISSUE
	if repo != "" {
		src = source.SOURCE_REPO
	}
	room, err = addRoom(root, icm.PlanRoom)
	if err != nil {
		return state.State{}, 0, newRoom{}, err
	}
	created, err := source.WriteNewSource(root, sourceDir, source.NewSourceOptions{
		Title: spec.Title, Source: src, Repo: repo, Rev: spec.Rev, Body: spec.Body, After: floor, Idea: spec.Idea,
	})
	if err != nil {
		return state.State{}, 0, room, err
	}
	rel := filepath.ToSlash(filepath.Join(sourceDir, fmt.Sprintf("%d.md", created.ID)))
	with := state.With{Files: append(room.Files, spec.Files...)}
	if spec.Saved != nil {
		with.Saved = func() { spec.Saved(name) }
	}
	st, err = state.SeedChangeWith(root, name, repo != "", []string{rel}, with, registered...)
	if err != nil {
		// Only a race or an I/O fault gets here; don't leave an intake that no
		// change records.
		os.Remove(source.SourcePath(source.SourceDir(root, sourceDir), created.ID))
		return state.State{}, 0, room, err
	}
	return st, created.ID, room, nil
}

// printCreatedChange prints what `change new` reports for a new change.
func printCreatedChange(st state.State, sourceID int) {
	fmt.Fprintf(Stdout, "created change %s (source #%d)\n", st.Name, sourceID)
	for _, phase := range []string{"explore", "synthesis"} {
		if st.Gates[phase] == kiso.Skipped {
			fmt.Fprintf(Stdout, "%s skipped\n", phase)
		}
	}
}

// intakeFloor is the highest intake id any change records in its sources,
// closed changes included, so a new intake never takes the id (and path) of one
// that was deleted while a change still cites it. An unreadable STATE.json is
// an error, never "no records".
func intakeFloor(root, sourceDir string) (int, error) {
	changes, err := state.ReadChanges(root)
	if err != nil {
		return 0, err
	}
	var recorded []string
	for _, c := range changes {
		recorded = append(recorded, c.Sources...)
	}
	return source.MaxRecordedId(sourceDir, recorded), nil
}

// changeRepos returns which --repo values are registered names. A single
// unregistered value is still accepted as a path to the codebase; several repos
// have to be registered, because a change can only track logical names.
func changeRepos(root string, args []string) ([]string, error) {
	reg, err := repos.Load(root, "daiku")
	if err != nil {
		return nil, err
	}
	var registered []string
	for _, a := range args {
		if reg.IsArchived(a) {
			return nil, reg.ArchivedError(a)
		}
		if _, ok := reg.Repos[a]; ok {
			registered = append(registered, a)
		} else if len(args) > 1 {
			return nil, fmt.Errorf("daiku: %q isn't registered; run `daiku repo add` for each repo in a multi-repo change", a)
		}
	}
	return registered, nil
}

func runEnv(root string) int {
	f, _, err := views.EnvView(root, Env)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	if f.Flags != "" {
		fmt.Fprintln(Stdout, f.Flags)
	}
	return 0
}

func runChangeClose(root string, args []string) int {
	pos, reason, _, err := parseTransition(args)
	if err != nil || len(pos) != 1 {
		fmt.Fprintln(Stderr, usageLine("change", "close"))
		return 1
	}
	// A close refreshes the overview, so a README that can't be written
	// safely refuses it before anything changes (S-0042 D5).
	if err := state.CheckClose(root, pos[0]); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	st, err := state.CloseChange(root, pos[0], reason)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "%s: closed\n", st.Name)
	return 0
}

// lockViolation is the repo lock's refusal when moving st to phase would take a
// repo another build holds (spec R29), or "" when it wouldn't. It runs for any
// move into implement through ship from outside that range, by gate or reopen,
// so neither a forced jump nor a reopen after ship puts two builds on one repo.
func lockViolation(root string, st state.State, phase string) (string, error) {
	if !lock.Enters(st, phase) {
		return "", nil
	}
	changes, err := state.ReadChanges(root)
	if err != nil {
		return "", err
	}
	if holder, at := lock.Holder(changes, st); holder != "" {
		return lock.Message(st.Repos[0], holder, at), nil
	}
	return "", nil
}

// parseTransition splits positional arguments from --reason and --force.
func parseTransition(args []string) (pos []string, reason string, force bool, err error) {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--force":
			force = true
		case a == "--reason" && i+1 < len(args):
			i++
			reason = args[i]
		case strings.HasPrefix(a, "-"):
			return nil, "", false, fmt.Errorf("unknown flag %q", a)
		default:
			pos = append(pos, a)
		}
	}
	return pos, reason, force, nil
}

func runGate(root string, args []string) int {
	usage := usageLine("gate")
	pos, reason, force, err := parseTransition(args)
	if err != nil || len(pos) != 2 {
		fmt.Fprintln(Stderr, usage)
		return 1
	}
	phase, status := pos[0], pos[1]
	st, err := state.LoadState(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	var notes []string
	if st.Name != "" {
		// The gate refreshes an overview: refuse now if it can't be written
		// safely, before any state changes (S-0042 D5).
		if err := state.CheckOverview(root, st); err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		probe := st
		if err := state.SetGate(&probe, phase, status, reason); err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		// Order, artifact and lock problems go through one policy step, so a
		// refusal lists them all. Each loop checks its own: a plan its artifacts,
		// a build entering implement its repo's lock.
		var violations []string
		if violation := state.CheckGate(st, phase, status); violation != nil {
			violations = append(violations, violation.Error())
			notes = append(notes, "override: "+violation.Error())
		}
		if msg, err := lockViolation(root, st, phase); err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		} else if msg != "" {
			violations = append(violations, msg)
			notes = append(notes, "override: "+msg)
		}
		if st.Loop != state.BuildLoop {
			if problems := state.PlanMachine.CheckArtifacts(root, st.Name, phase, status); len(problems) > 0 {
				lines := []string{fmt.Sprintf("daiku: %s %s: %d artifact problem(s):", phase, status, len(problems))}
				for _, p := range problems {
					lines = append(lines, "  "+p.String())
					notes = append(notes, "override: "+p.String())
				}
				violations = append(violations, strings.Join(lines, "\n"))
			}
		}
		if len(violations) > 0 {
			if err := gatePolicyAll(root, violations, force); err != nil {
				fmt.Fprintln(Stderr, err)
				return 1
			}
		}
	}
	st, err = state.AdvanceGate(root, phase, status, reason, notes...)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "%s: %s = %s\n", st.Name, st.Phase, st.Status)
	return 0
}

func runReopen(root string, args []string) int {
	pos, reason, force, err := parseTransition(args)
	if err != nil || len(pos) != 1 {
		fmt.Fprintln(Stderr, usageLine("reopen"))
		return 1
	}
	// Reopening a build into implement through ship takes its repo, as a gate
	// does, so the lock applies here too (code review finding 1).
	active, err := state.LoadState(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	if active.Name != "" {
		if err := state.CheckOverview(root, active); err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
	}
	var notes []string
	if msg, err := lockViolation(root, active, pos[0]); err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	} else if msg != "" {
		if err := gatePolicyAll(root, []string{msg}, force); err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		notes = append(notes, "override: "+msg)
	}
	st, err := state.Reopen(root, pos[0], reason, notes...)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "%s: %s = %s\n", st.Name, st.Phase, st.Status)
	return 0
}

func runSource(root string, args []string) int {
	loaded, err := settings.LoadSettings(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	dir := loaded.Effective.SourceDir
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list":
		list, _, err := views.SourceList(root, Env)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		for _, s := range list {
			label := s.Source
			if s.Source == source.SOURCE_REPO {
				label = "repo:" + s.Repo
			}
			fmt.Fprintf(Stdout, "#%d [%s] %s\n", s.ID, label, s.Title)
		}
		return 0
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(Stderr, usageLine("source", "show"))
			return 1
		}
		id, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintf(Stderr, "invalid id: %s\n", args[1])
			return 1
		}
		s, _, err := views.SourceShow(root, Env, id)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		extra := ""
		if s.Source == source.SOURCE_REPO {
			extra = fmt.Sprintf("\nrepo:     %s\nrev:      %s", s.Repo, s.Rev)
		}
		fmt.Fprintf(Stdout, "#%d [%s] %s%s\n%s\n", s.ID, s.Source, s.Title, extra, s.Body)
		return 0
	case "new":
		var title, repo, rev, body string
		for i := 1; i < len(args); i++ {
			switch a := args[i]; {
			case a == "--title" && i+1 < len(args):
				i++
				title = args[i]
			case a == "--repo" && i+1 < len(args):
				i++
				repo = args[i]
			case a == "--rev" && i+1 < len(args):
				i++
				rev = args[i]
			case a == "--body" && i+1 < len(args):
				i++
				body = args[i]
			case strings.HasPrefix(a, "-"):
				fmt.Fprintf(Stderr, "daiku source new: unknown flag %q, or it needs a value (see daiku source new --help)\n", a)
				return 1
			default:
				fmt.Fprintf(Stderr, "daiku source new: unexpected argument %q (use --title <t>; see daiku source new --help)\n", a)
				return 1
			}
		}
		if title == "" {
			fmt.Fprintln(Stderr, usageLine("source", "new"))
			return 1
		}
		floor, err := intakeFloor(root, dir)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		src := source.SOURCE_ISSUE
		if repo != "" {
			src = source.SOURCE_REPO
		}
		s, err := source.WriteNewSource(root, dir, source.NewSourceOptions{Title: title, Source: src, Repo: repo, Rev: rev, Body: body, After: floor})
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		fmt.Fprintf(Stdout, "created #%d [%s] %s\n", s.ID, s.Source, s.Title)
		return 0
	default:
		fmt.Fprintf(Stderr, "daiku source: unknown verb %q\n", args[0])
		fmt.Fprint(Stderr, usageText("source"))
		return 1
	}
}

func runAdr(root string, args []string) int {
	loaded, err := settings.LoadSettings(root)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	dir := loaded.Effective.AdrDir
	if len(args) == 0 {
		args = []string{"list"}
	}
	switch args[0] {
	case "list":
		list, _, err := views.AdrList(root, Env)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		for _, r := range list {
			fmt.Fprintf(Stdout, "%04d [%s] %s\n", r.Number, r.Status, r.Title)
		}
		return 0
	case "show":
		if len(args) < 2 {
			fmt.Fprintln(Stderr, usageLine("adr", "show"))
			return 1
		}
		n, err := strconv.Atoi(args[1])
		if err != nil {
			fmt.Fprintf(Stderr, "invalid number: %s\n", args[1])
			return 1
		}
		r, _, err := views.AdrShow(root, Env, n)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		fmt.Fprint(Stdout, r.Raw)
		return 0
	case "new":
		var title, deciders, context, decision, consequences, file string
		for i := 1; i < len(args); i++ {
			switch a := args[i]; {
			case a == "--title" && i+1 < len(args):
				i++
				title = args[i]
			case a == "--deciders" && i+1 < len(args):
				i++
				deciders = args[i]
			case a == "--context" && i+1 < len(args):
				i++
				context = args[i]
			case a == "--decision" && i+1 < len(args):
				i++
				decision = args[i]
			case a == "--consequences" && i+1 < len(args):
				i++
				consequences = args[i]
			case a == "--file" && i+1 < len(args):
				i++
				file = args[i]
			case strings.HasPrefix(a, "-"):
				fmt.Fprintf(Stderr, "daiku adr new: unknown flag %q, or it needs a value (see daiku adr new --help)\n", a)
				return 1
			default:
				fmt.Fprintf(Stderr, "daiku adr new: unexpected argument %q (use --title <t>; see daiku adr new --help)\n", a)
				return 1
			}
		}
		if title == "" {
			fmt.Fprintln(Stderr, usageLine("adr", "new"))
			return 1
		}
		opts := adr.Options{Title: title, Deciders: deciders, Context: context, Decision: decision, Consequences: consequences}
		if file != "" {
			data, err := os.ReadFile(file)
			if err != nil {
				fmt.Fprintln(Stderr, text.ShownPathErrorText(err))
				return 1
			}
			opts.Body = string(data)
		}
		r, err := adr.Create(root, dir, opts)
		if err != nil {
			fmt.Fprintln(Stderr, err)
			return 1
		}
		fmt.Fprintf(Stdout, "created %04d %s\n", r.Number, r.Title)
		return 0
	default:
		fmt.Fprintf(Stderr, "daiku adr: unknown verb %q\n", args[0])
		fmt.Fprint(Stderr, usageText("adr"))
		return 1
	}
}

// runReferences runs `daiku references check`. Warnings never change the exit
// code, so a check can sit in a script.
func runReferences(root string, args []string) int {
	if len(args) != 1 || args[0] != "check" {
		fmt.Fprint(Stderr, usageText("references"))
		return 1
	}
	res, _, err := views.ReferencesCheck(root, Env)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	if !res.Present {
		fmt.Fprintln(Stdout, "no references/ folder: run `daiku update` to add it")
		return 0
	}
	for _, f := range res.Findings {
		fmt.Fprintln(Stdout, "!", f.Message)
	}
	fmt.Fprintf(Stdout, "%d of %d file(s) indexed, %d warning(s)\n", res.Indexed, res.Files, len(res.Findings))
	return 0
}
