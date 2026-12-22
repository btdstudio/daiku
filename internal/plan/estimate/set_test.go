package estimate

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

// plannedVersion is planned with a second version made from the plan. portal has
// enough past work and web has none.
func plannedVersion(t *testing.T) string {
	t.Helper()
	root := planned(t)
	revise(t, root, portal)
	return root
}

// Two repos with histories that differ, so that their ranges can be told apart.
var portalDaily, webDaily = []int{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, []int{2, 2, 2, 2, 2, 2, 2, 2, 2, 2}

// shipDaily writes a history in which each repo shipped daily[i] builds on its
// i-th active day.
func shipDaily(t *testing.T, root string, daily map[string][]int) {
	t.Helper()
	var changes []string
	log := "# Log\n"
	id := 9101
	for _, repo := range slices.Sorted(maps.Keys(daily)) {
		for day, n := range daily[repo] {
			for range n {
				changes = append(changes, fmt.Sprintf(`"S-%d": {"loop": "build", "repos": [%q]}`, id, repo))
				log += fmt.Sprintf("- 2001-03-%02dT12:00:00.000Z S-%d: ship → complete\n", day+1, id)
				id++
			}
		}
	}
	var s struct {
		Changes map[string]json.RawMessage `json:"changes"`
	}
	if err := json.Unmarshal([]byte(readFile(t, root, "STATE.json")), &s); err != nil {
		t.Fatal(err)
	}
	for name, c := range s.Changes {
		if name == portal {
			changes = append(changes, fmt.Sprintf("%q: %s", name, c))
		}
	}
	write(t, root, "STATE.json", `{"changes": {`+strings.Join(changes, ",")+`}}`)
	write(t, root, "LOG.md", log)
}

const planDoc = "estimates/1-portal/v2.md"

// AC3, AC13: each repo's own history, added up.
func TestSetPlannedFromHistory(t *testing.T) {
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	two, err := forecast.FromHistory(2, 12, portalDaily, nil)
	if err != nil {
		t.Fatal(err)
	}
	one, err := forecast.FromHistory(1, 20, webDaily, nil)
	if err != nil {
		t.Fatal(err)
	}
	first := loaded(t, root).Versions[0]
	res := set(t, root, Change{})
	v := last(t, root)
	want := Calculated{Range{two.Low + one.Low, two.Likely + one.Likely, two.High + one.High}, forecast.BasisHistory}
	if v.Calculated == nil || *v.Calculated != want {
		t.Errorf("calculated = %+v, want %+v", v.Calculated, want)
	}
	samples := []RepoSample{
		{Repo: "portal", Tickets: 2, Sample: Sample{Shipped: 12, DaysByShips: map[int]int{1: 12}}},
		{Repo: "web", Tickets: 1, Sample: Sample{Shipped: 20, DaysByShips: map[int]int{2: 10}}},
	}
	if v.Sample != nil || !reflect.DeepEqual(v.Samples, samples) || v.Answers.Days != 0 || v.Answers.PieceCount != nil || v.Answers.Repo != "" {
		t.Errorf("version = %+v", v)
	}
	if res.HistoryRepo != "" || res.Picked || res.ClearedDays != 0 || res.DroppedOverride || res.Warnings != nil {
		t.Errorf("result = %+v", res)
	}
	doc := readFile(t, root, planDoc)
	for _, s := range []string{"Based on 32 finished pieces of past work.", "Not calculated yet.",
		fmt.Sprintf("| Days of work | %d | %d | %d |", want.Low, want.Likely, want.High)} {
		if !strings.Contains(doc, s) {
			t.Errorf("v2.md lacks %q:\n%s", s, doc)
		}
	}
	if !reflect.DeepEqual(loaded(t, root).Versions[0], first) {
		t.Error("the first version changed")
	}
}

// AC14: judgment, remembered on the version.
func TestSetPlannedOnJudgment(t *testing.T) {
	root := plannedVersion(t)
	res := set(t, root, Change{Days: ptr(10)})
	v := last(t, root)
	want := Calculated{Range{5, 10, 20}, forecast.BasisJudgment}
	if *v.Calculated != want || v.Sample != nil || v.Samples != nil || v.Answers.Days != 10 || res.ClearedDays != 0 {
		t.Fatalf("version = %+v", v)
	}
	if doc := readFile(t, root, planDoc); !strings.Contains(doc, "Based on judgment, not on past work.") {
		t.Errorf("v2.md:\n%s", doc)
	}
	set(t, root, Change{Buffer: ptr(1)})
	if v := last(t, root); *v.Calculated != want || v.Answers.Days != 10 {
		t.Errorf("version = %+v", v)
	}
}

func TestSetPlannedRefusals(t *testing.T) {
	root := plannedVersion(t)
	refused(t, root, Change{}, "EstimateHistory", `repo "web" has 0 finished builds over 0 active days`, "--days")
	for _, tc := range []struct {
		c    Change
		kind string
		has  []string
	}{
		{Change{PieceCount: &PieceCount{5, 10}}, "EstimateAnswer", []string{"--pieces 5-10", "planned"}},
		{Change{PieceCount: &PieceCount{5, 10}, Days: ptr(3)}, "EstimateAnswer", []string{"--pieces 5-10", "planned"}},
		{Change{Repo: ptr("portal")}, "EstimateAnswer", []string{`--repo "portal"`, "planned"}},
		{Change{NoRepo: true}, "EstimateAnswer", []string{"--no-repo", "planned"}},
		{Change{Days: ptr(0)}, "EstimateAnswer", []string{"--days is 0"}},
		{Change{Days: ptr(-1)}, "EstimateAnswer", []string{"--days is -1"}},
		{Change{Days: ptr(10001)}, "Forecast", []string{"10001"}},
		{Change{Days: ptr(3), DaysPerWeek: ptr(0)}, "EstimateAnswer", []string{"--days-per-week is 0"}},
	} {
		refused(t, root, tc.c, tc.kind, tc.has...)
	}

	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	refused(t, root, Change{Days: ptr(8)}, "EstimateAnswer", "--days 8", "past work")
}

// Every repo that falls short is named, and so are tickets with no repo.
func TestSetPlannedNamesAllThatFallsShort(t *testing.T) {
	root := planned(t)
	ship(t, root, 9, "portal")
	recordPlan(t, root, portal, "approved")
	ticketIn(t, root, portal, "S-9004", "story")
	ticketIn(t, root, portal, "S-9005", "story")
	revise(t, root, portal)
	refused(t, root, Change{}, "EstimateHistory",
		`repo "portal" has 9 finished builds over 9 active days`, `repo "web" has 0 finished builds`, "2 tickets have no repo", "--days")
	set(t, root, Change{Days: ptr(10)})

	// A ticket with no repo falls short, however much the repos have shipped.
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	set(t, root, Change{Days: ptr(10)})
	if v := last(t, root); v.Calculated.Basis != forecast.BasisJudgment {
		t.Errorf("calculated = %+v", v.Calculated)
	}
}

// D20: history becoming enough clears the saved days.
func TestSetPlannedClearsDaysWhenHistoryIsEnough(t *testing.T) {
	root := plannedVersion(t)
	set(t, root, Change{Days: ptr(10), Range: &Range{3, 6, 9}, Reason: ptr("Designs are supplied")})
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	res := set(t, root, Change{})
	v := last(t, root)
	if res.ClearedDays != 10 || v.Answers.Days != 0 || v.Calculated.Basis != forecast.BasisHistory {
		t.Errorf("result = %+v, version = %+v", res, v)
	}
	// An override isn't a size, so it holds.
	if res.DroppedOverride || v.Override == nil {
		t.Errorf("override = %+v", v.Override)
	}
	if res := set(t, root, Change{}); res.ClearedDays != 0 {
		t.Errorf("result = %+v", res)
	}
}

// AC15, R13: an override holds until --days is named without one.
func TestSetPlannedOverride(t *testing.T) {
	root := plannedVersion(t)
	given := Change{Days: ptr(10), Range: &Range{3, 6, 9}, Reason: ptr("Designs are supplied")}
	set(t, root, given)
	v := last(t, root)
	if *v.Override != (Override{Range{3, 6, 9}, "Designs are supplied"}) || v.Calculated.Likely != 10 {
		t.Fatalf("version = %+v", v)
	}
	if res := set(t, root, Change{Buffer: ptr(1)}); res.DroppedOverride || last(t, root).Override == nil {
		t.Errorf("result = %+v", res)
	}
	if res := set(t, root, Change{Days: ptr(10)}); !res.DroppedOverride || last(t, root).Override != nil {
		t.Errorf("result = %+v", res)
	}
	set(t, root, given)
	if doc := readFile(t, root, planDoc); !strings.Contains(doc, "Based on judgment") || !strings.Contains(doc, "| Days of work | 3 | 6 | 9 |") {
		t.Errorf("v2.md:\n%s", doc)
	}
}

// AC16: the same inputs give the same result, with waits, a buffer and 3 days a week.
func TestSetPlannedTwiceIsTheSame(t *testing.T) {
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	c := Change{DaysPerWeek: ptr(3), Buffer: ptr(2), Start: ptr("2027-01-04"), Waits: []Wait{{"Legal review", 3}}}
	set(t, root, c)
	before := tree(t, root)
	set(t, root, c)
	if !maps.Equal(tree(t, root), before) {
		t.Error("a second set changed the workspace")
	}
}

// D7, D8: the result comes from the snapshot, and a changed plan only warns.
func TestSetPlannedWarnsAboutAChangedPlan(t *testing.T) {
	const fix = "`daiku estimate revise 1 --plan 3-customer-portal --reason <r>`"
	warns := func(t *testing.T, res SetResult, has ...string) {
		t.Helper()
		if len(res.Warnings) != 1 {
			t.Fatalf("warnings = %+v", res.Warnings)
		}
		for _, s := range append(has, "; ", fix, portal) {
			if !strings.Contains(res.Warnings[0].Message, s) {
				t.Errorf("warning %q lacks %q", res.Warnings[0].Message, s)
			}
		}
	}
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	set(t, root, Change{})
	want := *last(t, root).Calculated

	ticketIn(t, root, portal, "S-9002", "story", "repo: web")
	ticketIn(t, root, portal, "S-9004", "story", "repo: quiet", "supersedes: T-9003")
	warns(t, set(t, root, Change{}), "added (S-9004)", "removed (T-9003)", "changed (S-9002)")
	if v := last(t, root); *v.Calculated != want || !reflect.DeepEqual(v.Tickets, plannedTickets) {
		t.Errorf("version = %+v", v)
	}

	root = plannedVersion(t)
	reopen(t, root)
	warns(t, set(t, root, Change{Days: ptr(8)}), "breakdown isn't approved")

	write(t, root, "plan/specs/"+portal+"/tickets/S-9001.md", "---\n")
	warns(t, set(t, root, Change{}), "S-9001.md")
	if v := last(t, root); v.Calculated.Likely != 8 {
		t.Errorf("calculated = %+v", v.Calculated)
	}
}

// signIn and pay are planned's tickets as two pieces.
var signIn, pay = piece("Sign in", "S-9001", "S-9002"), piece("Pay", "T-9003")

// windowsOf is each piece of the last version as "name low-high low/high".
func windowsOf(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for _, p := range last(t, root).Pieces {
		s := fmt.Sprintf("%s %d-%d", p.Name, p.Weekdays.Low, p.Weekdays.High)
		if p.Finish != nil {
			s += " " + p.Finish.Low + "/" + p.Finish.High
		}
		out = append(out, s)
	}
	return out
}

// D11, D12, AC5, AC17, AC19, AC21: on judgment a window is a share by ticket
// count, and each set works the windows out again.
func TestSetPlannedWindows(t *testing.T) {
	root := plannedVersion(t)
	doc := strings.Replace(readFile(t, root, planDoc), "## Scope\n", "## Scope\n\nAgent words.\n", 1)
	write(t, root, planDoc, doc)
	check := func(want ...string) {
		t.Helper()
		if got := windowsOf(t, root); !slices.Equal(got, want) {
			t.Errorf("windows = %q, want %q", got, want)
		}
	}
	set(t, root, Change{Days: ptr(10), Pieces: []Piece{signIn, pay}})
	check("Sign in 3-14", "Pay 5-20")
	rows := "| Sign in | about 1 to 3 weeks from when we start |\n| Pay | about 1 to 4 weeks from when we start |\n"
	if got := readFile(t, root, planDoc); !strings.Contains(got, rows) || !strings.Contains(got, "Agent words.\n") || strings.Contains(got, "2027") {
		t.Errorf("v2.md:\n%s", got)
	}

	// Waits could fall anywhere, so only the high end of an early window has them.
	set(t, root, Change{Waits: []Wait{{"Legal review", 5}}})
	check("Sign in 3-19", "Pay 10-25")

	// A start date alone brings dates.
	set(t, root, Change{NoWaits: true, Start: ptr("2027-01-04")})
	check("Sign in 3-14 2027-01-06/2027-01-21", "Pay 5-20 2027-01-08/2027-01-29")
	rows = "| Sign in | between the week of 4 January 2027 and the week of 18 January 2027 |\n" +
		"| Pay | between the week of 4 January 2027 and the week of 25 January 2027 |\n"
	if got := readFile(t, root, planDoc); !strings.Contains(got, rows) {
		t.Errorf("v2.md:\n%s", got)
	}

	// --piece replaces the whole list, in the order given.
	set(t, root, Change{NoStart: true, Pieces: []Piece{pay, signIn}})
	check("Pay 1-7", "Sign in 5-20")
}

// R13, AC15: the windows follow an override, and --piece alone keeps it.
func TestSetPlannedWindowsFollowAnOverride(t *testing.T) {
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	set(t, root, Change{Range: &Range{30, 60, 90}, Reason: ptr("Designs are supplied")})
	res := set(t, root, Change{Pieces: []Piece{signIn, pay}})
	if res.DroppedOverride || last(t, root).Override == nil {
		t.Errorf("result = %+v", res)
	}
	if got, want := windowsOf(t, root), []string{"Sign in 20-60", "Pay 30-90"}; !slices.Equal(got, want) {
		t.Errorf("windows = %q, want %q", got, want)
	}
}

// D10: from history, a window is each repo's range for its tickets so far.
func TestSetPlannedWindowsFromHistory(t *testing.T) {
	root := plannedVersion(t)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	two, err := forecast.FromHistory(2, 12, portalDaily, nil)
	if err != nil {
		t.Fatal(err)
	}
	set(t, root, Change{Pieces: []Piece{signIn, pay}})
	v := last(t, root)
	want := []string{fmt.Sprintf("Sign in %d-%d", two.Low, two.High), fmt.Sprintf("Pay %d-%d", v.Weekdays.Low, v.Weekdays.High)}
	if got := windowsOf(t, root); !slices.Equal(got, want) {
		t.Errorf("windows = %q, want %q", got, want)
	}

	// Saved pieces follow a change of history.
	shipDaily(t, root, map[string][]int{"portal": webDaily, "web": webDaily})
	set(t, root, Change{})
	two, err = forecast.FromHistory(2, 20, webDaily, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := last(t, root).Pieces[0].Weekdays; got != (Window{two.Low, two.High}) {
		t.Errorf("window = %+v, want %+v", got, two.Range)
	}
}

// S-0072 AC14: a plan with one ticket that has no repo can't be ranged from past
// work, even when every repo has enough, so set names that ticket and refuses.
func TestSetPlannedNamesOneTicketWithNoRepo(t *testing.T) {
	root := planned(t)
	ticketIn(t, root, portal, "S-9004", "story")
	revise(t, root, portal)
	shipDaily(t, root, map[string][]int{"portal": portalDaily, "web": webDaily})
	refused(t, root, Change{}, "EstimateHistory", "1 ticket has no repo", "--days")
	if got := set(t, root, Change{Days: ptr(10)}); got.HistoryRepo != "" || last(t, root).Calculated.Basis != forecast.BasisJudgment {
		t.Errorf("result = %+v", got)
	}
}

// S-0072 AC21: on a planned version, set keeps the agent's text outside daiku's
// blocks byte for byte, and the blocks follow each set.
func TestSetPlannedKeepsTextOutsideTheBlocks(t *testing.T) {
	root := plannedVersion(t)
	doc := strings.Replace(readFile(t, root, planDoc), "## Scope\n", "## Scope\n\nAgent words.  \n\t<b>\n", 1)
	write(t, root, planDoc, doc+"no newline at the end")
	want := outsidePlanned(t, readFile(t, root, planDoc))
	for _, c := range []Change{
		{Days: ptr(10), Pieces: []Piece{signIn, pay}},
		{Start: ptr("2027-01-04")},
		{Buffer: ptr(2), Waits: []Wait{{"Legal review", 3}}},
	} {
		set(t, root, c)
		if got := readFile(t, root, planDoc); outsidePlanned(t, got) != want {
			t.Fatalf("%+v: text outside the blocks changed:\n%q", c, got)
		}
	}
	if got := readFile(t, root, planDoc); !strings.Contains(got, "| Pay | between the week of") || !strings.Contains(got, "Agent words.  \n\t<b>\n") {
		t.Errorf("v2.md:\n%s", got)
	}
}

// outsidePlanned is a planned document without the lines between daiku's three
// pairs of markers. outsideBlocks only knows the first two.
func outsidePlanned(t *testing.T, doc string) string {
	t.Helper()
	lines, at, err := findBlocks("v2.md", []byte(doc), true)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(lines[:at[0]+1], "") + strings.Join(lines[at[1]:at[2]+1], "") +
		strings.Join(lines[at[3]:at[4]+1], "") + strings.Join(lines[at[5]:], "")
}

// D19: the plan's name goes into a command only when it is a known plan and a
// shell takes the name as it is.
func TestPlanWarningSuggestsOnlyASafeName(t *testing.T) {
	const odd = "3-a;b"
	warning := func(t *testing.T, root string) string {
		t.Helper()
		res := set(t, root, Change{Days: ptr(8)})
		if len(res.Warnings) != 1 {
			t.Fatalf("warnings = %+v", res.Warnings)
		}
		return res.Warnings[0].Message
	}
	wants := func(t *testing.T, msg, plan string) {
		t.Helper()
		if fix := "run `daiku estimate revise 1 --plan <change> --reason <r>`"; !strings.Contains(msg, fix) {
			t.Errorf("warning %q lacks %q", msg, fix)
		}
		if !strings.Contains(msg, fmt.Sprintf("plan %q no longer matches version 2: ", plan)) {
			t.Errorf("warning %q doesn't name the plan", msg)
		}
	}

	t.Run("unknown plan", func(t *testing.T) {
		root := plannedVersion(t)
		e := loaded(t, root)
		e.Versions[1].Plan = "9-gone"
		if err := save(root, e); err != nil {
			t.Fatal(err)
		}
		wants(t, warning(t, root), "9-gone")
	})

	// The folder is really there. daiku's plan names can't hold the characters, so
	// it isn't a known change either.
	t.Run("shell characters", func(t *testing.T) {
		root := plannedVersion(t)
		recordPlan(t, root, odd, "approved")
		ticketIn(t, root, odd, "S-9020", "story", "repo: portal")
		e := loaded(t, root)
		e.Versions[1].Plan = odd
		if err := save(root, e); err != nil {
			t.Fatal(err)
		}
		wants(t, warning(t, root), odd)
	})
}

func TestCommandName(t *testing.T) {
	for name, want := range map[string]string{
		portal: portal, "A_b.1-c": "A_b.1-c",
		"3-a;b": "<change>", "3-a b": "<change>", "3-$(x)": "<change>", "3-a`b": "<change>", "3-a\n": "<change>", "": "<change>",
	} {
		if got := commandName(name); got != want {
			t.Errorf("commandName(%q) = %q, want %q", name, got, want)
		}
	}
}
