package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/testbin"
)

var runnerBin, stubBin string

func TestMain(m *testing.M) {
	code := func() int {
		defer testbin.Cleanup()
		var err error
		runnerBin, err = testbin.Build("github.com/btdstudio/daiku/apps/daiku-fixtures", "daiku-fixtures")
		if err == nil {
			stubBin, err = testbin.Build("github.com/btdstudio/daiku/apps/daiku-fixtures/internal/stub", "daiku-fixtures-stub")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}()
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	code           int
}

func runIn(t *testing.T, cwd string, extraEnv []string, args ...string) result {
	t.Helper()
	cmd := exec.Command(runnerBin, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), extraEnv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = ee.ExitCode()
	}
	text := func(b *bytes.Buffer) string { return strings.ReplaceAll(b.String(), "\r\n", "\n") }
	return result{text(&stdout), text(&stderr), code}
}

func fixturesCmd(t *testing.T, cwd string, args ...string) result {
	return runIn(t, cwd, nil, args...)
}

func write(t *testing.T, path, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(s), 0o666); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// writeCase writes a case running the stub with the given case.toml body.
func writeCase(t *testing.T, cases, name, toml string) {
	t.Helper()
	write(t, filepath.Join(cases, name, "case.toml"), toml)
}

// currentOS is the OS name a case's skip_on uses.
func currentOS() string {
	if runtime.GOOS == "darwin" {
		return "macos"
	}
	return runtime.GOOS
}

func TestUsageErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{},
		{"bogus"},
		{"check"},
		{"check", "--bin"},
		{"check", "--bin", "x", "--usage", "u"},
		{"coverage", "--bin", "x"},
		{"coverage", "name"},
		{"capture", "--nope"},
	} {
		out := fixturesCmd(t, dir, args...)
		if out.code != 2 {
			t.Errorf("%q: exit %d: %s", args, out.code, out.stderr)
		}
		if !strings.Contains(out.stderr, "usage:") {
			t.Errorf("%q: no usage in %q", args, out.stderr)
		}
	}
}

func TestCheckPassesFailsAndSkips(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	writeCase(t, cases, "good", "args = [\"print\", \"hi\"]\n")
	writeCase(t, cases, "skipped", fmt.Sprintf("args = [\"print\", \"hi\"]\nskip_on = [\"%s\"]\n", currentOS()))

	cp := fixturesCmd(t, dir, "capture", "--bin", stubBin, "--cases", cases)
	if cp.code != 0 {
		t.Fatalf("capture exit %d: %s", cp.code, cp.stdout)
	}
	want := fmt.Sprintf("captured good\nskip skipped (%s)\n1 captured, 0 failed, 1 skipped\n", currentOS())
	if cp.stdout != want {
		t.Fatalf("capture stdout %q, want %q", cp.stdout, want)
	}

	ok := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases)
	if ok.code != 0 {
		t.Fatalf("check exit %d: %s", ok.code, ok.stdout)
	}
	want = fmt.Sprintf("ok   good\nskip skipped (%s)\n1 passed, 0 failed, 1 skipped\n", currentOS())
	if ok.stdout != want {
		t.Fatalf("check stdout %q, want %q", ok.stdout, want)
	}

	// Change the args and keep the captured [expect].
	file := filepath.Join(cases, "good/case.toml")
	toml := read(t, file)
	write(t, file, strings.Replace(toml, `"hi"]`, `"ho"]`, 1))
	bad := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases, "good")
	if bad.code != 1 {
		t.Fatalf("bad exit %d", bad.code)
	}
	s := bad.stdout
	if !strings.HasPrefix(s, "FAIL good\n  stdout:\n") {
		t.Errorf("stdout %q", s)
	}
	if !strings.Contains(s, "-hi") || !strings.Contains(s, "+ho") {
		t.Errorf("stdout %q", s)
	}
	if !strings.HasSuffix(s, "0 passed, 1 failed, 0 skipped\n") {
		t.Errorf("stdout %q", s)
	}
}

func TestRunErrorsFailTheCase(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	writeCase(t, cases, "a", "args = []\n")
	out := fixturesCmd(t, dir, "check", "--bin", "/no/such/daiku", "--cases", cases)
	if out.code != 1 {
		t.Errorf("exit %d", out.code)
	}
	if !strings.HasPrefix(out.stdout, "FAIL a\n  error: ") {
		t.Errorf("stdout %q", out.stdout)
	}
	out = fixturesCmd(t, dir, "capture", "--bin", "/no/such/daiku", "--cases", cases)
	if out.code != 1 {
		t.Errorf("capture exit %d", out.code)
	}
}

func TestUnknownCaseNameExits1(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "cases"), 0o777); err != nil {
		t.Fatal(err)
	}
	out := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", "cases", "nope")
	if out.code != 1 {
		t.Errorf("exit %d", out.code)
	}
	if !strings.Contains(out.stderr, "no such case") {
		t.Errorf("stderr %q", out.stderr)
	}
}

func TestCoverageListsUncoveredEntries(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "usage.txt"), "  daiku init [dir]\n  daiku tickets check\n")
	writeCase(t, filepath.Join(dir, "cases"), "init", "args = [\"init\"]\n")
	out := fixturesCmd(t, dir, "coverage", "--cases", "cases", "--usage", "usage.txt")
	if out.code != 1 {
		t.Errorf("exit %d", out.code)
	}
	if out.stdout != "uncovered: tickets check\n1 of 2 covered\n" {
		t.Errorf("stdout %q", out.stdout)
	}

	writeCase(t, filepath.Join(dir, "cases"), "check", "args = [\"tickets\", \"check\"]\n")
	out = fixturesCmd(t, dir, "coverage", "--cases", "cases", "--usage", "usage.txt")
	if out.code != 0 {
		t.Errorf("exit %d", out.code)
	}
	if out.stdout != "2 of 2 covered\n" {
		t.Errorf("stdout %q", out.stdout)
	}
}

func TestCoverageReadsEveryCasesFolder(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "usage.txt"), "  daiku init [dir]\n  daiku tickets check\n")
	writeCase(t, filepath.Join(dir, "a"), "init", "args = [\"init\"]\n")
	writeCase(t, filepath.Join(dir, "b"), "check", "args = [\"tickets\", \"check\"]\n")
	out := fixturesCmd(t, dir, "coverage", "--cases", "a", "--cases", "b", "--usage", "usage.txt")
	if out.code != 0 || out.stdout != "2 of 2 covered\n" {
		t.Errorf("exit %d, stdout %q", out.code, out.stdout)
	}
}

func TestCheckedInCasesCoverEveryUsageEntry(t *testing.T) {
	out := fixturesCmd(t, "../..", "coverage", "--cases", "fixtures/cases")
	if out.code != 0 {
		t.Errorf("exit %d: %s", out.code, out.stdout)
	}
	if out.stdout != "61 of 61 covered\n" {
		t.Errorf("stdout %q", out.stdout)
	}
}

// ---- the self-test case suite ----

func suiteDir(t *testing.T) string {
	t.Helper()
	d, err := filepath.Abs("testdata/cases")
	if err != nil {
		t.Fatal(err)
	}
	return d
}

type caseResult struct{ name, result string }

// results are each case's result: ok, skip, or FAIL <first part>.
func results(stdout string) []caseResult {
	var all []string
	if stdout != "" {
		all = strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	}
	var out []caseResult
	for i, line := range all {
		switch {
		case strings.HasPrefix(line, "ok   "):
			out = append(out, caseResult{strings.TrimPrefix(line, "ok   "), "ok"})
		case strings.HasPrefix(line, "skip "):
			name, _, _ := strings.Cut(strings.TrimPrefix(line, "skip "), " ")
			out = append(out, caseResult{name, "skip"})
		case strings.HasPrefix(line, "FAIL "):
			part := ""
			if i+1 < len(all) {
				part = strings.TrimRight(strings.TrimSpace(all[i+1]), ":")
			}
			out = append(out, caseResult{strings.TrimPrefix(line, "FAIL "), "FAIL " + part})
		}
	}
	return out
}

func TestSuiteCasesGiveTheirIntendedResults(t *testing.T) {
	suite := suiteDir(t)
	out := fixturesCmd(t, suite, "check", "--bin", stubBin, "--cases", suite)
	s := out.stdout
	if out.code != 1 {
		t.Fatalf("exit %d: %s", out.code, s)
	}
	want := []caseResult{
		{"empty-folder", "ok"},
		{"exit-diff", "FAIL exit"},
		{"git-two-commits", "ok"},
		{"json-by-value", "ok"},
		{"normalisation", "ok"},
		{"pass", "ok"},
		{"skip-on", "skip"},
		{"stdout-diff", "FAIL stdout"},
		{"tree-extra", "FAIL changes"},
		{"tree-missing", "FAIL changes"},
		{"unordered-stdout", "ok"},
	}
	if got := results(s); !slices.Equal(got, want) {
		t.Errorf("results %v\nwant %v\n%s", got, want, s)
	}
	for _, sub := range []string{"    ++ f extra.txt\n", "    -+ f gone.txt\n", "    -world!\n    +world\n"} {
		if !strings.Contains(s, sub) {
			t.Errorf("missing %q in %s", sub, s)
		}
	}
	if !strings.HasSuffix(s, "6 passed, 4 failed, 1 skipped\n") {
		t.Errorf("stdout %q", s)
	}
}

func TestPassingSuiteCasesCheckAloneExit0(t *testing.T) {
	suite := suiteDir(t)
	out := fixturesCmd(t, suite, "check", "--bin", stubBin, "--cases", suite, "pass", "normalisation", "skip-on")
	if out.code != 0 {
		t.Errorf("exit %d: %s", out.code, out.stdout)
	}
}

func TestCaptureThenCheckOnACopiedCase(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(suiteDir(t), "git-two-commits")
	to := filepath.Join(dir, "cases/copy")
	original := read(t, filepath.Join(from, "case.toml"))
	inputs, _, _ := strings.Cut(original, "\n[expect]\n")
	write(t, filepath.Join(to, "case.toml"), inputs)
	cases := filepath.Join(dir, "cases")
	if code := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases).code; code != 1 {
		t.Errorf("first check exit %d", code)
	}
	if code := fixturesCmd(t, dir, "capture", "--bin", stubBin, "--cases", cases).code; code != 0 {
		t.Errorf("capture exit %d", code)
	}
	ok := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases)
	if ok.code != 0 {
		t.Errorf("second check exit %d: %s", ok.code, ok.stdout)
	}
	if got := read(t, filepath.Join(to, "case.toml")); got != original {
		t.Errorf("capture writes the suite case's [expect] table exactly:\n got %q\nwant %q", got, original)
	}
}

// ---- AC8 with an explicit canary from the caller's environment ----

func TestCallerEnvironmentDoesNotReachTheBinary(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	writeCase(t, cases, "env", "args = [\"env\"]\n")
	out := runIn(t, dir, []string{"DAIKU_FX_CANARY=leaked", "TZ=America/New_York", "LANG=fr_FR.UTF-8"},
		"capture", "--bin", stubBin, "--cases", cases)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stdout)
	}
	c, err := fixtures.LoadCase(filepath.Join(cases, "env"))
	if err != nil {
		t.Fatal(err)
	}
	env := c.Spec.Expect.Stdout
	if strings.Contains(env, "DAIKU_FX_CANARY") || strings.Contains(env, "leaked") {
		t.Errorf("leaked: %s", env)
	}
	lines := strings.Split(env, "\n")
	if !slices.Contains(lines, "TZ=UTC") || !slices.Contains(lines, "LANG=C") {
		t.Errorf("env: %s", env)
	}
}

// ---- capture warns about run dates in starting files ----

func TestCaptureWarnsAboutTodaysDateAndStillCaptures(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	today, _ := fixtures.Civil(time.Now().Unix())
	writeCase(t, cases, "dated", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(cases, "dated/before/notes.md"), fmt.Sprintf("made %s\n", today))
	write(t, filepath.Join(cases, "dated/config/daiku/s.json"), fmt.Sprintf("%q", today))
	writeCase(t, cases, "past", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(cases, "past/before/notes.md"), "made 2026-01-02\n")
	out := fixturesCmd(t, dir, "capture", "--bin", stubBin, "--cases", cases)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	err := out.stderr
	if want := fmt.Sprintf("warning: dated: before/notes.md contains today's date %s", today); !strings.Contains(err, want) {
		t.Errorf("stderr %q lacks %q", err, want)
	}
	if !strings.Contains(err, "warning: dated: config/daiku/s.json") {
		t.Errorf("stderr %q", err)
	}
	if strings.Contains(err, "past") {
		t.Errorf("stderr %q", err)
	}
	toml := read(t, filepath.Join(cases, "dated/case.toml"))
	if !strings.Contains(toml, "\n[expect]\nexit = 0\n") {
		t.Errorf("toml %q", toml)
	}
}

func TestWorkspacesCommandBuildsAndReports(t *testing.T) {
	dir := t.TempDir()
	ws := filepath.Join(dir, "ws")
	write(t, filepath.Join(ws, "w/recipe.toml"), "steps = [[\"write\", \"a\", \"b\"]]\n")
	out := fixturesCmd(t, dir, "workspaces", "--bin", stubBin, "--workspaces", ws)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stderr)
	}
	if out.stdout != "built w\n1 built\n" {
		t.Errorf("stdout %q", out.stdout)
	}
	if got := read(t, filepath.Join(ws, "w/tree/a")); got != "b" {
		t.Errorf("w/tree/a %q", got)
	}

	write(t, filepath.Join(ws, "x/recipe.toml"), "steps = [[\"exit\", \"1\"]]\n")
	out = fixturesCmd(t, dir, "workspaces", "--bin", stubBin, "--workspaces", ws, "x")
	if out.code != 1 {
		t.Errorf("exit %d", out.code)
	}
	for _, args := range [][]string{{"workspaces"}, {"workspaces", "--bin", "s", "--cases", "c"}} {
		if code := fixturesCmd(t, dir, args...).code; code != 2 {
			t.Errorf("%q: exit %d", args, code)
		}
	}
}

// ---- the error-path checklist names every case, and only cases ----

// checklistNames are the backticked names in the checklist's table rows.
func checklistNames(text string) []string {
	var names []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		parts := strings.Split(line, "`")
		for i := 1; i < len(parts); i += 2 {
			names = append(names, parts[i])
		}
	}
	return names
}

// checklistProblems are the problems between a checklist and a set of case folders:
// names that aren't cases, cases that aren't named, and names given twice.
func checklistProblems(text string, cases []string) []string {
	var problems []string
	seen := map[string]bool{}
	for _, n := range checklistNames(text) {
		if !slices.Contains(cases, n) {
			problems = append(problems, "named but not a case: "+n)
		}
		if seen[n] {
			problems = append(problems, "named twice: "+n)
		}
		seen[n] = true
	}
	for _, c := range cases {
		if !seen[c] {
			problems = append(problems, "case not named: "+c)
		}
	}
	return problems
}

func TestErrorPathsNameEveryCase(t *testing.T) {
	dir := "../../fixtures"
	text := read(t, filepath.Join(dir, "ERROR-PATHS.md"))
	entries, err := os.ReadDir(filepath.Join(dir, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []string
	for _, e := range entries {
		if info, err := os.Stat(filepath.Join(dir, "cases", e.Name(), "case.toml")); err == nil && info.Mode().IsRegular() {
			cases = append(cases, e.Name())
		}
	}
	sort.Strings(cases)
	if problems := checklistProblems(text, cases); len(problems) != 0 {
		t.Errorf("fixtures/ERROR-PATHS.md:\n%s", strings.Join(problems, "\n"))
	}
}

func TestChecklistCheckCatchesRenamesAndGaps(t *testing.T) {
	text := "| args | `a`, `b` |\n| other | n/a: why |\nprose `not-a-row`\n"
	if got := checklistProblems(text, []string{"a", "b"}); len(got) != 0 {
		t.Errorf("got %q", got)
	}
	want := []string{"named but not a case: b", "case not named: c"}
	if got := checklistProblems(text, []string{"a", "c"}); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := checklistProblems("| x | `a`, `a` |", []string{"a"}); !slices.Equal(got, []string{"named twice: a"}) {
		t.Errorf("got %q", got)
	}
}

// ---- check --list ----

func TestCheckListRunsTheListedCases(t *testing.T) {
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	writeCase(t, cases, "one", "args = [\"print\", \"1\"]\n\n[expect]\nexit = 0\nstdout = \"1\\n\"\n")
	writeCase(t, cases, "two", "args = [\"print\", \"2\"]\n")
	list := filepath.Join(dir, "list.txt")
	write(t, list, "# a comment\n\none   # trailing comment\n")
	out := fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases, "--list", list)
	if out.code != 0 {
		t.Fatalf("exit %d: %s", out.code, out.stdout)
	}
	if out.stdout != "ok   one\n1 passed, 0 failed, 0 skipped\n" {
		t.Errorf("stdout %q", out.stdout)
	}

	write(t, list, "one\nghost\n")
	out = fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases, "--list", list)
	if out.code != 1 {
		t.Errorf("exit %d", out.code)
	}
	if !strings.Contains(out.stderr, "ghost") || !strings.Contains(out.stderr, "no such case") {
		t.Errorf("stderr %q", out.stderr)
	}

	write(t, list, "# nothing\n")
	out = fixturesCmd(t, dir, "check", "--bin", stubBin, "--cases", cases, "--list", list)
	if out.code != 2 {
		t.Errorf("exit %d", out.code)
	}
	if !strings.Contains(out.stderr, "lists no cases") {
		t.Errorf("stderr %q", out.stderr)
	}
}
