package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/views"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/estimate"
)

// estimateRoot is a scaffolded workspace, on a fixed day.
func estimateRoot(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	old := Env
	Env.Now = func() time.Time { return time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { Env = old })
	root := t.TempDir()
	if _, err := icm.Scaffold(root, icm.Options{}, "none"); err != nil {
		t.Fatal(err)
	}
	return root
}

// shippedRepo registers the repo portal with 12 finished builds, one a day.
func shippedRepo(t *testing.T, root string) {
	t.Helper()
	putFile(t, root, "REPOS.json", []byte(`{"repos": {"portal": {"remote": "git@example.com:x/portal.git", "defaultBranch": "main"}}}`))
	var changes []string
	log := "# Log\n"
	for i := range 12 {
		changes = append(changes, fmt.Sprintf(`"S-%d": {"loop": "build", "repos": ["portal"]}`, 9001+i))
		log += fmt.Sprintf("- 2001-03-%02dT12:00:00.000Z S-%d: ship → complete\n", i+1, 9001+i)
	}
	putFile(t, root, "STATE.json", []byte(`{"changes": {`+strings.Join(changes, ",")+`}}`))
	putFile(t, root, "LOG.md", []byte(log))
}

// estimateRun runs `daiku estimate <args>`, which must print no percentage.
func estimateRun(t *testing.T, root string, args ...string) (int, string, string) {
	t.Helper()
	code, out, errOut := runBoth(t, root, append([]string{"estimate"}, args...)...)
	if strings.Contains(out+errOut, "%") {
		t.Errorf("%q printed a percentage: %q, %q", args, out, errOut)
	}
	return code, out, errOut
}

func mustEstimate(t *testing.T, root string, args ...string) string {
	t.Helper()
	code, out, errOut := estimateRun(t, root, args...)
	if code != 0 || errOut != "" {
		t.Fatalf("daiku estimate %q = %d, %q, %q", args, code, out, errOut)
	}
	return out
}

func wantLines(t *testing.T, out string, lines ...string) {
	t.Helper()
	for _, l := range lines {
		if !strings.Contains("\n"+out, "\n"+l+"\n") {
			t.Errorf("no line %q in:\n%s", l, out)
		}
	}
}

func TestEstimateNewSetListShow(t *testing.T) {
	root := estimateRoot(t)
	out := mustEstimate(t, root, "new", "Customer portal")
	if want := "created room estimates/\ncreated estimate 1 Customer portal (estimates/1-customer-portal/)\n"; out != want {
		t.Errorf("new = %q, want %q", out, want)
	}
	if out := mustEstimate(t, root, "list"); out != "1 [draft] Customer portal: no range yet\n" {
		t.Errorf("list = %q", out)
	}
	wantLines(t, mustEstimate(t, root, "show", "1"), "status: draft", "idea: none", "repo: not set",
		"size: not set", "start: not set", "waits: none", "range: no range yet",
		"document: estimates/1-customer-portal/v1.md")

	wantLines(t, mustEstimate(t, root, "set", "1", "--days", "8"),
		"estimate 1: 4 to 16 days of work, most likely 8", "basis: judgment only",
		"history: none used", "document: estimates/1-customer-portal/v1.md")

	shippedRepo(t, root)
	out = mustEstimate(t, root, "set", "1", "--pieces", "5-10", "--start", "2026-02-02",
		"--days-per-week", "4", "--buffer", "2", "--wait", "Legal=review=3", "--wait", "Design=1")
	wantLines(t, out, "basis: past work, 12 finished builds", "history: repo portal (picked by daiku)")

	out = mustEstimate(t, root, "set", "1", "--range", "5/8/14", "--reason", "The client supplies the designs")
	wantLines(t, out, "estimate 1: 5 to 14 days of work, most likely 8", "basis: judgment only")
	if !strings.Contains(out, "\ncalculated: ") || !strings.Contains(out, "(past work, 12 finished builds)\n") {
		t.Errorf("no calculated range: %q", out)
	}

	out = mustEstimate(t, root, "show", "1")
	wantLines(t, out, "repo: portal (picked by daiku)", "size: 5 to 10 pieces", "days per week: 4",
		"start: 2026-02-02", "wait: Legal=review, 3 weekdays", "wait: Design, 1 weekday", "buffer: 2 days",
		"range: 5 to 14 days of work, most likely 8", "basis: judgment only",
		"your range: 5 to 14 days of work, most likely 8", "reason: The client supplies the designs",
		"the reader is told:", "  Based on judgment, not on past work.")
	if !strings.Contains(out, "calculated range: ") || !strings.Contains(out, "  About ") || strings.Contains(out, "**") {
		t.Errorf("show = %q", out)
	}
	doc := ideaFile(t, root, "estimates/1-customer-portal/v1.md")
	if strings.Contains(doc, "client supplies") || strings.Contains(doc, "%") || !strings.Contains(doc, "Based on judgment") {
		t.Errorf("document = %q", doc)
	}

	out = mustEstimate(t, root, "set", "1", "--repo", "portal", "--no-wait", "--no-start")
	wantLines(t, out, "history: repo portal",
		"dropped your range: the size or repo was named again; give --range and --reason to set it again")

	out = mustEstimate(t, root, "set", "1", "--no-repo", "--days", "3")
	wantLines(t, out, "history: none used")
}

func TestEstimateShowsAGivenDocument(t *testing.T) {
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal")
	record := filepath.Join(root, "estimates", "1-portal", "estimate.json")
	data := ideaFile(t, root, "estimates/1-portal/estimate.json")
	if err := os.WriteFile(record, []byte(strings.Replace(data, `"given_at": ""`, `"given_at": "2026-01-06"`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	wantLines(t, mustEstimate(t, root, "show", "1"), "status: given on 2026-01-06",
		"document: estimates/1-portal/v1.md (edited since it was given)")
	if out := mustEstimate(t, root, "list"); out != "1 [given] Portal: no range yet\n" {
		t.Errorf("list = %q", out)
	}
	if err := os.Remove(filepath.Join(root, "estimates", "1-portal", "v1.md")); err != nil {
		t.Fatal(err)
	}
	wantLines(t, mustEstimate(t, root, "show", "1"), "document: estimates/1-portal/v1.md (missing)")
}

func TestEstimateNewNamesEarlierOnes(t *testing.T) {
	root := estimateRoot(t)
	mustIdea(t, root, "new", "An idea")
	mustEstimate(t, root, "new", "First", "--idea", "1")
	out := mustEstimate(t, root, "new", "--idea", "1", "Second")
	want := "created estimate 2 Second (estimates/2-second/)\nidea 1 already has estimate 1 First\n"
	if out != want {
		t.Errorf("new = %q, want %q", out, want)
	}
}

func TestEstimateUnreadableRecords(t *testing.T) {
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal")
	putFile(t, root, "estimates/2-bad/estimate.json", []byte("{"))
	code, out, errOut := estimateRun(t, root, "list")
	if code != 0 || out != "1 [draft] Portal: no range yet\n" || !strings.HasPrefix(errOut, "warning: daiku: estimates/2-bad/estimate.json") {
		t.Errorf("list = %d, %q, %q", code, out, errOut)
	}
	_, out, errOut = estimateRun(t, root, "list", "--json")
	var list struct {
		Data     []views.EstimateRow `json:"data"`
		Warnings []string            `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(out), &list); err != nil || errOut != "" || len(list.Data) != 1 || len(list.Warnings) != 1 {
		t.Errorf("list --json = %q, %q, %v", out, errOut, err)
	}
	if code, out, errOut := estimateRun(t, root, "show", "2"); code != 1 || out != "" || !strings.Contains(errOut, "estimates/2-bad/estimate.json") {
		t.Errorf("show = %d, %q, %q", code, out, errOut)
	}
}

func TestEstimateRefusals(t *testing.T) {
	root := estimateRoot(t)
	shippedRepo(t, root)
	mustEstimate(t, root, "new", "Portal")
	mustEstimate(t, root, "set", "1", "--days", "8")
	for args, has := range map[string]string{
		"set":                                 "usage: daiku estimate set",
		"set 1 2 --days 3":                    `unexpected argument "2"`,
		"set x --days 3":                      "invalid id: x",
		"set 1 --frob":                        `unknown flag "--frob"`,
		"set 1 --days":                        "--days needs a value",
		"set 1 --days --buffer 1":             "--days needs a value",
		"set 1 --repo":                        "--repo needs a value",
		"set 1 --wait":                        "--wait needs a value",
		"set 1 --days 1.5":                    `--days "1.5" isn't a whole number`,
		"set 1 --pieces 5-":                   `--pieces "5-" isn't a whole number`,
		"set 1 --pieces a":                    `--pieces "a" isn't a whole number`,
		"set 1 --days-per-week two":           `--days-per-week "two" isn't a whole number`,
		"set 1 --buffer x":                    `--buffer "x" isn't a whole number`,
		"set 1 --range 1/2 --reason r":        `--range "1/2" isn't three whole numbers`,
		"set 1 --range 1/2/x --reason r":      `--range "1/2/x" isn't three whole numbers`,
		"set 1 --wait Legal":                  `--wait "Legal" has no "="`,
		"set 1 --wait Legal=x":                `--wait "Legal=x" doesn't end in a whole number`,
		"set 1 --days 1 --days 2":             "--days is given twice",
		"set 1 --no-wait --no-wait":           "--no-wait is given twice",
		"set 1 --pieces 2 --days 3":           "both sizes",
		"set 1 --repo portal --no-repo":       "contradict",
		"set 1 --start 2026-02-02 --no-start": "contradict",
		"set 1 --wait A=1 --no-wait":          "contradict",
		"set 1 --range 1/2/3":                 "has no reason",
		"set 1 --reason r":                    "has no range",
		"set 1 --pieces -5":                   "1 or more",
		"set 1 --json":                        `unknown flag "--json"`,
		"set 9 --days 1":                      "estimate 9 not found",
		"new":                                 "usage: daiku estimate new",
		"new a b":                             `unexpected argument "b"`,
		"new a --frob":                        `unknown flag "--frob"`,
		"new a --json":                        `unknown flag "--json"`,
		"new a --idea":                        "--idea needs a value",
		"new a --idea x":                      `--idea "x" isn't a whole number`,
		"new a --idea 0":                      `--idea "0"`,
		"new a --idea 1 --idea 2":             "--idea is given twice",
		"list extra":                          "usage: daiku estimate list",
		"list --frob":                         "usage: daiku estimate list",
		"show":                                "usage: daiku estimate show",
		"show 1 2":                            "usage: daiku estimate show",
		"show x":                              "invalid id: x",
		"give":                                "usage: daiku estimate give",
		"give 1 2":                            "usage: daiku estimate give",
		"give x":                              "invalid id: x",
		"give 1 --json":                       "usage: daiku estimate give",
		"give 9":                              "estimate 9 not found",
		"history extra":                       "usage: daiku estimate history",
		"export":                              "usage: daiku estimate export",
		"export 1 2":                          `unexpected argument "2"`,
		"export x":                            "invalid id: x",
		"export 9":                            "estimate 9 not found",
		"export 1 --frob":                     `unknown flag "--frob"`,
		"export 1 --json":                     `unknown flag "--json"`,
		"export 1 --out":                      "--out needs a value",
		"export 1 --out --frob":               "--out needs a value",
		"export 1 --out a.html --out b.html":  "--out is given twice",
		"export 1 --out page.pdf":             "--out page.pdf isn't the name of a page",
		"frob":                                `unknown verb "frob"`,
		"":                                    "daiku estimate set <id>",
	} {
		before := snapshot(t, root)
		code, out, errOut := estimateRun(t, root, strings.Fields(args)...)
		if code != 1 || out != "" || !strings.Contains(errOut, has) {
			t.Errorf("%q = %d, %q, %q; want %q", args, code, out, errOut, has)
		}
		if !mapsEqual(before, snapshot(t, root)) {
			t.Errorf("%q changed the workspace", args)
		}
	}
}

func TestEstimateJSONUsage(t *testing.T) {
	root := estimateRoot(t)
	for _, args := range [][]string{{}, {"show"}, {"show", "1", "2"}, {"show", "x"}, {"list", "extra"}, {"history", "extra"}} {
		code, out, errOut := estimateRun(t, root, append(args, "--json")...)
		if e := parse(t, out); code != 1 || errOut != "" || e.Error == nil || e.Error.Kind != "Usage" {
			t.Errorf("%q --json = %d, %q, %q; want a Usage error", args, code, out, errOut)
		}
	}
}

// The reads' JSON validates against the schemas, with and without a range.
func TestEstimateJSONMatchesItsSchemas(t *testing.T) {
	// Compiled first: the runs below change folder.
	list, show := compile(t, "Success_EstimateList.json"), compile(t, "Success_Estimate.json")
	root := estimateRoot(t)
	shippedRepo(t, root)
	check := func() {
		t.Helper()
		if err := validate(t, list, mustEstimate(t, root, "list", "--json")); err != nil {
			t.Errorf("list: %v", err)
		}
		out := mustEstimate(t, root, "show", "1", "--json")
		if err := validate(t, show, out); err != nil {
			t.Errorf("show: %v\n%s", err, out)
		}
	}
	mustEstimate(t, root, "new", "Portal")
	check()
	mustEstimate(t, root, "set", "1", "--pieces", "5-10", "--start", "2026-02-02", "--wait", "Legal=3")
	mustEstimate(t, root, "set", "1", "--range", "5/8/14", "--reason", "r")
	check()
	if args := []string{"estimate", "list", "--json"}; schemaFor(args) != "Success_EstimateList.json" ||
		schemaFor([]string{"estimate", "show", "1"}) != "Success_Estimate.json" {
		t.Error("schemaFor doesn't know estimate")
	}
}

func TestEstimateTextIsEscaped(t *testing.T) {
	root := estimateRoot(t)
	const hostile = "a\x1b[2J\nb\u202e"
	const shown = `a\x1b[2J\nb\u202e`
	mustEstimate(t, root, "new", "T\x1b\u202e")
	mustEstimate(t, root, "set", "1", "--days", "3", "--wait", hostile+"=1", "--range", "1/2/3", "--reason", hostile)
	out := mustEstimate(t, root, "show", "1")
	wantLines(t, out, `estimate 1: T\x1b\u202e`, "wait: "+shown+", 1 weekday", "reason: "+shown)
	if out := mustEstimate(t, root, "list"); !strings.Contains(out, `T\x1b\u202e`) || strings.Count(out, "\n") != 1 {
		t.Errorf("list = %q", out)
	}
}

func TestEstimateOutsideAWorkspace(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	for _, args := range []string{"new a", "set 1 --days 1", "give 1", "export 1", "export 1 --out page.html", "history", "list", "show 1", "compare 1", "list --json", "show 1 --json", "history --json"} {
		code, out, errOut := estimateRun(t, root, strings.Fields(args)...)
		if code != 1 || !strings.Contains(out+errOut, "not a daiku workspace") {
			t.Errorf("%q = %d, %q, %q", args, code, out, errOut)
		}
		if entries, _ := os.ReadDir(root); len(entries) != 0 {
			t.Fatalf("%q wrote %v", args, entries)
		}
	}
}

// fillIn replaces every slot of estimate 1's document with words, then adds more.
func fillIn(t *testing.T, root string, more ...string) {
	t.Helper()
	doc := ideaFile(t, root, "estimates/1-portal/v1.md")
	doc = regexp.MustCompile(`\[FILL IN:[^\]]*\]`).ReplaceAllString(doc, "Agreed")
	for _, l := range more {
		doc += l + "\n"
	}
	putFile(t, root, "estimates/1-portal/v1.md", []byte(doc))
}

// lineOf is the number of the line of estimate 1's document that is s.
func lineOf(t *testing.T, root, s string) int {
	t.Helper()
	for i, l := range strings.Split(ideaFile(t, root, "estimates/1-portal/v1.md"), "\n") {
		if l == s {
			return i + 1
		}
	}
	t.Fatalf("no line %q", s)
	return 0
}

func TestEstimateGiveRefusesAndListsEveryLine(t *testing.T) {
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal")
	mustEstimate(t, root, "set", "1", "--days", "8")
	fillIn(t, root, "See S-9001.", "Made with daiku \x1b[2J\u202e", "[FILL IN: half", "After the next phase.")
	before := snapshot(t, root)
	code, out, errOut := estimateRun(t, root, "give", "1")
	if code != 1 || out != "" {
		t.Fatalf("give = %d, %q, %q", code, out, errOut)
	}
	want := "daiku: estimate 1 isn't given: nothing is locked; fix these lines of estimates/1-portal/v1.md, then run `daiku estimate give 1` again\n" +
		fmt.Sprintf("line %d: a ticket id: See S-9001.\n", lineOf(t, root, "See S-9001.")) +
		fmt.Sprintf("line %d: the word daiku: Made with daiku \\x1b[2J\\u202e\n", lineOf(t, root, "Made with daiku \x1b[2J\u202e")) +
		fmt.Sprintf("line %d: a slot to fill in: [FILL IN: half\n", lineOf(t, root, "[FILL IN: half")) +
		fmt.Sprintf("warning: line %d: a word the reader may not know: After the next phase.\n", lineOf(t, root, "After the next phase."))
	if errOut != want {
		t.Errorf("stderr = %q\nwant %q", errOut, want)
	}
	if !mapsEqual(before, snapshot(t, root)) {
		t.Error("a refused give changed the workspace")
	}
}

func TestEstimateGiveWarnsAndLocks(t *testing.T) {
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal")
	mustEstimate(t, root, "set", "1", "--days", "8")
	fillIn(t, root, "After the next phase.")
	n := lineOf(t, root, "After the next phase.")
	code, out, errOut := estimateRun(t, root, "give", "1")
	wantOut := "estimate 1 given on 2026-01-05: version 1 is locked (estimates/1-portal/v1.md)\n"
	wantErr := fmt.Sprintf("warning: line %d: a word the reader may not know: After the next phase.\n", n)
	if code != 0 || out != wantOut || errOut != wantErr {
		t.Fatalf("give = %d, %q, %q", code, out, errOut)
	}
	wantLines(t, mustEstimate(t, root, "show", "1"), "status: given on 2026-01-05",
		"document: estimates/1-portal/v1.md (unchanged since it was given)")
	for _, args := range [][]string{{"give", "1"}, {"set", "1", "--days", "3"}} {
		if code, _, errOut := estimateRun(t, root, args...); code != 1 || !strings.Contains(errOut, "2026-01-05") {
			t.Errorf("%q = %d, %q", args, code, errOut)
		}
	}
}

func TestEstimateHistory(t *testing.T) {
	schema := compile(t, "Success_EstimateHistory.json") // before a run changes folder
	root := estimateRoot(t)
	if out := mustEstimate(t, root, "history"); out != "finished projects: none\nrepos: none\n" {
		t.Errorf("history = %q", out)
	}
	shippedRepo(t, root)
	putFile(t, root, "REPOS.json", []byte(`{"repos": {"portal": {"remote": "git@example.com:x/portal.git", "defaultBranch": "main"},
		"old": {"remote": "git@example.com:x/old.git", "defaultBranch": "main", "archived": true}}}`))
	putFile(t, root, "STATE.json", []byte(`{"changes": {
		"1-shop\u202e": {"loop": "plan"}, "2-blog": {"loop": "plan"},
		"S-9001": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}},
		"S-9002": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}},
		"S-9020": {"loop": "build", "repos": ["old"], "gates": {"ship": "complete"}}}}`))
	// U+202E is escaped when printed, and Windows allows it in a folder name.
	for plan, ids := range map[string][]string{"1-shop\u202e": {"S-9001", "S-9002"}, "2-blog": {"S-9020"}} {
		for _, id := range ids {
			putFile(t, root, "plan/specs/"+plan+"/tickets/"+id+".md",
				[]byte("---\nschema: 1\nid: "+id+"\ntype: story\ntitle: A piece\nstatus: ready\nrepo: portal\n---\n"))
		}
	}
	want := "finished projects:\n" +
		"  1-shop\\u202e: 2 tickets, 2 active days\n" +
		"  2-blog: 1 ticket, active days unknown\n" +
		"repos:\n" +
		"  old (archived): 0 finished builds over 0 active days, too few for a range\n" +
		"  portal: 2 finished builds over 2 active days, too few for a range\n"
	if out := mustEstimate(t, root, "history"); out != want {
		t.Errorf("history = %q\nwant %q", out, want)
	}
	out := mustEstimate(t, root, "history", "--json")
	if err := validate(t, schema, out); err != nil {
		t.Errorf("history: %v\n%s", err, out)
	}
	if !strings.Contains(out, `"activeDays": null`) {
		t.Errorf("unknown days aren't null: %s", out)
	}
}

const exportedHelp = "to save it as a PDF, open it in a browser, choose Print, then Save as PDF\n" +
	"turn off \"Headers and footers\" in the print window: they can show where the file is\n"

// draft is a workspace whose estimate 1 has a range and no slot left to fill.
func draft(t *testing.T, more ...string) string {
	t.Helper()
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal")
	mustEstimate(t, root, "set", "1", "--days", "8")
	fillIn(t, root, more...)
	return root
}

func TestEstimateExport(t *testing.T) {
	root := draft(t)
	out := mustEstimate(t, root, "export", "1")
	if want := "wrote estimates/1-portal/v1-final.html\n" + exportedHelp; out != want {
		t.Errorf("export = %q\nwant %q", out, want)
	}
	// U+202E is escaped when printed, and Windows allows it in a file name.
	out = mustEstimate(t, root, "export", "--out", "a\u202e.html", "1")
	if want := "wrote a\\u202e.html\n" + exportedHelp; out != want {
		t.Errorf("export --out = %q\nwant %q", out, want)
	}
	if page := ideaFile(t, root, "a\u202e.html"); page != ideaFile(t, root, "estimates/1-portal/v1-final.html") {
		t.Error("--out wrote a different page")
	}
}

func TestEstimateExportWarns(t *testing.T) {
	const link = "See [the notes](notes.md)."
	root := draft(t, "", "After the next phase.", "", link, "", strings.Repeat("word ", estimate.WordLimit))
	code, out, errOut := estimateRun(t, root, "export", "1")
	if code != 0 || out != "wrote estimates/1-portal/v1-final.html\n"+exportedHelp {
		t.Fatalf("export = %d, %q, %q", code, out, errOut)
	}
	want := regexp.QuoteMeta(fmt.Sprintf("warning: line %d: a word the reader may not know: \"After the next phase.\"\n", lineOf(t, root, "After the next phase."))+
		fmt.Sprintf("warning: line %d: a link that isn't http, https or mailto, so only its text is kept: \"%s\"\n", lineOf(t, root, link), link)) +
		`warning: the document has ([0-9]+) words, over the limit of 350; it may not fit one page\n`
	m := regexp.MustCompile("^" + want + "$").FindStringSubmatch(errOut)
	if m == nil {
		t.Fatalf("stderr = %q\nwant %q", errOut, want)
	}
	if n, _ := strconv.Atoi(m[1]); n <= estimate.WordLimit {
		t.Errorf("%d words is within the limit", n)
	}
}

func TestEstimateExportRefusesAndListsEveryLine(t *testing.T) {
	root := draft(t, "", "- Payments", "  - Refunds \x1b[2J\u202e", "", "See S-9001 after the next phase.")
	before := snapshot(t, root)
	code, out, errOut := estimateRun(t, root, "export", "1")
	nested, ticket := lineOf(t, root, "  - Refunds \x1b[2J\u202e"), lineOf(t, root, "See S-9001 after the next phase.")
	want := "daiku: estimate 1 isn't exported: nothing is written; fix these lines of estimates/1-portal/v1.md, then run `daiku estimate export 1` again\n" +
		fmt.Sprintf("line %d: a nested list: \"  - Refunds \\x1b[2J\\u202e\"\n", nested) +
		fmt.Sprintf("line %d: a ticket id: \"See S-9001 after the next phase.\"\n", ticket) +
		fmt.Sprintf("warning: line %d: a word the reader may not know: \"See S-9001 after the next phase.\"\n", ticket)
	if code != 1 || out != "" || errOut != want {
		t.Errorf("export = %d, %q, %q\nwant %q", code, out, errOut, want)
	}
	if !mapsEqual(before, snapshot(t, root)) {
		t.Error("a refused export changed the workspace")
	}
}

// A given estimate's text is locked, so the remedy is a new version.
func TestEstimateExportRefusesAGivenEstimate(t *testing.T) {
	root := draft(t, "", "- Payments", "  - Refunds")
	mustEstimate(t, root, "give", "1")
	before := snapshot(t, root)
	code, out, errOut := estimateRun(t, root, "export", "1")
	want := "daiku: estimate 1 isn't exported: nothing is written; these lines of estimates/1-portal/v1.md are locked, so start a new version with `daiku estimate revise 1 --reason <r>`\n" +
		fmt.Sprintf("line %d: a nested list: \"  - Refunds\"\n", lineOf(t, root, "  - Refunds"))
	if code != 1 || out != "" || errOut != want {
		t.Errorf("export = %d, %q, %q\nwant %q", code, out, errOut, want)
	}
	if !mapsEqual(before, snapshot(t, root)) {
		t.Error("a refused export changed the workspace")
	}
}

// Control characters in --out are escaped in every message that names it.
func TestEstimateExportEscapesOut(t *testing.T) {
	root := draft(t)
	const hostile, shown = "a\x1b\u202e", `a\x1b\u202e`
	putFile(t, root, "b\u202e.html", []byte("mine"))
	for _, c := range []struct{ out, has string }{
		{hostile + ".pdf", "--out " + shown + ".pdf isn't the name of a page"},
		{hostile + "/page.html", "--out " + shown + "/page.html: its folder"},
		{"b\u202e.html", `b\u202e.html was edited or isn't a page`},
	} {
		code, out, errOut := estimateRun(t, root, "export", "1", "--out", c.out)
		if code != 1 || out != "" || !strings.Contains(errOut, c.has) || strings.ContainsAny(errOut, "\x1b\u202e") {
			t.Errorf("--out %q = %d, %q, %q; want %q", c.out, code, out, errOut, c.has)
		}
	}
	code, out, errOut := estimateRun(t, root, "export", "1", "--out", "")
	want := "daiku estimate export: --out is empty; name a file that ends in .html (see daiku estimate export --help)\n"
	if code != 1 || out != "" || errOut != want {
		t.Errorf("--out \"\" = %d, %q, %q", code, out, errOut)
	}
}

// S-0071 AC21: in a git repo whose workspace is vcs none, export makes no commit
// and changes no file but the page.
func TestEstimateExportMakesNoCommit(t *testing.T) {
	root := draft(t)
	gitRepo(t, root)
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "before export")
	git(t, root, "status", "--porcelain") // refreshes .git/index, which git does on its own
	head := strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
	before := snapshot(t, root)
	if code, out, errOut := estimateRun(t, root, "export", "1"); code != 0 {
		t.Fatalf("export = %d, %q, %q", code, out, errOut)
	}
	const page = "estimates/1-portal/v1-final.html"
	after := snapshot(t, root)
	delete(after, filepath.Join(root, filepath.FromSlash(page)))
	if got := strings.TrimSpace(git(t, root, "rev-parse", "HEAD")); got != head {
		t.Errorf("HEAD moved from %s to %s", head, got)
	}
	if status := git(t, root, "status", "--porcelain"); status != "?? "+page+"\n" {
		t.Errorf("status = %q", status)
	}
	if !mapsEqual(before, after) {
		t.Error("export changed a file other than the page")
	}
}

// S-0071 AC20 and AC21: the same document and record make the same page under vcs
// git and none. Under vcs git, export makes no commit and changes nothing but the page.
func TestEstimateExportSamePageUnderBothVCS(t *testing.T) {
	const page = "estimates/1-portal/v1-final.html"
	pages := map[string]string{}
	for _, vcs := range []string{"none", "git"} {
		root := draft(t)
		var head string
		if vcs == "git" {
			gitRepo(t, root)
			settings := filepath.Join(root, ".daiku", "settings.json")
			data, err := os.ReadFile(settings)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(data), `"vcs": "none"`, `"vcs": "git"`, 1)
			if changed == string(data) {
				t.Fatalf("no vcs none to change in:\n%s", data)
			}
			if err := os.WriteFile(settings, []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, root, "add", "-A")
			git(t, root, "commit", "-q", "-m", "before export")
			head = strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
		}
		if code, out, errOut := estimateRun(t, root, "export", "1"); code != 0 {
			t.Fatalf("vcs %s: export = %d, %q, %q", vcs, code, out, errOut)
		}
		if vcs == "git" {
			if got := strings.TrimSpace(git(t, root, "rev-parse", "HEAD")); got != head {
				t.Errorf("HEAD moved from %s to %s", head, got)
			}
			if status := git(t, root, "status", "--porcelain"); status != "?? "+page+"\n" {
				t.Errorf("status = %q", status)
			}
		}
		pages[vcs] = ideaFile(t, root, page)
	}
	if pages["git"] != pages["none"] {
		t.Error("the page differs under vcs git")
	}
}

// planRoot is estimateRoot with the repo portal, an estimate titled title, and an
// approved plan of three tickets: two in portal, and one with no repo.
func planRoot(t *testing.T, title string) string {
	t.Helper()
	root := estimateRoot(t)
	shippedRepo(t, root)
	mustEstimate(t, root, "new", title)
	state := ideaFile(t, root, "STATE.json")
	putFile(t, root, "STATE.json", []byte(strings.Replace(state, `{"changes": {`, `{"changes": {"3-shop": {"loop": "plan", "gates": {"breakdown": "approved"}},`, 1)))
	for id, lines := range map[string]string{"S-9001": "repo: portal\n", "S-9002": "repo: portal\ndepends_on: [S-9001]\n", "S-9003": ""} {
		planFile(t, root, id, lines)
	}
	return root
}

func planFile(t *testing.T, root, id, lines string) {
	t.Helper()
	putFile(t, root, "plan/specs/3-shop/tickets/"+id+".md", []byte("---\nschema: 1\nid: "+id+"\ntype: story\ntitle: Work\nstatus: draft\n"+lines+"---\n"))
}

func TestEstimateReviseSetShow(t *testing.T) {
	root := planRoot(t, "Portal")
	out := mustEstimate(t, root, "revise", "1", "--plan", "3-shop", "--reason", "The work is planned")
	want := "estimate 1: version 2 (estimates/1-portal/v2.md)\n" +
		"plan: 3-shop, 3 tickets\n" +
		"  portal: 2 tickets, 12 finished builds over 12 active days, enough for a range\n" +
		"  no repo: 1 ticket\n" +
		"`daiku estimate set 1` will need --days <n>: past work can't give a range for every ticket\n"
	if out != want {
		t.Errorf("revise = %q\nwant %q", out, want)
	}
	wantLines(t, mustEstimate(t, root, "show", "1"), "plan: plan/specs/3-shop/", "size: 3 tickets",
		"pieces: none yet", "  1: 2026-01-05, not given", "  2: 2026-01-05, not given; reason: The work is planned")

	out = mustEstimate(t, root, "set", "1", "--days", "8")
	want = "estimate 1: 4 to 16 days of work, most likely 8\n" +
		"basis: judgment only\n" +
		"history: none used\n" +
		"pieces: none yet; name them with --piece \"<name>=<ticket>,<ticket>\"\n" +
		"document: estimates/1-portal/v2.md\n"
	if out != want {
		t.Errorf("set = %q\nwant %q", out, want)
	}

	// The name splits at the last "=", and ids may have spaces around them.
	out = mustEstimate(t, root, "set", "1", "--piece", "Sign=in= S-9001 , S-9002", "--piece", "Pay=S-9003")
	wantLines(t, out, "pieces:",
		"  Sign=in: about 1 to 3 weeks from when we start",
		"  Pay: about 1 to 4 weeks from when we start")

	out = mustEstimate(t, root, "show", "1")
	wantLines(t, out, "plan: plan/specs/3-shop/", "tickets:",
		"  S-9001 (portal): plan/specs/3-shop/tickets/S-9001.md",
		"  S-9003 (no repo): plan/specs/3-shop/tickets/S-9003.md",
		"size: 8 days of work", "pieces:",
		"  Sign=in (S-9001, S-9002): about 1 to 3 weeks from when we start",
		"  Pay (S-9003): about 1 to 4 weeks from when we start",
		"versions:", "document: estimates/1-portal/v2.md")
	if strings.Contains(out, "\nrepo: ") {
		t.Errorf("show of a planned version has a repo line: %q", out)
	}

	// With the third ticket in portal, past work covers the plan.
	planFile(t, root, "S-9003", "repo: portal\n")
	code, out, errOut := estimateRun(t, root, "set", "1")
	if code != 0 || !strings.HasPrefix(errOut, `warning: daiku: plan "3-shop" no longer matches version 2: tickets changed (S-9003)`) {
		t.Errorf("set = %d, %q, %q", code, out, errOut)
	}
	out = mustEstimate(t, root, "revise", "1", "--reason", "r", "--plan", "3-shop")
	if strings.Contains(out, "--days") {
		t.Errorf("revise = %q", out)
	}
	mustEstimate(t, root, "set", "1", "--piece", "All=S-9001,S-9002,S-9003")
	out = mustEstimate(t, root, "set", "1")
	wantLines(t, out, "basis: past work, 12 finished builds", "history: repo portal")
	// Its size is its tickets, since no days were given.
	wantLines(t, mustEstimate(t, root, "show", "1"), "size: 3 tickets")
	if out := mustEstimate(t, root, "set", "1", "--range", "1/2/3", "--reason", "r"); !strings.Contains(out, "(past work, 12 finished builds)\n") {
		t.Errorf("set = %q", out)
	}
}

func TestEstimateSetClearsDaysAndDropsARange(t *testing.T) {
	root := planRoot(t, "Portal")
	planFile(t, root, "S-9003", "repo: web\n")
	mustEstimate(t, root, "revise", "1", "--plan", "3-shop", "--reason", "r")
	mustEstimate(t, root, "set", "1", "--days", "8", "--range", "1/2/3", "--reason", "r")
	wantLines(t, mustEstimate(t, root, "set", "1", "--days", "8"),
		"dropped your range: --days was named again; give --range and --reason to set it again")

	// web ships enough for past work to cover the plan.
	var changes []string
	log := ideaFile(t, root, "LOG.md")
	for i := range 12 {
		changes = append(changes, fmt.Sprintf(`"S-%d": {"loop": "build", "repos": ["web"]},`, 9101+i))
		log += fmt.Sprintf("- 2001-03-%02dT12:00:00.000Z S-%d: ship → complete\n", i+1, 9101+i)
	}
	state := ideaFile(t, root, "STATE.json")
	putFile(t, root, "STATE.json", []byte(strings.Replace(state, `{"changes": {`, `{"changes": {`+strings.Join(changes, ""), 1)))
	putFile(t, root, "LOG.md", []byte(log))
	wantLines(t, mustEstimate(t, root, "set", "1"), "basis: past work, 24 finished builds", "history: repos portal, web",
		"cleared --days 8: every repo now has enough past work")
}

func TestEstimateReviseRefusals(t *testing.T) {
	root := planRoot(t, "Portal")
	before := snapshot(t, root)
	for _, c := range []struct {
		args []string
		has  string
	}{
		{[]string{"revise"}, "usage: daiku estimate revise"},
		{[]string{"revise", "x", "--reason", "r"}, "invalid id: x"},
		{[]string{"revise", "1"}, `the reason is ""`},
		{[]string{"revise", "1", "--reason", "r"}, "isn't given yet"},
		{[]string{"revise", "1", "--reason", "r", "--plan", ""}, "--plan is empty"},
		{[]string{"revise", "1", "--reason", "r", "--plan", "9-none"}, "isn't a known change"},
		{[]string{"revise", "1", "--reason", "r", "--plan", "3-shop", "--json"}, `unknown flag "--json"`},
		{[]string{"set", "1", "--piece", "Pay"}, `--piece "Pay" has no "="`},
		{[]string{"set", "1", "--days", "3", "--piece", "Pay=S-9001"}, "only a planned version has pieces"},
	} {
		code, out, errOut := estimateRun(t, root, c.args...)
		if code != 1 || out != "" || !strings.Contains(errOut, c.has) {
			t.Errorf("%q = %d, %q, %q; want %q", c.args, code, out, errOut, c.has)
		}
	}
	if !mapsEqual(before, snapshot(t, root)) {
		t.Error("a refusal changed the workspace")
	}
}

// A given estimate is revised, and a changed plan warns at give.
func TestEstimateReviseGiveAndExport(t *testing.T) {
	root := planRoot(t, "Portal")
	mustEstimate(t, root, "set", "1", "--days", "8")
	fillIn(t, root)
	mustEstimate(t, root, "give", "1")
	code, _, errOut := estimateRun(t, root, "set", "1", "--days", "3")
	if code != 1 || !strings.Contains(errOut, "start a new version with `daiku estimate revise 1 --reason <r>`") {
		t.Errorf("set = %d, %q", code, errOut)
	}
	if out := mustEstimate(t, root, "revise", "1", "--reason", "r"); out != "estimate 1: version 2 (estimates/1-portal/v2.md)\n" {
		t.Errorf("revise = %q", out)
	}
	mustEstimate(t, root, "revise", "1", "--reason", "r", "--plan", "3-shop")
	mustEstimate(t, root, "set", "1", "--days", "8", "--piece", "All=S-9001,S-9002,S-9003")
	const doc = "estimates/1-portal/v3.md"
	text := regexp.MustCompile(`\[FILL IN:[^\]]*\]`).ReplaceAllString(ideaFile(t, root, doc), "Words")
	putFile(t, root, doc, []byte(text+strings.Repeat("word ", estimate.PlannedWordLimit)+"\n"))
	code, out, errOut := estimateRun(t, root, "export", "1")
	if code != 0 || !regexp.MustCompile(`^warning: the document has [0-9]+ words, over the limit of 800; it may not fit two pages\n$`).MatchString(errOut) {
		t.Errorf("export = %d, %q, %q", code, out, errOut)
	}
	planFile(t, root, "S-9004", "repo: portal\n")
	code, out, errOut = estimateRun(t, root, "give", "1")
	if code != 0 || !strings.HasPrefix(errOut, `warning: daiku: plan "3-shop" no longer matches version 3: tickets added (S-9004)`) ||
		out != "estimate 1 given on 2026-01-05: version 3 is locked ("+doc+")\n" {
		t.Errorf("give = %d, %q, %q", code, out, errOut)
	}
}

// N5, AC29.
func TestEstimatePlannedTextIsEscaped(t *testing.T) {
	root := planRoot(t, "T\x1b\u202e")
	const hostile = "a\x1b[2J\nb\u202e"
	mustEstimate(t, root, "revise", "1", "--plan", "3-shop", "--reason", hostile)
	out := mustEstimate(t, root, "set", "1", "--days", "3", "--piece", "p\u202e=S-9001,S-9002,S-9003")
	wantLines(t, out, `  p\u202e: about 1 to 6 working days from when we start`)
	out = mustEstimate(t, root, "show", "1")
	wantLines(t, out, `  p\u202e (S-9001, S-9002, S-9003): about 1 to 6 working days from when we start`,
		`  2: 2026-01-05, not given; reason: a\x1b[2J\nb\u202e`)
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Errorf("show = %q", out)
	}
}

// S-0072 AC27: revise and set of a planned version write the same files under
// vcs git and none. Under git they make no commit, and the only changes are under
// estimates/.
func TestEstimateRevisePlannedMakesNoCommit(t *testing.T) {
	files := map[string]string{}
	for _, vcs := range []string{"none", "git"} {
		root := planRoot(t, "Portal")
		var head string
		if vcs == "git" {
			gitRepo(t, root)
			settings := filepath.Join(root, ".daiku", "settings.json")
			data, err := os.ReadFile(settings)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(data), `"vcs": "none"`, `"vcs": "git"`, 1)
			if changed == string(data) {
				t.Fatalf("no vcs none to change in:\n%s", data)
			}
			if err := os.WriteFile(settings, []byte(changed), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, root, "add", "-A")
			git(t, root, "commit", "-q", "-m", "before revise")
			head = strings.TrimSpace(git(t, root, "rev-parse", "HEAD"))
		}
		mustEstimate(t, root, "revise", "1", "--plan", "3-shop", "--reason", "The work is planned")
		mustEstimate(t, root, "set", "1", "--days", "8", "--piece", "All=S-9001,S-9002,S-9003")
		if vcs == "git" {
			if got := strings.TrimSpace(git(t, root, "rev-parse", "HEAD")); got != head {
				t.Errorf("HEAD moved from %s to %s", head, got)
			}
			// Porcelain lines start with a two-column status, so only the newline goes.
			for _, line := range strings.Split(strings.TrimRight(git(t, root, "status", "--porcelain"), "\n"), "\n") {
				if len(line) < 4 || !strings.HasPrefix(line[3:], "estimates/") {
					t.Errorf("status has a change outside estimates/: %q", line)
				}
			}
		}
		files[vcs] = ideaFile(t, root, "estimates/1-portal/v2.md") + ideaFile(t, root, "estimates/1-portal/estimate.json")
	}
	if files["git"] != files["none"] {
		t.Error("the files differ under vcs git")
	}
}

// S-0072 AC25: show and list of a planned version validate against their schemas,
// and each ticket and document path they give is a real file.
func TestEstimatePlannedJSONMatchesItsSchema(t *testing.T) {
	list, show := compile(t, "Success_EstimateList.json"), compile(t, "Success_Estimate.json")
	root := planRoot(t, "Portal")
	mustEstimate(t, root, "revise", "1", "--plan", "3-shop", "--reason", "The work is planned")
	mustEstimate(t, root, "set", "1", "--days", "8", "--piece", "Sign in=S-9001,S-9002", "--piece", "Pay=S-9003")
	out := mustEstimate(t, root, "show", "1", "--json")
	if err := validate(t, show, out); err != nil {
		t.Errorf("show: %v\n%s", err, out)
	}
	if err := validate(t, list, mustEstimate(t, root, "list", "--json")); err != nil {
		t.Errorf("list: %v", err)
	}
	var env struct {
		Data struct {
			Document string `json:"document"`
			Tickets  []struct {
				Path string `json:"path"`
			} `json:"tickets"`
			Pieces []struct {
				Name string `json:"name"`
			} `json:"pieces"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data.Tickets) != 3 || len(env.Data.Pieces) != 2 {
		t.Errorf("tickets = %d, pieces = %d", len(env.Data.Tickets), len(env.Data.Pieces))
	}
	for _, p := range append([]string{env.Data.Document}, func() []string {
		var out []string
		for _, tk := range env.Data.Tickets {
			out = append(out, tk.Path)
		}
		return out
	}()...) {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
			t.Errorf("link %s: %v", p, err)
		}
	}
}

// S-0072 AC16, R27: set has no flag for a date the person hopes for. --start is
// the day work begins, and that is all a date can be.
func TestEstimateSetHasNoFlagForAHopedForDate(t *testing.T) {
	root := planRoot(t, "Portal")
	for _, flag := range []string{"--finish", "--by", "--deadline", "--target", "--due", "--hope", "--until", "--finish-by"} {
		code, out, errOut := estimateRun(t, root, "set", "1", flag, "2027-03-01")
		if code != 1 || out != "" || !strings.Contains(errOut, `unknown flag "`+flag+`"`) {
			t.Errorf("%s = %d, %q, %q; want an unknown flag", flag, code, out, errOut)
		}
	}
}

// compareRoot is a workspace whose estimate 1 has a given first and planned
// version, and a plan of six shipped tickets: the sample in S-0073's design.
func compareRoot(t *testing.T) string {
	t.Helper()
	root := estimateRoot(t)
	Env.Now = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC) }
	mustEstimate(t, root, "new", "Portal")
	ids := []string{"S-9001", "S-9002", "S-9004", "S-9005", "S-9006", "S-9007"}
	changes := []string{`"3-customer-portal": {"loop": "plan", "gates": {"breakdown": "approved"}}`}
	log := "# Log\n- 2026-11-02T12:00:00.000Z 3-customer-portal: created\n"
	for _, id := range ids {
		putFile(t, root, "plan/specs/3-customer-portal/tickets/"+id+".md",
			[]byte("---\nschema: 1\nid: "+id+"\ntype: story\ntitle: Work\nstatus: draft\nrepo: portal\n---\n"))
		changes = append(changes, `"`+id+`": {"loop": "build", "repos": ["portal"], "gates": {"ship": "complete"}}`)
		log += "- 2026-11-09T12:00:00.000Z " + id + ": created\n"
	}
	// 13 active days: the first, these, and the ships.
	for _, day := range []int{10, 11, 12, 13, 16, 17, 18, 19, 20, 23, 24} {
		log += fmt.Sprintf("- 2026-11-%02dT12:00:00.000Z S-9001: implement → in-progress\n", day)
	}
	for _, id := range ids {
		log += "- 2026-11-30T12:00:00.000Z " + id + ": ship → complete\n"
	}
	putFile(t, root, "STATE.json", []byte(`{"changes": {`+strings.Join(changes, ",")+`}}`))
	putFile(t, root, "LOG.md", []byte(log))

	version := func(n int, given string, low, high int, basis forecast.Basis) estimate.Version {
		return estimate.Version{
			Version: n, Created: given, GivenAt: given, Hash: "x", Answers: estimate.Answers{DaysPerWeek: 5, Waits: []estimate.Wait{}},
			Calculated: &estimate.Calculated{Range: estimate.Range{Low: low, Likely: low, High: high}, Basis: basis},
			Weekdays:   &estimate.Range{Low: low, Likely: low, High: high},
		}
	}
	second := version(2, "2026-11-09", 8, 14, forecast.BasisHistory)
	second.Plan = "3-customer-portal"
	second.Samples = []estimate.RepoSample{{Repo: "portal", Tickets: 6, Sample: estimate.Sample{Shipped: 32}}}
	for _, id := range []string{"S-9001", "S-9002", "S-9003", "S-9004", "S-9005", "S-9006"} {
		second.Tickets = append(second.Tickets, estimate.PlanTicket{ID: id, Repo: "portal"})
	}
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Versions = []estimate.Version{version(1, "2026-11-02", 10, 40, forecast.BasisJudgment), second}
	})
	return root
}

const compareRecord = "estimates/1-portal/estimate.json"

func editRecord(t *testing.T, root string, edit func(*estimate.Estimate)) {
	t.Helper()
	e, err := estimate.Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	edit(&e)
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, root, compareRecord, data)
}

const comparedVersions = "version 1 (first estimate, given on 2026-11-02, judgment only)\n" +
	"  range: 10 to 40 weekdays from start to finish\n" +
	"  took: 21 weekdays, 2026-11-02 to 2026-11-30, inside the range\n" +
	"  scope: no ticket list was recorded\n" +
	"version 2 (made from the plan, given on 2026-11-09, past work, 32 finished builds)\n" +
	"  range: 8 to 14 weekdays from start to finish\n" +
	"  took: 16 weekdays, 2026-11-09 to 2026-11-30, longer than the range\n" +
	"  scope: added S-9007; removed S-9003\n"

// S-0073 R31, R32, AC4, AC11, AC24.
func TestEstimateCompare(t *testing.T) {
	// Compiled first: the runs below change folder.
	list, show := compile(t, "Success_EstimateList.json"), compile(t, "Success_Estimate.json")
	root := compareRoot(t)
	const row = "1 [given] Portal: 8 to 14 days of work, most likely 8 (past work, 32 finished builds)"
	wantLines(t, mustEstimate(t, root, "list"), row+", ready to compare")
	if out := mustEstimate(t, root, "list", "--json"); !strings.Contains(out, `"compareState": "ready"`) {
		t.Errorf("list --json = %s", out)
	}
	if out := mustEstimate(t, root, "show", "1"); strings.Contains(out, "compared with") {
		t.Errorf("show before compare = %s", out)
	}

	out := mustEstimate(t, root, "compare", "1")
	want := "estimate 1 compared with plan 3-customer-portal: 6 tickets, all shipped\n" +
		"days of work: not recorded; add them with `daiku estimate compare 1 --days <n>`\n" +
		comparedVersions +
		"later estimates learn from versions 1 and 2, using 13 active days from the log\n"
	if out != want {
		t.Errorf("compare = %q\nwant %q", out, want)
	}
	wantLines(t, mustEstimate(t, root, "list"), row+", compared")

	out = mustEstimate(t, root, "compare", "1", "--days", "12", "--plan", "3-customer-portal")
	want = "estimate 1 compared with plan 3-customer-portal: 6 tickets, all shipped\n" +
		"days of work: 12\n" + comparedVersions +
		"later estimates learn from versions 1 and 2, using 12 days of work you gave\n"
	if out != want {
		t.Errorf("compare --days = %q\nwant %q", out, want)
	}
	// show prints the same block.
	shown := mustEstimate(t, root, "show", "1")
	block := "\n" + want
	if !strings.HasSuffix(shown, block) {
		t.Errorf("show = %q\nwant it to end %q", shown, block)
	}
	out = mustEstimate(t, root, "show", "1", "--json")
	if !strings.Contains(out, `"compareState": "compared"`) || !strings.Contains(out, `"learnsFrom": "days"`) {
		t.Errorf("show --json = %s", out)
	}
	for args, schema := range map[string]*jsonschema.Schema{"show 1 --json": show, "list --json": list} {
		if err := validate(t, schema, mustEstimate(t, root, strings.Fields(args)...)); err != nil {
			t.Errorf("%s: %v", args, err)
		}
	}
}

// Singulars, a shorter result, times not recorded and nothing to learn from.
func TestEstimateCompareWording(t *testing.T) {
	root := compareRoot(t)
	for _, id := range []string{"S-9002", "S-9004", "S-9005", "S-9006", "S-9007"} {
		if err := os.Remove(filepath.Join(root, "plan", "specs", "3-customer-portal", "tickets", id+".md")); err != nil {
			t.Fatal(err)
		}
	}
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Versions = e.Versions[:1]
		e.Versions[0].Weekdays = &estimate.Range{Low: 1, Likely: 1, High: 1}
	})
	log := "- 2026-11-02T12:00:00.000Z 3-customer-portal: created\n" +
		"- 2026-11-02T12:00:00.000Z S-9001: created\n- 2026-11-02T13:00:00.000Z S-9001: ship → complete\n"
	putFile(t, root, "LOG.md", []byte(log))
	out := mustEstimate(t, root, "compare", "1", "--plan", "3-customer-portal")
	wantLines(t, out, "estimate 1 compared with plan 3-customer-portal: 1 ticket, all shipped",
		"  range: 1 weekday from start to finish",
		"  took: 1 weekday, 2026-11-02 to 2026-11-02, inside the range",
		"later estimates learn from version 1, using 1 active day from the log")
	wantLines(t, mustEstimate(t, root, "compare", "1", "--days", "1"),
		"days of work: 1", "later estimates learn from version 1, using 1 day of work you gave")

	editRecord(t, root, func(e *estimate.Estimate) {
		e.Versions[0].Weekdays = &estimate.Range{Low: 2, Likely: 3, High: 4}
	})
	wantLines(t, mustEstimate(t, root, "compare", "1"), "  took: 1 weekday, 2026-11-02 to 2026-11-02, shorter than the range")

	editRecord(t, root, func(e *estimate.Estimate) { e.Comparison = nil })
	putFile(t, root, "LOG.md", []byte("# Log\n"))
	wantLines(t, mustEstimate(t, root, "compare", "1", "--plan", "3-customer-portal"),
		"  took: not recorded",
		"later estimates learn nothing from it: no days of work are recorded, and the log gives no active days")
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Comparison.Days = 5
		e.Versions[0].Calculated.Likely = 0
	})
	wantLines(t, mustEstimate(t, root, "show", "1"), "later estimates learn nothing from it: a recorded number is below 1 or above 10000")
	// A hand-edited record can lack the ticket count, or hold too many days.
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Comparison.Tickets, e.Comparison.Days = 0, 10001
		e.Versions[0].Calculated.Likely = 5
	})
	wantLines(t, mustEstimate(t, root, "show", "1"), "estimate 1 compared with plan 3-customer-portal",
		"later estimates learn nothing from it: a recorded number is below 1 or above 10000")

	// A planned version whose tickets haven't changed.
	root = compareRoot(t)
	mustEstimate(t, root, "compare", "1")
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Comparison.Versions[1].Added, e.Comparison.Versions[1].Removed = nil, nil
	})
	wantLines(t, mustEstimate(t, root, "show", "1"), "  scope: no tickets added or removed")
}

func TestEstimateCompareRefusals(t *testing.T) {
	root := compareRoot(t)
	for _, c := range []struct{ args, want string }{
		{"compare", "daiku estimate compare <id>"},
		{"compare 1 2", `unexpected argument "2"`},
		{"compare x", "x"},
		{"compare 1 --json", `unknown flag "--json"; remove it`},
		{"compare 1 --days x", `--days "x" isn't a whole number`},
		{"compare 1 --days 0", "--days is 0"},
		{"compare 1 --days", "--days needs a value"},
		{"compare 1 --plan=x", "unknown flag"},
		{"compare 9", "estimate 9 not found"},
	} {
		before := ideaFile(t, root, compareRecord)
		code, out, errOut := estimateRun(t, root, strings.Fields(c.args)...)
		if code != 1 || out != "" || !strings.Contains(errOut, c.want) {
			t.Errorf("%q = %d, %q, %q; want %q", c.args, code, out, errOut, c.want)
		}
		if ideaFile(t, root, compareRecord) != before {
			t.Errorf("%q wrote the record", c.args)
		}
	}
	code, _, errOut := estimateRun(t, root, "compare", "1", "--plan", "")
	if code != 1 || !strings.Contains(errOut, "--plan is empty") {
		t.Errorf("empty --plan = %d, %q", code, errOut)
	}
}

// AC29.
func TestEstimateCompareTextIsEscaped(t *testing.T) {
	root := compareRoot(t)
	mustEstimate(t, root, "compare", "1")
	const hostile = "a\x1b[2J\nb\u202e"
	const shown = `a\x1b[2J\nb\u202e`
	editRecord(t, root, func(e *estimate.Estimate) {
		e.Versions[0].GivenAt = hostile
		c := e.Comparison
		c.Plan = hostile
		c.Versions[0].From, c.Versions[0].To = hostile, hostile
		c.Versions[1].Added, c.Versions[1].Removed = []string{hostile}, []string{hostile}
	})
	out := mustEstimate(t, root, "show", "1")
	wantLines(t, out, "estimate 1 compared with plan "+shown+": 6 tickets, all shipped",
		"version 1 (first estimate, given on "+shown+", judgment only)",
		"  took: 21 weekdays, "+shown+" to "+shown+", inside the range",
		"  scope: added "+shown+"; removed "+shown)
	if strings.ContainsAny(out, "\x1b\u202e") {
		t.Errorf("show = %q", out)
	}
}

// S-0073 D14, AC15, AC16, AC20: set and show tell the person, and only when the
// range in use is the corrected one.
func TestEstimateSaysAPastCorrection(t *testing.T) {
	// Compiled first: the runs below change folder.
	schema := compile(t, "Success_Estimate.json")
	root := estimateRoot(t)
	mustEstimate(t, root, "new", "Portal") // the past one, which editRecord writes
	mustEstimate(t, root, "new", "Next")
	past := func(likely, actual int, basis forecast.Basis) {
		t.Helper()
		editRecord(t, root, func(e *estimate.Estimate) {
			e.Versions[0].GivenAt, e.Versions[0].Hash = "2026-01-05", "x"
			e.Versions[0].Calculated = &estimate.Calculated{Range: estimate.Range{Low: likely, Likely: likely, High: likely}, Basis: basis}
			e.Versions[0].Weekdays = &estimate.Range{Low: likely, Likely: likely, High: likely}
			e.Comparison = &estimate.Comparison{Plan: "1-shop", Compared: "2026-01-05", Days: actual,
				Versions: []estimate.ComparedVersion{{Version: 1}}}
		})
	}
	check := func(line string, args ...string) {
		t.Helper()
		out := mustEstimate(t, root, args...)
		if line == "" {
			if strings.Contains(out, "past estimates") {
				t.Errorf("%q = %q", args, out)
			}
			return
		}
		wantLines(t, out, line)
	}
	const high = "past estimates ran high (1 compared, judgment only): most likely was 20 days before the correction"
	past(24, 12, forecast.BasisJudgment)
	check(high, "set", "2", "--days", "20")
	check(high, "show", "2")
	out := mustEstimate(t, root, "show", "2", "--json")
	if !strings.Contains(out, `"direction": "high"`) || !strings.Contains(out, `"count": 1`) {
		t.Errorf("show --json = %s", out)
	}
	if err := validate(t, schema, out); err != nil {
		t.Errorf("show: %v\n%s", err, out)
	}

	check("", "set", "2", "--range", "1/2/3", "--reason", "r")
	check("", "show", "2")
	if out := mustEstimate(t, root, "show", "2", "--json"); !strings.Contains(out, `"correction": null`) {
		t.Errorf("show --json = %s", out)
	}

	past(10, 30, forecast.BasisJudgment)
	const low = "past estimates ran low (1 compared, judgment only): most likely was 1 day before the correction"
	mustEstimate(t, root, "set", "2", "--days", "20") // the size drops the override
	check(low, "set", "2", "--days", "1")

	past(24, 12, forecast.BasisHistory)
	check("", "set", "2")
	shippedRepo(t, root)
	const work = "past estimates ran high (1 compared, past work): most likely was "
	if out := mustEstimate(t, root, "set", "2", "--pieces", "20"); !strings.Contains(out, "\n"+work) {
		t.Errorf("set = %q", out)
	}
}

// S-0073 R30, AC23: with ten or more compared estimates, no command, document
// or page prints a percentage or a share.
func TestEstimateWithTenComparedPrintsNoPercentage(t *testing.T) {
	root := compareRoot(t)
	mustEstimate(t, root, "compare", "1")
	record := ideaFile(t, root, compareRecord)
	for id := 2; id <= 10; id++ {
		putFile(t, root, fmt.Sprintf("estimates/%d-copy/estimate.json", id),
			[]byte(strings.Replace(record, `"id": 1`, fmt.Sprintf(`"id": %d`, id), 1)))
	}
	out := mustEstimate(t, root, "new", "Eleventh")
	if !strings.Contains(out, "estimate 11") {
		t.Fatalf("new = %q", out)
	}
	set := mustEstimate(t, root, "set", "11", "--days", "20")
	if !strings.Contains(set, "past estimates ran") || !strings.Contains(set, "(10 compared, judgment only)") {
		t.Errorf("set = %q, want the correction with 10 compared", set)
	}
	if doc := ideaFile(t, root, "estimates/11-eleventh/v1.md"); strings.Contains(doc, "%") || strings.Contains(doc, "compared") {
		t.Errorf("document = %q", doc)
	}
	for _, args := range [][]string{
		{"list"}, {"list", "--json"}, {"show", "1"}, {"show", "1", "--json"},
		{"show", "11"}, {"show", "11", "--json"}, {"compare", "2"},
	} {
		if code, _, errOut := estimateRun(t, root, args...); code != 0 {
			t.Errorf("%q = %d, %q", args, code, errOut)
		}
	}
	if code, out, errOut := runBoth(t, root, "status"); code != 0 || strings.Contains(out+errOut, "%") {
		t.Errorf("status = %d, %q, %q", code, out, errOut)
	}
}
