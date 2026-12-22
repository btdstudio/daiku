package cli

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/plan/estimate"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// runStatus prints the active change's block and the board of every open change
// (S-0042 D6, D8), or with a plan change's name, that plan's tickets and their
// builds (D7). It only reads: no file is written and git never runs.
func runStatus(root string, args []string) int {
	switch {
	case len(args) == 1 && !strings.HasPrefix(args[0], "-"):
		return runInitiative(root, args[0])
	case len(args) > 0:
		fmt.Fprintln(Stderr, usageLine("status"))
		return 1
	}
	b, warns, err := views.Status(root, Env)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	if b.Active == nil {
		fmt.Fprintln(Stdout, "no active change")
	} else {
		printActive(b.Active)
	}
	fmt.Fprintf(Stdout, "vcs:      %s\n", b.VCS)
	printReady(estimate.Ready(root))
	printWarnings(views.Messages(warns))
	active := ""
	if b.Active != nil {
		active = b.Active.Change.Name
	}
	fmt.Fprint(Stdout, renderBoard(b, active))
	return 0
}

// printReady says which estimates can be compared with what happened, in one
// line however many there are (S-0073 D16).
func printReady(ids []int) {
	switch len(ids) {
	case 0:
	case 1:
		fmt.Fprintf(Stdout, "estimate: %d is ready to compare; run `daiku estimate compare %d`\n", ids[0], ids[0])
	default:
		var all []string
		for _, id := range ids {
			all = append(all, strconv.Itoa(id))
		}
		fmt.Fprintf(Stdout, "estimates: %s are ready to compare; run `daiku estimate compare <id>`\n", strings.Join(all, ", "))
	}
}

// printActive is the active change's block, without its vcs line.
func printActive(a *views.ActiveStatus) {
	c := a.Change
	fmt.Fprintf(Stdout, "change:   %s\n", c.Name)
	fmt.Fprintf(Stdout, "room:     %s\n", c.Loop)
	if len(c.Repos) > 0 {
		fmt.Fprintf(Stdout, "repo:     %s\n", strings.Join(c.Repos, ", "))
	}
	fmt.Fprintf(Stdout, "phase:    %s\n", c.Phase)
	fmt.Fprintf(Stdout, "status:   %s\n", c.Status)
	var gates []string
	for _, p := range a.Phases {
		gates = append(gates, p+"="+c.Gates[p])
	}
	fmt.Fprintf(Stdout, "gates:    %s\n", strings.Join(gates, " "))
	fmt.Fprintf(Stdout, "initiative: %s\n", a.Initiative)
	if len(c.Repos) > 0 {
		fmt.Fprintf(Stdout, "code:     %s\n", codePaths(a.Code))
	}
	if c.Loop == state.BuildLoop && a.Ticket != nil {
		// tomo's ticket and branch lines: the branch ship expects.
		fmt.Fprintf(Stdout, "ticket:   %s %s\n", a.Ticket[0], a.Ticket[1])
		fmt.Fprintf(Stdout, "branch:   %s\n", a.Ticket[2])
	}
}

// codePaths is each repo's local checkout, "<repo>=<path>", or "(not set)".
func codePaths(code []views.CodePath) string {
	var parts []string
	for _, c := range code {
		path := "(not set)"
		if c.Path != nil {
			path = text.Display(*c.Path, text.Field)
		}
		parts = append(parts, c.Repo+"="+path)
	}
	return strings.Join(parts, " ")
}

// renderBoard lists every change that isn't closed: plans by name, then builds
// grouped by repo with each repo's lock holder. active is marked "* ". It starts
// with a blank line, and says so when there are no changes at all.
func renderBoard(b views.Board, active string) string {
	var sb strings.Builder
	sb.WriteString("\n")
	if b.NoChanges {
		sb.WriteString("no changes yet\n")
		return sb.String()
	}
	mark := func(name string) string {
		if name == active {
			return "* "
		}
		return "  "
	}
	if len(b.Plans) > 0 {
		sb.WriteString("plans:\n")
		for _, c := range b.Plans {
			fmt.Fprintf(&sb, "%s%s  %s %s\n", mark(c.Name), c.Name, c.Phase, c.Status)
		}
	}
	if len(b.Builds) > 0 {
		if len(b.Plans) > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString("builds:\n")
		for _, r := range b.Builds {
			if r.Holder != nil {
				fmt.Fprintf(&sb, "  %s  held by %s\n", r.Repo, *r.Holder)
			} else {
				fmt.Fprintf(&sb, "  %s  free\n", r.Repo)
			}
			for _, c := range r.Builds {
				done := ""
				if c.Phase == "ship" && c.Status == "complete" {
					done = " (done)"
				}
				fmt.Fprintf(&sb, "  %s%s  %s %s%s\n", mark(c.Name), c.Name, c.Phase, c.Status, done)
			}
		}
	}
	if len(b.Plans) == 0 && len(b.Builds) == 0 {
		sb.WriteString("no open changes\n")
	}
	return sb.String()
}

// runInitiative prints a plan's phase, then one line per ticket: its id, repo and
// build (R5). Anything but a plan change in this workspace is refused (R6).
func runInitiative(root, name string) int {
	p, _, err := views.StatusPlan(root, Env, name)
	if err != nil {
		fmt.Fprintln(Stderr, err)
		return 1
	}
	fmt.Fprintf(Stdout, "%s  %s %s\n", name, p.Plan.Phase, p.Plan.Status)
	if len(p.Rows) == 0 {
		fmt.Fprintln(Stdout, "  no tickets yet")
	}
	for _, r := range p.Rows {
		repo := r.Repo
		if repo == "" {
			repo = "-"
		}
		fmt.Fprintf(Stdout, "  %s  %s  %s\n", r.ID, repo, r.Build())
	}
	return 0
}
