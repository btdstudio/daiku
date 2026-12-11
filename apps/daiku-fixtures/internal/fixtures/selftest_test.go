package fixtures_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
)

// ---- case loading ----

func TestLoadsCasesSortedAndByName(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "b/case.toml"), "args = [\"x\"]\n")
	write(t, filepath.Join(dir, "a/case.toml"),
		"args = [\"y\", \"z\"]\nunordered_stdout = true\ngit = true\nskip_on = [\"windows\"]\nenv = { K = \"{ROOT}/v\" }\n")
	if err := os.MkdirAll(filepath.Join(dir, "not-a-case"), 0o777); err != nil {
		t.Fatal(err)
	}

	all, err := fixtures.LoadCases(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range all {
		names = append(names, c.Name)
	}
	wantStrings(t, "names", names, []string{"a", "b"})
	a := all[0].Spec
	wantStrings(t, "args", a.Args, []string{"y", "z"})
	if !a.UnorderedStdout || !a.Git {
		t.Fatalf("flags: %+v", a)
	}
	if !slices.Equal(a.SkipOn, []fixtures.Os{fixtures.Windows}) {
		t.Fatalf("skip_on: %v", a.SkipOn)
	}
	if a.Env["K"] != "{ROOT}/v" {
		t.Fatalf("env: %v", a.Env)
	}

	b := all[1].Spec
	if b.UnorderedStdout || b.Git || len(b.SkipOn) != 0 || len(b.Env) != 0 {
		t.Fatalf("defaults: %+v", b)
	}

	one, err := fixtures.LoadCases(dir, []string{"b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(one) != 1 || one[0].Name != "b" {
		t.Fatalf("by name: %+v", one)
	}
}

func TestRejectsBadCases(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "os/case.toml"), "args = []\nskip_on = [\"plan9\"]\n")
	write(t, filepath.Join(dir, "key/case.toml"), "args = []\nbogus = 1\n")
	write(t, filepath.Join(dir, "noargs/case.toml"), "git = true\n")
	// deviations was removed (N-0011): a leftover one is an unknown key.
	write(t, filepath.Join(dir, "leftover-deviations/case.toml"), "args = []\ndeviations = \"x\"\n")
	for _, name := range []string{"os", "key", "noargs", "leftover-deviations", "missing"} {
		_, err := fixtures.LoadCases(dir, []string{name})
		if err == nil {
			t.Fatalf("%s: want an error", name)
		}
		if !strings.Contains(err.Error(), name) {
			t.Errorf("%s: error should name the case: %v", name, err)
		}
	}
}

// N-0005 D4: origin is for git cases, and only as a plain URL.
func TestOriginIsChecked(t *testing.T) {
	dir := t.TempDir()
	ok := "args = []\ngit = true\norigin = \"https://u:p@example.invalid/x.git\"\n"
	write(t, filepath.Join(dir, "ok/case.toml"), ok)
	loaded, err := fixtures.LoadCases(dir, []string{"ok"})
	if err != nil {
		t.Fatal(err)
	}
	if o := loaded[0].Spec.Origin; o == nil || *o != "https://u:p@example.invalid/x.git" {
		t.Fatalf("origin: %v", o)
	}
	for _, c := range []struct{ name, toml, want string }{
		{"nogit", "args = []\norigin = \"https://example.invalid/x\"\n", "needs git = true"},
		{"empty", "args = []\ngit = true\norigin = \"\"\n", "must not be empty"},
		{"dash", "args = []\ngit = true\norigin = \"--upload-pack=x\"\n", "must not start with '-'"},
		{"ctrl", "args = []\ngit = true\norigin = \"https://x/\\u001b\"\n", "control characters"},
		{"helper", "args = []\ngit = true\norigin = \"ext::sh -c x\"\n", "remote helper"},
	} {
		write(t, filepath.Join(dir, c.name, "case.toml"), c.toml)
		_, err := fixtures.LoadCases(dir, []string{c.name})
		if err == nil {
			t.Fatalf("%s: want an error", c.name)
		}
		if msg := err.Error(); !strings.Contains(msg, c.want) || !strings.Contains(msg, c.name) {
			t.Errorf("%s: %s", c.name, msg)
		}
	}
}

// ---- helpers for running the stub ----

// caseAt builds a case folder name under dir with the given case.toml body.
func caseAt(t *testing.T, dir, name, toml string) fixtures.Case {
	t.Helper()
	write(t, filepath.Join(dir, name, "case.toml"), toml)
	c, err := fixtures.LoadCase(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ---- sandbox and run ----

func TestEnvironmentIsSealed(t *testing.T) {
	dir := t.TempDir()
	toml := script(step("env"), step("pwd")) + "env = { EXTRA = \"{ROOT}/x\" }\n"
	obs := runOK(t, caseAt(t, dir, "env", toml))

	allowed := []string{
		"PATH", "HOME", "XDG_CONFIG_HOME", "TZ", "LANG", "LC_ALL",
		"GIT_CONFIG_NOSYSTEM", "GIT_CONFIG_GLOBAL", "EXTRA",
	}
	if isWindows() {
		allowed = append(allowed, "USERPROFILE", "SystemRoot")
	}
	all := lines(obs.StdoutText())
	vars, pwd := all[:len(all)-1], all[len(all)-1]
	for _, line := range vars {
		key, _, _ := strings.Cut(line, "=")
		if !slices.Contains(allowed, key) {
			t.Errorf("unexpected variable %s", line)
		}
	}
	for _, want := range []string{"HOME={HOME}", "XDG_CONFIG_HOME={CONFIG}", "TZ=UTC", "LANG=C", "LC_ALL=C"} {
		if !slices.Contains(vars, want) {
			t.Errorf("missing %s in %q", want, vars)
		}
	}
	if !slices.ContainsFunc(vars, func(l string) bool { return strings.HasPrefix(l, "PATH=") }) {
		t.Errorf("no PATH in %q", vars)
	}
	if !slices.Contains(vars, "EXTRA={ROOT}/x") && !slices.Contains(vars, `EXTRA={ROOT}\x`) {
		t.Errorf("EXTRA: %q", vars)
	}
	if pwd != "{ROOT}" {
		t.Errorf("pwd %q", pwd)
	}
}

func TestBeforeIsCopiedAndKeepMarkersDropped(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "copy", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(c.Dir, "before/a.txt"), "a")
	write(t, filepath.Join(c.Dir, "before/empty/.fixture-keep"), "")
	obs := mustRun(t, c)
	wantStrings(t, "manifest", obs.Manifest, []string{"f a.txt", "d empty"})
	if string(obs.Files["a.txt"]) != "a" {
		t.Fatalf("a.txt: %q", obs.Files["a.txt"])
	}
}

func TestArgsExpandPathTokens(t *testing.T) {
	dir := t.TempDir()
	obs := runOK(t, caseAt(t, dir, "expand", script(step("write", "{ROOT}/out.txt", "{HOME}|{CONFIG}"))))
	if got := string(obs.Files["out.txt"]); got != "{HOME}|{CONFIG}" {
		t.Fatalf("out.txt: %q", got)
	}
}

func TestSlowBinaryTimesOut(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "slow", script(step("sleep", "5000")))
	_, err := fixtures.RunCaseWithTimeout(stubBin, c, 200*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("err: %v", err)
	}
}

func TestExitCodeAndStderrAreKept(t *testing.T) {
	dir := t.TempDir()
	obs := mustRun(t, caseAt(t, dir, "exit", script(step("eprint", "bad"), step("exit", "7"))))
	if obs.Exit != 7 {
		t.Fatalf("exit %d", obs.Exit)
	}
	if got := strings.ReplaceAll(obs.StderrText(), "\r\n", "\n"); got != "bad\n" {
		t.Fatalf("stderr %q", got)
	}
}

// ---- observation ----

func TestGitCaseRecordsTreeAndLog(t *testing.T) {
	dir := t.TempDir()
	toml := script(
		step("write", "a.txt", "x"),
		step("commit", "one"),
		step("mkdir", "empty"),
		step("write", "b/c.txt", "y"),
		step("commit", "two"),
	) + "git = true\n"
	obs := runOK(t, caseAt(t, dir, "git", toml))
	wantStrings(t, "manifest", obs.Manifest, []string{"f a.txt", "d b", "f b/c.txt", "d empty"})
	want := "one\n\nA\ta.txt\ntwo\n\nA\tb/c.txt\n"
	if obs.GitLog == nil || *obs.GitLog != want {
		t.Fatalf("log %v, want %q", obs.GitLog, want)
	}
	if len(obs.Commits) != 3 {
		t.Fatalf("base plus two, got %d", len(obs.Commits))
	}
}

func TestNonGitCaseHasNoLog(t *testing.T) {
	dir := t.TempDir()
	obs := mustRun(t, caseAt(t, dir, "nogit", script(step("print", "x"))))
	if obs.GitLog != nil || len(obs.Commits) != 0 {
		t.Fatalf("log %v, commits %v", obs.GitLog, obs.Commits)
	}
}

// ---- normalisation through a run ----

func TestRunOutputNormalisesToTokens(t *testing.T) {
	dir := t.TempDir()
	toml := script(
		step("now"),
		step("today"),
		step("pwd"),
		step("write", "note.txt", "{ROOT}"),
		step("commit", "x"),
	) + "git = true\n"
	obs := runOK(t, caseAt(t, dir, "norm", toml))
	if got := strings.ReplaceAll(obs.StdoutText(), "\r\n", "\n"); got != "{TIMESTAMP}\n{TODAY}\n{ROOT}\n{COMMIT}\n" {
		t.Fatalf("stdout %q", got)
	}
	if got := string(obs.Files["note.txt"]); got != "{ROOT}" {
		t.Fatalf("note.txt %q", got)
	}
}

// ---- compare and write ----

type part struct{ name, detail string }

func parts(t *testing.T, c fixtures.Case) []part {
	t.Helper()
	obs := mustRun(t, c)
	out := []part{}
	for _, d := range fixtures.Compare(c, obs) {
		out = append(out, part{d.Part, d.Detail})
	}
	return out
}

// capturedThen captures c, then swaps its args for args (a stub script) and reloads it.
func capturedThen(t *testing.T, c fixtures.Case, args string) fixtures.Case {
	t.Helper()
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(c.Dir, "case.toml")
	toml := read(t, file)
	first, _, _ := strings.Cut(toml, "\n")
	toml = strings.Replace(toml, first, strings.TrimRight(args, " \t\r\n"), 1)
	write(t, file, toml)
	out, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCaptureThenCheckPasses(t *testing.T) {
	dir := t.TempDir()
	toml := script(
		step("print", "hello"),
		step("now"),
		step("write", "a/b.json", "{\"k\": 1}"),
		step("mkdir", "empty"),
		step("write", "x.txt", "x"),
		step("commit", "c"),
	) + "git = true\n"
	c := caseAt(t, dir, "cap", toml)
	p := parts(t, c)
	if len(p) != 1 || p[0] != (part{"expect", "case.toml has no [expect] table; run capture"}) {
		t.Fatalf("parts %v", p)
	}
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a/b.json", "x.txt"} {
		if info, err := os.Stat(filepath.Join(c.ExpectDir(), f)); err != nil || !info.Mode().IsRegular() {
			t.Errorf("%s: %v", f, err)
		}
	}
	c, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	want := c.Spec.Expect
	if want.Exit != 0 {
		t.Errorf("exit %d", want.Exit)
	}
	if want.Stdout != "hello\n{TIMESTAMP}\n{COMMIT}\n" {
		t.Errorf("stdout %q", want.Stdout)
	}
	if want.Stderr != "" {
		t.Errorf("stderr %q", want.Stderr)
	}
	wantStrings(t, "changes", want.Changes, []string{"+ d a", "+ f a/b.json", "+ d empty", "+ f x.txt"})
	if want.GitLog != "c\n\nA\ta/b.json\nA\tx.txt\n" {
		t.Errorf("git_log %q", want.GitLog)
	}
	if p := parts(t, c); len(p) != 0 {
		t.Fatalf("parts %v", p)
	}
}

func TestCaptureReplacesStaleFiles(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "stale", script(step("print", "x")))
	write(t, filepath.Join(c.ExpectDir(), "old.txt"), "old")
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.ExpectDir()); !os.IsNotExist(err) {
		t.Fatalf("a run that writes no file has no expect/: %v", err)
	}
}

func TestStdoutDifferenceNamesTheLine(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "out", script(step("print", "same"), step("print", "abc")))
	c = capturedThen(t, c, script(step("print", "same"), step("print", "abd")))
	p := parts(t, c)
	if len(p) != 1 || p[0].name != "stdout" {
		t.Fatalf("parts %v", p)
	}
	if !strings.Contains(p[0].detail, "-abc") || !strings.Contains(p[0].detail, "+abd") {
		t.Fatalf("detail %s", p[0].detail)
	}
}

// Output that isn't valid UTF-8 is stored as stdout_bytes and checks.
func TestNonUTF8OutputRoundTrips(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "bytes", script(
		step("printx", `Caf\xe9 \\ \xff`),
		step("today"),
		step("pwd"),
		step("writex", "f.bin", `\xfe ok`),
	))
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	c, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	want := c.Spec.Expect
	if want.Stdout != "" {
		t.Errorf("valid UTF-8 only goes in stdout, got %q", want.Stdout)
	}
	if want.StdoutBytes != `Caf\xe9 \\ \xff`+"\n{TODAY}\n{ROOT}\n" {
		t.Errorf("stdout_bytes %q", want.StdoutBytes)
	}
	if got := read(t, filepath.Join(c.ExpectDir(), "f.bin")); got != "\xfe ok" {
		t.Errorf("f.bin %q", got)
	}
	if p := parts(t, c); len(p) != 0 {
		t.Errorf("parts %v", p)
	}
	if toml := read(t, filepath.Join(c.Dir, "case.toml")); !strings.Contains(toml, "stdout_bytes = ") {
		t.Errorf("toml %s", toml)
	}
}

// One changed byte that isn't valid UTF-8 is a named difference, in stdout and in a file.
func TestNonUTF8DifferenceNamesTheByte(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "byte", script(step("printx", `a\xe9`), step("writex", "f.bin", `\xe9`)))
	c = capturedThen(t, c, script(step("printx", `a\xe8`), step("writex", "f.bin", `\xe8`)))
	p := parts(t, c)
	if len(p) != 2 {
		t.Fatalf("parts %v", p)
	}
	if p[0].name != "stdout" || !strings.Contains(p[0].detail, `-a\xe9`) || !strings.Contains(p[0].detail, `+a\xe8`) {
		t.Errorf("stdout part %v", p[0])
	}
	if p[1].name != "expect/f.bin" || !strings.Contains(p[1].detail, `\xe9`) || !strings.Contains(p[1].detail, `\xe8`) {
		t.Errorf("file part %v", p[1])
	}
}

// A case may store stdout one way, not both, and only known escapes.
func TestStoredBytesMustBeOneFormAndDecode(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, expect string }{
		{"both", "stdout = \"x\"\nstdout_bytes = \"y\"\n"},
		{"bad-escape", "stdout_bytes = \"\\\\q\"\n"},
		{"both-err", "stderr = \"x\"\nstderr_bytes = \"\\\\xff\"\n"},
	} {
		d := filepath.Join(dir, c.name)
		write(t, filepath.Join(d, "case.toml"), "args = [\"x\"]\n\n[expect]\nexit = 0\n"+c.expect)
		_, err := fixtures.LoadCase(d)
		if err == nil || !strings.Contains(err.Error(), "_bytes") {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func TestExitDifference(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "exit", script(step("exit", "0")))
	c = capturedThen(t, c, script(step("exit", "1")))
	p := parts(t, c)
	if len(p) != 1 || p[0] != (part{"exit", "expected 0, got 1"}) {
		t.Fatalf("parts %v", p)
	}
}

func TestUnorderedStdoutIgnoresOrder(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "unordered", script(step("print", "a"), step("print", "b"))+"unordered_stdout = true\n")
	c = capturedThen(t, c, script(step("print", "b"), step("print", "a")))
	if p := parts(t, c); len(p) != 0 {
		t.Fatalf("parts %v", p)
	}
	c = capturedThen(t, c, script(step("print", "b"), step("print", "c")))
	if p := parts(t, c); len(p) == 0 || p[0].name != "stdout" {
		t.Fatalf("parts %v", p)
	}
}

func TestJSONComparesByValue(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "json", script(step("write", "d.json", `{"a":1,"b":[2]}`)))
	c = capturedThen(t, c, script(step("write", "d.json", "{ \"b\": [ 2 ],\n  \"a\": 1 }\n")))
	if p := parts(t, c); len(p) != 0 {
		t.Fatalf("parts %v", p)
	}
	c = capturedThen(t, c, script(step("write", "d.json", `{"a":2,"b":[2]}`)))
	p := parts(t, c)
	// capturedThen recaptured the previous script, so this compares against {a:1}.
	if len(p) != 1 || p[0].name != "expect/d.json" {
		t.Fatalf("parts %v", p)
	}
}

func TestTextFilesCompareWithLfLineEndings(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "crlf", script(step("write", "t.txt", "a\nb\n")))
	c = capturedThen(t, c, script(step("write", "t.txt", "a\r\nb\r\n")))
	if p := parts(t, c); len(p) != 0 {
		t.Fatalf("parts %v", p)
	}
}

func TestExtraAndMissingTreePathsAreNamed(t *testing.T) {
	dir := t.TempDir()
	c := caseAt(t, dir, "tree", script(step("write", "keep.txt", "k"), step("write", "gone.txt", "g")))
	c = capturedThen(t, c, script(step("write", "keep.txt", "k"), step("write", "new.txt", "n")))
	p := parts(t, c)
	if len(p) != 1 || p[0].name != "changes" {
		t.Fatalf("parts %v", p)
	}
	if !strings.Contains(p[0].detail, "\n-+ f gone.txt\n") {
		t.Errorf("detail %s", p[0].detail)
	}
	if !strings.Contains(p[0].detail, "\n++ f new.txt\n") {
		t.Errorf("detail %s", p[0].detail)
	}
}

func TestGitLogRecordsBothCommits(t *testing.T) {
	dir := t.TempDir()
	toml := script(
		step("write", "a.txt", "1"),
		step("commit", "first"),
		step("write", "a.txt", "2"),
		step("write", "b.txt", "b"),
		step("commit", "second"),
	) + "git = true\n"
	c := caseAt(t, dir, "log", toml)
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	c, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Spec.Expect.GitLog; got != "first\n\nA\ta.txt\nsecond\n\nM\ta.txt\nA\tb.txt\n" {
		t.Fatalf("git_log %q", got)
	}
	if p := parts(t, c); len(p) != 0 {
		t.Fatalf("parts %v", p)
	}
}

// ---- coverage ----

func TestACaseCoversEntriesItsArgsStartWith(t *testing.T) {
	dir := t.TempDir()
	usage := "  daiku tickets check     x\n  daiku tickets new <t>\n  daiku gate <p>\n"
	cases := []fixtures.Case{
		caseAt(t, dir, "a", "args = [\"tickets\", \"check\", \"--json\"]\n"),
		caseAt(t, dir, "b", "args = [\"gate\", \"spec\", \"approved\"]\n"),
	}
	wantStrings(t, "uncovered", fixtures.Uncovered(usage, cases), []string{"tickets new"})
}

// ---- a case may not link outside itself ----

// outside is a folder outside the case holding a "secret" file.
func outside(t *testing.T, dir string) string {
	t.Helper()
	o := filepath.Join(dir, "outside")
	write(t, filepath.Join(o, "secret.txt"), "SECRET")
	return o
}

func loadErr(t *testing.T, dir, name string) string {
	t.Helper()
	_, err := fixtures.LoadCases(dir, []string{name})
	if err == nil {
		t.Fatalf("%s: want an error", name)
	}
	return err.Error()
}

func runErr(t *testing.T, c fixtures.Case) string {
	t.Helper()
	_, err := fixtures.RunCase(stubBin, c)
	if err == nil {
		t.Fatalf("%s: want an error", c.Name)
	}
	return err.Error()
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkedBeforeExpectCaseTomlOrCaseFolderIsRefused(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	cases := filepath.Join(dir, "cases")
	o := outside(t, dir)

	write(t, filepath.Join(cases, "b/case.toml"), "args = []\n")
	symlink(t, o, filepath.Join(cases, "b/before"))
	if !strings.Contains(loadErr(t, cases, "b"), "is a symlink") {
		t.Error("before")
	}

	write(t, filepath.Join(cases, "e/case.toml"), "args = []\n")
	symlink(t, o, filepath.Join(cases, "e/expect"))
	if !strings.Contains(loadErr(t, cases, "e"), "is a symlink") {
		t.Error("expect")
	}

	if err := os.MkdirAll(filepath.Join(cases, "t"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(o, "secret.txt"), filepath.Join(cases, "t/case.toml"))
	if err := loadErr(t, cases, "t"); !strings.Contains(err, "is a symlink") || strings.Contains(err, "SECRET") {
		t.Errorf("case.toml: %s", err)
	}

	write(t, filepath.Join(o, "case.toml"), "args = []\n")
	symlink(t, o, filepath.Join(cases, "d"))
	if !strings.Contains(loadErr(t, cases, "d"), "is a symlink") {
		t.Error("folder")
	}
	// Listing every case refuses it too, rather than skipping it quietly.
	if _, err := fixtures.LoadCases(cases, nil); err == nil {
		t.Error("listing should fail")
	}
}

func TestLinksInsideBeforeMustStayInside(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	o := outside(t, dir)
	c := caseAt(t, dir, "abs", "args = [\"print\", \"x\"]\n")
	if err := os.MkdirAll(filepath.Join(c.Dir, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(o, "secret.txt"), filepath.Join(c.Dir, "before/link"))
	if err := runErr(t, c); !strings.Contains(err, "leaves before/") {
		t.Errorf("abs: %s", err)
	}

	c = caseAt(t, dir, "up", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(c.Dir, "before/sub/a.txt"), "a")
	symlink(t, "../../outside/secret.txt", filepath.Join(c.Dir, "before/sub/link"))
	if err := runErr(t, c); !strings.Contains(err, "leaves before/") {
		t.Errorf("up: %s", err)
	}

	c = caseAt(t, dir, "ok", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(c.Dir, "before/sub/a.txt"), "a")
	symlink(t, "../top.txt", filepath.Join(c.Dir, "before/sub/link"))
	write(t, filepath.Join(c.Dir, "before/top.txt"), "t")
	obs := mustRun(t, c)
	wantStrings(t, "manifest", obs.Manifest, []string{"d sub", "f sub/a.txt", "l sub/link -> ../top.txt", "f top.txt"})
}

func TestChainedLinksThatClimbOutAreRefused(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	c := caseAt(t, dir, "chain", "args = [\"print\", \"x\"]\n")
	before := filepath.Join(c.Dir, "before")
	if err := os.MkdirAll(before, 0o777); err != nil {
		t.Fatal(err)
	}
	// Each target passes the text check; together they climb above the workspace.
	symlink(t, ".", filepath.Join(before, "d"))
	symlink(t, "d/..", filepath.Join(before, "e"))
	symlink(t, "e/..", filepath.Join(before, "f"))
	if err := runErr(t, c); !strings.Contains(err, "resolves outside before/") {
		t.Errorf("err %s", err)
	}
	if _, err := os.Stat(c.ExpectDir()); !os.IsNotExist(err) {
		t.Errorf("expect/ exists: %v", err)
	}
}

func TestDanglingAndLoopingLinksAreRefused(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	c := caseAt(t, dir, "dangling", "args = [\"print\", \"x\"]\n")
	if err := os.MkdirAll(filepath.Join(c.Dir, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "missing.txt", filepath.Join(c.Dir, "before/link"))
	if err := runErr(t, c); !strings.Contains(err, "can't be resolved") {
		t.Errorf("dangling: %s", err)
	}

	c = caseAt(t, dir, "loop", "args = [\"print\", \"x\"]\n")
	if err := os.MkdirAll(filepath.Join(c.Dir, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "b", filepath.Join(c.Dir, "before/a"))
	symlink(t, "a", filepath.Join(c.Dir, "before/b"))
	if err := runErr(t, c); !strings.Contains(err, "can't be resolved") {
		t.Errorf("loop: %s", err)
	}
}

func TestLinksToTheWorkspaceItselfAreAllowed(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	c := caseAt(t, dir, "dot", "args = [\"print\", \"x\"]\n")
	write(t, filepath.Join(c.Dir, "before/sub/a.txt"), "a")
	symlink(t, ".", filepath.Join(c.Dir, "before/here"))
	symlink(t, "..", filepath.Join(c.Dir, "before/sub/up"))
	obs := mustRun(t, c)
	wantStrings(t, "manifest", obs.Manifest, []string{"l here -> .", "d sub", "f sub/a.txt", "l sub/up -> .."})
}

func TestSymlinksInsideExpectAreRefusedWithoutReadingThem(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	o := outside(t, dir)
	c := caseAt(t, dir, "x", script(step("write", "a.txt", "a")))
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	c, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(c.ExpectDir(), "a.txt")); err != nil {
		t.Fatal(err)
	}
	symlink(t, filepath.Join(o, "secret.txt"), filepath.Join(c.ExpectDir(), "a.txt"))

	diffs := fixtures.Compare(c, mustRun(t, c))
	if len(diffs) != 1 || diffs[0].Part != "expect/a.txt" {
		t.Fatalf("diffs %v", diffs)
	}
	for _, d := range diffs {
		if !strings.Contains(d.Detail, "is a symlink") || strings.Contains(d.Detail, "SECRET") {
			t.Errorf("detail %v", d)
		}
	}
}

func TestCaptureOverASymlinkedExpectIsRefusedAndLeavesTheTarget(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	o := outside(t, dir)
	write(t, filepath.Join(dir, "cases/c/case.toml"), "args = [\"print\", \"x\"]\n")
	symlink(t, o, filepath.Join(dir, "cases/c/expect"))
	if !strings.Contains(loadErr(t, filepath.Join(dir, "cases"), "c"), "is a symlink") {
		t.Error("want a symlink refusal")
	}
	if got := read(t, filepath.Join(o, "secret.txt")); got != "SECRET" {
		t.Errorf("secret %q", got)
	}
}

// ---- the [expect] table in case.toml ----

func TestCaptureKeepsTheInputsAsWritten(t *testing.T) {
	dir := t.TempDir()
	inputs := "# A comment the owner wrote.\nargs = [\"print\", \"x\"]   # trailing\n\nunordered_stdout = false\n"
	c := caseAt(t, dir, "keep", inputs)
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(c.Dir, "case.toml")
	text := read(t, file)
	want := strings.TrimRight(inputs, " \t\r\n") + "\n\n[expect]\nexit = 0\nstdout = \"x\\n\"\n"
	if text != want {
		t.Fatalf("case.toml %q, want %q", text, want)
	}
	// Capturing again replaces the table, not the inputs.
	c, err := fixtures.LoadCase(c.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := fixtures.WriteExpect(c, mustRun(t, c)); err != nil {
		t.Fatal(err)
	}
	if got := read(t, file); got != text {
		t.Fatalf("second capture %q", got)
	}
}

func TestAwkwardOutputRoundTrips(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ name, text string }{
		{"quote-end", "it's\nend'"},
		{"triple", "a\n'''\nb\n"},
		{"control", "bell\u0007\nx\n"},
		{"crlf", "a\r\nb\r\n"},
		{"lead", "\n\nlead\n"},
		{"backslash", "C:\\x\n\"q\"\n"},
		{"unicode", "\u2717 \u2014 caf\u00e9\n"},
	} {
		cs := caseAt(t, dir, c.name, script(step("eprint", c.text)))
		if err := fixtures.WriteExpect(cs, mustRun(t, cs)); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		cs, err := fixtures.LoadCase(cs.Dir)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := cs.Spec.Expect.Stderr; got != c.text+"\n" {
			t.Errorf("%s: stderr %q", c.name, got)
		}
		if p := parts(t, cs); len(p) != 0 {
			t.Errorf("%s: parts %v", c.name, p)
		}
	}
}

func TestAnInputAfterExpectStopsCapture(t *testing.T) {
	// [env] after [expect] is a valid input, but capture would drop it, so the
	// read-back check refuses and leaves case.toml alone.
	dir := t.TempDir()
	text := "args = [\"print\", \"x\"]\n[expect]\nexit = 0\n[env]\nDAIKU_K = \"v\"\n"
	c := caseAt(t, dir, "late", text)
	if c.Spec.Env["DAIKU_K"] != "v" {
		t.Fatalf("env %v", c.Spec.Env)
	}
	err := fixtures.WriteExpect(c, mustRun(t, c))
	if err == nil || !strings.Contains(err.Error(), "reads back differently") {
		t.Fatalf("err %v", err)
	}
	if got := read(t, filepath.Join(c.Dir, "case.toml")); got != text {
		t.Fatalf("case.toml %q", got)
	}
}
