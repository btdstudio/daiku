package internal_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// usesKey finds a `uses` key: at the start of a line or inside `{...}`, quoted or not.
var usesKey = regexp.MustCompile(`(^\s*(-\s+)?|[\[{,]\s*)["']?uses["']?\s*:`)

// pinnedUses is the one accepted form. The version ends the line, so Dependabot
// updates it with the commit.
var pinnedUses = regexp.MustCompile(`^\s*(-\s+)?uses:\s+[A-Za-z0-9][\w-]*(/[\w.-]+)+@[0-9a-f]{40}\s+#\s+v\d+\.\d+\.\d+\s*$`)

// unpinnedUses returns the numbers of the lines that use an action without a pin.
func unpinnedUses(text string) []int {
	var bad []int
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if usesKey.MatchString(line) && !pinnedUses.MatchString(line) {
			bad = append(bad, i+1)
		}
	}
	return bad
}

// workflowFiles returns the paths of the workflows. It fails the test on none.
func workflowFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		found, err := filepath.Glob("../.github/workflows/" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Fatal("no workflow found; fix the path in this test")
	}
	return files
}

// TestWorkflowActionsArePinned fails on an action named by a tag or a branch,
// which can be moved to other code.
func TestWorkflowActionsArePinned(t *testing.T) {
	for _, file := range workflowFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range unpinnedUses(string(data)) {
			t.Errorf("%s:%d: action not pinned; write `uses: owner/action@<full commit SHA> # v1.2.3`",
				strings.TrimPrefix(filepath.ToSlash(file), "../"), line)
		}
	}
}

func TestUnpinnedUses(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	const pin = "a/b@" + sha + " # v1.2.3"
	for src, want := range map[string]string{
		"- uses: " + pin: "[]",
		"  uses: " + pin: "[]",
		"- uses: a/b/sub/dir@" + sha + " # v1.2.3":  "[]",
		"- uses: " + pin + "\r\n- run: x\r\n":       "[]",
		"# - uses: a/b@v1":                          "[]",
		"- run: echo refuses: a":                    "[]",
		"- uses: a/b@v1":                            "[1]",
		"- uses: a/b@main # v1.2.3":                 "[1]",
		"- uses: a/b@0123456 # v1.2.3":              "[1]",
		"- uses: a/b@" + sha:                        "[1]",
		"- uses: a/b@" + sha + " # v1":              "[1]",
		"- uses: a/b@" + sha + " # v1.2":            "[1]",
		"- uses: 'a/b@" + sha + "' # v1.2.3":        "[1]",
		`- "uses": a/b@v1`:                          "[1]",
		"- 'uses' : a/b@v1":                         "[1]",
		"- { name: x, uses: a/b@v1 }":               "[1]",
		"- {uses: a/b@v1}":                          "[1]",
		"- { uses: a/b@" + sha + " } # v1.2.3":      "[1]",
		"- uses: ./.github/actions/x":               "[1]",
		"- uses: ./x@" + sha + " # v1.2.3":          "[1]",
		"- uses: docker://alpine:3.20":              "[1]",
		"- uses: " + pin + "\r\n- uses: a/b@v1\r\n": "[2]",
		"steps:\n  - name: x\n    uses: a/b@v1\n":   "[3]",
	} {
		if got := fmt.Sprint(unpinnedUses(src)); got != want {
			t.Errorf("%q: %s, want %s", src, got, want)
		}
	}
}

var (
	jobKey   = regexp.MustCompile(`^  ([\w-]+):\s*(#.*)?$`)
	pathItem = regexp.MustCompile(`^      - (?:"([^"]+)"|'([^']+)')\s*$`)
	pathspec = regexp.MustCompile(`^':\((glob|glob,exclude)\)([^']+)'$`)
)

// resultIf makes a result job run on every pull request, after a failure too.
const resultIf = "    if: always() && github.event_name == 'pull_request'"

// block returns the lines under the line `key`, up to the next line that is indented
// no more than it. Blank lines and comments are left out. It is nil without the key.
func block(lines []string, key string) []string {
	indent := func(s string) int { return len(s) - len(strings.TrimLeft(s, " ")) }
	start := slices.Index(lines, key)
	if start < 0 {
		return nil
	}
	var in []string
	for _, line := range lines[start+1:] {
		if s := strings.TrimSpace(line); s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if indent(line) <= indent(key) {
			break
		}
		in = append(in, line)
	}
	return in
}

// resultCheckProblems returns what is wrong with the parts of a workflow that make its
// required check: pull requests start it unfiltered, the paths of the `changes` job, and
// the `result` job's name, condition and needs.
// It reads lines, so it expects the layout the workflows have.
func resultCheckProblems(text, name string) []string {
	var problems []string
	add := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")

	// The push filter, and the magic its paths need in `changes`.
	on := block(lines, "on:")
	push := block(on, "  push:")
	magic, filter := "glob", block(push, "    paths:")
	if ignored := block(push, "    paths-ignore:"); ignored != nil {
		magic, filter = "glob,exclude", ignored
	}
	var pushed []string
	for _, line := range filter {
		if m := pathItem.FindStringSubmatch(line); m != nil && !strings.HasPrefix(m[1]+m[2], "!") {
			pushed = append(pushed, m[1]+m[2])
		} else {
			add("can't read the push path %q", strings.TrimSpace(line))
		}
	}
	if len(pushed) == 0 {
		add("no paths or paths-ignore found under on.push")
	}

	if !slices.Contains(on, "  pull_request:") || len(block(on, "  pull_request:")) > 0 {
		add("on.pull_request must be there with no filter: a required check that never starts blocks the merge")
	}

	jobs := block(lines, "jobs:")
	var names []string
	for _, line := range jobs {
		if m := jobKey.FindStringSubmatch(line); m != nil {
			names = append(names, m[1])
		} else if !strings.HasPrefix(line, "   ") {
			add("can't read the job line %q", line)
		}
	}
	job := func(id string) []string {
		i := slices.IndexFunc(jobs, func(line string) bool {
			m := jobKey.FindStringSubmatch(line)
			return m != nil && m[1] == id
		})
		if i < 0 {
			add("no job `%s` found", id)
			return nil
		}
		return block(jobs, jobs[i])
	}

	// The paths of the `git diff` command in `changes`, over its continued lines.
	const diff = "git diff --quiet HEAD^1 HEAD --"
	var command string
	for _, line := range job("changes") {
		s := strings.TrimSpace(line)
		if command == "" && !strings.HasPrefix(s, diff) {
			continue
		}
		rest, more := strings.CutSuffix(s, `\`)
		command += rest + " "
		if !more {
			break
		}
	}
	args, found := strings.CutPrefix(command, diff)
	args, ended := strings.CutSuffix(strings.TrimSpace(args), "|| code=$?")
	if !found || !ended {
		add("no `%s <paths> || code=$?` found in the job `changes`", diff)
	} else {
		var diffed []string
		for _, arg := range strings.Fields(args) {
			if m := pathspec.FindStringSubmatch(arg); m != nil && m[1] == magic {
				diffed = append(diffed, m[2])
			} else {
				add("the job `changes` has the path %s; want ':(%s)<push path>'", arg, magic)
			}
		}
		for _, path := range pushed {
			if !slices.Contains(diffed, path) {
				add("%q is in the push filter but not in the job `changes`", path)
			}
		}
		for _, path := range diffed {
			if !slices.Contains(pushed, path) {
				add("%q is in the job `changes` but not in the push filter", path)
			}
		}
	}

	result := job("result")
	if result == nil {
		return problems
	}
	if !slices.Contains(result, "    name: "+name) {
		add("the job `result` is not named %q; the main ruleset requires that name", name)
	}
	if !slices.Contains(result, resultIf) {
		add("the job `result` lacks %q; GitHub counts a skipped check as passed", strings.TrimSpace(resultIf))
	}
	var needs []string
	for _, line := range result {
		if list, ok := strings.CutPrefix(line, "    needs: ["); ok {
			if list, ok = strings.CutSuffix(strings.TrimSpace(list), "]"); ok {
				for _, id := range strings.Split(list, ",") {
					needs = append(needs, strings.TrimSpace(id))
				}
			}
		}
	}
	if needs == nil {
		add("no `needs: [...]` found in the job `result`")
		return problems
	}
	for _, id := range names {
		if id != "result" && !slices.Contains(needs, id) {
			add("the job `%s` is not in the needs of the job `result`", id)
		}
	}
	return problems
}

// TestWorkflowResultChecks keeps together what the required checks depend on. A path
// that only the push filter has, or a job the result job doesn't wait for, would let
// a pull request merge untested.
func TestWorkflowResultChecks(t *testing.T) {
	for file, name := range map[string]string{"ci.yml": "CI result", "app.yml": "App result"} {
		data, err := os.ReadFile("../.github/workflows/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range resultCheckProblems(string(data), name) {
			t.Errorf(".github/workflows/%s: %s", file, problem)
		}
	}
}

func TestResultCheckProblems(t *testing.T) {
	const good = `on:
  pull_request:
  push:
    branches: [main]
    paths-ignore:
      # a comment
      - "docs/**"
      - 'a.md'

jobs:
  changes:
    steps:
      - run: |
          git diff --quiet HEAD^1 HEAD -- \
            ':(glob,exclude)docs/**' \
            ':(glob,exclude)a.md' || code=$?
  # a comment
  go:
    needs: changes
  result:
    name: CI result
    if: always() && github.event_name == 'pull_request'
    needs: [changes, go]
`
	for _, c := range []struct{ old, new, want string }{
		{"", "", ""},
		{"\n", "\r\n", ""},
		{`- 'a.md'`, "- 'a.md'\n      - \"new\"", `"new" is in the push filter but not`},
		{"      - 'a.md'\n", "", `"a.md" is in the job ` + "`changes`" + ` but not`},
		{`':(glob,exclude)a.md'`, `':(glob,exclude)a.md' ':(glob,exclude)new'`, `"new" is in the job`},
		{"            ':(glob,exclude)docs/**' \\\n", "", `"docs/**" is in the push filter but not`},
		{`(glob,exclude)a.md`, `(glob)a.md`, "want ':(glob,exclude)"},
		{"paths-ignore:", "paths:", "want ':(glob)<push path>'"},
		{"paths-ignore:", "other:", "no paths or paths-ignore"},
		{`- "docs/**"`, `- docs/**`, "can't read the push path"},
		{"git diff --quiet", "git diff", "no `git diff --quiet"},
		{"|| code=$?", "", "no `git diff --quiet"},
		{"  changes:\n", "  other:\n", "no job `changes`"},
		{"  go:\n", "  go:\n    x: y\n  lint:\n", "`lint` is not in the needs"},
		{"  go:\n", "  \"go\":\n", "can't read the job line"},
		{"  result:\n", "  results:\n", "no job `result`"},
		{"name: CI result", "name: CI results", `not named "CI result"`},
		{"  pull_request:\n", "  pull_request:\n    paths:\n      - \"a\"\n", "with no filter"},
		{"  pull_request:\n", "", "with no filter"},
		{"if: always() && ", "if: ", "counts a skipped check as passed"},
		{"needs: [changes, go]", "needs: changes", "no `needs: [...]`"},
	} {
		src := good
		if c.old != "" {
			if !strings.Contains(src, c.old) {
				t.Fatalf("%q is not in the good workflow", c.old)
			}
			n := 1
			if c.new == "\r\n" {
				n = -1
			}
			src = strings.Replace(src, c.old, c.new, n)
		}
		got := strings.Join(resultCheckProblems(src, "CI result"), "; ")
		if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
			t.Errorf("%q to %q: got %q, want %q", c.old, c.new, got, c.want)
		}
	}
}

// linuxChecks are, by workflow, what its Linux job runs for Windows. CI's Windows jobs
// don't lint or run the import rules, and App has no Windows job.
var linuxChecks = map[string]struct {
	job      string
	commands []string
}{
	"ci.yml": {"lint", []string{
		"GOOS=windows go vet $GO_PKGS",
		"GOOS=windows go vet -tags panictest ./apps/daiku-tui/...",
		"go tool staticcheck -matrix $GO_PKGS <<<'windows: GOOS=windows'",
		"go tool staticcheck -matrix ./apps/daiku-tui/... <<<'windows: GOOS=windows -tags=panictest'",
	}},
	"app.yml": {"app", []string{
		`GOOS=windows go build -buildvcs=false -o "$RUNNER_TEMP/daiku-desktop.exe" ./apps/daiku-desktop`,
		"GOOS=windows go build -buildvcs=false ./apps/daiku-desktop/backend/...",
		"GOOS=windows go vet $pkgs",
		"go tool staticcheck -matrix $pkgs <<<'windows: GOOS=windows'",
		"run: go test ./internal",
	}},
}

// linuxCheckProblems returns the commands that the job `id` doesn't run on Linux, and
// the steps that lint on Windows. A job on Windows is one that names windows-latest.
// A step with the condition `runner.os == 'Linux'` doesn't run there.
func linuxCheckProblems(text, id string, commands []string) []string {
	var problems []string
	missing := slices.Clone(commands)
	jobs := block(strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "jobs:")
	for _, key := range jobs {
		m := jobKey.FindStringSubmatch(key)
		if m == nil {
			continue
		}
		job := block(jobs, key)
		windows := strings.Contains(strings.Join(job, "\n"), "windows-latest")
		var steps [][]string
		for _, line := range block(job, "    steps:") {
			if strings.HasPrefix(line, "      - ") {
				steps = append(steps, nil)
			}
			if len(steps) > 0 {
				steps[len(steps)-1] = append(steps[len(steps)-1], line)
			}
		}
		for _, step := range steps {
			linux := slices.Contains(step, "        if: runner.os == 'Linux'")
			conditional := slices.ContainsFunc(step, func(line string) bool { return strings.HasPrefix(line, "        if:") })
			for _, line := range step {
				line = strings.TrimSpace(line)
				if windows && !linux && (strings.Contains(line, "go vet ") || strings.Contains(line, "go tool staticcheck ")) {
					problems = append(problems, fmt.Sprintf("the job `%s` lints on Windows: %s", m[1], line))
				}
				if m[1] == id && (linux || !conditional) {
					missing = slices.DeleteFunc(missing, func(c string) bool { return c == line })
				}
			}
		}
	}
	for _, c := range missing {
		problems = append(problems, fmt.Sprintf("the job `%s` doesn't run on Linux: %s", id, c))
	}
	return problems
}

// TestWorkflowLinuxChecks keeps the Windows lint and the import rules from being
// dropped without notice.
func TestWorkflowLinuxChecks(t *testing.T) {
	for file, want := range linuxChecks {
		data, err := os.ReadFile("../.github/workflows/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range linuxCheckProblems(string(data), want.job, want.commands) {
			t.Errorf(".github/workflows/%s: %s", file, problem)
		}
	}
}

func TestLinuxCheckProblems(t *testing.T) {
	const good = `jobs:
  go:
    runs-on: ${{ matrix.os }}
    strategy:
      matrix:
        os: [ubuntu-latest, windows-latest]
    steps:
      - name: lint
        if: runner.os == 'Linux'
        run: |
          GOOS=windows go vet ./x
      - run: go test ./x
  windows:
    runs-on: windows-latest
    steps:
      - run: go build ./x
`
	for _, c := range []struct{ old, new, want string }{
		{"", "", ""},
		{"\n", "\r\n", ""},
		{"GOOS=windows go vet ./x", "true", "doesn't run on Linux: GOOS=windows"},
		{"GOOS=windows go vet", "# GOOS=windows go vet", "doesn't run on Linux: GOOS=windows"},
		{"if: runner.os == 'Linux'", "if: runner.os == 'Windows'", "doesn't run on Linux"},
		{"        if: runner.os == 'Linux'\n", "", "`go` lints on Windows"},
		{"go build ./x", "go vet ./x", "`windows` lints on Windows"},
		{"go build ./x", "go tool staticcheck ./x", "`windows` lints on Windows"},
	} {
		src := good
		if c.old != "" {
			if !strings.Contains(src, c.old) {
				t.Fatalf("%q is not in the good workflow", c.old)
			}
			n := 1
			if c.new == "\r\n" {
				n = -1
			}
			src = strings.Replace(src, c.old, c.new, n)
		}
		got := strings.Join(linuxCheckProblems(src, "go", []string{"GOOS=windows go vet ./x"}), "; ")
		if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
			t.Errorf("%q to %q: got %q, want %q", c.old, c.new, got, c.want)
		}
	}
}

// jobTimeout is a job's own timeout. A step's is indented further.
var jobTimeout = regexp.MustCompile(`^    timeout-minutes:\s*[1-9]\d*\s*(#.*)?$`)

// timeoutProblems returns the jobs that have no timeout.
// It reads lines, so it expects the layout the workflows have.
func timeoutProblems(text string) []string {
	var problems []string
	jobs := block(strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "jobs:")
	if len(jobs) == 0 {
		return []string{"no jobs found"}
	}
	for _, line := range jobs {
		if m := jobKey.FindStringSubmatch(line); m != nil {
			if !slices.ContainsFunc(block(jobs, line), jobTimeout.MatchString) {
				problems = append(problems, fmt.Sprintf("the job `%s` has no timeout-minutes", m[1]))
			}
		} else if !strings.HasPrefix(line, "   ") {
			problems = append(problems, fmt.Sprintf("can't read the job line %q", line))
		}
	}
	return problems
}

// TestWorkflowJobTimeouts fails on a job without a timeout, which GitHub lets run for
// six hours.
func TestWorkflowJobTimeouts(t *testing.T) {
	for _, file := range workflowFiles(t) {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, problem := range timeoutProblems(string(data)) {
			t.Errorf("%s: %s", strings.TrimPrefix(filepath.ToSlash(file), "../"), problem)
		}
	}
}

func TestTimeoutProblems(t *testing.T) {
	const good = `jobs:
  one:
    timeout-minutes: 5
    steps:
      - run: x
  # a comment
  two:
    runs-on: x
    timeout-minutes: 10 # why
`
	for _, c := range []struct{ old, new, want string }{
		{"", "", ""},
		{"\n", "\r\n", ""},
		{"    timeout-minutes: 5\n", "", "`one` has no timeout-minutes"},
		{"    timeout-minutes: 10", "    # timeout-minutes: 10", "`two` has no timeout-minutes"},
		{"      - run: x", "      - run: x\n        timeout-minutes: 1", ""},
		{"    timeout-minutes: 5\n    steps:\n      - run: x", "    steps:\n      - run: x\n        timeout-minutes: 1", "`one` has no"},
		{"  two:\n", "  \"two\":\n", "can't read the job line"},
		{"jobs:", "other:", "no jobs found"},
	} {
		src := good
		if c.old != "" {
			if !strings.Contains(src, c.old) {
				t.Fatalf("%q is not in the good workflow", c.old)
			}
			n := 1
			if c.new == "\r\n" {
				n = -1
			}
			src = strings.Replace(src, c.old, c.new, n)
		}
		got := strings.Join(timeoutProblems(src), "; ")
		if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
			t.Errorf("%q to %q: got %q, want %q", c.old, c.new, got, c.want)
		}
	}
}
