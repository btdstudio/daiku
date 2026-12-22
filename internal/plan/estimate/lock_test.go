package estimate

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestHashReadsCRLFAsLF(t *testing.T) {
	// sha256 of "a\nb\n".
	const want = "911169ddaaf146aff539f58c26c489af3b892dff0fe283c1c264c65ae5aa59a2"
	lf, crlf := hashOf([]byte("a\nb\n")), hashOf([]byte("a\r\nb\r\n"))
	if lf != want || lf != crlf || lf == hashOf([]byte("a\nb")) || lf == hashOf([]byte("a\rb\r")) {
		t.Errorf("hashes = %s, %s", lf, crlf)
	}
	if got := hashOf(nil); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("hash of nothing = %s", got)
	}
}

func TestCheckDocument(t *testing.T) {
	root := newWorkspace(t)
	e := newEstimate(t, root, "Portal", 0).Estimate
	v := e.Versions[0]
	doc := readFile(t, root, docPath)
	v.Hash = hashOf([]byte(doc))
	check := func(want DocState) {
		t.Helper()
		got, err := CheckDocument(root, e, v)
		if err != nil || got != want {
			t.Errorf("got %q, %v, want %q", got, err, want)
		}
	}
	if got := e.Document(v); got != docPath {
		t.Errorf("Document = %q", got)
	}
	check(Unchanged)
	write(t, root, docPath, crlf(doc))
	check(Unchanged)
	write(t, root, docPath, doc+" ")
	check(Edited)
	p := filepath.Join(root, filepath.FromSlash(docPath))
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	check(Missing)

	outside := filepath.Join(t.TempDir(), "v1.md")
	if err := os.WriteFile(outside, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, p)
	_, err := CheckDocument(root, e, v)
	wantRefusal(t, err, "EstimatePath", "symlink", "; ")
}

var slotRe = regexp.MustCompile(`\[FILL IN:[^\]]*\]`)

// filled is a workspace whose estimate has a range and the shipped template
// filled in the way a client would read it.
func filled(t *testing.T) string {
	t.Helper()
	root := setUp(t)
	set(t, root, Change{Days: ptr(8), Start: ptr("2027-01-04")})
	write(t, root, docPath, slotRe.ReplaceAllString(readFile(t, root, docPath), "A booking page for members of the club"))
	return root
}

// add appends lines to the document, and returns the number of the first one.
func add(t *testing.T, root string, lines ...string) int {
	t.Helper()
	doc := readFile(t, root, docPath)
	write(t, root, docPath, doc+strings.Join(lines, "\n")+"\n")
	return strings.Count(doc, "\n") + 1
}

func give(t *testing.T, root string) GiveResult {
	t.Helper()
	res, err := Give(root, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// notGiven checks that res is a refusal and that nothing changed since before.
func notGiven(t *testing.T, root string, before map[string]string, res GiveResult) {
	t.Helper()
	if len(res.Refused) == 0 || res.Estimate.Versions[0].GivenAt != "" || res.Estimate.Versions[0].Hash != "" {
		t.Errorf("result = %+v", res)
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("a refusal changed the workspace")
	}
}

func TestGiveLocksTheFilledTemplate(t *testing.T) {
	root := filled(t)
	doc := readFile(t, root, docPath)
	if !strings.Contains(doc, "<!-- daiku:answer (daiku") {
		t.Fatal("the markers no longer name daiku")
	}
	before := tree(t, root)
	res := give(t, root)
	if res.Refused != nil || res.Warned != nil {
		t.Fatalf("refused = %+v, warned = %+v", res.Refused, res.Warned)
	}
	v := version(t, root)
	if v.GivenAt != today || v.Hash != hashOf([]byte(doc)) || !reflect.DeepEqual(res.Estimate.Versions[0], v) {
		t.Errorf("version = %+v", v)
	}
	after := tree(t, root)
	record := filepath.Join(root, filepath.FromSlash(recordPath))
	delete(before, record)
	delete(after, record)
	if !maps.Equal(before, after) {
		t.Error("another workspace file changed")
	}

	refused(t, root, Change{Days: ptr(1)}, "EstimateGiven", "locked", "`daiku estimate revise 1 --reason <r>`")
	locked := tree(t, root)
	_, err := Give(root, 1, today)
	wantRefusal(t, err, "EstimateGiven", "already given", today, "; ", "`daiku estimate revise 1 --reason <r>`")
	if !maps.Equal(tree(t, root), locked) {
		t.Error("a second give changed the workspace")
	}

	e := res.Estimate
	for _, c := range []struct {
		doc  string
		want DocState
	}{{crlf(doc), Unchanged}, {doc + "One more line.\n", Edited}} {
		write(t, root, docPath, c.doc)
		if got, err := CheckDocument(root, e, v); err != nil || got != c.want {
			t.Errorf("got %q, %v, want %q", got, err, c.want)
		}
	}
}

func TestGiveLocksACRLFDocument(t *testing.T) {
	root := filled(t)
	doc := readFile(t, root, docPath)
	write(t, root, docPath, crlf(doc))
	if res := give(t, root); res.Refused != nil || res.Warned != nil {
		t.Fatalf("result = %+v", res)
	}
	if v := version(t, root); v.Hash != hashOf([]byte(doc)) {
		t.Errorf("hash = %s", v.Hash)
	}
}

func TestGiveRefuses(t *testing.T) {
	for _, c := range []struct{ line, kind string }{
		{"See S-9001.", FindingTicket},
		{"(N-90012)", FindingTicket},
		{"[the plan](https://example.com/S-9001/notes)", FindingTicket},
		{"Covers T-9002 next.", FindingTicket},
		{"Covers E-9003.", FindingTicket},
		{"Covers X-9004.", FindingTicket},
		{"_X-PROJ-9005_", FindingTicket},
		{"Made with daiku.", FindingDaiku},
		{"DAIKU", FindingDaiku},
		{"See .Daiku/active", FindingDaiku},
		{"_daiku_", FindingDaiku},
		{"<!-- ask daiku -->", FindingDaiku},
		{"[FILL IN: the date]", FindingSlot},
		{"FILL IN: half edited]", FindingSlot},
		{"    [FILL IN", FindingSlot},
	} {
		t.Run(c.line, func(t *testing.T) {
			root := filled(t)
			ids(t, root)
			n := add(t, root, c.line)
			before := tree(t, root)
			res := give(t, root)
			want := []Finding{{n, c.kind, c.line}}
			if !reflect.DeepEqual(res.Refused, want) || res.Warned != nil {
				t.Errorf("refused = %+v, warned = %+v, want %+v", res.Refused, res.Warned, want)
			}
			notGiven(t, root, before, res)
		})
	}
}

// ids adds tickets the pattern alone doesn't know: planned, pulled and a build.
func ids(t *testing.T, root string) {
	t.Helper()
	write(t, root, "plan/specs/1-portal/tickets/T-9002.md", "a task\n")
	write(t, root, "plan/specs/1-portal/tickets/E-9003.md", "not even a ticket\n")
	write(t, root, "plan/specs/1-portal/tickets/notes.md", "a booking page\n")
	write(t, root, "build/tickets/X-9004.md", "pulled\n")
	write(t, root, "STATE.json", `{"changes": {"X-PROJ-9005": {"loop": "build"}, "1-portal": {"loop": "plan"}}}`)
}

func TestGivePasses(t *testing.T) {
	root := filled(t)
	ids(t, root)
	add(t, root,
		"An X-ray viewer, T-90020 and X-90041 are not ids here.",
		"The 1-portal page. S-901 and BUS-9001 too.",
		"daikus and Kodaiku are other words. Please fill in the form. Fill In.",
		"Gateway, phased, roomy, classroom and ticketing are fine.")
	if res := give(t, root); res.Refused != nil || res.Warned != nil {
		t.Errorf("refused = %+v, warned = %+v", res.Refused, res.Warned)
	}
}

func TestGiveWarnsAndStillLocks(t *testing.T) {
	root := filled(t)
	lines := []string{"One Gate.", "Two phases", "the intake", "a BREAKDOWN", "tickets, rooms and gates", "plain", "Room"}
	n := add(t, root, lines...)
	res := give(t, root)
	var want []Finding
	for i, l := range lines {
		if l != "plain" {
			want = append(want, Finding{n + i, FindingWord, l})
		}
	}
	if res.Refused != nil || !reflect.DeepEqual(res.Warned, want) {
		t.Errorf("refused = %+v, warned = %+v, want %+v", res.Refused, res.Warned, want)
	}
	if v := version(t, root); v.GivenAt != today {
		t.Errorf("version = %+v", v)
	}
}

func TestGiveListsEveryLine(t *testing.T) {
	root := filled(t)
	n := add(t, root,
		"<!-- an open comment",
		"[FILL IN: daiku phase for S-9001 and N-9002]",
		"nothing wrong",
		"the next gate",
		"daiku again")
	write(t, root, docPath, crlf(readFile(t, root, docPath)))
	before := tree(t, root)
	res := give(t, root)
	all := "[FILL IN: daiku phase for S-9001 and N-9002]"
	want := []Finding{{n + 1, FindingTicket, all}, {n + 1, FindingDaiku, all}, {n + 1, FindingSlot, all}, {n + 4, FindingDaiku, "daiku again"}}
	warned := []Finding{{n + 1, FindingWord, all}, {n + 3, FindingWord, "the next gate"}}
	if !reflect.DeepEqual(res.Refused, want) || !reflect.DeepEqual(res.Warned, warned) {
		t.Errorf("refused = %+v\nwarned = %+v", res.Refused, res.Warned)
	}
	notGiven(t, root, before, res)
}

func TestGiveWithNoStateFilePlanOrBuild(t *testing.T) {
	root := filled(t)
	for _, name := range []string{"STATE.json", "LOG.md", "plan", "build"} {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	if res := give(t, root); res.Refused != nil {
		t.Errorf("refused = %+v", res.Refused)
	}
}

// cannotGive checks that Give fails and that nothing changed.
func cannotGive(t *testing.T, root string, id int, date, kind string, has ...string) {
	t.Helper()
	before := tree(t, root)
	_, err := Give(root, id, date)
	wantRefusal(t, err, kind, append(has, "; ")...)
	if !maps.Equal(tree(t, root), before) {
		t.Error("a failed give changed the workspace")
	}
}

func TestGiveErrors(t *testing.T) {
	cannotGive(t, filled(t), 9, today, "EstimateNotFound")
	cannotGive(t, filled(t), 1, "", "EstimateDate")
	cannotGive(t, setUp(t), 1, today, "EstimateRange", "`daiku estimate set 1`")

	edit := func(old, new string) string {
		root := filled(t)
		doc := readFile(t, root, docPath)
		if !strings.Contains(doc, old) {
			t.Fatalf("v1.md lacks %q", old)
		}
		write(t, root, docPath, strings.ReplaceAll(doc, old, new))
		return root
	}
	cannotGive(t, edit("| Days of work | 4 |", "| Days of work | 3 |"), 1, today,
		"EstimateStale", docPath, "the block on line", "`daiku estimate set 1` again")
	cannotGive(t, edit("**", "__"), 1, today, "EstimateStale", "line 8")
	cannotGive(t, edit("<!-- /daiku:answer -->", ""), 1, today, "EstimateMarkers", "<!-- /daiku:answer")

	// The record moved on from the blocks.
	root := filled(t)
	doc := readFile(t, root, docPath)
	set(t, root, Change{Days: ptr(40)})
	write(t, root, docPath, doc)
	cannotGive(t, root, 1, today, "EstimateStale", "the blocks on lines 8 and 24")

	root = filled(t)
	p := filepath.Join(root, filepath.FromSlash(docPath))
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	cannotGive(t, root, 1, today, "EstimateDocument", docPath)

	outside := filepath.Join(t.TempDir(), "v1.md")
	if err := os.WriteFile(outside, []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	symlink(t, outside, p)
	cannotGive(t, root, 1, today, "EstimatePath", "symlink")

	root = filled(t)
	write(t, root, "STATE.json", "{")
	cannotGive(t, root, 1, today, "EstimateState", "STATE.json")
}

func TestGiveAgainAfterSet(t *testing.T) {
	root := filled(t)
	if _, err := Set(root, 1, Change{Days: ptr(40)}, time.UTC); err != nil {
		t.Fatal(err)
	}
	if res := give(t, root); res.Refused != nil {
		t.Errorf("refused = %+v", res.Refused)
	}
}

func TestGiveReportsNoRangeBeforeAnUnreadableDocument(t *testing.T) {
	root := setUp(t)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
		t.Fatal(err)
	}
	cannotGive(t, root, 1, today, "EstimateRange")
}

// Export calls checkDraft without Give's earlier check.
func TestCheckDraftWithNoRange(t *testing.T) {
	root := setUp(t)
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = checkDraft(root, e, e.Versions[0], []byte(readFile(t, root, docPath)))
	wantRefusal(t, err, "EstimateRange", "`daiku estimate set 1`", "; ")
}

// plannedDraft is plannedVersion with a range and, when pieces are given, a road
// map, and every slot of its document filled in.
func plannedDraft(t *testing.T, pieces ...Piece) string {
	t.Helper()
	root := plannedVersion(t)
	set(t, root, Change{Days: ptr(8), Pieces: pieces})
	write(t, root, planDoc, slotRe.ReplaceAllString(readFile(t, root, planDoc), "A booking page for members of the club"))
	return root
}

// R27, AC23, D18: a planned version needs a road map before it is given.
func TestGiveAndExportNeedPieces(t *testing.T) {
	root := plannedDraft(t)
	cannotGive(t, root, 1, today, "EstimatePiece", "version 2 has no pieces", "`daiku estimate set 1 --piece")
	cannotExport(t, root, "", "EstimatePiece", "version 2 has no pieces", "`daiku estimate set 1 --piece")
	set(t, root, Change{Pieces: []Piece{signIn, pay}})
	if res := give(t, root); res.Refused != nil || res.Warnings != nil || version2(t, root).GivenAt != today {
		t.Errorf("result = %+v", res)
	}
}

func version2(t *testing.T, root string) Version {
	t.Helper()
	return loaded(t, root).Versions[1]
}

func TestGiveAndExportRefuseAStaleRoadMap(t *testing.T) {
	root := plannedDraft(t, signIn, pay)
	doc := readFile(t, root, planDoc)
	stale := strings.Replace(doc, "| Sign in |", "| Sign up |", 1)
	if stale == doc {
		t.Fatalf("v2.md:\n%s", doc)
	}
	write(t, root, planDoc, stale)
	cannotGive(t, root, 1, today, "EstimateStale", planDoc, "`daiku estimate set 1` again")
	cannotExport(t, root, "", "EstimateStale", planDoc, "`daiku estimate set 1` again")
}

// R22, AC6: the section on what changed has to be written.
func TestGiveAndExportRefuseAnUnwrittenChange(t *testing.T) {
	root := givenFirst(t)
	revise(t, root, portal)
	set(t, root, Change{Days: ptr(8), Pieces: []Piece{signIn, pay}})
	var slot string
	write(t, root, planDoc, slotRe.ReplaceAllStringFunc(readFile(t, root, planDoc), func(s string) string {
		if strings.Contains(s, "what has changed") {
			slot = s
			return s
		}
		return "A booking page"
	}))
	res, err := Give(root, 1, today)
	if err != nil || len(res.Refused) != 1 || res.Refused[0].Kind != FindingSlot || res.Refused[0].Text != slot || version2(t, root).GivenAt != "" {
		t.Errorf("give = %+v, %v", res, err)
	}
	exp, err := Export(root, 1, "")
	if err != nil || exp.Path != "" || len(exp.Refused) != 1 || exp.Refused[0].Kind != FindingSlot {
		t.Errorf("export = %+v, %v", exp, err)
	}
}

// D8: a changed plan warns, and the version is still locked.
func TestGiveWarnsAboutAChangedPlan(t *testing.T) {
	root := plannedDraft(t, signIn, pay)
	ticketIn(t, root, portal, "S-9004", "story", "repo: web")
	res := give(t, root)
	if res.Refused != nil || len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0].Message, "added (S-9004)") {
		t.Fatalf("result = %+v", res)
	}
	if version2(t, root).GivenAt != today {
		t.Error("a warning stopped the lock")
	}
}

// S-0072 R27, AC23: a planned version with pieces and every slot filled gives, then
// refuses a ticket id, set and a second give. The lock is kept.
func TestGivenPlannedVersionIsLocked(t *testing.T) {
	root := plannedDraft(t, signIn, pay)
	write(t, root, planDoc, readFile(t, root, planDoc)+"See S-9001.\n")
	res := give(t, root)
	if len(res.Refused) != 1 || res.Refused[0].Kind != FindingTicket || version2(t, root).GivenAt != "" {
		t.Fatalf("give = %+v", res)
	}
	write(t, root, planDoc, strings.Replace(readFile(t, root, planDoc), "See S-9001.\n", "", 1))
	if res := give(t, root); res.Refused != nil || version2(t, root).GivenAt != today {
		t.Fatalf("give = %+v", res)
	}
	refused(t, root, Change{Days: ptr(1)}, "EstimateGiven", "locked", "`daiku estimate revise 1 --reason <r>`")
	_, err := Give(root, 1, today)
	wantRefusal(t, err, "EstimateGiven", "already given", today)
}
