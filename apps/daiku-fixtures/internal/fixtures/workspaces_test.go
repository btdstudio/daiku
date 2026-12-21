package fixtures_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/apps/daiku-fixtures/internal/fixtures"
)

// A fixtures folder with cases/ and workspaces/.
type fx struct {
	t    *testing.T
	root string
}

func newFx(t *testing.T) *fx {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"cases", "workspaces"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	return &fx{t, root}
}

func (f *fx) cases() string { return filepath.Join(f.root, "cases") }
func (f *fx) ws() string    { return filepath.Join(f.root, "workspaces") }

func (f *fx) newCase(name, toml string) string {
	f.t.Helper()
	d := filepath.Join(f.cases(), name)
	write(f.t, filepath.Join(d, "case.toml"), toml)
	return d
}

func (f *fx) load(name string) fixtures.Case {
	f.t.Helper()
	c, err := fixtures.LoadCase(filepath.Join(f.cases(), name))
	if err != nil {
		f.t.Fatal(err)
	}
	return c
}

func (f *fx) loadErr(name string) string {
	f.t.Helper()
	_, err := fixtures.LoadCase(filepath.Join(f.cases(), name))
	if err == nil {
		f.t.Fatalf("%s: want an error", name)
	}
	return err.Error()
}

func (f *fx) recipe(name, toml string) {
	f.t.Helper()
	write(f.t, filepath.Join(f.ws(), name, "recipe.toml"), toml)
}

func (f *fx) build(names ...string) ([]string, error) {
	return fixtures.BuildWorkspaces(stubBin, f.ws(), names)
}

// ---- case options ----

func TestLoadsWorkspaceAndTools(t *testing.T) {
	f := newFx(t)
	write(t, filepath.Join(f.ws(), "base/tree/a.txt"), "a")
	f.newCase("with", "args = []\nworkspace = \"base\"\ntools = [\"git\"]\n")
	f.newCase("without", "args = []\n")
	all, err := fixtures.LoadCases(f.cases(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if w := all[0].Spec.Workspace; w == nil || *w != "base" {
		t.Errorf("workspace %v", w)
	}
	wantStrings(t, "tools", all[0].Spec.Tools, []string{"git"})
	if !strings.HasSuffix(all[0].WorkspaceDir, "base") {
		t.Errorf("workspace dir %q", all[0].WorkspaceDir)
	}
	if all[1].Spec.Workspace != nil || len(all[1].Spec.Tools) != 0 || all[1].WorkspaceDir != "" {
		t.Errorf("without: %+v", all[1])
	}
}

func TestRejectsMissingWorkspaceAndBadNames(t *testing.T) {
	f := newFx(t)
	if err := os.MkdirAll(filepath.Join(f.ws(), "no-tree"), 0o777); err != nil {
		t.Fatal(err)
	}
	f.newCase("missing", "args = []\nworkspace = \"nope\"\n")
	f.newCase("no-tree", "args = []\nworkspace = \"no-tree\"\n")
	for _, name := range []string{"missing", "no-tree"} {
		if err := f.loadErr(name); !strings.Contains(err, name) || !strings.Contains(err, "tree") {
			t.Errorf("%s: %s", name, err)
		}
	}
	f.newCase("dotdot", "args = []\nworkspace = \"..\"\n")
	f.newCase("slash", "args = []\nworkspace = \"a/b\"\n")
	f.newCase("tool", "args = []\ntools = [\"../bin/sh\"]\n")
	for _, name := range []string{"dotdot", "slash", "tool"} {
		if err := f.loadErr(name); !strings.Contains(err, "plain name") {
			t.Errorf("%s: %s", name, err)
		}
	}
	f.newCase("cfg-file", "args = []\n")
	write(t, filepath.Join(f.cases(), "cfg-file/config"), "not a folder")
	if !strings.Contains(f.loadErr("cfg-file"), "not a folder") {
		t.Error("cfg-file")
	}
}

func TestRejectsSymlinkedConfigAndWorkspaceTree(t *testing.T) {
	skipOnWindows(t)
	f := newFx(t)
	out := t.TempDir()
	d := f.newCase("cfg-link", "args = []\n")
	symlink(t, out, filepath.Join(d, "config"))
	if !strings.Contains(f.loadErr("cfg-link"), "symlink") {
		t.Error("cfg-link")
	}

	if err := os.MkdirAll(filepath.Join(f.ws(), "linked"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, out, filepath.Join(f.ws(), "linked/tree"))
	f.newCase("ws-link", "args = []\nworkspace = \"linked\"\n")
	if !strings.Contains(f.loadErr("ws-link"), "symlink") {
		t.Error("ws-link")
	}
}

// ---- layering, config/ and token expansion ----

func TestCaseFilesOverlayTheWorkspace(t *testing.T) {
	f := newFx(t)
	write(t, filepath.Join(f.ws(), "base/tree/keep.txt"), "from workspace")
	write(t, filepath.Join(f.ws(), "base/tree/swap.txt"), "from workspace")
	write(t, filepath.Join(f.ws(), "base/tree/empty/.fixture-keep"), "")
	d := f.newCase("overlay", "args = [\"print\", \"x\"]\nworkspace = \"base\"\n")
	write(t, filepath.Join(d, "before/swap.txt"), "from case")
	write(t, filepath.Join(d, "before/new/added.txt"), "added")
	obs := runOK(t, f.load("overlay"))
	wantStrings(t, "manifest", obs.Manifest,
		[]string{"d empty", "f keep.txt", "d new", "f new/added.txt", "f swap.txt"})
	if string(obs.Files["keep.txt"]) != "from workspace" {
		t.Errorf("keep.txt %q", obs.Files["keep.txt"])
	}
	if string(obs.Files["swap.txt"]) != "from case" {
		t.Errorf("swap.txt %q", obs.Files["swap.txt"])
	}
}

func TestAFileMayNotReplaceAFolder(t *testing.T) {
	f := newFx(t)
	write(t, filepath.Join(f.ws(), "base/tree/thing/x.txt"), "x")
	d := f.newCase("clash", "args = []\nworkspace = \"base\"\n")
	write(t, filepath.Join(d, "before/thing"), "a file")
	err := runErr(t, f.load("clash"))
	if !strings.Contains(err, "thing") || !strings.Contains(err, "replace") {
		t.Errorf("err %s", err)
	}
}

func TestConfigReachesTheGlobalConfigFolder(t *testing.T) {
	f := newFx(t)
	write(t, filepath.Join(f.ws(), "base/tree/.keep-me"), "workspace file in the root")
	write(t, filepath.Join(f.ws(), "base/config/daiku/from-ws.txt"), "ws\n")
	d := f.newCase("cfg", script(
		step("cat", "{CONFIG}/daiku/settings.json"),
		step("cat", "{CONFIG}/daiku/from-ws.txt"),
	)+"workspace = \"base\"\n")
	write(t, filepath.Join(d, "config/daiku/settings.json"), "{\"gates\": \"auto\"}\n")
	obs := runOK(t, f.load("cfg"))
	if got := obs.StdoutText(); got != "{\"gates\": \"auto\"}\nws\n" {
		t.Errorf("stdout %q", got)
	}
	// The config folder isn't part of the workspace tree.
	wantStrings(t, "manifest", obs.Manifest, []string{"f .keep-me"})
}

func TestTokensInStartingFilesExpandAndNormaliseBack(t *testing.T) {
	f := newFx(t)
	d := f.newCase("tok", script(step("cat", "paths.txt"), step("pwd")))
	write(t, filepath.Join(d, "before/paths.txt"), "{ROOT}|{HOME}|{CONFIG}\n")
	bin := []byte{0xff, 0xfe, '{', 'R', 'O', 'O', 'T', '}'}
	if err := os.WriteFile(filepath.Join(d, "before/blob.bin"), bin, 0o666); err != nil {
		t.Fatal(err)
	}
	obs := runOK(t, f.load("tok"))
	if got := obs.StdoutText(); got != "{ROOT}|{HOME}|{CONFIG}\n{ROOT}\n" {
		t.Errorf("stdout %q", got)
	}
	if got := string(obs.Files["paths.txt"]); got != "{ROOT}|{HOME}|{CONFIG}\n" {
		t.Errorf("paths.txt %q", got)
	}
	if string(obs.Files["blob.bin"]) != string(bin) {
		t.Errorf("binary files are copied as is: %q", obs.Files["blob.bin"])
	}
}

func TestSymlinksMayNotEscapeConfigOrTheWorkspace(t *testing.T) {
	skipOnWindows(t)
	f := newFx(t)
	d := f.newCase("cfg-escape", "args = []\n")
	if err := os.MkdirAll(filepath.Join(d, "config"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "../../x", filepath.Join(d, "config/out"))
	if err := runErr(t, f.load("cfg-escape")); !strings.Contains(err, "leaves config/") {
		t.Errorf("cfg-escape: %s", err)
	}

	if err := os.MkdirAll(filepath.Join(f.ws(), "w/tree"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "/etc/hosts", filepath.Join(f.ws(), "w/tree/hosts"))
	f.newCase("ws-escape", "args = []\nworkspace = \"w\"\n")
	if err := runErr(t, f.load("ws-escape")); !strings.Contains(err, "leaves workspaces/w/tree/") {
		t.Errorf("ws-escape: %s", err)
	}

	// A link in before/ may replace a workspace file, but not a folder.
	write(t, filepath.Join(f.ws(), "r/tree/STATE.json"), "{}")
	write(t, filepath.Join(f.ws(), "r/tree/real/STATE.json"), "{\"real\": true}")
	if err := os.MkdirAll(filepath.Join(f.ws(), "r/tree/dir"), 0o777); err != nil {
		t.Fatal(err)
	}
	d = f.newCase("link-over-file", "args = [\"cat\", \"STATE.json\"]\nworkspace = \"r\"\n")
	if err := os.MkdirAll(filepath.Join(d, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "real/STATE.json", filepath.Join(d, "before/STATE.json"))
	obs := runOK(t, f.load("link-over-file"))
	if got := obs.StdoutText(); got != "{\"real\": true}" {
		t.Errorf("stdout %q", got)
	}
	if !slices.Contains(obs.Manifest, "l STATE.json -> real/STATE.json") {
		t.Errorf("manifest %q", obs.Manifest)
	}
	d = f.newCase("link-over-dir", "args = []\nworkspace = \"r\"\n")
	if err := os.MkdirAll(filepath.Join(d, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "real", filepath.Join(d, "before/dir"))
	if err := runErr(t, f.load("link-over-dir")); !strings.Contains(err, "replace a folder") {
		t.Errorf("link-over-dir: %s", err)
	}

	// A link from before/ to a file the workspace provides stays inside.
	write(t, filepath.Join(f.ws(), "v/tree/target.txt"), "t")
	d = f.newCase("ws-link-ok", "args = [\"cat\", \"link.txt\"]\nworkspace = \"v\"\n")
	if err := os.MkdirAll(filepath.Join(d, "before"), 0o777); err != nil {
		t.Fatal(err)
	}
	symlink(t, "target.txt", filepath.Join(d, "before/link.txt"))
	if got := runOK(t, f.load("ws-link-ok")).StdoutText(); got != "t" {
		t.Errorf("ws-link-ok: %q", got)
	}
}

// ---- tools ----

func TestToolsLimitPathToOneFolder(t *testing.T) {
	skipOnWindows(t)
	f := newFx(t)
	f.newCase("tools", script(step("env"), step("write", "f.txt", "x"), step("commit", "second"))+
		"git = true\ntools = [\"git\"]\n")
	obs := runOK(t, f.load("tools"))
	stdout := obs.StdoutText()
	path := ""
	for _, l := range lines(stdout) {
		if p, ok := strings.CutPrefix(l, "PATH="); ok {
			path = p
			break
		}
	}
	if strings.Contains(path, ":") {
		t.Errorf("one folder: %s", path)
	}
	if !strings.HasPrefix(path, "{HOME}/") {
		t.Errorf("path %s", path)
	}
	if !strings.Contains(stdout, "{COMMIT}") {
		t.Errorf("stdout %s", stdout)
	}
	wantStrings(t, "manifest (bin/ is outside the workspace)", obs.Manifest, []string{"f f.txt"})
	if obs.GitLog == nil || *obs.GitLog != "second\n\nA\tf.txt\n" {
		t.Errorf("git log %v", obs.GitLog)
	}
}

func TestAnEmptyToolsListEmptiesPath(t *testing.T) {
	skipOnWindows(t)
	f := newFx(t)
	f.newCase("none", script(step("env"))+"tools = []\n")
	if out := runOK(t, f.load("none")).StdoutText(); !strings.Contains(out, "PATH={HOME}/.fixture-bin\n") {
		t.Errorf("stdout %s", out)
	}
}

func TestAMissingToolFailsTheRun(t *testing.T) {
	skipOnWindows(t)
	f := newFx(t)
	f.newCase("gone", "args = []\ntools = [\"no-such-tool-xyz\"]\n")
	if err := runErr(t, f.load("gone")); !strings.Contains(err, "no-such-tool-xyz") {
		t.Errorf("err %s", err)
	}
}

func TestToolsAreRefusedOnWindows(t *testing.T) {
	if !isWindows() {
		t.Skip("Windows only")
	}
	f := newFx(t)
	f.newCase("win", "args = []\ntools = [\"git\"]\n")
	if err := runErr(t, f.load("win")); !strings.Contains(err, "isn't supported on Windows") {
		t.Errorf("err %s", err)
	}
}

// ---- recipes ----

func twoLevel(f *fx) {
	f.recipe("parent", `steps = [["write", "a.txt", "parent at {ROOT}"], ["mkdir", "empty"]]
[[files]]
path = "config/daiku/settings.json"
text = '{"gates": "prompt"}'
`)
	f.recipe("child", `from = "parent"
steps = [["stamp", "stamp.txt"], ["write", "b.txt", "child"]]
`)
}

func TestRecipesBuildParentsFirstWithFixedValues(t *testing.T) {
	f := newFx(t)
	twoLevel(f)
	built, err := f.build()
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "built", built, []string{"parent", "child"})

	child := snapshotDir(t, filepath.Join(f.ws(), "child/tree"))
	wantStrings(t, "names", sortedKeys(child), []string{"a.txt", "b.txt", "empty/.fixture-keep", "stamp.txt"})
	if child["a.txt"] != "parent at {ROOT}" {
		t.Errorf("a.txt %q", child["a.txt"])
	}
	if child["stamp.txt"] != "date 2026-01-15\nat 2026-01-15T00:00:00.000Z\n" {
		t.Errorf("stamp.txt %q", child["stamp.txt"])
	}
	cfg := snapshotDir(t, filepath.Join(f.ws(), "child/config"))
	if cfg["daiku/settings.json"] != `{"gates": "prompt"}` {
		t.Errorf("settings.json %q", cfg["daiku/settings.json"])
	}

	// A case built on it sees the expanded paths and the config.
	f.newCase("use", script(step("cat", "a.txt"), step("cat", "{CONFIG}/daiku/settings.json"))+"workspace = \"child\"\n")
	obs := runOK(t, f.load("use"))
	if got := obs.StdoutText(); got != "parent at {ROOT}{\"gates\": \"prompt\"}" {
		t.Errorf("stdout %q", got)
	}
}

func TestRebuildingGivesIdenticalBytes(t *testing.T) {
	f := newFx(t)
	twoLevel(f)
	if _, err := f.build(); err != nil {
		t.Fatal(err)
	}
	first := snapshotDir(t, f.ws())
	if _, err := f.build(); err != nil {
		t.Fatal(err)
	}
	second := snapshotDir(t, f.ws())
	if fmt.Sprint(first) != fmt.Sprint(second) {
		t.Fatalf("rebuild differs:\n%v\n%v", first, second)
	}
}

func TestNamedBuildsAddOnlyMissingParents(t *testing.T) {
	f := newFx(t)
	twoLevel(f)
	built, err := f.build("child")
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "first", built, []string{"parent", "child"})
	built, err = f.build("child")
	if err != nil {
		t.Fatal(err)
	}
	wantStrings(t, "second", built, []string{"child"})
}

func TestAFailingStepNamesItself(t *testing.T) {
	f := newFx(t)
	f.recipe("bad", `steps = [["print", "ok"], ["eprint", "boom", ";", "exit", "3"]]`)
	_, err := f.build()
	if err == nil {
		t.Fatal("want an error")
	}
	for _, want := range []string{"step 2", "exited 3", "boom"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%s not in %v", want, err)
		}
	}
}

func TestRecipeLoopsAndUnknownParentsAreRefused(t *testing.T) {
	f := newFx(t)
	f.recipe("a", "from = \"b\"\n")
	f.recipe("b", "from = \"a\"\n")
	if _, err := f.build(); err == nil || !strings.Contains(err.Error(), "loop") {
		t.Errorf("loop: %v", err)
	}

	f = newFx(t)
	f.recipe("orphan", "from = \"ghost\"\n")
	if _, err := f.build(); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("ghost: %v", err)
	}

	f = newFx(t)
	f.recipe("esc", "[[files]]\npath = \"../x\"\ntext = \"\"\n")
	if _, err := f.build(); err == nil || !strings.Contains(err.Error(), "inside the workspace") {
		t.Errorf("esc: %v", err)
	}
}

func TestGitRecipesDropTheRepo(t *testing.T) {
	f := newFx(t)
	f.recipe("g", "git = true\nsteps = [[\"write\", \"f.txt\", \"x\", \";\", \"commit\", \"one\"]]\n")
	if _, err := f.build(); err != nil {
		t.Fatal(err)
	}
	tree := snapshotDir(t, filepath.Join(f.ws(), "g/tree"))
	wantStrings(t, "tree", sortedKeys(tree), []string{"f.txt"})
}

// ---- stage/: staged changes for git cases ----

func TestStageFilesAreStagedAfterTheBaseCommit(t *testing.T) {
	f := newFx(t)
	d := f.newCase("staged", "args = [\"staged\"]\ngit = true\n")
	write(t, filepath.Join(d, "before/kept.txt"), "base")
	write(t, filepath.Join(d, "stage/kept.txt"), "changed in {ROOT}")
	write(t, filepath.Join(d, "stage/new/added.txt"), "new")
	obs := runOK(t, f.load("staged"))
	if got := obs.StdoutText(); got != "kept.txt\nnew/added.txt\n" {
		t.Errorf("stdout %q", got)
	}
	if got := string(obs.Files["kept.txt"]); got != "changed in {ROOT}" {
		t.Errorf("kept.txt %q", got)
	}
	if obs.GitLog == nil || *obs.GitLog != "" {
		t.Errorf("stage/ makes no commit: %v", obs.GitLog)
	}
}

func TestStageNeedsAGitCase(t *testing.T) {
	f := newFx(t)
	d := f.newCase("no-git", "args = []\n")
	write(t, filepath.Join(d, "stage/a.txt"), "a")
	if !strings.Contains(f.loadErr("no-git"), "needs git = true") {
		t.Error("want needs git = true")
	}
}

// ---- case data may not make git run commands ----

func TestConfigMayNotHoldGitConfig(t *testing.T) {
	f := newFx(t)
	for _, c := range []struct{ name, folder string }{{"lower", "git"}, {"upper", "Git"}} {
		d := f.newCase(c.name, "args = []\ngit = true\n")
		write(t, filepath.Join(d, "config", c.folder, "config"), "[core]\n")
		if err := f.loadErr(c.name); !strings.Contains(err, "may not hold git's config") {
			t.Errorf("%s: %s", c.name, err)
		}
	}
	write(t, filepath.Join(f.ws(), "w/tree/a.txt"), "a")
	write(t, filepath.Join(f.ws(), "w/config/git/config"), "[core]\n")
	f.newCase("ws", "args = []\nworkspace = \"w\"\n")
	if !strings.Contains(f.loadErr("ws"), "may not hold git's config") {
		t.Error("ws")
	}
}

func TestRecipesMayNotWriteGitConfigOrARepo(t *testing.T) {
	for _, path := range []string{"config/git/config", "config/GIT/attributes", ".git", "sub/.GIT"} {
		f := newFx(t)
		f.recipe("r", fmt.Sprintf("[[files]]\npath = \"%s\"\ntext = \"x\"\n", path))
		_, err := f.build()
		if err == nil || !strings.Contains(err.Error(), "git's config or repo") {
			t.Errorf("%s: %v", path, err)
		}
	}
}

func TestStartingFilesMayNotBeNamedDotGit(t *testing.T) {
	f := newFx(t)
	for _, c := range []struct{ name, path string }{{"top", "before/.git"}, {"nested", "before/sub/.GIT"}} {
		d := f.newCase(c.name, "args = []\n")
		write(t, filepath.Join(d, c.path), "gitdir: /elsewhere\n")
		if err := runErr(t, f.load(c.name)); !strings.Contains(err, "named .git") {
			t.Errorf("%s: %s", c.name, err)
		}
	}
}

func TestEnvMayNotRedirectProcesses(t *testing.T) {
	f := newFx(t)
	for _, key := range []string{
		"PATH", "Path", "HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "GIT_CONFIG_COUNT",
		"git_dir", "LD_PRELOAD", "DYLD_INSERT_LIBRARIES", "TZ",
	} {
		f.newCase(key, fmt.Sprintf("args = []\nenv = { %s = \"x\" }\n", key))
		if err := f.loadErr(key); !strings.Contains(err, "can't be set by a case") {
			t.Errorf("%s: %s", key, err)
		}
	}
	f.newCase("ok", "args = []\nenv = { DAIKU_X = \"{ROOT}\" }\n")
	f.load("ok")
}

// The global and system git config are empty for every process in a run, so a global
// config file the binary (or anything) writes into {HOME} or {CONFIG} is ignored by
// the runner's own git too.
func TestGitIgnoresGlobalConfigFromHomeAndConfig(t *testing.T) {
	skipOnWindows(t)
	ran := filepath.Join(t.TempDir(), "ran")
	cfg := fmt.Sprintf("[filter \"x\"]\n\tclean = sh -c 'echo ran > %s'; cat\n", ran)
	f := newFx(t)
	// The stub writes the would-be global configs, then commits through git with a
	// .gitattributes that asks for the filter.
	f.newCase("global", script(
		step("write", "{HOME}/.gitconfig", cfg),
		step("write", "{CONFIG}/git/config", cfg),
		step("write", ".gitattributes", "* filter=x\n"),
		step("write", "f.txt", "hi\n"),
		step("commit", "add"),
	)+"git = true\n")
	obs := runOK(t, f.load("global"))
	if _, err := os.Stat(ran); err == nil {
		t.Error("a filter from global config ran")
	}
	if obs.GitLog == nil || !strings.Contains(*obs.GitLog, "f.txt") {
		t.Errorf("git log %v", obs.GitLog)
	}
}

// ---- expect/ records only what the run changed ----

func TestExpectRecordsOnlyChangesAndStaysStrict(t *testing.T) {
	f := newFx(t)
	write(t, filepath.Join(f.ws(), "w/tree/same.txt"), "same")
	write(t, filepath.Join(f.ws(), "w/tree/edit.txt"), "old")
	write(t, filepath.Join(f.ws(), "w/tree/kept/.fixture-keep"), "")
	toml := func(steps ...[]string) string { return script(steps...) + "workspace = \"w\"\n" }
	// Change edit.txt, rewrite same.txt with the same bytes, add new/n.txt. Removals
	// and changes of kind are covered by the unit tests in observe_test.go.
	f.newCase("c", toml(
		step("write", "edit.txt", "new"),
		step("write", "same.txt", "same"),
		step("write", "new/n.txt", "n"),
	))
	c := f.load("c")
	obs := runOK(t, c)
	wantStrings(t, "changes", obs.Changes, []string{"~ f edit.txt", "+ d new", "+ f new/n.txt"})
	if err := fixtures.WriteExpect(c, obs); err != nil {
		t.Fatal(err)
	}
	c = f.load("c")
	stored := snapshotDir(t, c.ExpectDir())
	wantStrings(t, "stored", sortedKeys(stored), []string{"edit.txt", "new/n.txt"})
	if d := fixtures.Compare(c, mustRun(t, c)); len(d) != 0 {
		t.Fatalf("diffs %v", d)
	}

	// Touching a file the expectation says is unchanged fails the case: keep the
	// captured [expect], change only the args.
	file := filepath.Join(c.Dir, "case.toml")
	text := read(t, file)
	args := script(
		step("write", "edit.txt", "new"),
		step("write", "same.txt", "different"),
		step("write", "new/n.txt", "n"),
	)
	first, _, _ := strings.Cut(text, "\n")
	write(t, file, strings.Replace(text, first, strings.TrimRight(args, " \t\r\n"), 1))
	c = f.load("c")
	diffs := fixtures.Compare(c, mustRun(t, c))
	if len(diffs) != 1 || diffs[0].Part != "changes" {
		t.Fatalf("diffs %v", diffs)
	}
	if !strings.Contains(diffs[0].Detail, "\n+~ f same.txt\n") {
		t.Errorf("detail %s", diffs[0].Detail)
	}
}

// ---- stored names for git files ----

func TestGitFilesAreStoredUnderAnotherName(t *testing.T) {
	f := newFx(t)
	// A raw .gitignore in fixture data is refused.
	d := f.newCase("raw", "args = []\n")
	write(t, filepath.Join(d, "before/.gitignore"), "x\n")
	if err := runErr(t, f.load("raw")); !strings.Contains(err, "as .gitignore.fixture") {
		t.Errorf("raw: %s", err)
	}

	// The stored name arrives under the real name, and a .gitignore the run writes is
	// stored under the other name in expect/.
	d = f.newCase("named", script(step("cat", ".gitignore"), step("write", "sub/.gitattributes", "a\n")))
	write(t, filepath.Join(d, "before/.gitignore.fixture"), "ignored\n")
	c := f.load("named")
	obs := mustRun(t, c)
	if got := obs.StdoutText(); got != "ignored\n" {
		t.Errorf("stdout %q", got)
	}
	if !slices.Contains(obs.Manifest, "f .gitignore") {
		t.Errorf("manifest %q", obs.Manifest)
	}
	wantStrings(t, "changes", obs.Changes, []string{"+ d sub", "+ f sub/.gitattributes"})
	if err := fixtures.WriteExpect(c, obs); err != nil {
		t.Fatal(err)
	}
	c = f.load("named")
	stored := snapshotDir(t, c.ExpectDir())
	wantStrings(t, "stored", sortedKeys(stored), []string{"sub/.gitattributes.fixture"})
	if diffs := fixtures.Compare(c, mustRun(t, c)); len(diffs) != 0 {
		t.Errorf("diffs %v", diffs)
	}

	// Workspaces store them the same way.
	f.recipe("g", "steps = [[\"write\", \".gitignore\", \"x\"]]\n")
	if _, err := f.build(); err != nil {
		t.Fatal(err)
	}
	tree := snapshotDir(t, filepath.Join(f.ws(), "g/tree"))
	wantStrings(t, "tree", sortedKeys(tree), []string{".gitignore.fixture"})
}
