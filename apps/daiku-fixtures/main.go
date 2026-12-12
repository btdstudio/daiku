// Command daiku-fixtures checks, captures or measures coverage of fixture cases.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
)

const usage = `usage:
  daiku-fixtures check    --bin PATH [--cases DIR] [--list FILE] [CASE...]
  daiku-fixtures capture  --bin PATH [--cases DIR] [CASE...]
  daiku-fixtures coverage [--cases DIR]... [--usage FILE]
  daiku-fixtures workspaces --bin PATH [--workspaces DIR] [NAME...]
`

type args struct {
	command string
	bin     string
	hasBin  bool
	cases   string
	// more are the further --cases folders coverage reads.
	more       []string
	casesSet   bool
	usage      string
	workspaces string
	names      []string
}

func parse(argv []string) (args, error) {
	if len(argv) == 0 {
		return args{}, fmt.Errorf("missing command")
	}
	command, rest := argv[0], argv[1:]
	switch command {
	case "check", "capture", "coverage", "workspaces":
	default:
		return args{}, fmt.Errorf("unknown command %s", quote(command))
	}
	a := args{
		command:    command,
		cases:      "fixtures/cases",
		usage:      "fixtures/usage.txt",
		workspaces: "fixtures/workspaces",
	}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		value := func() (string, error) {
			if i+1 >= len(rest) {
				return "", fmt.Errorf("%s needs a value", arg)
			}
			i++
			return rest[i], nil
		}
		switch {
		case arg == "--bin" && command != "coverage":
			v, err := value()
			if err != nil {
				return args{}, err
			}
			a.bin, a.hasBin = v, true
		case arg == "--cases" && command != "workspaces":
			v, err := value()
			if err != nil {
				return args{}, err
			}
			switch {
			case a.casesSet && command == "coverage":
				a.more = append(a.more, v)
			default:
				a.cases, a.casesSet = v, true
			}
		case arg == "--list" && command == "check":
			file, err := value()
			if err != nil {
				return args{}, err
			}
			data, err := os.ReadFile(file)
			if err != nil {
				return args{}, fmt.Errorf("%s: %s", file, ioErr(err))
			}
			names := listNames(string(data))
			if len(names) == 0 {
				return args{}, fmt.Errorf("%s lists no cases", file)
			}
			a.names = append(a.names, names...)
		case arg == "--workspaces" && command == "workspaces":
			v, err := value()
			if err != nil {
				return args{}, err
			}
			a.workspaces = v
		case arg == "--usage" && command == "coverage":
			v, err := value()
			if err != nil {
				return args{}, err
			}
			a.usage = v
		case strings.HasPrefix(arg, "-"):
			return args{}, fmt.Errorf("unknown flag %s for %s", quote(arg), command)
		case command != "coverage":
			a.names = append(a.names, arg)
		default:
			return args{}, fmt.Errorf("coverage takes no case names, got %s", quote(arg))
		}
	}
	if command != "coverage" && !a.hasBin {
		return args{}, fmt.Errorf("%s needs --bin PATH", command)
	}
	return a, nil
}

// listNames reads case names from a list file: one per line, blank lines and #
// comments skipped.
func listNames(text string) []string {
	var names []string
	for _, l := range strings.Split(text, "\n") {
		l, _, _ = strings.Cut(strings.TrimSuffix(l, "\r"), "#")
		if l = strings.TrimSpace(l); l != "" {
			names = append(names, l)
		}
	}
	return names
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(argv []string) int {
	a, err := parse(argv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daiku-fixtures: %s\n%s", err, usage)
		return 2
	}
	if a.command == "workspaces" {
		built, err := fixtures.BuildWorkspaces(a.bin, a.workspaces, a.names)
		if err != nil {
			fmt.Fprintf(os.Stderr, "daiku-fixtures: %s\n", err)
			return 1
		}
		for _, name := range built {
			out("built " + name + "\n")
		}
		out(fmt.Sprintf("%d built\n", len(built)))
		return 0
	}
	cases, err := fixtures.LoadCases(a.cases, a.names)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daiku-fixtures: %s\n", err)
		return 1
	}
	for _, dir := range a.more {
		extra, err := fixtures.LoadCases(dir, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "daiku-fixtures: %s\n", err)
			return 1
		}
		cases = append(cases, extra...)
	}
	var ok bool
	switch a.command {
	case "check":
		ok = check(a.bin, cases)
	case "capture":
		ok = capture(a.bin, cases)
	default:
		ok = coverage(a.usage, cases)
	}
	if ok {
		return 0
	}
	return 1
}

// out writes to stdout, one write per call.
func out(s string) {
	_, _ = os.Stdout.WriteString(s)
}

func check(bin string, cases []fixtures.Case) bool {
	var summary fixtures.Summary
	for _, c := range cases {
		var outcome fixtures.Outcome
		if osName, skip := c.SkippedHere(); skip {
			outcome = fixtures.Outcome{Kind: fixtures.Skip, Os: osName}
		} else if obs, err := fixtures.RunCase(bin, c); err != nil {
			outcome = fixtures.Outcome{Kind: fixtures.Errored, Err: err}
		} else if diffs := fixtures.Compare(c, obs); len(diffs) == 0 {
			outcome = fixtures.Outcome{Kind: fixtures.Pass}
		} else {
			outcome = fixtures.Outcome{Kind: fixtures.Fail, Diffs: diffs}
		}
		out(fixtures.CaseReport(c.Name, outcome))
		summary.Add(outcome)
	}
	out(summary.Line())
	return summary.Failed == 0
}

func capture(bin string, cases []fixtures.Case) bool {
	captured, skipped, failed := 0, 0, 0
	for _, c := range cases {
		if osName, skip := c.SkippedHere(); skip {
			out(fixtures.CaseReport(c.Name, fixtures.Outcome{Kind: fixtures.Skip, Os: osName}))
			skipped++
			continue
		}
		for _, w := range fixtures.DateWarnings(c) {
			fmt.Fprintf(os.Stderr, "warning: %s\n", w)
		}
		obs, err := fixtures.RunCase(bin, c)
		if err == nil {
			err = fixtures.WriteExpect(c, obs)
		}
		if err != nil {
			out(fixtures.CaseReport(c.Name, fixtures.Outcome{Kind: fixtures.Errored, Err: err}))
			failed++
			continue
		}
		out("captured " + c.Name + "\n")
		captured++
	}
	out(fmt.Sprintf("%d captured, %d failed, %d skipped\n", captured, failed, skipped))
	return failed == 0
}

func coverage(usageFile string, cases []fixtures.Case) bool {
	data, err := os.ReadFile(usageFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "daiku-fixtures: %s: %s\n", usageFile, ioErr(err))
		return false
	}
	text := string(data)
	total := len(fixtures.UsageEntries(text))
	missing := fixtures.Uncovered(text, cases)
	for _, m := range missing {
		out("uncovered: " + m + "\n")
	}
	out(fmt.Sprintf("%d of %d covered\n", total-len(missing), total))
	return len(missing) == 0
}

// quote is Rust's {:?} for a str.
func quote(s string) string { return fixtures.Quote(s) }

// ioErr words an OS error as Rust's io::Error does.
func ioErr(err error) string { return fixtures.IOError(err) }
