package icm

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/agents"
	"github.com/btdstudio/daiku/internal/scaffold"
)

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func agentsText(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// AC1: init in an empty folder writes only the root: the root files, .daiku/,
// ideas/ and references/, and no plan/, build/ or estimates/.
func TestScaffoldIsRootOnly(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if _, err := Scaffold(dir, Options{NoGit: true}, "none"); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", "README.md", "STATE.json", "LOG.md", "REPOS.json", ".daiku", "ideas", "references"} {
		if !exists(filepath.Join(dir, rel)) {
			t.Errorf("init didn't write %s", rel)
		}
	}
	for _, rel := range []string{"plan", "build", "estimates", "specs", "00_intake"} {
		if exists(filepath.Join(dir, rel)) {
			t.Errorf("init wrote %s", rel)
		}
	}
	text := agentsText(t, dir)
	if !strings.Contains(text, "## How to start") || strings.Contains(text, "## Plan loop") {
		t.Errorf("root-only AGENTS.md:\n%s", text)
	}
	state, _ := os.ReadFile(filepath.Join(dir, "STATE.json"))
	if !strings.Contains(string(state), `"schema": 1`) {
		t.Errorf("STATE.json = %s", state)
	}
}

// AC3: EnsureRoom creates plan/ and adds its AGENTS.md sections; a second call
// creates nothing.
func TestEnsureRoomPlan(t *testing.T) {
	dir := scaffoldWorkspace(t)
	first, err := EnsureRoom(dir, PlanRoom)
	if err != nil || !first.Created {
		t.Fatalf("room = %+v, err = %v", first, err)
	}
	if !exists(filepath.Join(dir, "plan", "00_intake", "context.md")) || !exists(filepath.Join(dir, "plan", "specs")) {
		t.Error("plan room files missing")
	}
	if exists(filepath.Join(dir, "build")) {
		t.Error("the plan room created build/")
	}
	if text := agentsText(t, dir); !strings.Contains(text, "## Plan loop") || !strings.Contains(text, "## How to start") {
		t.Errorf("AGENTS.md lacks the plan sections:\n%s", text)
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Files["plan/00_intake/context.md"] == "" {
		t.Error("manifest doesn't list the plan room")
	}
	before := agentsText(t, dir)
	again, err := EnsureRoom(dir, PlanRoom)
	if err != nil || again.Created {
		t.Fatalf("second EnsureRoom = %+v, %v", again, err)
	}
	if agentsText(t, dir) != before {
		t.Error("second EnsureRoom changed AGENTS.md")
	}
}

// S-0070 R1: EnsureRoom creates estimates/ once and merges its AGENTS.md
// sections. init and update never do.
func TestEnsureRoomEstimates(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if _, err := Update(dir); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(dir, "estimates")) || strings.Contains(agentsText(t, dir), "## Estimates") {
		t.Fatal("init or update brought in the estimates room")
	}
	first, err := EnsureRoom(dir, EstimatesRoom)
	if err != nil || !first.Created {
		t.Fatalf("room = %+v, err = %v", first, err)
	}
	for _, rel := range []string{"context.md", "templates/first.md"} {
		if !exists(filepath.Join(dir, "estimates", filepath.FromSlash(rel))) {
			t.Errorf("estimates/%s missing", rel)
		}
	}
	if exists(filepath.Join(dir, "plan")) || exists(filepath.Join(dir, "build")) {
		t.Error("the estimates room created another room")
	}
	text := agentsText(t, dir)
	for _, h := range []string{"## Estimates\n", "## Estimates routing\n"} {
		if !strings.Contains(text, h) {
			t.Errorf("AGENTS.md lacks %q", h)
		}
	}
	m, err := ReadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if m.Files["estimates/templates/first.md"] == "" {
		t.Error("manifest doesn't list the estimates room")
	}
	if again, err := EnsureRoom(dir, EstimatesRoom); err != nil || again.Created {
		t.Fatalf("second EnsureRoom = %+v, %v", again, err)
	}
	if agentsText(t, dir) != text {
		t.Error("second EnsureRoom changed AGENTS.md")
	}
}

// S-0070 N2: update keeps an edited estimates room file.
func TestUpdateKeepsAnEditedEstimatesFile(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if _, err := EnsureRoom(dir, EstimatesRoom); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "estimates", "context.md")
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine\n" || !slices.Contains(rep.Skipped, "estimates/context.md") {
		t.Errorf("context.md = %q, report = %+v", got, rep)
	}
}

// AC4: update keeps a section the person added and refreshes daiku's sections
// for the rooms that exist.
func TestUpdateKeepsTheirSectionAndRefreshesRooms(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if _, err := EnsureRoom(dir, PlanRoom); err != nil {
		t.Fatal(err)
	}
	text := agentsText(t, dir)
	text = strings.Replace(text, "## Plan routing\n", "## Plan routing\n\nstale rows\n", 1)
	text += "\n## Team notes\n\nkeep me\n"
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := agentsText(t, dir)
	if !strings.Contains(got, "## Team notes\n\nkeep me\n") {
		t.Error("their section was lost")
	}
	if strings.Contains(got, "stale rows") {
		t.Error("Plan routing wasn't refreshed")
	}
	if !slices.Contains(rep.Merged, "AGENTS.md") {
		t.Errorf("report = %+v, want AGENTS.md merged", rep)
	}
	again, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(again.Unchanged, "AGENTS.md") || agentsText(t, dir) != got {
		t.Errorf("a second update changed AGENTS.md: %+v", again)
	}
}

// A file the merge can't handle is left alone and reported, not overwritten.
func TestUpdateReportsUnmergeableAgents(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("no headings here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NotMerged["AGENTS.md"] != "no ## headings" || !slices.Contains(rep.Skipped, "AGENTS.md") {
		t.Errorf("report = %+v", rep)
	}
	if agentsText(t, dir) != "no headings here\n" {
		t.Error("an unmergeable AGENTS.md was overwritten")
	}
}

// A deleted AGENTS.md comes back on update.
func TestUpdateRestoresMissingAgents(t *testing.T) {
	dir := scaffoldWorkspace(t)
	if err := os.Remove(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	rep, err := Update(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(rep.Updated, "AGENTS.md") || !exists(filepath.Join(dir, "AGENTS.md")) {
		t.Errorf("report = %+v", rep)
	}
}

// R10: init and update refuse a zumen or tomo workspace and write nothing.
func TestLegacyWorkspacesAreRefused(t *testing.T) {
	for _, tool := range []string{"zumen", "tomo"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "."+tool), 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := Scaffold(dir, Options{NoGit: true}, "none"); err == nil || !strings.Contains(err.Error(), "a "+tool+" workspace") {
			t.Errorf("%s: Scaffold err = %v", tool, err)
		}
		if _, err := Update(dir); err == nil || !strings.Contains(err.Error(), "a "+tool+" workspace") {
			t.Errorf("%s: Update err = %v", tool, err)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 1 {
			t.Errorf("%s: wrote %d entries", tool, len(entries)-1)
		}
	}
}

// AC10: a symlinked references/ or AGENTS.md is refused by update, and nothing
// is written where it points.
func TestUpdateRefusesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	t.Run("references", func(t *testing.T) {
		dir := scaffoldWorkspace(t)
		outside := t.TempDir()
		if err := os.RemoveAll(filepath.Join(dir, "references")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "references")); err != nil {
			t.Fatal(err)
		}
		if _, err := Update(dir); err == nil || !strings.Contains(err.Error(), "references is a symlink") {
			t.Fatalf("err = %v", err)
		}
		if entries, _ := os.ReadDir(outside); len(entries) != 0 {
			t.Fatalf("wrote %d entries outside", len(entries))
		}
	})
	t.Run("AGENTS.md", func(t *testing.T) {
		dir := scaffoldWorkspace(t)
		outside := filepath.Join(t.TempDir(), "AGENTS.md")
		if err := os.WriteFile(outside, []byte("theirs\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(dir, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "AGENTS.md")); err != nil {
			t.Fatal(err)
		}
		if _, err := Update(dir); err == nil || !strings.Contains(err.Error(), "AGENTS.md is a symlink") {
			t.Fatalf("err = %v", err)
		}
		if got, _ := os.ReadFile(outside); string(got) != "theirs\n" {
			t.Fatalf("the file outside was changed: %q", got)
		}
	})
}

// Code review finding 2: init over an existing AGENTS.md it can't merge leaves
// the file alone, reports it, and succeeds.
func TestScaffoldSkipsAnUnmergeableAgents(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("no headings here\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := Scaffold(dir, Options{NoGit: true}, "none")
	if err != nil {
		t.Fatalf("Scaffold = %v", err)
	}
	if rep.NotMerged["AGENTS.md"] != "no ## headings" || slices.Contains(rep.Written, "AGENTS.md") {
		t.Errorf("report = %+v", rep)
	}
	if agentsText(t, dir) != "no headings here\n" {
		t.Error("init overwrote an AGENTS.md it couldn't merge")
	}
	if !exists(filepath.Join(dir, "STATE.json")) {
		t.Error("init stopped before the rest of the root")
	}
}

// Spec R5, R8: the build room appears on first use, with its rooms and inbox,
// and its AGENTS.md sections; it never brings plan/.
func TestEnsureRoomBuild(t *testing.T) {
	dir := scaffoldWorkspace(t)
	first, err := EnsureRoom(dir, BuildRoom)
	if err != nil || !first.Created {
		t.Fatalf("room = %+v, err = %v", first, err)
	}
	for _, rel := range []string{"01_design/context.md", "02_implementation/personas/coder.md", "03_testing/context.md", "04_refactoring/personas/security.md", "tickets"} {
		if !exists(filepath.Join(dir, "build", filepath.FromSlash(rel))) {
			t.Errorf("build/%s missing", rel)
		}
	}
	if exists(filepath.Join(dir, "plan")) {
		t.Error("the build room created plan/")
	}
	if text := agentsText(t, dir); !strings.Contains(text, "## Build loop") || strings.Contains(text, "## Plan loop") {
		t.Errorf("AGENTS.md doesn't have exactly the build sections:\n%s", text)
	}
	before := agentsText(t, dir)
	if again, err := EnsureRoom(dir, BuildRoom); err != nil || again.Created {
		t.Fatalf("second EnsureRoom = %+v, %v", again, err)
	}
	if agentsText(t, dir) != before {
		t.Error("second EnsureRoom changed AGENTS.md")
	}
}

// An inbox written before the room (tickets new --inbox) doesn't count as the
// build room: AGENTS.md has no build sections, update leaves it, and EnsureRoom
// still creates the room around the ticket.
func TestInboxBeforeTheBuildRoom(t *testing.T) {
	dir := scaffoldWorkspace(t)
	inbox := filepath.Join(dir, "build", "tickets")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	ticket := filepath.Join(inbox, "N-0001.md")
	if err := os.WriteFile(ticket, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(dir); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(agentsText(t, dir), "## Build loop") || exists(filepath.Join(dir, "build", "01_design")) {
		t.Fatal("an inbox alone brought in the build room")
	}
	if r, err := EnsureRoom(dir, BuildRoom); err != nil || !r.Created {
		t.Fatalf("EnsureRoom = %+v, %v", r, err)
	}
	if got, _ := os.ReadFile(ticket); string(got) != "mine\n" {
		t.Fatalf("the inbox ticket changed: %q", got)
	}
	if !strings.Contains(agentsText(t, dir), "## Build loop") {
		t.Fatal("no build sections after EnsureRoom")
	}
}

// N3: a symlinked build/ is refused, and nothing is written where it points.
func TestEnsureRoomRefusesASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, outside := scaffoldWorkspace(t), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "build")); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureRoom(dir, BuildRoom); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("wrote %d entries outside", len(entries))
	}
}

// R6: the first use of each room writes exactly the shipped scaffold, and the
// manifest matches Rust's golden one. On vcs: none no git files appear.
func TestFirstUseRoomsMatchScaffold(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	setup := func(t *testing.T, vcs string) string {
		t.Helper()
		dir := t.TempDir()
		if _, err := Scaffold(dir, Options{NoGit: true}, vcs); err != nil {
			t.Fatal(err)
		}
		if _, err := EnsureRoom(dir, PlanRoom); err != nil {
			t.Fatal(err)
		}
		if _, err := EnsureRoom(dir, BuildRoom); err != nil {
			t.Fatal(err)
		}
		if _, err := EnsureRoom(dir, EstimatesRoom); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	t.Run("git", func(t *testing.T) {
		dir := setup(t, "git")
		for prefix, fsys := range map[string]fs.FS{"plan/": scaffold.PlanFS, "build/": scaffold.BuildFS, "estimates/": scaffold.EstimatesFS} {
			err := fs.WalkDir(fsys, ".", func(rel string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
					return err
				}
				want, err := fs.ReadFile(fsys, rel)
				if err != nil {
					return err
				}
				got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(prefix+rel)))
				if err != nil {
					t.Errorf("%s%s: %v", prefix, rel, err)
					return nil
				}
				if string(got) != string(want) {
					t.Errorf("%s%s differs from the scaffold", prefix, rel)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
		m, err := ReadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !maps.Equal(m.Files, goldenFiles(t)) {
			t.Error("the manifest's files differ from the golden manifest")
		}
		want, err := agents.Assemble("plan", "build", "estimates")
		if err != nil {
			t.Fatal(err)
		}
		if got := agentsText(t, dir); got != want {
			t.Error("AGENTS.md isn't the assembled scaffold")
		}
	})
	t.Run("none", func(t *testing.T) {
		dir := setup(t, "none")
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && (d.Name() == ".gitattributes" || d.Name() == ".gitkeep") {
				t.Errorf("vcs: none wrote %s", p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if !exists(filepath.Join(dir, ".gitignore")) {
			t.Error("vcs: none didn't write .gitignore")
		}
	})
}

// Room lists what adding a room wrote, so a command can commit it. Agents is
// false when AGENTS.md already holds the room's sections.
func TestEnsureRoomReportsWhatItWrote(t *testing.T) {
	dir := scaffoldWorkspace(t)
	want := []string{WorkspaceDir + "/manifest.json"}
	err := fs.WalkDir(scaffold.PlanFS, ".", func(rel string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
			return err
		}
		want = append(want, PlanRoom+"/"+rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(want)
	check := func(step string, agentsWritten bool) {
		t.Helper()
		room, err := EnsureRoom(dir, PlanRoom)
		if err != nil || !room.Created || room.Agents != agentsWritten {
			t.Fatalf("%s: room = %+v, err = %v", step, room, err)
		}
		got := slices.Clone(room.Files)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s: Files = %q, want %q", step, got, want)
		}
	}
	check("new room", true)

	room, err := EnsureRoom(dir, PlanRoom)
	if err != nil || room.Created || room.Agents || room.Files != nil {
		t.Errorf("a room that's there = %+v, %v", room, err)
	}

	if err := os.RemoveAll(filepath.Join(dir, PlanRoom)); err != nil {
		t.Fatal(err)
	}
	check("sections already there", false)
}
