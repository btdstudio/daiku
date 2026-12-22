package estimate

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/scaffold"
)

const reviseDay = "2026-12-22"

func revise(t *testing.T, root, plan string) Revised {
	t.Helper()
	res, err := Revise(root, 1, plan, "The work is planned", reviseDay, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func last(t *testing.T, root string) Version {
	t.Helper()
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	return e.Versions[len(e.Versions)-1]
}

// givenFirst is planned with its first estimate filled in and given: a size, a
// repo, an override and every calendar answer.
func givenFirst(t *testing.T) string {
	t.Helper()
	root := planned(t)
	set(t, root, Change{PieceCount: &PieceCount{5, 10}, Repo: ptr("portal"), DaysPerWeek: ptr(4), Start: ptr("2027-01-04"),
		Waits: []Wait{{"Legal review", 3}}, Buffer: ptr(2), Range: &Range{3, 6, 9}, Reason: ptr("Designs are supplied")})
	write(t, root, docPath, slotRe.ReplaceAllString(readFile(t, root, docPath), "A booking page"))
	if res := give(t, root); res.Refused != nil {
		t.Fatalf("refused = %+v", res.Refused)
	}
	return root
}

// sections are a document's second-level headings, in order.
func sections(doc string) string {
	var out []string
	for _, m := range regexp.MustCompile(`(?m)^## (.*)$`).FindAllStringSubmatch(doc, -1) {
		out = append(out, m[1])
	}
	return strings.Join(out, ", ")
}

const (
	refinedSections = "The answer, What changed and why, Scope, Timeline, Road map, Assumptions, Exclusions, What would change the range"
	plannedSections = "The answer, Scope, Timeline, Road map, Assumptions, Exclusions, What would change the range"
	firstSections   = "The answer, What changed and why, Scope, Timeline, Assumptions, Exclusions, What would change the range"
)

// appended checks that revise added only version n's document and entry, and
// returns the document.
func appended(t *testing.T, root string, before map[string]string, was Estimate) string {
	t.Helper()
	after := tree(t, root)
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	n := len(was.Versions) + 1
	if len(e.Versions) != n || !reflect.DeepEqual(e.Versions[:n-1], was.Versions) {
		t.Fatalf("versions = %+v", e.Versions)
	}
	rel := e.Document(e.Versions[n-1])
	for _, p := range []string{rel, recordPath} {
		delete(before, filepath.Join(root, filepath.FromSlash(p)))
		delete(after, filepath.Join(root, filepath.FromSlash(p)))
	}
	if !maps.Equal(before, after) {
		t.Error("another workspace file changed")
	}
	return readFile(t, root, rel)
}

func loaded(t *testing.T, root string) Estimate {
	t.Helper()
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestReviseFromAPlan(t *testing.T) {
	root := givenFirst(t)
	before, was := tree(t, root), loaded(t, root)
	record := readFile(t, root, recordPath)
	res := revise(t, root, portal)
	doc := appended(t, root, before, was)

	// R8, R9: the calendar answers are kept, and nothing that sized the range.
	want := Version{
		Version: 2, Created: reviseDay, Reason: "The work is planned", Plan: portal, Tickets: plannedTickets,
		Answers: Answers{DaysPerWeek: 4, Start: "2027-01-04", Waits: []Wait{{"Legal review", 3}}, Buffer: 2},
	}
	if v := last(t, root); !reflect.DeepEqual(v, want) {
		t.Errorf("version = %+v, want %+v", v, want)
	}
	wantRepos := []RepoCount{
		{Repo: "portal", Tickets: 2, Shipped: 12, ActiveDays: 12, Enough: true},
		{Repo: "web", Tickets: 1},
	}
	if !reflect.DeepEqual(res.Repos, wantRepos) || res.Warnings != nil || !reflect.DeepEqual(res.Estimate, loaded(t, root)) {
		t.Errorf("result = %+v", res)
	}
	// The first version's entry keeps its bytes.
	entry := record[:strings.LastIndex(record, "\n    }")]
	if !strings.HasPrefix(readFile(t, root, recordPath), entry+"\n    },\n") {
		t.Error("the first version's entry changed")
	}
	raw := readFile(t, root, recordPath)
	for _, s := range []string{`"schema": 1`, `"reason": "The work is planned"`, `"plan": "3-customer-portal"`,
		"\"id\": \"S-9001\",\n          \"repo\": \"portal\"\n", `"depends_on": [`} {
		if !strings.Contains(raw, s) {
			t.Errorf("estimate.json lacks %s:\n%s", s, raw)
		}
	}

	if got := sections(doc); got != refinedSections {
		t.Errorf("sections = %s", got)
	}
	for _, s := range []string{"# Portal\n", "This estimate is dated 22 December 2026.",
		"Each row shows when that piece and everything above it are finished.", "<!-- daiku:roadmap"} {
		if !strings.Contains(doc, s) {
			t.Errorf("v2.md lacks %q", s)
		}
	}
	if strings.Contains(doc, "first estimate") || strings.Contains(doc, "<title>") || strings.Contains(doc, "<date>") {
		t.Errorf("v2.md:\n%s", doc)
	}
}

func TestReviseADraftFromAPlan(t *testing.T) {
	root := planned(t)
	before, was := tree(t, root), loaded(t, root)
	res := revise(t, root, portal)
	if doc := appended(t, root, before, was); sections(doc) != plannedSections {
		t.Errorf("sections = %s", sections(doc))
	}
	if res.Warnings != nil {
		t.Errorf("warnings = %+v", res.Warnings)
	}
}

func TestReviseAFirstEstimate(t *testing.T) {
	root := givenFirst(t)
	old := last(t, root)
	before, was := tree(t, root), loaded(t, root)
	res := revise(t, root, "")
	doc := appended(t, root, before, was)

	// R9: a version that isn't planned keeps every answer, and waits for set.
	want := Version{Version: 2, Created: reviseDay, Reason: "The work is planned", Answers: old.Answers, Override: old.Override}
	if v := last(t, root); !reflect.DeepEqual(v, want) {
		t.Errorf("version = %+v, want %+v", v, want)
	}
	if res.Repos != nil {
		t.Errorf("repos = %+v", res.Repos)
	}
	if got := sections(doc); got != firstSections {
		t.Errorf("sections = %s", got)
	}
	if !strings.Contains(doc, "This is a first estimate, dated 22 December 2026.") {
		t.Errorf("v2.md:\n%s", doc)
	}
}

// A planned version is revised from the same plan, and takes no days from it.
func TestReviseAPlannedVersion(t *testing.T) {
	root := givenFirst(t)
	revise(t, root, portal)
	e := loaded(t, root)
	v := &e.Versions[1]
	v.Answers.Days = 7
	v.Sample = &Sample{Shipped: 3}
	v.Samples = []RepoSample{{Repo: "portal", Tickets: 2, Sample: Sample{Shipped: 12, DaysByShips: map[int]int{1: 12}}}}
	v.Calculated = &Calculated{Range{1, 2, 3}, forecast.BasisHistory}
	v.Override = &Override{Range{1, 2, 3}, "Because"}
	v.Weekdays, v.Finish = &Range{1, 2, 3}, &Finish{"2027-01-04", "2027-01-05", "2027-01-06"}
	v.Pieces = []Piece{{Name: "Sign in", Tickets: []string{"S-9001"}, Weekdays: Window{4, 9}, Finish: &WindowDates{"2027-01-07", "2027-01-14"}}}
	v.GivenAt, v.Hash = reviseDay, hashOf([]byte(readFile(t, root, "estimates/1-portal/v2.md")))
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"samples": [`, `"tickets": 2,`, `"days_by_ships": {`, `"pieces": [`, `"name": "Sign in"`, `"low": 4,`, `"low": "2027-01-07"`} {
		if raw := readFile(t, root, recordPath); !strings.Contains(raw, s) {
			t.Errorf("estimate.json lacks %s:\n%s", s, raw)
		}
	}
	ticketIn(t, root, portal, "S-9004", "story", "repo: web")

	before, was := tree(t, root), loaded(t, root)
	if !reflect.DeepEqual(was.Versions[1], *v) {
		t.Errorf("loaded %+v, want %+v", was.Versions[1], *v)
	}
	revise(t, root, "")
	doc := appended(t, root, before, was)
	got := last(t, root)
	want := Version{
		Version: 3, Created: reviseDay, Reason: "The work is planned", Plan: portal,
		Tickets: append(append([]PlanTicket{}, plannedTickets[:2]...), PlanTicket{ID: "S-9004", Repo: "web"}, plannedTickets[2]),
		Answers: Answers{DaysPerWeek: 4, Start: "2027-01-04", Waits: []Wait{{"Legal review", 3}}, Buffer: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("version = %+v, want %+v", got, want)
	}
	if got := sections(doc); got != refinedSections {
		t.Errorf("sections = %s", got)
	}
}

// "What changed and why" depends on any earlier version having been given.
func TestReviseAfterAGivenVersionAndADraft(t *testing.T) {
	root := givenFirst(t)
	revise(t, root, portal)
	before, was := tree(t, root), loaded(t, root)
	revise(t, root, portal)
	if doc := appended(t, root, before, was); sections(doc) != refinedSections {
		t.Errorf("sections = %s", sections(doc))
	}
}

func TestReviseCountsTicketsWithNoRepo(t *testing.T) {
	root := planned(t)
	ticketIn(t, root, portal, "S-9004", "story")
	if got := revise(t, root, portal).Repos[0]; got != (RepoCount{Tickets: 1}) {
		t.Errorf("repos = %+v", got)
	}
}

func TestReviseWarnsAboutTheGivenDocument(t *testing.T) {
	for _, c := range []struct {
		name, says string
		change     func(t *testing.T, root string)
	}{
		{"edited", "has changed since", func(t *testing.T, root string) { add(t, root, "One more line.") }},
		{"missing", "is missing", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
				t.Fatal(err)
			}
		}},
		{"a folder", "cannot read", func(t *testing.T, root string) {
			p := filepath.Join(root, filepath.FromSlash(docPath))
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		for _, plan := range []string{"", portal} {
			t.Run(c.name+" "+plan, func(t *testing.T) {
				root := givenFirst(t)
				c.change(t, root)
				before, was := tree(t, root), loaded(t, root)
				res := revise(t, root, plan)
				appended(t, root, before, was)
				if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0].Message, c.says) || !strings.Contains(res.Warnings[0].Message, docPath) {
					t.Errorf("warnings = %+v", res.Warnings)
				}
			})
		}
	}
}

func TestReviseRefusals(t *testing.T) {
	draft, given := planned, givenFirst
	for _, c := range []struct {
		name                      string
		root                      func(*testing.T) string
		change                    func(t *testing.T, root string)
		id                        int
		plan, reason, today, kind string
		has                       []string
	}{
		{name: "no reason", root: given, kind: "EstimateReason", has: []string{`""`, "--reason"}},
		{name: "blank reason", root: given, reason: " \t ", kind: "EstimateReason", has: []string{"--reason"}},
		{name: "unknown estimate", root: given, id: 9, reason: "r", kind: "EstimateNotFound", has: []string{"9"}},
		{name: "no date", root: given, reason: "r", today: "soon", kind: "EstimateDate", has: []string{`"soon"`}},
		{name: "a draft with no plan", root: draft, reason: "r", kind: "EstimateDraft", has: []string{"version 1", "--plan", "`daiku estimate set 1`"}},
		{name: "a planned draft with no plan", root: draft, reason: "r", kind: "EstimateDraft", has: []string{"version 2"},
			change: func(t *testing.T, root string) { revise(t, root, portal) }},
		{name: "unknown change", root: draft, reason: "r", plan: "9-nothing", kind: "EstimatePlan", has: []string{`"9-nothing"`}},
		{name: "not approved", root: draft, reason: "r", plan: portal, kind: "EstimatePlan", has: []string{"breakdown isn't approved"},
			change: func(t *testing.T, root string) { reopen(t, root) }},
		{name: "another plan", root: draft, reason: "r", plan: "4-other", kind: "EstimatePlan",
			has: []string{`"4-other"`, `"` + portal + `"`, "`daiku estimate new <title>`"},
			change: func(t *testing.T, root string) {
				revise(t, root, portal)
				recordPlan(t, root, "4-other", "approved")
				ticketIn(t, root, "4-other", "S-9030", "story", "repo: web")
			}},
		{name: "planned, plan reopened", root: given, reason: "r", kind: "EstimatePlan", has: []string{"breakdown isn't approved"},
			change: func(t *testing.T, root string) {
				revise(t, root, portal)
				e := loaded(t, root)
				e.Versions[1].GivenAt = reviseDay
				if err := save(root, e); err != nil {
					t.Fatal(err)
				}
				reopen(t, root)
			}},
		{name: "unreadable log", root: draft, reason: "r", plan: portal, kind: "Io", has: []string{"log"},
			change: func(t *testing.T, root string) {
				p := filepath.Join(root, "LOG.md")
				if err := os.RemoveAll(p); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(p, 0o755); err != nil {
					t.Fatal(err)
				}
			}},
		{name: "a leftover document", root: given, reason: "r", kind: "EstimateExists", has: []string{"estimates/1-portal/v2.md"},
			change: func(t *testing.T, root string) { write(t, root, "estimates/1-portal/v2.md", "mine") }},
		{name: "a linked record", root: given, reason: "r", kind: "EstimatePath", has: []string{"symlink"},
			change: func(t *testing.T, root string) {
				outside := filepath.Join(t.TempDir(), "estimate.json")
				if err := os.WriteFile(outside, []byte(readFile(t, root, recordPath)), 0o644); err != nil {
					t.Fatal(err)
				}
				p := filepath.Join(root, filepath.FromSlash(recordPath))
				if err := os.Remove(p); err != nil {
					t.Fatal(err)
				}
				symlink(t, outside, p)
			}},
		{name: "a linked document", root: given, reason: "r", kind: "EstimatePath", has: []string{"symlink"},
			change: func(t *testing.T, root string) {
				symlink(t, filepath.Join(t.TempDir(), "v2.md"), filepath.Join(root, "estimates", "1-portal", "v2.md"))
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := c.root(t)
			if c.change != nil {
				c.change(t, root)
			}
			if c.id == 0 {
				c.id = 1
			}
			if c.today == "" {
				c.today = reviseDay
			}
			before := tree(t, root)
			_, err := Revise(root, c.id, c.plan, c.reason, c.today, time.UTC)
			wantRefusal(t, err, c.kind, c.has...)
			if !maps.Equal(tree(t, root), before) {
				t.Error("a refusal changed the workspace")
			}
		})
	}
}

func TestReviseOutsideAWorkspace(t *testing.T) {
	root := t.TempDir()
	_, err := Revise(root, 1, "", "r", reviseDay, time.UTC)
	wantRefusal(t, err, "EstimateNoWorkspace")
	if len(tree(t, root)) != 1 {
		t.Error("wrote something")
	}
}

func TestReviseRemovesTheDocumentWhenTheRecordCannotBeWritten(t *testing.T) {
	root := givenFirst(t)
	record := filepath.Join(root, filepath.FromSlash(recordPath))
	if err := os.Chmod(record, 0o444); err != nil {
		t.Fatal(err)
	}
	if f, err := os.OpenFile(record, os.O_WRONLY, 0); err == nil {
		f.Close()
		t.Skip("this user can write a read-only file")
	}
	before := tree(t, root)
	_, err := Revise(root, 1, "", "r", reviseDay, time.UTC)
	wantRefusal(t, err, "EstimateWrite", recordPath, "; ")
	if !maps.Equal(tree(t, root), before) {
		t.Error("the new document was left behind")
	}
}

// D5: a record made before versions had plans keeps its bytes.
func TestRecordsKeepTheirBytes(t *testing.T) {
	root := givenFirst(t)
	want := readFile(t, root, recordPath)
	if err := save(root, loaded(t, root)); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, root, recordPath); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// R21, R25: the refined template, and the section it shares with a revised first
// estimate.
func TestRefinedTemplate(t *testing.T) {
	read := func(rel string) string {
		data, err := fs.ReadFile(scaffold.EstimatesFS, rel)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	text := read("templates/refined.md")
	if got := sections(text); got != refinedSections {
		t.Errorf("sections = %s", got)
	}
	if strings.Contains(read("templates/first.md"), "What changed") {
		t.Error("first.md holds a copy of the shared section")
	}
	for i, m := range []string{"answer", "timeline", "roadmap"} {
		open, end := fmt.Sprintf("\n<!-- daiku:%s (", m), fmt.Sprintf("\n<!-- /daiku:%s -->\n", m)
		if strings.Count(text, open) != 1 || strings.Count(text, end) != 1 || strings.Index(text, open) > strings.Index(text, end) {
			t.Errorf("block %d (%s) isn't there once", i, m)
		}
	}
	reader := regexp.MustCompile(`(?m)^<!-- .*-->$`).ReplaceAllString(text, "")
	if m := regexp.MustCompile(`(?i)\b(daiku|gates?|phases?|intake|breakdown|tickets?|rooms?|narrow\w*|first estimate)\b|\{\{|<!--`).FindString(reader); m != "" {
		t.Errorf("the reader's text has %q", m)
	}
}

// outside is the workspace's files, but not the ones under estimates/.
func outside(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for p, data := range tree(t, root) {
		if rel, err := filepath.Rel(root, p); err == nil && rel != "estimates" && !strings.HasPrefix(rel, "estimates"+string(filepath.Separator)) {
			out[p] = data
		}
	}
	return out
}

// S-0072 N1, AC7: a planned version, revised, set and given, changes no file
// outside estimates/: the plan's tickets, STATE.json and LOG.md keep their bytes.
func TestPlannedVersionChangesNothingOutsideEstimates(t *testing.T) {
	root := planned(t)
	before := outside(t, root)
	revise(t, root, portal)
	set(t, root, Change{Days: ptr(8), Pieces: []Piece{signIn, pay}})
	write(t, root, planDoc, slotRe.ReplaceAllString(readFile(t, root, planDoc), "A booking page for members of the club"))
	if res := give(t, root); res.Refused != nil {
		t.Fatalf("refused = %+v", res.Refused)
	}
	if got := outside(t, root); !maps.Equal(got, before) {
		t.Errorf("a file outside estimates/ changed: %d before, %d after", len(before), len(got))
	}
}
