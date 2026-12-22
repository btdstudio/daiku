package cli

import (
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/internal/core/artifacts"
	"github.com/btdstudio/daiku/internal/core/next"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/repos"
	"github.com/btdstudio/daiku/internal/core/viewrules"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/jsonout"
)

// RunJSON runs `daiku <command> <args>` when it is a --json read form (ADR-0004)
// and returns its exit code. handled is false when it isn't one, so the text
// path runs with its arguments untouched.
//
// A read group named with no verb (tickets, idea, repo, references) is a read
// form too: it writes a Usage envelope. An unknown verb isn't, because it can't
// be told apart from a command that writes. A read form writes one envelope to
// stdout and nothing to stderr; its warnings go in the envelope.
func RunJSON(command string, args []string) (code int, handled bool) {
	rest, ok, escape := takeFlags(args)
	if !ok {
		return 0, false
	}
	escapeOut = escape
	defer func() { escapeOut = false }()
	return runJSON(".", command, rest)
}

// escapeOut is set while a --json --escape read runs: writeEnvelope then shows
// control characters as visible escapes (ADR-0008).
var escapeOut bool

// takeFlags is args without any --json and --escape, whether there was a
// --json, and whether --escape went with it. Without --json, args come back
// untouched, so --escape is an ordinary argument of the text path.
func takeFlags(args []string) (rest []string, json, escape bool) {
	hasJSON := false
	for _, a := range args {
		if a == "--json" {
			hasJSON = true
			break
		}
	}
	if !hasJSON {
		return args, false, false
	}
	rest = make([]string, 0, len(args))
	for _, a := range args {
		switch a {
		case "--json":
		case "--escape":
			escape = true
		default:
			rest = append(rest, a)
		}
	}
	return rest, true, escape
}

// builder is a read form's core function, as the views give it.
type builder[T any] func() (T, []outcome.Warning, error)

// emit writes a read's envelope and returns exit code code, or 1 on an error.
func emit[T any](f builder[T], code func(T) int) int {
	data, warns, err := f()
	if err != nil {
		return writeEnvelope(jsonout.Fail(err), 1)
	}
	c := 0
	if code != nil {
		c = code(data)
	}
	return writeEnvelope(jsonout.Ok(data, views.Messages(warns)), c)
}

func read[T any](f builder[T]) int { return emit(f, nil) }

func fail(err error) int { return writeEnvelope(jsonout.Fail(err), 1) }

func usageErr(msg string) int { return writeEnvelope(jsonout.UsageFailure(msg), 1) }

func runJSON(root, command string, rest []string) (int, bool) {
	e := Env
	switch command {
	case "version", "--version", "-v":
		return read(func() (views.Version, []outcome.Warning, error) { return views.BuildVersion(), nil, nil }), true
	case "settings":
		return read(func() (views.Loaded, []outcome.Warning, error) { return views.Settings(root, e) }), true
	case "artifacts":
		if len(rest) == 1 && !strings.HasPrefix(rest[0], "-") {
			return read(func() (views.ArtifactList, []outcome.Warning, error) { return artifacts.List(root, e, rest[0]) }), true
		}
		return usageErr(usageLine("artifacts")), true
	case "read":
		return jsonRead(root, rest), true
	case "watch":
		return jsonWatch(root, rest), true
	case "view":
		if len(rest) == 0 {
			return read(func() (viewrules.View, []outcome.Warning, error) { return viewrules.Compute(root, e) }), true
		}
		return usageErr(usageLine("view")), true
	case "next":
		if len(rest) == 0 {
			return read(func() (views.NextList, []outcome.Warning, error) { return next.Next(root, e) }), true
		}
		return usageErr(usageLine("next")), true
	case "status":
		switch {
		case len(rest) == 0:
			return read(func() (views.Board, []outcome.Warning, error) { return views.Status(root, e) }), true
		case len(rest) == 1 && !strings.HasPrefix(rest[0], "-"):
			return read(func() (views.PlanStatus, []outcome.Warning, error) { return views.StatusPlan(root, e, rest[0]) }), true
		}
		return usageErr(usageLine("status")), true
	case "switch":
		// Only the listing; `switch <change>` changes state.
		all := len(rest) > 0 && rest[0] == "--all"
		n := 0
		if all {
			n = 1
		}
		if len(rest) != n {
			return 0, false
		}
		return read(func() ([]views.Known, []outcome.Warning, error) { return views.SwitchList(root, e, all) }), true
	case "env":
		return read(func() (views.EnvFlags, []outcome.Warning, error) { return views.EnvView(root, e) }), true
	case "pr":
		// Only the template; opening a pull request is interactive.
		if len(rest) == 1 && rest[0] == "--template" {
			return read(func() (views.PRTemplate, []outcome.Warning, error) { return prTemplate(root) }), true
		}
		return usageErr(usageLine("pr")), true
	case "repo":
		switch {
		case len(rest) == 0:
			return usageErr(usageText("repo")), true
		case rest[0] == "list":
			// The registry loads before the verb is read.
			if _, err := repos.Load(root, "daiku"); err != nil {
				return fail(err), true
			}
			return read(func() ([]views.RepoRow, []outcome.Warning, error) { return views.RepoList(root, e) }), true
		}
		return 0, false
	case "tickets":
		return jsonTickets(root, rest)
	case "references":
		if len(rest) == 1 && rest[0] == "check" {
			return read(func() (views.Check, []outcome.Warning, error) { return views.ReferencesCheck(root, e) }), true
		}
		return usageErr(usageText("references")), true
	case "source", "adr":
		return planRecord(root, command, rest)
	case "idea":
		return jsonIdea(root, rest)
	case "estimate":
		return jsonEstimate(root, rest)
	}
	return 0, false
}

func jsonTickets(root string, rest []string) (int, bool) {
	e := Env
	if len(rest) == 0 {
		return usageErr(usageText("tickets")), true
	}
	switch rest[0] {
	case "check":
		return emit(func() (views.CheckReport, []outcome.Warning, error) { return views.TicketsCheck(root, e) },
			func(r views.CheckReport) int {
				if len(r.Errors) > 0 {
					return 1
				}
				return 0
			}), true
	case "status":
		return read(func() (views.TicketsStatusReport, []outcome.Warning, error) { return views.TicketsStatus(root, e) }), true
	case "list":
		if len(rest) == 1 {
			return read(func() (views.TicketList, []outcome.Warning, error) { return views.TicketsList(root, e) }), true
		}
		return usageErr(usageLine("tickets", "list")), true
	case "order":
		return read(func() ([]views.Ordered, []outcome.Warning, error) { return views.TicketsOrder(root, e) }), true
	}
	return 0, false
}

func jsonIdea(root string, rest []string) (int, bool) {
	e := Env
	switch {
	case len(rest) == 0:
		return usageErr(usageText("idea")), true
	case rest[0] == "list":
		return read(func() ([]views.Idea, []outcome.Warning, error) { return views.IdeaList(root, e) }), true
	case rest[0] == "show" && len(rest) == 2:
		n, err := strconv.ParseInt(rest[1], 10, 64)
		if err != nil || n < 1 {
			return usageErr("invalid id: " + rest[1]), true
		}
		return read(func() (views.IdeaSummary, []outcome.Warning, error) { return views.IdeaSummaryOf(root, e, int(n)) }), true
	case rest[0] == "show":
		return usageErr(usageLine("idea", "show")), true
	}
	return 0, false
}

func jsonEstimate(root string, rest []string) (int, bool) {
	e := Env
	switch {
	case len(rest) == 0:
		return usageErr(usageText("estimate")), true
	case rest[0] == "list" && len(rest) == 1:
		return read(func() ([]views.EstimateRow, []outcome.Warning, error) { return views.EstimateList(root, e) }), true
	case rest[0] == "list":
		return usageErr(usageLine("estimate", "list")), true
	case rest[0] == "show" && len(rest) == 2:
		id, err := parseIdeaID(rest[1])
		if err != nil {
			return usageErr(err.Error()), true
		}
		return read(func() (views.Estimate, []outcome.Warning, error) { return views.EstimateShow(root, e, id) }), true
	case rest[0] == "show":
		return usageErr(usageLine("estimate", "show")), true
	case rest[0] == "history" && len(rest) == 1:
		return read(func() (views.EstimateHistory, []outcome.Warning, error) { return views.EstimateHistoryOf(root, e) }), true
	case rest[0] == "history":
		return usageErr(usageLine("estimate", "history")), true
	}
	return 0, false
}

// planRecord is `source` and `adr`: list (the default) and show. The settings
// load before the verb is read, so a settings error comes first.
func planRecord(root, command string, rest []string) (int, bool) {
	e := Env
	verb := "list"
	if len(rest) > 0 {
		verb = rest[0]
	}
	if verb != "list" && verb != "show" {
		return 0, false
	}
	if _, _, err := views.Settings(root, e); err != nil {
		return fail(err), true
	}
	source := command == "source"
	if verb == "list" {
		if source {
			return read(func() ([]views.Source, []outcome.Warning, error) { return views.SourceList(root, e) }), true
		}
		return read(func() ([]views.AdrRecord, []outcome.Warning, error) { return views.AdrList(root, e) }), true
	}
	if len(rest) < 2 {
		return usageErr(usageLine(command, "show")), true
	}
	n, err := strconv.ParseInt(rest[1], 10, 64)
	switch {
	case err != nil && source:
		return usageErr("invalid id: " + rest[1]), true
	case err != nil:
		return usageErr("invalid number: " + rest[1]), true
	case source:
		return read(func() (views.Source, []outcome.Warning, error) { return views.SourceShow(root, e, int(n)) }), true
	}
	return read(func() (views.AdrRecord, []outcome.Warning, error) { return views.AdrShow(root, e, int(n)) }), true
}

// prTemplate is the active build's pull request template.
func prTemplate(root string) (views.PRTemplate, []outcome.Warning, error) {
	st, dir, err := activeBuild(root)
	if err != nil {
		return views.PRTemplate{}, nil, err
	}
	return views.PRTemplateOf(root, dir, changeTicket(root, st), planFolder(st))
}
