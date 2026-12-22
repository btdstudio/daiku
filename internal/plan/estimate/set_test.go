package estimate

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
)

func ptr[T any](v T) *T { return &v }

// register writes REPOS.json with the live repos, and the archived ones after "-".
func register(t *testing.T, root string, names ...string) {
	t.Helper()
	var entries []string
	for _, name := range names {
		name, archived := strings.CutPrefix(name, "-")
		entries = append(entries, fmt.Sprintf(`%q: {"remote": "git@example.com:x/%s.git", "defaultBranch": "main", "archived": %t}`, name, name, archived))
	}
	write(t, root, "REPOS.json", `{"repos": {`+strings.Join(entries, ",")+`}}`)
}

// ship writes a history in which each repo shipped n builds, one a day.
func ship(t *testing.T, root string, n int, names ...string) {
	t.Helper()
	var changes []string
	log := "# Log\n"
	id := 9001
	for _, repo := range names {
		for i := range n {
			changes = append(changes, fmt.Sprintf(`"S-%d": {"loop": "build", "repos": [%q]}`, id, repo))
			log += fmt.Sprintf("- 2001-03-%02dT12:00:00.000Z S-%d: ship → complete\n", i+1, id)
			id++
		}
	}
	write(t, root, "STATE.json", `{"changes": {`+strings.Join(changes, ",")+`}}`)
	write(t, root, "LOG.md", log)
}

// setUp is a workspace with one estimate, the repo portal and 12 ships in it.
func setUp(t *testing.T) string {
	t.Helper()
	root := newWorkspace(t)
	register(t, root, "portal")
	ship(t, root, 12, "portal")
	newEstimate(t, root, "Portal", 0)
	return root
}

const (
	docPath    = "estimates/1-portal/v1.md"
	recordPath = "estimates/1-portal/estimate.json"
)

func set(t *testing.T, root string, c Change) SetResult {
	t.Helper()
	res, err := Set(root, 1, c, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// version is the one version of estimate 1, as read back from disk.
func version(t *testing.T, root string) Version {
	t.Helper()
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	return e.Versions[0]
}

// refused checks that c is refused and that nothing in the workspace changed.
func refused(t *testing.T, root string, c Change, kind string, has ...string) {
	t.Helper()
	before := tree(t, root)
	_, err := Set(root, 1, c, time.UTC)
	wantRefusal(t, err, kind, append(has, "; ")...)
	if !maps.Equal(tree(t, root), before) {
		t.Errorf("%+v changed the workspace", c)
	}
}

// outsideBlocks is doc without the lines between daiku's markers.
func outsideBlocks(t *testing.T, doc string) string {
	t.Helper()
	lines, at, err := findBlocks("v1.md", []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines[:at[0]+1], "") + strings.Join(lines[at[1]:at[2]+1], "") + strings.Join(lines[at[3]:], "")
}

func TestSetDays(t *testing.T) {
	root := setUp(t)
	before := tree(t, root)
	res := set(t, root, Change{Days: ptr(8)})
	v := version(t, root)
	want := Calculated{Range{4, 8, 16}, forecast.BasisJudgment}
	if v.Calculated == nil || *v.Calculated != want || v.Sample != nil || v.Finish != nil || v.Answers.Repo != "" || v.Answers.RepoChoice != "" {
		t.Fatalf("version = %+v", v)
	}
	if res.HistoryRepo != "" || res.Picked || res.DroppedOverride || !reflect.DeepEqual(res.Estimate.Versions[0], v) {
		t.Fatalf("result = %+v", res)
	}
	doc := readFile(t, root, docPath)
	for _, s := range []string{"**About 1 to 4 weeks from when we start, most likely about 2 weeks.**", "Based on judgment, not on past work.", "| Days of work | 4 | 8 | 16 |"} {
		if !strings.Contains(doc, s) {
			t.Errorf("v1.md lacks %q:\n%s", s, doc)
		}
	}
	for _, s := range []string{"Starting ", "| Finish |", "%", "2001"} {
		if strings.Contains(doc, s) {
			t.Errorf("v1.md has %q:\n%s", s, doc)
		}
	}
	// Only the estimate's two files changed.
	after := tree(t, root)
	for _, rel := range []string{docPath, recordPath} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		delete(before, p)
		delete(after, p)
	}
	if !maps.Equal(before, after) {
		t.Error("another workspace file changed")
	}
}

func TestSetPieces(t *testing.T) {
	root := setUp(t)
	res := set(t, root, Change{PieceCount: &PieceCount{5, 10}})
	v := version(t, root)
	daily := []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	want, err := forecast.FromPieces(5, 10, 12, daily, nil)
	if err != nil {
		t.Fatal(err)
	}
	if *v.Calculated != (Calculated{Range(want.Range), forecast.BasisHistory}) {
		t.Errorf("calculated = %+v, want %+v", v.Calculated, want)
	}
	if v.Sample == nil || v.Sample.Shipped != 12 || !maps.Equal(v.Sample.DaysByShips, map[int]int{1: 12}) {
		t.Errorf("sample = %+v", v.Sample)
	}
	if v.Answers.Repo != "portal" || v.Answers.RepoChoice != "picked" || res.HistoryRepo != "portal" || !res.Picked {
		t.Errorf("answers = %+v, result = %+v", v.Answers, res)
	}
	if doc := readFile(t, root, docPath); !strings.Contains(doc, "Based on 12 finished pieces of past work.") {
		t.Errorf("v1.md:\n%s", doc)
	}

	// A picked repo is remembered when a second is added.
	register(t, root, "portal", "web")
	if res := set(t, root, Change{}); res.HistoryRepo != "portal" || !res.Picked {
		t.Errorf("result = %+v", res)
	}
	res = set(t, root, Change{Repo: ptr("portal")})
	if res.Picked || version(t, root).Answers.RepoChoice != "named" {
		t.Errorf("result = %+v", res)
	}
}

func TestSetRecalculatesFromCurrentHistory(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{PieceCount: &PieceCount{5, 5}})
	ship(t, root, 20, "portal")
	set(t, root, Change{})
	if v := version(t, root); v.Sample.Shipped != 20 {
		t.Errorf("sample = %+v", v.Sample)
	}
}

func TestSetArchivedRepo(t *testing.T) {
	root := setUp(t)
	register(t, root, "-old", "portal")
	ship(t, root, 12, "old", "portal")
	if res := set(t, root, Change{PieceCount: &PieceCount{5, 5}}); res.HistoryRepo != "portal" || !res.Picked {
		t.Errorf("result = %+v", res)
	}
	if res := set(t, root, Change{Repo: ptr("old")}); res.HistoryRepo != "old" || res.Picked {
		t.Errorf("result = %+v", res)
	}
}

func TestSetSavedRepoNoLongerRegistered(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{PieceCount: &PieceCount{5, 5}})
	register(t, root, "web")
	refused(t, root, Change{}, "EstimateRepo", `"portal"`, "--repo", "--days")
	set(t, root, Change{Days: ptr(3)})
	if a := version(t, root).Answers; a.Repo != "portal" || a.RepoChoice != "picked" || a.PieceCount != nil {
		t.Errorf("answers = %+v", a)
	}
	// Days never read history, so a saved repo doesn't matter.
	set(t, root, Change{})
}

func TestSetReplacesOnlyWhatIsNamed(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(5), DaysPerWeek: ptr(4), Start: ptr("2027-01-04"), Buffer: ptr(2),
		Waits: []Wait{{"Legal", 3}, {"Sign-off", 1}}})
	want := version(t, root).Answers

	set(t, root, Change{Buffer: ptr(0)})
	want.Buffer = 0
	check := func() {
		t.Helper()
		if got := version(t, root).Answers; !reflect.DeepEqual(got, want) {
			t.Errorf("answers = %+v, want %+v", got, want)
		}
	}
	check()
	set(t, root, Change{Waits: []Wait{{"Brand", 0}}})
	want.Waits = []Wait{{"Brand", 0}}
	check()
	set(t, root, Change{NoWaits: true})
	want.Waits = []Wait{}
	check()
	if raw := readFile(t, root, recordPath); !strings.Contains(raw, `"waits": []`) {
		t.Errorf("estimate.json:\n%s", raw)
	}
	set(t, root, Change{NoStart: true})
	want.Start = ""
	check()
	if v := version(t, root); v.Finish != nil {
		t.Errorf("finish = %+v", v.Finish)
	}
	set(t, root, Change{PieceCount: &PieceCount{5, 10}})
	want.PieceCount, want.Days, want.Repo, want.RepoChoice = &PieceCount{5, 10}, 0, "portal", "picked"
	check()
	set(t, root, Change{NoRepo: true, Days: ptr(2)})
	want.PieceCount, want.Days, want.Repo, want.RepoChoice = nil, 2, "", "none"
	check()
	if v := version(t, root); v.Sample != nil {
		t.Errorf("sample = %+v", v.Sample)
	}
}

func TestSetStartDate(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(8)})
	if doc := readFile(t, root, docPath); strings.Contains(doc, "2027") {
		t.Errorf("v1.md has dates:\n%s", doc)
	}
	set(t, root, Change{Start: ptr("2027-01-04")})
	v := version(t, root)
	if v.Answers.Days != 8 || v.Finish == nil || *v.Finish != (Finish{"2027-01-07", "2027-01-13", "2027-01-25"}) {
		t.Errorf("version = %+v, finish = %+v", v, v.Finish)
	}
	if doc := readFile(t, root, docPath); !strings.Contains(doc, "Starting 4 January 2027, we expect to finish ") {
		t.Errorf("v1.md:\n%s", doc)
	}
}

func TestSetWaitsAndDaysPerWeekAddCalendarTimeOnly(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(5)})
	plain := *version(t, root).Weekdays
	set(t, root, Change{Waits: []Wait{{"Legal", 3}}})
	v := version(t, root)
	if v.Calculated.Likely != 5 || *v.Weekdays != (Range{plain.Low + 3, plain.Likely + 3, plain.High + 3}) {
		t.Errorf("weekdays = %+v, plain %+v", v.Weekdays, plain)
	}
	if !reflect.DeepEqual(v.Answers.Waits, []Wait{{"Legal", 3}}) || strings.Contains(readFile(t, root, docPath), "Legal") {
		t.Errorf("waits = %+v", v.Answers.Waits)
	}
	set(t, root, Change{NoWaits: true, DaysPerWeek: ptr(2)})
	v = version(t, root)
	if v.Calculated.Likely != 5 || v.Weekdays.Likely <= plain.Likely {
		t.Errorf("weekdays = %+v, plain %+v", v.Weekdays, plain)
	}
}

func TestSetOverride(t *testing.T) {
	root := setUp(t)
	given := Change{Range: &Range{5, 8, 14}, Reason: ptr("Designs are supplied")}
	set(t, root, Change{PieceCount: &PieceCount{5, 10}})
	calculated := *version(t, root).Calculated
	set(t, root, given)
	v := version(t, root)
	if *v.Calculated != calculated || v.Override == nil || *v.Override != (Override{Range{5, 8, 14}, "Designs are supplied"}) {
		t.Fatalf("version = %+v", v)
	}
	r, ok := v.Reading()
	if !ok || r.Basis != forecast.BasisJudgment || r.Work != (forecast.Range{Low: 5, Likely: 8, High: 14}) {
		t.Errorf("reading = %+v, %v", r, ok)
	}
	doc := readFile(t, root, docPath)
	if !strings.Contains(doc, "Based on judgment") || !strings.Contains(doc, "| Days of work | 5 | 8 | 14 |") || strings.Contains(doc, "Designs") {
		t.Errorf("v1.md:\n%s", doc)
	}
	// Other answers keep it.
	if res := set(t, root, Change{Buffer: ptr(1)}); res.DroppedOverride || version(t, root).Override == nil {
		t.Errorf("result = %+v", res)
	}
	// A range with a size replaces it.
	res := set(t, root, Change{Days: ptr(4), Range: &Range{1, 1, 1}, Reason: ptr("Tiny")})
	if v := version(t, root); res.DroppedOverride || v.Override.Reason != "Tiny" || v.Calculated.Likely != 4 {
		t.Errorf("version = %+v", v)
	}
	for _, c := range []Change{
		{Days: ptr(4)},
		{PieceCount: &PieceCount{5, 10}},
		{PieceCount: &PieceCount{5, 10}},
		{Repo: ptr("portal")},
		{NoRepo: true, Days: ptr(4)},
	} {
		set(t, root, given)
		res := set(t, root, c)
		if v := version(t, root); !res.DroppedOverride || v.Override != nil {
			t.Errorf("%+v: result = %+v, override = %+v", c, res, v.Override)
		}
	}
}

func TestSetKeepsTextOutsideTheBlocks(t *testing.T) {
	for name, ending := range map[string]func(string) string{"LF": func(s string) string { return s }, "CRLF": crlf} {
		t.Run(name, func(t *testing.T) {
			root := setUp(t)
			doc := strings.Replace(readFile(t, root, docPath), "## Scope\n", "## Scope\n\nAgent words.  \n\t<b>\n", 1)
			write(t, root, docPath, ending(doc+"no newline at the end"))
			want := outsideBlocks(t, readFile(t, root, docPath))
			for _, c := range []Change{{Days: ptr(8)}, {Start: ptr("2027-01-04")}, {}} {
				set(t, root, c)
				got := readFile(t, root, docPath)
				if outsideBlocks(t, got) != want {
					t.Fatalf("%+v: v1.md =\n%q", c, got)
				}
				if name == "CRLF" && strings.Count(got, "\n") != strings.Count(got, "\r\n") {
					t.Errorf("%+v: mixed line endings:\n%q", c, got)
				}
			}
		})
	}
}

func TestSetRefusals(t *testing.T) {
	root := setUp(t)
	register(t, root, "portal", "quiet")
	refused(t, root, Change{}, "EstimateAnswer", "--pieces", "--days")
	refused(t, root, Change{Buffer: ptr(1)}, "EstimateAnswer", "--pieces", "--days")
	refused(t, root, Change{PieceCount: &PieceCount{5, 10}}, "EstimateRepo", "--pieces 5-10", "2 active repos", "--days")
	set(t, root, Change{Days: ptr(8)})

	for _, tc := range []struct {
		c    Change
		kind string
		has  []string
	}{
		{Change{PieceCount: &PieceCount{5, 10}, Days: ptr(8)}, "EstimateAnswer", []string{"--pieces 5-10", "--days 8"}},
		{Change{PieceCount: &PieceCount{0, 0}}, "EstimateAnswer", []string{"--pieces is 0"}},
		{Change{PieceCount: &PieceCount{-1, 3}}, "EstimateAnswer", []string{"--pieces is -1-3"}},
		{Change{PieceCount: &PieceCount{10, 5}}, "EstimateAnswer", []string{"--pieces is 10-5"}},
		{Change{Days: ptr(0)}, "EstimateAnswer", []string{"--days is 0"}},
		{Change{Days: ptr(-2)}, "EstimateAnswer", []string{"--days is -2"}},
		{Change{Days: ptr(10001)}, "Forecast", []string{"10001"}},
		{Change{DaysPerWeek: ptr(0)}, "EstimateAnswer", []string{"--days-per-week is 0"}},
		{Change{DaysPerWeek: ptr(8)}, "EstimateAnswer", []string{"--days-per-week is 8"}},
		{Change{Waits: []Wait{{"Legal", -1}}}, "EstimateAnswer", []string{"--wait", `"Legal"`, "-1"}},
		{Change{Waits: []Wait{{" ", 1}}}, "EstimateAnswer", []string{"--wait", `" "`}},
		{Change{Buffer: ptr(-3)}, "EstimateAnswer", []string{"--buffer is -3"}},
		{Change{Start: ptr("next week")}, "EstimateAnswer", []string{"--start", `"next week"`}},
		{Change{Start: ptr("2027-02-30")}, "EstimateAnswer", []string{`"2027-02-30"`}},
		{Change{Start: ptr("0001-01-01")}, "EstimateAnswer", []string{`"0001-01-01"`}},
		{Change{Start: ptr("")}, "EstimateAnswer", []string{`--start is ""`}},
		{Change{Start: ptr("9999-12-30")}, "EstimateDate", []string{`"9999-12-30"`}},
		{Change{Start: ptr("2027-01-04"), NoStart: true}, "EstimateAnswer", []string{"2027-01-04", "--no-start"}},
		{Change{Waits: []Wait{{"Legal", 1}}, NoWaits: true}, "EstimateAnswer", []string{"Legal", "--no-wait"}},
		{Change{Repo: ptr("portal"), NoRepo: true}, "EstimateAnswer", []string{"portal", "--no-repo"}},
		{Change{Repo: ptr("nope")}, "EstimateRepo", []string{`"nope"`}},
		{Change{Repo: ptr("")}, "EstimateRepo", []string{`""`}},
		{Change{Range: &Range{5, 8, 14}}, "EstimateAnswer", []string{"--range 5/8/14", "--reason"}},
		{Change{Range: &Range{5, 8, 14}, Reason: ptr(" \n")}, "EstimateAnswer", []string{"--reason"}},
		{Change{Reason: ptr("Why")}, "EstimateAnswer", []string{`"Why"`, "--range"}},
		{Change{Range: &Range{8, 5, 14}, Reason: ptr("x")}, "EstimateAnswer", []string{"--range is 8/5/14"}},
		{Change{Range: &Range{5, 15, 14}, Reason: ptr("x")}, "EstimateAnswer", []string{"5/15/14"}},
		{Change{Range: &Range{0, 1, 2}, Reason: ptr("x")}, "EstimateAnswer", []string{"0/1/2"}},
		{Change{Range: &Range{1, 2, 10001}, Reason: ptr("x")}, "Forecast", []string{"10001"}},
		{Change{PieceCount: &PieceCount{5, 5}, NoRepo: true}, "EstimateRepo", []string{"--pieces 5", "--days"}},
		{Change{PieceCount: &PieceCount{5, 5}, Repo: ptr("quiet")}, "EstimateHistory", []string{"--pieces 5", `"quiet"`, "--days"}},
		{Change{PieceCount: &PieceCount{5, 1001}, Repo: ptr("portal")}, "Forecast", []string{"1001"}},
	} {
		t.Run(strings.Join(tc.has, " "), func(t *testing.T) { refused(t, root, tc.c, tc.kind, tc.has...) })
	}

	before := tree(t, root)
	_, err := Set(root, 7, Change{}, time.UTC)
	wantRefusal(t, err, "EstimateNotFound", "7")
	if !maps.Equal(tree(t, root), before) {
		t.Error("an unknown id changed the workspace")
	}
}

func TestSetPiecesWithNoRepos(t *testing.T) {
	root := setUp(t)
	register(t, root, "-portal")
	refused(t, root, Change{PieceCount: &PieceCount{5, 5}}, "EstimateRepo", "0 active repos", "--days")
	write(t, root, "REPOS.json", "{")
	refused(t, root, Change{PieceCount: &PieceCount{5, 5}}, "EstimateRepo", "REPOS.json")
}

func TestSetRefusesADamagedDocument(t *testing.T) {
	root := setUp(t)
	doc := readFile(t, root, docPath)
	write(t, root, docPath, strings.Replace(doc, "<!-- /daiku:timeline -->\n", "", 1))
	refused(t, root, Change{Days: ptr(8)}, "EstimateMarkers", docPath, "/daiku:timeline")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
		t.Fatal(err)
	}
	refused(t, root, Change{Days: ptr(8)}, "EstimateDocument", docPath)
}

func TestSetRefusesALinkedDocument(t *testing.T) {
	root := setUp(t)
	outside := filepath.Join(t.TempDir(), "v1.md")
	if err := os.WriteFile(outside, []byte(readFile(t, root, docPath)), 0o644); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, filepath.FromSlash(docPath))
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, p)
	refused(t, root, Change{Days: ptr(8)}, "EstimatePath", "symlink")
}

func TestSetRefusesAGivenVersion(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(8)})
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.Versions[0].GivenAt, e.Versions[0].Hash = today, hashOf([]byte(readFile(t, root, docPath)))
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	refused(t, root, Change{}, "EstimateGiven", "locked", today)
	refused(t, root, Change{Days: ptr(1)}, "EstimateGiven", "locked")
}

// Set works on the last version, and leaves the earlier ones alone.
func TestSetChangesTheLastVersion(t *testing.T) {
	root := setUp(t)
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	first := e.Versions[0]
	first.GivenAt = today
	second := e.Versions[0]
	second.Version = 2
	e.Versions = []Version{first, second}
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	write(t, root, "estimates/1-portal/v2.md", readFile(t, root, docPath))
	doc := readFile(t, root, docPath)
	res := set(t, root, Change{Days: ptr(8)})
	if res.Estimate.Versions[0].Calculated != nil || res.Estimate.Versions[1].Calculated == nil || readFile(t, root, docPath) != doc {
		t.Errorf("versions = %+v", res.Estimate.Versions)
	}
	if !strings.Contains(readFile(t, root, "estimates/1-portal/v2.md"), "About 1 to 4 weeks") {
		t.Error("v2.md wasn't written")
	}
}

func TestSetSaysToRunAgainWhenTheDocumentCannotBeWritten(t *testing.T) {
	root := setUp(t)
	p := filepath.Join(root, filepath.FromSlash(docPath))
	if err := os.Chmod(p, 0o444); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(p, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("read-only files are writable here")
	}
	_, err := Set(root, 1, Change{Days: ptr(8)}, time.UTC)
	wantRefusal(t, err, "EstimateWrite", docPath, "`daiku estimate set 1` again")
}

func TestSetWithNoStateFile(t *testing.T) {
	root := setUp(t)
	for _, name := range []string{"STATE.json", "LOG.md"} {
		if err := os.Remove(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	set(t, root, Change{Days: ptr(8)})
	refused(t, root, Change{PieceCount: &PieceCount{5, 5}}, "EstimateHistory", "--days")
}

func TestReadingNeedsARange(t *testing.T) {
	root := setUp(t)
	if _, ok := version(t, root).Reading(); ok {
		t.Error("a new version has a reading")
	}
}

// S-0070 AC3: --pieces 5-10 on 12 builds, one shipped a day, reads 5, 8 and 11
// days: the 5-piece low, the 8-piece likely (the midpoint, rounded up) and the
// 10-piece high plus one, as FromHistory sets it.
func TestSetPiecesRangeAC3(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{PieceCount: &PieceCount{5, 10}})
	v := version(t, root)
	if *v.Calculated != (Calculated{Range{5, 8, 11}, forecast.BasisHistory}) || v.Sample == nil || v.Sample.Shipped != 12 {
		t.Fatalf("calculated = %+v, sample = %+v", v.Calculated, v.Sample)
	}
	doc := readFile(t, root, docPath)
	for _, s := range []string{"Based on 12 finished pieces of past work.", "| Days of work | 5 | 8 | 11 |"} {
		if !strings.Contains(doc, s) {
			t.Errorf("v1.md lacks %q:\n%s", s, doc)
		}
	}
}

// S-0070 AC19: with 2 days a week, the reader's length is the calendar span:
// 2, 11 and 22 weekdays, so 1 to 5 weeks. The 5 work days don't set it.
func TestSetDaysPerWeekReaderSpanAC19(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(5), DaysPerWeek: ptr(2)})
	doc := readFile(t, root, docPath)
	for _, s := range []string{
		"**About 1 to 5 weeks from when we start, most likely about 2 weeks.**",
		"| Days of work | 2 | 5 | 10 |",
		"| Start to finish | 1 week | 2 weeks | 5 weeks |",
	} {
		if !strings.Contains(doc, s) {
			t.Errorf("v1.md lacks %q:\n%s", s, doc)
		}
	}
}
