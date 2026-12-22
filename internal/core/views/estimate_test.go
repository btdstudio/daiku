package views

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/estimate"
)

// estimates is a workspace with one estimate, set to days of work when days is
// above 0.
func estimates(t *testing.T, days int) string {
	t.Helper()
	root := t.TempDir()
	if _, err := icm.Scaffold(root, icm.Options{}, "none"); err != nil {
		t.Fatal(err)
	}
	if _, err := estimate.New(root, "Portal", 0, "2026-01-05"); err != nil {
		t.Fatal(err)
	}
	if days > 0 {
		if _, err := estimate.Set(root, 1, estimate.Change{Days: &days}, time.UTC); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func marshal(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// markGiven marks the version in the record as given, with doc's hash.
func markGiven(t *testing.T, root, doc string) {
	t.Helper()
	data, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(root, "estimates", "1-portal", "estimate.json")
	old, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	given := strings.NewReplacer(`"given_at": ""`, `"given_at": "2026-01-06"`,
		`"hash": ""`, fmt.Sprintf(`"hash": "%x"`, sha256.Sum256(data))).Replace(string(old))
	if err := os.WriteFile(record, []byte(given), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestEstimateViewsOfADraftWithNoRange(t *testing.T) {
	root := estimates(t, 0)
	rows, warns, err := EstimateList(root, env.Env{})
	if err != nil || len(warns) != 0 {
		t.Fatal(warns, err)
	}
	want := `[{"id":1,"title":"Portal","status":"draft","range":null,"basis":null,"shipped":null,"compareState":null}]`
	if got := marshal(t, rows); got != want {
		t.Errorf("list = %s, want %s", got, want)
	}
	e, _, err := EstimateShow(root, env.Env{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	want = `{"id":1,"title":"Portal","status":"draft","range":null,"basis":null,"shipped":null,"compareState":null,` +
		`"idea":null,"version":1,"given":null,` +
		`"answers":{"repo":null,"repoChoice":null,"pieceCount":null,"days":null,"daysPerWeek":5,"start":null,"waits":[],"buffer":0},` +
		`"calculated":null,"correction":null,"override":null,"wording":null,"document":"estimates/1-portal/v1.md","documentState":null,` +
		`"plan":null,"tickets":[],"pieces":[],` +
		`"versions":[{"version":1,"created":"2026-01-05","reason":null,"given":null}],"comparison":null}`
	if got := marshal(t, e); got != want {
		t.Errorf("show = %s\nwant %s", got, want)
	}
}

func TestEstimateViewsOfARangeAndALock(t *testing.T) {
	root := estimates(t, 8)
	e, _, err := EstimateShow(root, env.Env{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	got := marshal(t, e)
	for _, has := range []string{
		`"range":{"low":4,"likely":8,"high":16}`, `"basis":"judgment"`, `"shipped":null`,
		`"calculated":{"low":4,"likely":8,"high":16,"basis":"judgment","shipped":null}`,
		`"days":8`, `"wording":"**About `,
	} {
		if !strings.Contains(got, has) {
			t.Errorf("show lacks %s: %s", has, got)
		}
	}

	doc := filepath.Join(root, "estimates", "1-portal", "v1.md")
	markGiven(t, root, doc)
	for _, step := range []struct {
		state string
		do    func() error
	}{
		{"unchanged", func() error { return nil }},
		{"edited", func() error { return os.WriteFile(doc, []byte("other\n"), 0o644) }},
		{"missing", func() error { return os.Remove(doc) }},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		e, _, err := EstimateShow(root, env.Env{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		if e.Status != "given" || e.Given == nil || *e.Given != "2026-01-06" || e.DocumentState == nil || *e.DocumentState != step.state {
			t.Errorf("%s: %s", step.state, marshal(t, e))
		}
	}
}

func TestEstimateHistoryViewNeverHasANullList(t *testing.T) {
	root := estimates(t, 0)
	e := env.Env{Now: func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }}
	h, warns, err := EstimateHistoryOf(root, e)
	if err != nil || len(warns) != 0 {
		t.Fatal(warns, err)
	}
	if got := marshal(t, h); got != `{"projects":[],"repos":[]}` {
		t.Errorf("history = %s", got)
	}
}

func TestEstimateHistoryViewOfUnknownDays(t *testing.T) {
	root := estimates(t, 0)
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("REPOS.json", `{"repos": {"portal": {"remote": "git@example.com:x/portal.git", "defaultBranch": "main"}}}`)
	write("STATE.json", `{"changes": {"1-shop": {"loop": "plan"}, "S-9001": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}}}}`)
	write("plan/specs/1-shop/tickets/S-9001.md", "---\nschema: 1\nid: S-9001\ntype: story\ntitle: A piece\nstatus: ready\nrepo: portal\n---\n")
	h, _, err := EstimateHistoryOf(root, env.Env{Now: time.Now})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"projects":[{"change":"1-shop","tickets":1,"activeDays":null}],` +
		`"repos":[{"repo":"portal","archived":false,"shipped":0,"activeDays":0,"enough":false}]}`
	if got := marshal(t, h); got != want {
		t.Errorf("history = %s\nwant %s", got, want)
	}
}

// plannedEstimate is a given first estimate, then a version from a plan of two
// tickets, one with no repo.
func plannedEstimate(t *testing.T) string {
	t.Helper()
	root := estimates(t, 8)
	markGiven(t, root, filepath.Join(root, "estimates", "1-portal", "v1.md"))
	write := func(rel, text string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("REPOS.json", `{"repos": {"portal": {"remote": "git@example.com:x/portal.git", "defaultBranch": "main"}}}`)
	write("STATE.json", `{"changes": {"1-shop": {"loop": "plan", "gates": {"breakdown": "approved"}}}}`)
	write("plan/specs/1-shop/tickets/S-9001.md", "---\nschema: 1\nid: S-9001\ntype: story\ntitle: A piece\nstatus: draft\nrepo: portal\n---\n")
	write("plan/specs/1-shop/tickets/S-9002.md", "---\nschema: 1\nid: S-9002\ntype: story\ntitle: Another\nstatus: draft\n---\n")
	if _, err := estimate.Revise(root, 1, "1-shop", "The work is planned", "2026-02-02", time.UTC); err != nil {
		t.Fatal(err)
	}
	return root
}

const (
	plannedTickets = `"plan":"1-shop","tickets":[` +
		`{"id":"S-9001","repo":"portal","path":"plan/specs/1-shop/tickets/S-9001.md"},` +
		`{"id":"S-9002","repo":null,"path":"plan/specs/1-shop/tickets/S-9002.md"}],`
	plannedVersions = `"versions":[{"version":1,"created":"2026-01-05","reason":null,"given":"2026-01-06"},` +
		`{"version":2,"created":"2026-02-02","reason":"The work is planned","given":null}],"comparison":null}`
)

func show(t *testing.T, root string) string {
	t.Helper()
	e, _, err := EstimateShow(root, env.Env{}, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range e.Tickets {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p.Path))); err != nil {
			t.Error(err)
		}
	}
	return marshal(t, e)
}

// R7, R29, AC25.
func TestEstimateViewsOfAPlannedVersion(t *testing.T) {
	root := plannedEstimate(t)
	want := plannedTickets + `"pieces":[],` + plannedVersions
	if got := show(t, root); !strings.HasSuffix(got, want) || !strings.Contains(got, `"range":null`) {
		t.Errorf("show = %s\nwant it to end %s", got, want)
	}

	set := func(c estimate.Change) {
		t.Helper()
		if _, err := estimate.Set(root, 1, c, time.UTC); err != nil {
			t.Fatal(err)
		}
	}
	days := 8
	set(estimate.Change{Days: &days, Pieces: []estimate.Piece{
		{Name: "Sign in", Tickets: []string{"S-9001"}}, {Name: "Pay", Tickets: []string{"S-9002"}}}})
	want = plannedTickets + `"pieces":[` +
		`{"name":"Sign in","tickets":["S-9001"],"weekdays":{"low":2,"high":8},"finish":null,"words":"about 1 to 2 weeks from when we start"},` +
		`{"name":"Pay","tickets":["S-9002"],"weekdays":{"low":4,"high":16},"finish":null,"words":"about 1 to 4 weeks from when we start"}],` +
		plannedVersions
	if got := show(t, root); !strings.HasSuffix(got, want) {
		t.Errorf("show = %s\nwant it to end %s", got, want)
	}

	start := "2027-01-04"
	set(estimate.Change{Start: &start})
	want = `"finish":{"low":"2027-01-05","high":"2027-01-13"},"words":"between the week of 4 January 2027 and the week of 11 January 2027"`
	if got := show(t, root); !strings.Contains(got, want) {
		t.Errorf("show = %s\nwant %s", got, want)
	}
}

// A planned range from past work says how many builds it used, calculated or not.
func TestEstimateViewsOfAPlannedRangeFromHistory(t *testing.T) {
	v := estimate.Version{Version: 2, Plan: "1-shop", Answers: estimate.Answers{DaysPerWeek: 5},
		Samples:    []estimate.RepoSample{{Repo: "portal", Sample: estimate.Sample{Shipped: 12}}, {Repo: "web", Sample: estimate.Sample{Shipped: 10}}},
		Calculated: &estimate.Calculated{Range: estimate.Range{Low: 1, Likely: 2, High: 3}, Basis: forecast.BasisHistory},
		Override:   &estimate.Override{Range: estimate.Range{Low: 4, Likely: 5, High: 6}, Reason: "r"},
		Weekdays:   &estimate.Range{Low: 4, Likely: 5, High: 6}}
	got := marshal(t, NewEstimate(estimate.Estimate{ID: 1, Versions: []estimate.Version{v}}))
	if want := `"calculated":{"low":1,"likely":2,"high":3,"basis":"history","shipped":22}`; !strings.Contains(got, want) {
		t.Errorf("view = %s, want %s", got, want)
	}
}

// S-0073 R31, R33: each compared version with its result and whether it teaches.
func TestEstimateViewsOfAComparison(t *testing.T) {
	version := func(n int, plan string, basis forecast.Basis) estimate.Version {
		v := estimate.Version{Version: n, Plan: plan, GivenAt: "2026-01-06", Answers: estimate.Answers{DaysPerWeek: 5},
			Calculated: &estimate.Calculated{Range: estimate.Range{Low: 1, Likely: 2, High: 3}, Basis: basis},
			Weekdays:   &estimate.Range{Low: 8, Likely: 10, High: 14}}
		if basis == forecast.BasisHistory {
			v.Samples = []estimate.RepoSample{{Repo: "portal", Sample: estimate.Sample{Shipped: 12}}}
		}
		return v
	}
	e := estimate.Estimate{ID: 1, Versions: []estimate.Version{
		version(1, "", forecast.BasisJudgment), version(2, "1-shop", forecast.BasisHistory), version(3, "1-shop", forecast.BasisHistory),
		version(4, "1-shop", forecast.BasisHistory),
	}, Comparison: &estimate.Comparison{Plan: "1-shop", Compared: "2026-03-02", ActiveDays: 6, Versions: []estimate.ComparedVersion{
		{Version: 1},
		{Version: 2, From: "2026-01-06", To: "2026-01-14", Weekdays: 7, Added: []string{"S-9002"}},
		{Version: 3, From: "2026-01-06", To: "2026-01-15", Weekdays: 8},
		{Version: 4, From: "2026-01-06", To: "2026-02-02", Weekdays: 20, Removed: []string{"S-9001"}},
	}}}
	compared := func(n int, plan, basis, shipped, times, scope string, teaches bool) string {
		return fmt.Sprintf(`{"version":%d,"plan":%s,"given":"2026-01-06","basis":%q,"shipped":%s,"range":{"low":8,"high":14},%s,"scope":%s,"teaches":%t}`,
			n, plan, basis, shipped, times, scope, teaches)
	}
	times := func(to string, n int, result string) string {
		return fmt.Sprintf(`"from":"2026-01-06","to":%q,"weekdays":%d,"result":%q`, to, n, result)
	}
	want := `"comparison":{"plan":"1-shop","compared":"2026-03-02","tickets":null,"days":null,"activeDays":6,"learnsFrom":"activeDays","versions":[` +
		strings.Join([]string{
			compared(1, "null", "judgment", "null", `"from":null,"to":null,"weekdays":null,"result":null`, "null", true),
			compared(2, `"1-shop"`, "history", "12", times("2026-01-14", 7, "shorter"), `{"added":["S-9002"],"removed":[]}`, true),
			compared(3, `"1-shop"`, "history", "12", times("2026-01-15", 8, "inside"), `{"added":[],"removed":[]}`, false),
			compared(4, `"1-shop"`, "history", "12", times("2026-02-02", 20, "longer"), `{"added":[],"removed":["S-9001"]}`, false),
		}, ",") + `]}`
	got := NewEstimate(e)
	if s := marshal(t, got); !strings.Contains(s, `"compareState":"compared"`) || !strings.HasSuffix(s, want+"}") {
		t.Errorf("view = %s\nwant it to end %s", s, want)
	}

	e.Comparison.Tickets = 2
	if c := NewEstimate(e).Comparison; c.Tickets == nil || *c.Tickets != 2 {
		t.Errorf("comparison = %s", marshal(t, c))
	}

	// The high end is inside, and days of work are what teaches when given.
	e.Comparison.Days, e.Comparison.Versions[3].Weekdays = 4, 14
	c := NewEstimate(e).Comparison
	if *c.Versions[3].Result != "inside" || *c.Days != 4 || *c.LearnsFrom != "days" {
		t.Errorf("comparison = %s", marshal(t, c))
	}
	e.Comparison.Days, e.Comparison.ActiveDays = 0, 0
	if c = NewEstimate(e).Comparison; c.LearnsFrom != nil || c.ActiveDays != nil || c.Versions[0].Teaches {
		t.Errorf("comparison = %s", marshal(t, c))
	}
}

// S-0073 R32: list and show say whether an estimate is ready or compared.
func TestEstimateViewsSayWhetherToCompare(t *testing.T) {
	root := plannedEstimate(t)
	state := func(want string) {
		t.Helper()
		rows, _, err := EstimateList(root, env.Env{})
		if err != nil {
			t.Fatal(err)
		}
		e, _, err := EstimateShow(root, env.Env{}, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []*string{rows[0].CompareState, e.CompareState} {
			if got == nil && want != "" || got != nil && *got != want {
				t.Errorf("compareState = %s / %s, want %q", marshal(t, rows), marshal(t, e.CompareState), want)
			}
		}
	}
	state("")
	ticket := "plan/specs/1-shop/tickets/S-9002.md"
	for rel, text := range map[string]string{
		ticket: "---\nschema: 1\nid: S-9002\ntype: story\ntitle: Another\nstatus: draft\nrepo: portal\n---\n",
		"STATE.json": `{"changes": {"1-shop": {"loop": "plan", "gates": {"breakdown": "approved"}},` +
			`"S-9001": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}},` +
			`"S-9002": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}}}}`,
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(rel)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	state("ready")
	if _, err := estimate.Compare(root, 1, "", nil, "2026-03-02", time.UTC); err != nil {
		t.Fatal(err)
	}
	state("compared")
}

// S-0073 R27, R28: the correction is shown only when the range in use is the
// corrected one.
func TestEstimateViewsOfACorrection(t *testing.T) {
	v := estimate.Version{Version: 1, Answers: estimate.Answers{DaysPerWeek: 5},
		Calculated: &estimate.Calculated{Range: estimate.Range{Low: 7, Likely: 14, High: 29}, Basis: forecast.BasisJudgment},
		Correction: &estimate.Correction{Likely: 20, From: []estimate.Lesson{{Actual: 12, Likely: 24}, {Actual: 30, Likely: 24}, {Actual: 12, Likely: 24}}},
		Weekdays:   &estimate.Range{Low: 7, Likely: 14, High: 29}}
	view := func() string {
		return marshal(t, NewEstimate(estimate.Estimate{ID: 1, Versions: []estimate.Version{v}}))
	}
	if got, want := view(), `"correction":{"direction":"high","count":3,"likely":20}`; !strings.Contains(got, want) {
		t.Errorf("view = %s, want %s", got, want)
	}
	v.Correction.From = []estimate.Lesson{{Actual: 30, Likely: 24}}
	if got, want := view(), `"correction":{"direction":"low","count":1,"likely":20}`; !strings.Contains(got, want) {
		t.Errorf("view = %s, want %s", got, want)
	}
	v.Override = &estimate.Override{Range: estimate.Range{Low: 1, Likely: 2, High: 3}, Reason: "r"}
	if got := view(); !strings.Contains(got, `"correction":null`) {
		t.Errorf("view = %s", got)
	}
}
