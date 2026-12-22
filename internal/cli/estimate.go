package cli

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/printhtml"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/plan/estimate"
	"github.com/btdstudio/daiku/internal/text"
)

// runEstimate runs `daiku estimate <verb>`.
func runEstimate(root string, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(Stderr, usageText("estimate"))
		return 1
	}
	verbs := map[string]func(string, []string) error{
		"new": estimateNew, "set": estimateSet, "give": estimateGive, "revise": estimateRevise,
		"export": estimateExport, "compare": estimateCompare, "list": estimateList, "show": estimateShow, "history": estimateHistory,
	}
	run, ok := verbs[args[0]]
	if !ok {
		fmt.Fprintf(Stderr, "daiku estimate: unknown verb %q\n", args[0])
		fmt.Fprint(Stderr, usageText("estimate"))
		return 1
	}
	if err := run(root, args[1:]); err != nil {
		if !errors.Is(err, errRefused) {
			fmt.Fprintln(Stderr, err)
		}
		return 1
	}
	return 0
}

// estimateArgs splits args into positionals and flag values. takesValue names
// the known flags. Only --wait and --piece repeat.
func estimateArgs(verb string, args []string, takesValue map[string]bool) (pos []string, flags map[string][]string, err error) {
	refuse := func(format string, a ...any) ([]string, map[string][]string, error) {
		return nil, nil, fmt.Errorf("daiku estimate %s: "+format+" (see daiku estimate %s --help)", append(append([]any{verb}, a...), verb)...)
	}
	flags = map[string][]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		valued, known := takesValue[a]
		if !known {
			return refuse("unknown flag %q; remove it", a)
		}
		if flags[a] != nil && a != "--wait" && a != "--piece" {
			return refuse("%s is given twice; give it once", a)
		}
		value := ""
		if valued {
			// A following flag is not a value; -1 is, and is refused later.
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "--") {
				return refuse("%s needs a value; add one after it", a)
			}
			i++
			value = args[i]
		}
		flags[a] = append(flags[a], value)
	}
	return pos, flags, nil
}

// wholeNumber reads the value of flag.
func wholeNumber(flag, value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("daiku: %s %q isn't a whole number; give one such as 3", flag, value)
	}
	return n, nil
}

// onePositional is the single positional argument of verb.
func onePositional(verb string, pos []string, hint string) (string, error) {
	switch len(pos) {
	case 0:
		return "", fmt.Errorf("%s", usageLine("estimate", verb))
	case 1:
		return pos[0], nil
	}
	return "", fmt.Errorf("daiku estimate %s: unexpected argument %q (%s)", verb, pos[1], hint)
}

func estimateNew(root string, args []string) error {
	pos, flags, err := estimateArgs("new", args, map[string]bool{"--idea": true})
	if err != nil {
		return err
	}
	title, err := onePositional("new", pos, "quote a multi-word title")
	if err != nil {
		return err
	}
	ideaID := 0
	if v := flags["--idea"]; v != nil {
		if ideaID, err = wholeNumber("--idea", v[0]); err != nil {
			return err
		}
		// 0 would read as no idea.
		if ideaID < 1 {
			return fmt.Errorf("daiku: --idea %q isn't an idea id; pass one from `daiku idea list`", v[0])
		}
	}
	c, err := estimate.New(root, title, ideaID, Env.Now().Format(time.DateOnly))
	if err != nil {
		return err
	}
	if c.RoomCreated {
		fmt.Fprintf(Stdout, "created room %s/\n", estimate.Dir)
	}
	warn(c.Warnings)
	e := c.Estimate
	fmt.Fprintf(Stdout, "created estimate %d %s (%s/)\n", e.ID, field(e.Title), field(e.Dir))
	for _, old := range c.Earlier {
		fmt.Fprintf(Stdout, "idea %d already has estimate %d %s\n", ideaID, old.ID, field(old.Title))
	}
	return nil
}

// setFlags are the flags of `estimate set`, and whether each takes a value.
var setFlags = map[string]bool{
	"--repo": true, "--no-repo": false, "--pieces": true, "--days": true,
	"--days-per-week": true, "--start": true, "--no-start": false,
	"--wait": true, "--no-wait": false, "--buffer": true,
	"--range": true, "--reason": true, "--piece": true,
}

// estimateChange turns set's flags into the answers they name. The estimate
// package checks what the values mean.
func estimateChange(flags map[string][]string) (estimate.Change, error) {
	var c estimate.Change
	text := func(flag string) *string {
		if v := flags[flag]; v != nil {
			return &v[0]
		}
		return nil
	}
	c.Repo, c.Start, c.Reason = text("--repo"), text("--start"), text("--reason")
	c.NoRepo, c.NoStart, c.NoWaits = flags["--no-repo"] != nil, flags["--no-start"] != nil, flags["--no-wait"] != nil
	for flag, to := range map[string]**int{"--days": &c.Days, "--days-per-week": &c.DaysPerWeek, "--buffer": &c.Buffer} {
		if v := flags[flag]; v != nil {
			n, err := wholeNumber(flag, v[0])
			if err != nil {
				return c, err
			}
			*to = &n
		}
	}
	if v := flags["--pieces"]; v != nil {
		p, err := pieceCount(v[0])
		if err != nil {
			return c, err
		}
		c.PieceCount = &p
	}
	if v := flags["--range"]; v != nil {
		r, err := rangeValue(v[0])
		if err != nil {
			return c, err
		}
		c.Range = &r
	}
	for _, v := range flags["--wait"] {
		// The last "=", so a name can hold one.
		at := strings.LastIndex(v, "=")
		if at < 0 {
			return c, fmt.Errorf(`daiku: --wait %q has no "="; give <name>=<days>`, v)
		}
		days, err := strconv.Atoi(v[at+1:])
		if err != nil {
			return c, fmt.Errorf("daiku: --wait %q doesn't end in a whole number of days; give <name>=<days>", v)
		}
		c.Waits = append(c.Waits, estimate.Wait{Name: v[:at], Days: days})
	}
	for _, v := range flags["--piece"] {
		at := strings.LastIndex(v, "=")
		if at < 0 {
			return c, fmt.Errorf(`daiku: --piece %q has no "="; give <name>=<ticket>,<ticket>`, v)
		}
		c.Pieces = append(c.Pieces, estimate.Piece{Name: v[:at], Tickets: strings.Split(v[at+1:], ",")})
	}
	return c, nil
}

// pieceCount reads --pieces: a count, or low-high.
func pieceCount(value string) (estimate.PieceCount, error) {
	if n, err := strconv.Atoi(value); err == nil {
		return estimate.PieceCount{Low: n, High: n}, nil
	}
	low, high, _ := strings.Cut(value, "-")
	l, errLow := strconv.Atoi(low)
	h, errHigh := strconv.Atoi(high)
	if errLow != nil || errHigh != nil {
		return estimate.PieceCount{}, fmt.Errorf("daiku: --pieces %q isn't a whole number or a range of them; give <n> or <low>-<high>", value)
	}
	return estimate.PieceCount{Low: l, High: h}, nil
}

// rangeValue reads --range: low/likely/high.
func rangeValue(value string) (estimate.Range, error) {
	var n []int
	for _, part := range strings.Split(value, "/") {
		v, err := strconv.Atoi(part)
		if err != nil {
			n = nil
			break
		}
		n = append(n, v)
	}
	if len(n) != 3 {
		return estimate.Range{}, fmt.Errorf("daiku: --range %q isn't three whole numbers; give <low>/<likely>/<high>", value)
	}
	return estimate.Range{Low: n[0], Likely: n[1], High: n[2]}, nil
}

func estimateSet(root string, args []string) error {
	pos, flags, err := estimateArgs("set", args, setFlags)
	if err != nil {
		return err
	}
	arg, err := onePositional("set", pos, "give one id")
	if err != nil {
		return err
	}
	id, err := parseIdeaID(arg)
	if err != nil {
		return err
	}
	change, err := estimateChange(flags)
	if err != nil {
		return err
	}
	res, err := estimate.Set(root, id, change, Env.Now().Location())
	if err != nil {
		return err
	}
	e := res.Estimate
	v := e.Versions[len(e.Versions)-1]
	view := views.NewEstimate(e)
	warn(res.Warnings)
	fmt.Fprintf(Stdout, "estimate %d: %s\n", e.ID, daysText(*view.Range))
	fmt.Fprintf(Stdout, "basis: %s\n", basisText(*view.Basis, view.Shipped))
	printCorrection(view)
	if c := view.Calculated; view.Override != nil {
		fmt.Fprintf(Stdout, "calculated: %s (%s)\n", daysText(c.EstimateRange), basisText(c.Basis, c.Shipped))
	}
	var repos []string // a planned version's
	for _, s := range v.Samples {
		repos = append(repos, field(s.Repo))
	}
	switch {
	case len(repos) == 1:
		fmt.Fprintf(Stdout, "history: repo %s\n", repos[0])
	case len(repos) > 1:
		fmt.Fprintf(Stdout, "history: repos %s\n", strings.Join(repos, ", "))
	case res.HistoryRepo == "":
		fmt.Fprintln(Stdout, "history: none used")
	case res.Picked:
		fmt.Fprintf(Stdout, "history: repo %s (picked by daiku)\n", field(res.HistoryRepo))
	default:
		fmt.Fprintf(Stdout, "history: repo %s\n", field(res.HistoryRepo))
	}
	if res.ClearedDays > 0 {
		fmt.Fprintf(Stdout, "cleared --days %d: every repo now has enough past work\n", res.ClearedDays)
	}
	if res.DroppedOverride {
		named := "the size or repo was"
		if v.Plan != "" {
			named = "--days was"
		}
		fmt.Fprintf(Stdout, "dropped your range: %s named again; give --range and --reason to set it again\n", named)
	}
	switch {
	case v.Plan == "":
	case len(view.Pieces) == 0:
		fmt.Fprintln(Stdout, `pieces: none yet; name them with --piece "<name>=<ticket>,<ticket>"`)
	default:
		fmt.Fprintln(Stdout, "pieces:")
		for _, p := range view.Pieces {
			fmt.Fprintf(Stdout, "  %s: %s\n", field(p.Name), field(p.Words))
		}
	}
	fmt.Fprintf(Stdout, "document: %s\n", field(e.Document(v)))
	return nil
}

// warn prints each warning on a line of stderr.
func warn(warnings []outcome.Warning) {
	for _, w := range views.Messages(warnings) {
		fmt.Fprintf(Stderr, "warning: %s\n", field(w))
	}
}

func estimateRevise(root string, args []string) error {
	pos, flags, err := estimateArgs("revise", args, map[string]bool{"--reason": true, "--plan": true})
	if err != nil {
		return err
	}
	arg, err := onePositional("revise", pos, "give one id")
	if err != nil {
		return err
	}
	id, err := parseIdeaID(arg)
	if err != nil {
		return err
	}
	reason, plan := "", ""
	if v := flags["--reason"]; v != nil {
		reason = v[0]
	}
	if v := flags["--plan"]; v != nil {
		// Revise reads "" as no --plan.
		if plan = v[0]; plan == "" {
			return errors.New("daiku estimate revise: --plan is empty; name a plan change (see daiku estimate revise --help)")
		}
	}
	res, err := estimate.Revise(root, id, plan, reason, Env.Now().Format(time.DateOnly), Env.Now().Location())
	if err != nil {
		return err
	}
	e := res.Estimate
	v := e.Versions[len(e.Versions)-1]
	warn(res.Warnings)
	fmt.Fprintf(Stdout, "estimate %d: version %d (%s)\n", e.ID, v.Version, field(e.Document(v)))
	if v.Plan == "" {
		return nil
	}
	fmt.Fprintf(Stdout, "plan: %s, %s\n", field(v.Plan), counted(len(v.Tickets), "ticket"))
	short, none := false, 0
	for _, r := range res.Repos {
		short = short || !r.Enough
		if r.Repo == "" {
			none = r.Tickets // said after the repos
			continue
		}
		enough := "too few for a range"
		if r.Enough {
			enough = "enough for a range"
		}
		fmt.Fprintf(Stdout, "  %s: %s, %s over %s, %s\n", field(r.Repo), counted(r.Tickets, "ticket"),
			counted(r.Shipped, "finished build"), counted(r.ActiveDays, "active day"), enough)
	}
	if none > 0 {
		fmt.Fprintf(Stdout, "  no repo: %s\n", counted(none, "ticket"))
	}
	if short {
		fmt.Fprintf(Stdout, "`daiku estimate set %d` will need --days <n>: past work can't give a range for every ticket\n", e.ID)
	}
	return nil
}

// errRefused is a give or export whose findings are already printed.
var errRefused = errors.New("refused")

// findingText says what is wrong with a line.
var findingText = map[string]string{
	estimate.FindingTicket: "a ticket id",
	estimate.FindingDaiku:  "the word daiku",
	estimate.FindingSlot:   "a slot to fill in",
	estimate.FindingWord:   "a word the reader may not know",
}

func estimateGive(root string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s", usageLine("estimate", "give"))
	}
	id, err := parseIdeaID(args[0])
	if err != nil {
		return err
	}
	res, err := estimate.Give(root, id, Env.Now().Format(time.DateOnly))
	if err != nil {
		return err
	}
	e := res.Estimate
	v := e.Versions[len(e.Versions)-1]
	warn(res.Warnings)
	line := func(prefix string, f estimate.Finding) {
		fmt.Fprintf(Stderr, "%sline %d: %s: %s\n", prefix, f.Line, findingText[f.Kind], field(f.Text))
	}
	if len(res.Refused) > 0 {
		fmt.Fprintf(Stderr, "daiku: estimate %d isn't given: nothing is locked; fix these lines of %s, then run `daiku estimate give %d` again\n",
			id, field(e.Document(v)), id)
		for _, f := range res.Refused {
			line("", f)
		}
	}
	for _, f := range res.Warned {
		line("warning: ", f)
	}
	if len(res.Refused) > 0 {
		return errRefused
	}
	fmt.Fprintf(Stdout, "estimate %d given on %s: version %d is locked (%s)\n", e.ID, v.GivenAt, v.Version, field(e.Document(v)))
	return nil
}

// flaggedLine is a line of a document, and what is wrong with it.
type flaggedLine struct {
	line         int
	reason, text string
}

// flaggedLines merges findings and problems into line order.
func flaggedLines(findings []estimate.Finding, problems []printhtml.Problem) []flaggedLine {
	var out []flaggedLine
	for _, f := range findings {
		out = append(out, flaggedLine{f.Line, findingText[f.Kind], f.Text})
	}
	for _, p := range problems {
		out = append(out, flaggedLine{p.Line, p.What, p.Text})
	}
	slices.SortStableFunc(out, func(a, b flaggedLine) int { return cmp.Compare(a.line, b.line) })
	return out
}

func estimateExport(root string, args []string) error {
	pos, flags, err := estimateArgs("export", args, map[string]bool{"--out": true})
	if err != nil {
		return err
	}
	arg, err := onePositional("export", pos, "give one id")
	if err != nil {
		return err
	}
	id, err := parseIdeaID(arg)
	if err != nil {
		return err
	}
	out := ""
	if v := flags["--out"]; v != nil {
		// Export reads "" as the default path.
		if out = v[0]; out == "" {
			return errors.New("daiku estimate export: --out is empty; name a file that ends in .html (see daiku estimate export --help)")
		}
	}
	res, err := estimate.Export(root, id, out)
	if err != nil {
		return err
	}
	e := res.Estimate
	print := func(prefix string, lines []flaggedLine) {
		for _, l := range lines {
			fmt.Fprintf(Stderr, "%sline %d: %s: \"%s\"\n", prefix, l.line, l.reason, field(l.text))
		}
	}
	refused := flaggedLines(res.Refused, res.Unsupported)
	if len(refused) > 0 {
		doc := field(e.Document(e.Versions[len(e.Versions)-1]))
		remedy := fmt.Sprintf("fix these lines of %s, then run `daiku estimate export %d` again", doc, id)
		if res.Given {
			remedy = fmt.Sprintf("these lines of %s are locked, so start a new version with `daiku estimate revise %d --reason <r>`", doc, id)
		}
		fmt.Fprintf(Stderr, "daiku: estimate %d isn't exported: nothing is written; %s\n", id, remedy)
		print("", refused)
	}
	print("warning: ", flaggedLines(res.Warned, res.Links))
	if res.Words > res.Limit {
		pages := "one page"
		if res.Pages > 1 {
			pages = "two pages"
		}
		fmt.Fprintf(Stderr, "warning: the document has %d words, over the limit of %d; it may not fit %s\n", res.Words, res.Limit, pages)
	}
	if len(refused) > 0 {
		return errRefused
	}
	fmt.Fprintf(Stdout, "wrote %s\n", field(res.Path))
	fmt.Fprintln(Stdout, "to save it as a PDF, open it in a browser, choose Print, then Save as PDF")
	fmt.Fprintln(Stdout, `turn off "Headers and footers" in the print window: they can show where the file is`)
	return nil
}

func estimateCompare(root string, args []string) error {
	pos, flags, err := estimateArgs("compare", args, map[string]bool{"--days": true, "--plan": true})
	if err != nil {
		return err
	}
	arg, err := onePositional("compare", pos, "give one id")
	if err != nil {
		return err
	}
	id, err := parseIdeaID(arg)
	if err != nil {
		return err
	}
	var days *int
	if v := flags["--days"]; v != nil {
		n, err := wholeNumber("--days", v[0])
		if err != nil {
			return err
		}
		days = &n
	}
	plan := ""
	if v := flags["--plan"]; v != nil {
		// Compare reads "" as no --plan.
		if plan = v[0]; plan == "" {
			return errors.New("daiku estimate compare: --plan is empty; name a plan change (see daiku estimate compare --help)")
		}
	}
	res, err := estimate.Compare(root, id, plan, days, Env.Now().Format(time.DateOnly), Env.Now().Location())
	if err != nil {
		return err
	}
	view := views.NewEstimate(res.Estimate)
	printComparison(view.ID, *view.Comparison)
	return nil
}

// printCorrection tells the person that past comparisons scaled e's range. It
// gives no percentage or factor (S-0073 D14).
func printCorrection(e views.Estimate) {
	c := e.Correction
	if c == nil || e.Basis == nil {
		return
	}
	basis := "judgment only"
	if forecast.Basis(*e.Basis) == forecast.BasisHistory {
		basis = "past work"
	}
	fmt.Fprintf(Stdout, "past estimates ran %s (%d compared, %s): most likely was %s before the correction\n",
		c.Direction, c.Count, basis, counted(c.Likely, "day"))
}

// printComparison prints what estimate id's comparison found.
func printComparison(id int, c views.EstimateComparison) {
	tickets := ""
	if c.Tickets != nil {
		tickets = ": " + counted(*c.Tickets, "ticket") + ", all shipped"
	}
	fmt.Fprintf(Stdout, "estimate %d compared with plan %s%s\n", id, field(c.Plan), tickets)
	if c.Days != nil {
		fmt.Fprintf(Stdout, "days of work: %d\n", *c.Days)
	} else {
		fmt.Fprintf(Stdout, "days of work: not recorded; add them with `daiku estimate compare %d --days <n>`\n", id)
	}
	var teach []string
	for _, v := range c.Versions {
		if v.Teaches {
			teach = append(teach, strconv.Itoa(v.Version))
		}
		kind := "first estimate"
		if v.Plan != nil {
			kind = "made from the plan"
		}
		fmt.Fprintf(Stdout, "version %d (%s, given on %s, %s)\n", v.Version, kind, field(v.Given), basisText(v.Basis, v.Shipped))
		length := fmt.Sprintf("%d to %d weekdays", v.Range.Low, v.Range.High)
		if v.Range.Low == v.Range.High {
			length = counted(v.Range.Low, "weekday")
		}
		fmt.Fprintf(Stdout, "  range: %s from start to finish\n", length)
		if v.Weekdays == nil {
			fmt.Fprintln(Stdout, "  took: not recorded")
		} else {
			result := "inside the range"
			if *v.Result != "inside" {
				result = *v.Result + " than the range"
			}
			fmt.Fprintf(Stdout, "  took: %s, %s to %s, %s\n", counted(*v.Weekdays, "weekday"), optional(v.From), optional(v.To), result)
		}
		fmt.Fprintf(Stdout, "  scope: %s\n", scopeText(v.Scope))
	}
	switch {
	case c.LearnsFrom != nil:
		word := "version "
		if len(teach) > 1 {
			word = "versions "
		}
		var from string
		if *c.LearnsFrom == "days" {
			from = counted(*c.Days, "day") + " of work you gave"
		} else {
			from = counted(*c.ActiveDays, "active day") + " from the log"
		}
		fmt.Fprintf(Stdout, "later estimates learn from %s%s, using %s\n", word, strings.Join(teach, " and "), from)
	case c.Days == nil && c.ActiveDays == nil:
		fmt.Fprintln(Stdout, "later estimates learn nothing from it: no days of work are recorded, and the log gives no active days")
	default:
		fmt.Fprintln(Stdout, "later estimates learn nothing from it: a recorded number is below 1 or above 10000")
	}
}

// optional is *s as field shows it, or "" for a hand-edited record that lacks it.
func optional(s *string) string {
	if s == nil {
		return ""
	}
	return field(*s)
}

func scopeText(s *views.EstimateScope) string {
	if s == nil {
		return "no ticket list was recorded"
	}
	var parts []string
	if len(s.Added) > 0 {
		parts = append(parts, "added "+field(strings.Join(s.Added, ", ")))
	}
	if len(s.Removed) > 0 {
		parts = append(parts, "removed "+field(strings.Join(s.Removed, ", ")))
	}
	if parts == nil {
		return "no tickets added or removed"
	}
	return strings.Join(parts, "; ")
}

func estimateHistory(root string, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("%s", usageLine("estimate", "history"))
	}
	h, _, err := views.EstimateHistoryOf(root, Env)
	if err != nil {
		return err
	}
	heading := func(name string, n int) {
		if n == 0 {
			name += " none"
		}
		fmt.Fprintln(Stdout, name)
	}
	heading("finished projects:", len(h.Projects))
	for _, p := range h.Projects {
		days := "active days unknown"
		if p.ActiveDays != nil {
			days = counted(*p.ActiveDays, "active day")
		}
		fmt.Fprintf(Stdout, "  %s: %s, %s\n", field(p.Change), counted(p.Tickets, "ticket"), days)
	}
	heading("repos:", len(h.Repos))
	for _, r := range h.Repos {
		name, enough := field(r.Repo), "too few for a range"
		if r.Archived {
			name += " (archived)"
		}
		if r.Enough {
			enough = "enough for a range"
		}
		fmt.Fprintf(Stdout, "  %s: %s over %s, %s\n", name, counted(r.Shipped, "finished build"), counted(r.ActiveDays, "active day"), enough)
	}
	return nil
}

func estimateList(root string, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("%s", usageLine("estimate", "list"))
	}
	rows, warnings, err := views.EstimateList(root, Env)
	if err != nil {
		return err
	}
	warn(warnings)
	for _, r := range rows {
		line := fmt.Sprintf("%d [%s] %s: ", r.ID, r.Status, field(r.Title))
		if r.Range == nil {
			line += "no range yet"
		} else {
			line += fmt.Sprintf("%s (%s)", daysText(*r.Range), basisText(*r.Basis, r.Shipped))
		}
		if s := r.CompareState; s != nil && *s == views.EstimateReady {
			line += ", ready to compare"
		} else if s != nil {
			line += ", compared"
		}
		fmt.Fprintln(Stdout, line)
	}
	return nil
}

func estimateShow(root string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("%s", usageLine("estimate", "show"))
	}
	id, err := parseIdeaID(args[0])
	if err != nil {
		return err
	}
	e, _, err := views.EstimateShow(root, Env, id)
	if err != nil {
		return err
	}
	line := func(name, value string) { fmt.Fprintf(Stdout, "%s: %s\n", name, value) }
	fmt.Fprintf(Stdout, "estimate %d: %s\n", e.ID, field(e.Title))
	line("version", strconv.Itoa(e.Version))
	if e.Given != nil {
		line("status", "given on "+field(*e.Given))
	} else {
		line("status", e.Status)
	}
	if e.Idea != nil {
		line("idea", strconv.Itoa(*e.Idea))
	} else {
		line("idea", "none")
	}
	planned := e.Plan != nil
	if planned {
		line("plan", "plan/specs/"+field(*e.Plan)+"/")
		fmt.Fprintln(Stdout, "tickets:")
		for _, t := range e.Tickets {
			repo := "no repo"
			if t.Repo != nil {
				repo = field(*t.Repo)
			}
			fmt.Fprintf(Stdout, "  %s (%s): %s\n", field(t.ID), repo, field(t.Path))
		}
	}

	a := e.Answers
	choice := ""
	if a.RepoChoice != nil {
		choice = *a.RepoChoice
	}
	switch {
	case planned: // its tickets name the repos
	case a.Repo != nil && choice == "picked":
		line("repo", field(*a.Repo)+" (picked by daiku)")
	case a.Repo != nil:
		line("repo", field(*a.Repo))
	case choice == "none":
		line("repo", "none (no repo's history applies)")
	default:
		line("repo", "not set")
	}
	switch p := a.PieceCount; {
	case p != nil && p.Low != p.High:
		line("size", fmt.Sprintf("%d to %d pieces", p.Low, p.High))
	case p != nil:
		line("size", counted(p.Low, "piece"))
	case a.Days != nil:
		line("size", counted(*a.Days, "day")+" of work")
	case planned:
		line("size", counted(len(e.Tickets), "ticket"))
	default:
		line("size", "not set")
	}
	line("days per week", strconv.Itoa(a.DaysPerWeek))
	if a.Start != nil {
		line("start", field(*a.Start))
	} else {
		line("start", "not set")
	}
	if len(a.Waits) == 0 {
		line("waits", "none")
	}
	for _, w := range a.Waits {
		line("wait", field(w.Name)+", "+counted(w.Days, "weekday"))
	}
	line("buffer", counted(a.Buffer, "day"))

	if e.Range == nil {
		line("range", "no range yet")
	} else {
		line("range", daysText(*e.Range))
		line("basis", basisText(*e.Basis, e.Shipped))
	}
	printCorrection(e)
	if c := e.Calculated; c != nil {
		line("calculated range", fmt.Sprintf("%s (%s)", daysText(c.EstimateRange), basisText(c.Basis, c.Shipped)))
	}
	if o := e.Override; o != nil {
		line("your range", daysText(o.EstimateRange))
		line("reason", field(o.Reason))
	}
	if e.Wording != nil {
		fmt.Fprintln(Stdout, "the reader is told:")
		for _, l := range strings.Split(strings.TrimRight(strings.ReplaceAll(*e.Wording, "**", ""), "\n"), "\n") {
			if l != "" {
				l = "  " + l
			}
			fmt.Fprintln(Stdout, l)
		}
	}
	switch {
	case !planned:
	case len(e.Pieces) == 0:
		line("pieces", "none yet")
	default:
		fmt.Fprintln(Stdout, "pieces:")
		for _, p := range e.Pieces {
			fmt.Fprintf(Stdout, "  %s (%s): %s\n", field(p.Name), field(strings.Join(p.Tickets, ", ")), field(p.Words))
		}
	}
	// A first estimate that was never revised has no history to tell.
	if len(e.Versions) > 1 || planned || e.Versions[0].Reason != nil {
		fmt.Fprintln(Stdout, "versions:")
		for _, v := range e.Versions {
			given := "not given"
			if v.Given != nil {
				given = "given on " + field(*v.Given)
			}
			if v.Reason != nil {
				given += "; reason: " + field(*v.Reason)
			}
			fmt.Fprintf(Stdout, "  %d: %s, %s\n", v.Version, field(v.Created), given)
		}
	}
	document := field(e.Document)
	if s := e.DocumentState; s != nil {
		switch estimate.DocState(*s) {
		case estimate.Missing:
			document += " (missing)"
		case estimate.Edited:
			document += " (edited since it was given)"
		default:
			document += " (unchanged since it was given)"
		}
	}
	line("document", document)
	if c := e.Comparison; c != nil {
		printComparison(e.ID, *c)
	}
	return nil
}

// field is s on one line, with control characters shown (ADR-0008).
func field(s string) string { return text.Display(s, text.Field) }

func counted(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

func daysText(r views.EstimateRange) string {
	return fmt.Sprintf("%d to %d days of work, most likely %d", r.Low, r.High, r.Likely)
}

func basisText(basis string, shipped *int) string {
	if forecast.Basis(basis) == forecast.BasisHistory && shipped != nil {
		return "past work, " + counted(*shipped, "finished build")
	}
	return "judgment only"
}
