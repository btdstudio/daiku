package estimate

import (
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

const (
	compareDay = "2001-04-02"
	shipLine   = "ship → complete"
)

// shipLog is a whole log for planned's tickets. 1 March 2001 is a Thursday: the
// plan starts then, the first build on Monday the 5th, and the last ship is on
// Friday the 30th.
var shipLog = []string{
	"1 12 " + portal + ": created",
	"5 12 S-9001: created",
	"6 12 S-9002: created",
	"7 12 T-9003: created",
	"8 12 S-9001: " + shipLine,
	"9 12 S-9002: " + shipLine,
	"30 12 T-9003: " + shipLine,
}

// without is shipLog without the lines holding s.
func without(s string) []string {
	return slices.DeleteFunc(slices.Clone(shipLog), func(l string) bool { return strings.Contains(l, s) })
}

// shipBuilds records a build for each id in repo, with its ship gate complete.
func shipBuilds(t *testing.T, root, repo string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		recordChange(t, root, id, map[string]any{"loop": "build", "repos": []string{repo}, "gates": map[string]string{"ship": "complete"}})
	}
}

func givenVersion(n int, low, likely, high int) Version {
	return Version{
		Version: n, Created: today, Answers: Answers{DaysPerWeek: 5, Waits: []Wait{}},
		Calculated: &Calculated{Range{low, likely, high}, forecast.BasisJudgment},
		Weekdays:   &Range{low, likely, high}, GivenAt: today, Hash: "x",
	}
}

func plannedGiven(n int, low, likely, high int) Version {
	v := givenVersion(n, low, likely, high)
	v.Plan, v.Tickets = portal, plannedTickets
	return v
}

// versions replaces estimate 1's versions.
func versions(t *testing.T, root string, all ...Version) {
	t.Helper()
	change(t, root, func(e *Estimate) { e.Versions = all })
}

func change(t *testing.T, root string, f func(*Estimate)) {
	t.Helper()
	e := loaded(t, root)
	f(&e)
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
}

// shippedPlan is planned with every ticket shipped, and a given first and planned
// version of estimate 1.
func shippedPlan(t *testing.T) string {
	t.Helper()
	root := planned(t)
	register(t, root, "portal", "web")
	shipBuilds(t, root, "portal", "S-9001", "S-9002")
	shipBuilds(t, root, "web", "T-9003")
	logged(t, root, shipLog...)
	versions(t, root, givenVersion(1, 10, 15, 40), plannedGiven(2, 8, 10, 14))
	return root
}

// firstOnly is shippedPlan with only the first estimate, which names no plan.
func firstOnly(t *testing.T) string {
	t.Helper()
	root := shippedPlan(t)
	versions(t, root, givenVersion(1, 10, 15, 40))
	return root
}

// ideaWith gives estimate 1 an idea promoted to changes.
func ideaWith(t *testing.T, root, changes string) {
	t.Helper()
	i := newIdea(t, root, "Portal")
	write(t, root, i.Dir+"/summary.md", "---\ntitle: Portal\nstatus: promoted\nchanges: "+changes+"\n---\n")
	change(t, root, func(e *Estimate) { e.Idea = i.ID })
}

func compare(t *testing.T, root, plan string, days *int, loc *time.Location) Compared {
	t.Helper()
	before := outside(t, root)
	res, err := Compare(root, 1, plan, days, compareDay, loc)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(outside(t, root), before) {
		t.Error("compare changed a file outside estimates/")
	}
	if e := loaded(t, root); !reflect.DeepEqual(res.Estimate, e) {
		t.Errorf("result = %+v, saved %+v", res.Estimate, e)
	}
	return res
}

func comparison(t *testing.T, root string) Comparison {
	t.Helper()
	c := loaded(t, root).Comparison
	if c == nil {
		t.Fatal("no comparison")
	}
	return *c
}

func TestCompare(t *testing.T) {
	root := shippedPlan(t)
	before, was := tree(t, root), loaded(t, root)
	res := compare(t, root, "", nil, time.UTC)
	want := Comparison{Plan: portal, Compared: compareDay, Tickets: 3, ActiveDays: 6, Versions: []ComparedVersion{
		{Version: 1, From: "2001-03-01", To: "2001-03-30", Weekdays: 22},
		{Version: 2, From: "2001-03-05", To: "2001-03-30", Weekdays: 20},
	}}
	if got := comparison(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("comparison = %+v, want %+v", got, want)
	}
	if res.Plan != portal || !reflect.DeepEqual(res.Estimate.Versions, was.Versions) {
		t.Errorf("result = %+v", res)
	}
	after := tree(t, root)
	p := filepath.Join(root, filepath.FromSlash(recordPath))
	delete(before, p)
	delete(after, p)
	if !maps.Equal(before, after) {
		t.Error("another file than the record changed")
	}
	record := readFile(t, root, recordPath)
	for _, s := range []string{`"comparison": {`, `"compared": "2001-04-02"`, `"active_days": 6`} {
		if !strings.Contains(record, s) {
			t.Errorf("record lacks %s:\n%s", s, record)
		}
	}
	for _, s := range []string{`"days"`, `"added"`, `"removed"`} {
		if strings.Contains(record, s) {
			t.Errorf("record has %s:\n%s", s, record)
		}
	}
	compare(t, root, "", nil, time.UTC)
	if got := readFile(t, root, recordPath); got != record {
		t.Errorf("a second compare gave\n%s", got)
	}
}

// R9: days can be added later, and are kept.
func TestCompareDays(t *testing.T) {
	root := shippedPlan(t)
	compare(t, root, "", nil, time.UTC)
	for _, c := range []struct {
		days *int
		want int
	}{{ptr(12), 12}, {nil, 12}, {ptr(1), 1}, {ptr(10000), 10000}} {
		compare(t, root, "", c.days, time.UTC)
		if got := comparison(t, root); got.Days != c.want || got.ActiveDays != 6 {
			t.Errorf("--days %v: comparison = %+v", c.days, got)
		}
	}
}

// D5, D6.
func TestCompareTimes(t *testing.T) {
	second := ComparedVersion{Version: 2, From: "2001-03-05", To: "2001-03-30", Weekdays: 20}
	none1, none2 := ComparedVersion{Version: 1}, ComparedVersion{Version: 2}
	east := time.FixedZone("east", 2*60*60)
	// The plan starts, and the last build ships, late in the day.
	late := append(without(portal), "1 23 "+portal+": created")
	late = append(slices.DeleteFunc(late, func(l string) bool { return l == shipLog[6] }), "29 23 T-9003: "+shipLine)
	for _, c := range []struct {
		name   string
		log    []string
		loc    *time.Location
		want   []ComparedVersion
		active int
	}{
		{"no plan line", without(portal), time.UTC, []ComparedVersion{none1, second}, 6},
		{"a build with no created line", without("S-9002: created"), time.UTC, []ComparedVersion{none1, none2}, 0},
		{"a build with no ship line", without("S-9002: " + shipLine), time.UTC, []ComparedVersion{none1, none2}, 0},
		{"no log lines", nil, time.UTC, []ComparedVersion{none1, none2}, 0},
		{"the earliest created and the latest ship", append(slices.Clone(shipLog),
			"2 12 "+portal+": created", "12 12 S-9001: created",
			"13 12 S-9001: reopened to implement (a test failed)", "31 12 S-9001: "+shipLine), time.UTC,
			[]ComparedVersion{
				{Version: 1, From: "2001-03-01", To: "2001-03-31", Weekdays: 22},
				{Version: 2, From: "2001-03-05", To: "2001-03-31", Weekdays: 20},
			}, 9},
		{"days in UTC", late, time.UTC, []ComparedVersion{
			{Version: 1, From: "2001-03-01", To: "2001-03-29", Weekdays: 21},
			{Version: 2, From: "2001-03-05", To: "2001-03-29", Weekdays: 19},
		}, 6},
		{"days in another zone", late, east, []ComparedVersion{
			{Version: 1, From: "2001-03-02", To: "2001-03-30", Weekdays: 21},
			second,
		}, 6},
		{"a weekend", []string{
			"3 12 " + portal + ": created",
			"3 12 S-9001: created", "3 12 S-9002: created", "3 12 T-9003: created",
			"4 12 S-9001: " + shipLine, "4 12 S-9002: " + shipLine, "4 12 T-9003: " + shipLine,
		}, time.UTC, []ComparedVersion{
			{Version: 1, From: "2001-03-03", To: "2001-03-04", Weekdays: 1},
			{Version: 2, From: "2001-03-03", To: "2001-03-04", Weekdays: 1},
		}, 4},
		{"the plan recorded after the last ship", append(without(portal), "30 13 "+portal+": created"), time.UTC,
			[]ComparedVersion{none1, second}, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := shippedPlan(t)
			logged(t, root, c.log...)
			compare(t, root, "", nil, c.loc)
			got := comparison(t, root)
			if !reflect.DeepEqual(got.Versions, c.want) || got.ActiveDays != c.active {
				t.Errorf("comparison = %+v, want %+v and %d active days", got, c.want, c.active)
			}
		})
	}
}

func TestCompareWithNoLog(t *testing.T) {
	root := shippedPlan(t)
	if err := os.Remove(filepath.Join(root, "LOG.md")); err != nil {
		t.Fatal(err)
	}
	compare(t, root, "", nil, time.UTC)
	record := readFile(t, root, recordPath)
	for _, s := range []string{`"from": "2001`, `"to"`, `"active_days"`, `"weekdays": 0`} {
		if strings.Contains(record, s) {
			t.Errorf("record has %s:\n%s", s, record)
		}
	}
}

// R3, R11, R12: drafts are left out, and scope is today's tickets against each
// version's list.
func TestCompareScope(t *testing.T) {
	root := shippedPlan(t)
	draft := plannedGiven(3, 1, 2, 3)
	draft.GivenAt, draft.Hash = "", ""
	change(t, root, func(e *Estimate) { e.Versions = append(e.Versions, draft) })
	ticketIn(t, root, portal, "S-9004", "story", "repo: web", "supersedes: T-9003")
	ticketIn(t, root, portal, "E-9005", "epic")
	ticketIn(t, root, portal, "F-9006", "feature")
	shipBuilds(t, root, "web", "S-9004")
	logged(t, root, append(slices.Clone(shipLog), "7 12 S-9004: created", "30 12 S-9004: "+shipLine)...)

	res := compare(t, root, "", nil, time.UTC)
	got := comparison(t, root)
	if got.Tickets != 3 || len(got.Versions) != 2 {
		t.Fatalf("result = %+v, comparison %+v", res, got)
	}
	if v := got.Versions[0]; v.Added != nil || v.Removed != nil {
		t.Errorf("version 1 = %+v", v)
	}
	if v := got.Versions[1]; !slices.Equal(v.Added, []string{"S-9004"}) || !slices.Equal(v.Removed, []string{"T-9003"}) {
		t.Errorf("version 2 = %+v", v)
	}
}

// D2, D3.
func TestCompareFindsThePlan(t *testing.T) {
	const other = "4-other"
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, root string)
		plan  string // --plan
		kind  string // "" compares with portal
		has   []string
	}{
		{name: "named", plan: portal},
		{name: "no idea", kind: "EstimatePlan", has: []string{"no plan to compare with", "--plan <change>"}},
		{name: "an idea with one plan", setup: func(t *testing.T, root string) { ideaWith(t, root, portal) }},
		{name: "one plan listed twice", setup: func(t *testing.T, root string) { ideaWith(t, root, portal+", "+portal) }},
		{name: "one plan, named too", setup: func(t *testing.T, root string) { ideaWith(t, root, portal) }, plan: portal},
		{name: "one plan, another named", setup: func(t *testing.T, root string) { ideaWith(t, root, portal) }, plan: other,
			kind: "EstimatePlan", has: []string{`--plan "4-other"`, `plan "3-customer-portal"`, "leave --plan out"}},
		{name: "an idea with no plan", setup: func(t *testing.T, root string) { ideaWith(t, root, "") },
			kind: "EstimatePlan", has: []string{"--plan <change>"}},
		{name: "an idea with no plan, named", setup: func(t *testing.T, root string) { ideaWith(t, root, "") }, plan: portal},
		{name: "an idea with several", setup: func(t *testing.T, root string) { ideaWith(t, root, other+", "+portal) },
			kind: "EstimatePlan", has: []string{"--plan <change>"}},
		{name: "an idea with several, named", setup: func(t *testing.T, root string) { ideaWith(t, root, other+", "+portal) }, plan: portal},
		{name: "an unreadable idea", setup: func(t *testing.T, root string) { change(t, root, func(e *Estimate) { e.Idea = 7 }) },
			kind: "EstimateIdea", has: []string{"idea 7", "--plan <change>"}},
		{name: "an unreadable idea, named", setup: func(t *testing.T, root string) { change(t, root, func(e *Estimate) { e.Idea = 7 }) }, plan: portal},
		{name: "the saved plan, over the idea's", setup: func(t *testing.T, root string) {
			compare(t, root, portal, nil, time.UTC)
			ideaWith(t, root, other)
		}},
		{name: "the saved plan, another named", setup: func(t *testing.T, root string) { compare(t, root, portal, nil, time.UTC) },
			plan: other, kind: "EstimatePlan", has: []string{`--plan "4-other"`, "leave --plan out"}},
		{name: "the last version's plan, over the idea's and the saved one", setup: func(t *testing.T, root string) {
			ideaWith(t, root, other)
			change(t, root, func(e *Estimate) {
				e.Versions = append(e.Versions, plannedGiven(2, 1, 2, 3))
				e.Comparison = &Comparison{Plan: other, Compared: compareDay}
			})
		}},
		// A saved plan and an idea's count only while they are known plans.
		{name: "the idea's plan is gone", setup: func(t *testing.T, root string) { ideaWith(t, root, "9-gone") },
			kind: "EstimatePlan", has: []string{"no plan to compare with", "--plan <change>"}},
		{name: "the idea's plan is gone, named", setup: func(t *testing.T, root string) { ideaWith(t, root, "9-gone") }, plan: portal},
		{name: "the idea's change is a build", setup: func(t *testing.T, root string) { ideaWith(t, root, "S-9001") },
			kind: "EstimatePlan", has: []string{"--plan <change>"}},
		{name: "the idea's change is a build, named", setup: func(t *testing.T, root string) { ideaWith(t, root, "S-9001") }, plan: portal},
		{name: "the saved plan is gone", setup: savedPlan("9-gone"),
			kind: "EstimatePlan", has: []string{"no plan to compare with", "--plan <change>"}},
		{name: "the saved plan is gone, named", setup: savedPlan("9-gone"), plan: portal},
		{name: "the saved plan is gone, the idea's used", setup: func(t *testing.T, root string) {
			savedPlan("9-gone")(t, root)
			ideaWith(t, root, portal)
		}},
		{name: "the last version's plan is gone, another named", setup: func(t *testing.T, root string) {
			v := plannedGiven(2, 1, 2, 3)
			v.Plan = "9-gone"
			change(t, root, func(e *Estimate) { e.Versions = append(e.Versions, v) })
		}, plan: portal, kind: "EstimatePlan", has: []string{`for plan "9-gone"`, "leave --plan out"}},
		{name: "the last version's plan is gone", setup: func(t *testing.T, root string) {
			v := plannedGiven(2, 1, 2, 3)
			v.Plan = "9-gone"
			change(t, root, func(e *Estimate) { e.Versions = append(e.Versions, v) })
		}, kind: "EstimatePlan", has: []string{`"9-gone" isn't a known change`}},
		{name: "a draft's plan", setup: func(t *testing.T, root string) {
			draft := plannedGiven(2, 1, 2, 3)
			draft.GivenAt = ""
			change(t, root, func(e *Estimate) { e.Versions = append(e.Versions, draft) })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := firstOnly(t)
			if c.setup != nil {
				c.setup(t, root)
			}
			if c.kind != "" {
				noCompare(t, root, c.plan, c.kind, c.has...)
				return
			}
			compare(t, root, c.plan, nil, time.UTC)
			if got := comparison(t, root); got.Plan != portal {
				t.Errorf("plan = %q", got.Plan)
			}
		})
	}
}

// savedPlan gives estimate 1 a comparison with the plan name.
func savedPlan(name string) func(*testing.T, string) {
	return func(t *testing.T, root string) {
		t.Helper()
		change(t, root, func(e *Estimate) { e.Comparison = &Comparison{Plan: name, Compared: compareDay} })
	}
}

// noCompare checks that compare refuses and that nothing changed.
func noCompare(t *testing.T, root, plan, kind string, has ...string) {
	t.Helper()
	before := tree(t, root)
	_, err := Compare(root, 1, plan, nil, compareDay, time.UTC)
	wantRefusal(t, err, kind, append(has, "; ")...)
	if !maps.Equal(tree(t, root), before) {
		t.Error("a refusal changed the workspace")
	}
}

func TestCompareRefusals(t *testing.T) {
	ticketPath := "plan/specs/" + portal + "/tickets/S-9001.md"
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, root string)
		id    int // 0 is 1
		plan  string
		days  *int
		day   string // "" is compareDay
		kind  string
		has   []string
	}{
		{name: "unknown estimate", id: 9, kind: "EstimateNotFound", has: []string{"estimate 9"}},
		{name: "no days", days: ptr(0), kind: "EstimateDays", has: []string{"--days is 0", "1 to 10000"}},
		{name: "negative days", days: ptr(-3), kind: "EstimateDays", has: []string{"--days is -3"}},
		{name: "too many days", days: ptr(10001), kind: "EstimateDays", has: []string{"--days is 10001"}},
		{name: "bad date", day: "soon", kind: "EstimateDate", has: []string{`"soon"`}},
		{name: "no given version", setup: func(t *testing.T, root string) {
			change(t, root, func(e *Estimate) {
				for i := range e.Versions {
					e.Versions[i].GivenAt = ""
				}
			})
		}, kind: "EstimateNotGiven", has: []string{"estimate 1", "`daiku estimate give 1`"}},
		{name: "a given version with no range", setup: func(t *testing.T, root string) {
			change(t, root, func(e *Estimate) { e.Versions[1].Weekdays = nil })
		}, kind: "EstimateInvalid", has: []string{recordPath, "version 2", "restore the file"}},
		{name: "unknown change", setup: func(t *testing.T, root string) { versions(t, root, givenVersion(1, 1, 2, 3)) },
			plan: "9-nothing", kind: "EstimatePlan", has: []string{`"9-nothing"`, "known change"}},
		{name: "a build", setup: func(t *testing.T, root string) {
			versions(t, root, givenVersion(1, 1, 2, 3))
			write(t, root, "build/portal/changes/S-9001/note.md", "x")
		}, plan: "S-9001", kind: "EstimatePlan", has: []string{`"S-9001"`, "is a build"}},
		{name: "another plan than the version's", plan: "4-other", kind: "EstimatePlan", has: []string{`--plan "4-other"`}},
		{name: "no counted ticket", setup: func(t *testing.T, root string) {
			for _, id := range []string{"S-9001", "S-9002", "T-9003"} {
				ticketIn(t, root, portal, id, "epic")
			}
		}, kind: "EstimatePlan", has: []string{portal, "no ticket to count"}},
		{name: "unshipped tickets", setup: func(t *testing.T, root string) {
			recordChange(t, root, "S-9002", map[string]any{"loop": "build", "repos": []string{"portal"}, "gates": map[string]string{"ship": "in-progress"}})
			ticketIn(t, root, portal, "S-9004", "story", "repo: web") // no build
			ticketIn(t, root, portal, "S-9005", "story")              // no repo
			shipBuilds(t, root, "web", "S-9005")
		}, kind: "EstimateUnshipped", has: []string{portal, "S-9002, S-9004, S-9005", "supersede"}},
		{name: "broken ticket", setup: func(t *testing.T, root string) { write(t, root, ticketPath, "---\nid: S-9001\n") },
			kind: "EstimateTicket", has: []string{ticketPath}},
		{name: "broken state", setup: func(t *testing.T, root string) { write(t, root, "STATE.json", "{") },
			kind: "EstimateState", has: []string{"STATE.json"}},
		{name: "unreadable log", setup: func(t *testing.T, root string) { unreadableLog(t, root) },
			kind: "Io", has: []string{"LOG.md"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := shippedPlan(t)
			if c.setup != nil {
				c.setup(t, root)
			}
			id, day := c.id, c.day
			if id == 0 {
				id = 1
			}
			if day == "" {
				day = compareDay
			}
			before := tree(t, root)
			_, err := Compare(root, id, c.plan, c.days, day, time.UTC)
			wantRefusal(t, err, c.kind, append(c.has, "; ")...)
			if !maps.Equal(tree(t, root), before) {
				t.Error("a refusal changed the workspace")
			}
			if c.kind == "EstimateUnshipped" && strings.Contains(err.Error(), "S-9001") {
				t.Errorf("a shipped ticket is named: %v", err)
			}
		})
	}
}

func unreadableLog(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, "LOG.md")
	os.Remove(p)
	if err := os.Mkdir(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCompareOutsideAWorkspace(t *testing.T) {
	root := t.TempDir()
	_, err := Compare(root, 1, "", nil, compareDay, time.UTC)
	wantRefusal(t, err, "EstimateNoWorkspace", "daiku init")
	if got := tree(t, root); len(got) != 1 {
		t.Errorf("tree = %v", got)
	}
}

func TestCompareWithNoZone(t *testing.T) {
	root := shippedPlan(t)
	before := tree(t, root)
	_, err := Compare(root, 1, "", nil, compareDay, nil)
	wantRefusal(t, err, "EstimateDate", "time zone", "; ")
	if !maps.Equal(tree(t, root), before) {
		t.Error("a refusal changed the workspace")
	}
}

// R10: the old comparison stays.
func TestCompareAgainWithANewTicket(t *testing.T) {
	root := shippedPlan(t)
	compare(t, root, "", ptr(5), time.UTC)
	ticketIn(t, root, portal, "S-9004", "story", "repo: web")
	noCompare(t, root, "", "EstimateUnshipped", "S-9004")
	if got := comparison(t, root); got.Days != 5 {
		t.Errorf("comparison = %+v", got)
	}
}

func TestLaterCommandsKeepTheComparison(t *testing.T) {
	root := givenFirst(t)
	shipBuilds(t, root, "portal", "S-9001", "S-9002")
	shipBuilds(t, root, "web", "T-9003")
	compare(t, root, portal, ptr(5), time.UTC)
	want := comparison(t, root)
	revise(t, root, portal)
	set(t, root, Change{Days: ptr(8), Pieces: []Piece{signIn, pay}})
	write(t, root, planDoc, slotRe.ReplaceAllString(readFile(t, root, planDoc), "A booking page"))
	if res := give(t, root); res.Refused != nil {
		t.Fatalf("refused = %+v", res.Refused)
	}
	if got := comparison(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("comparison = %+v, want %+v", got, want)
	}
}

func wantReady(t *testing.T, root string, want ...int) {
	t.Helper()
	before := tree(t, root)
	if got := Ready(root); !slices.Equal(got, want) {
		t.Errorf("Ready = %v, want %v", got, want)
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("Ready changed the workspace")
	}
}

// another copies estimate 1 as estimate 2.
func another(t *testing.T, root string) {
	t.Helper()
	e := loaded(t, root)
	e.ID, e.Dir = 2, "estimates/2-again"
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(e.Dir)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
}

// D17.
func TestReady(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(t *testing.T, root string)
		want  []int
	}{
		{"one", nil, []int{1}},
		{"several", another, []int{1, 2}},
		{"compared", func(t *testing.T, root string) {
			another(t, root)
			compare(t, root, "", nil, time.UTC)
		}, []int{2}},
		{"only drafts", func(t *testing.T, root string) {
			change(t, root, func(e *Estimate) { e.Versions[0].GivenAt, e.Versions[1].GivenAt = "", "" })
		}, nil},
		{"a given version with no range", func(t *testing.T, root string) {
			change(t, root, func(e *Estimate) { e.Versions[0].Weekdays = nil })
		}, nil},
		{"the idea's plan", func(t *testing.T, root string) {
			versions(t, root, givenVersion(1, 1, 2, 3))
			ideaWith(t, root, portal)
		}, []int{1}},
		{"no plan", func(t *testing.T, root string) { versions(t, root, givenVersion(1, 1, 2, 3)) }, nil},
		{"an unreadable idea", func(t *testing.T, root string) {
			versions(t, root, givenVersion(1, 1, 2, 3))
			change(t, root, func(e *Estimate) { e.Idea = 7 })
		}, nil},
		{"not shipped", func(t *testing.T, root string) { ticketIn(t, root, portal, "S-9004", "story", "repo: web") }, nil},
		{"nothing to count", func(t *testing.T, root string) {
			for _, id := range []string{"S-9001", "S-9002", "T-9003"} {
				ticketIn(t, root, portal, id, "epic")
			}
		}, nil},
		{"an unknown plan", func(t *testing.T, root string) {
			change(t, root, func(e *Estimate) { e.Versions[1].Plan = "9-gone" })
		}, nil},
		{"the plan is a build", func(t *testing.T, root string) {
			recordChange(t, root, portal, map[string]any{"loop": "build", "repos": []string{"portal"}})
		}, nil},
		{"a broken estimate", func(t *testing.T, root string) {
			another(t, root)
			write(t, root, recordPath, "{")
		}, []int{2}},
		{"two folders with one id", func(t *testing.T, root string) {
			write(t, root, "estimates/1-twin/estimate.json", readFile(t, root, recordPath))
		}, nil},
		{"a broken ticket", func(t *testing.T, root string) { write(t, root, "plan/specs/4-other/tickets/S-9050.md", "---\n") }, nil},
		{"broken state", func(t *testing.T, root string) { write(t, root, "STATE.json", "{") }, nil},
		{"an unreadable log", unreadableLog, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := shippedPlan(t)
			if c.setup != nil {
				c.setup(t, root)
			}
			wantReady(t, root, c.want...)
		})
	}
}

func TestReadyWithNoEstimates(t *testing.T) {
	wantReady(t, newWorkspace(t))
	wantReady(t, t.TempDir())
}

// AC13, R10: a reopened ticket makes compare refuse too, and the old comparison
// stays.
func TestCompareAgainAfterAReopenedTicket(t *testing.T) {
	root := shippedPlan(t)
	compare(t, root, "", ptr(5), time.UTC)
	want := comparison(t, root)
	recordChange(t, root, "S-9002", map[string]any{"loop": "build", "repos": []string{"portal"}, "gates": map[string]string{"ship": "in-progress"}})
	noCompare(t, root, "", "EstimateUnshipped", "S-9002")
	if got := comparison(t, root); !reflect.DeepEqual(got, want) {
		t.Errorf("comparison = %+v, want %+v", got, want)
	}
}
