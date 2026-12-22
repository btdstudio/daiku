package estimate

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/icm"
	"github.com/btdstudio/daiku/internal/plan/idea"
)

const today = "2026-12-21"

func newWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := icm.Scaffold(root, icm.Options{}, "none"); err != nil {
		t.Fatal(err)
	}
	return root
}

func readFile(t *testing.T, root, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree is every path under root with its content.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		out[p] = ""
		if d.Type().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[p] = string(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func newEstimate(t *testing.T, root, title string, ideaID int) Created {
	t.Helper()
	c, err := New(root, title, ideaID, today)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func newIdea(t *testing.T, root, title string) idea.Idea {
	t.Helper()
	i, err := idea.New(root, title, today)
	if err != nil {
		t.Fatal(err)
	}
	return i
}

// wantRefusal checks err's kind and that its message holds each of has.
func wantRefusal(t *testing.T, err error, kind string, has ...string) {
	t.Helper()
	if got, _ := errs.KindOf(err); got != kind {
		t.Fatalf("error = %v (kind %q), want kind %q", err, got, kind)
	}
	for _, s := range has {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q lacks %q", err, s)
		}
	}
}

func TestNewWritesTheRecordAndTheDocument(t *testing.T) {
	root := newWorkspace(t)
	c := newEstimate(t, root, "Customer portal & <date>", 0)
	if !c.RoomCreated || c.Estimate.ID != 1 || c.Estimate.Dir != "estimates/1-customer-portal-date" || len(c.Earlier) != 0 || len(c.Warnings) != 0 {
		t.Fatalf("created = %+v", c)
	}
	want := `{
  "schema": 1,
  "id": 1,
  "title": "Customer portal & <date>",
  "versions": [
    {
      "version": 1,
      "created": "2026-12-21",
      "answers": {
        "repo": "",
        "repo_choice": "",
        "days_per_week": 5,
        "start": "",
        "waits": [],
        "buffer": 0
      },
      "given_at": "",
      "hash": ""
    }
  ]
}
`
	if got := readFile(t, root, c.Estimate.Dir+"/estimate.json"); got != want {
		t.Errorf("estimate.json =\n%s\nwant\n%s", got, want)
	}
	doc := readFile(t, root, c.Estimate.Dir+"/v1.md")
	if !strings.HasPrefix(doc, "# Customer portal & <date>\n\nThis is a first estimate, dated 21 December 2026.") {
		t.Errorf("v1.md starts %q", doc[:min(len(doc), 120)])
	}
	if _, _, err := findBlocks("v1.md", []byte(doc)); err != nil {
		t.Error(err)
	}
	readFile(t, root, "estimates/context.md")

	got, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != c.Estimate.Title || got.Dir != c.Estimate.Dir || len(got.Versions) != 1 || got.Versions[0].Calculated != nil {
		t.Errorf("loaded = %+v", got)
	}
}

func TestSaveKeepsEveryField(t *testing.T) {
	root := newWorkspace(t)
	e := newEstimate(t, root, "Portal", 0).Estimate
	v := &e.Versions[0]
	v.Answers = Answers{Repo: "portal", RepoChoice: "picked", PieceCount: &PieceCount{5, 10}, Days: 8,
		DaysPerWeek: 5, Start: "2027-01-04", Waits: []Wait{{"Legal review", 3}}}
	v.Sample = &Sample{Shipped: 14, DaysByShips: map[int]int{0: 6, 1: 10}}
	v.Calculated = &Calculated{Range: Range{5, 10, 17}, Basis: forecast.BasisHistory}
	v.Override = &Override{Range: Range{5, 8, 14}, Reason: "Designs are supplied"}
	v.Weekdays = &Range{8, 11, 17}
	v.Finish = &Finish{"2027-01-13", "2027-01-18", "2027-01-26"}
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	raw := readFile(t, root, e.Dir+"/estimate.json")
	for _, s := range []string{
		`"piece_count": {`, `"days": 8`, `"days": 3`, `"days_by_ships": {`, `"0": 6`, `"basis": "history"`,
		`"override": {`, `"reason": "Designs are supplied"`, `"weekdays": {`, `"finish": {`, `"likely": "2027-01-18"`,
	} {
		if !strings.Contains(raw, s) {
			t.Errorf("estimate.json lacks %s:\n%s", s, raw)
		}
	}
	got, err := Load(root, e.ID)
	if err != nil {
		t.Fatal(err)
	}
	g := got.Versions[0]
	if *g.Calculated != *v.Calculated || *g.Override != *v.Override || *g.Finish != *v.Finish || !maps.Equal(g.Sample.DaysByShips, v.Sample.DaysByShips) {
		t.Errorf("loaded = %+v", g)
	}
}

func TestNewIdsFollowTheHighestFolder(t *testing.T) {
	root := newWorkspace(t)
	newEstimate(t, root, "One", 0)
	write(t, root, "estimates/7-kept/note.md", "x")
	c := newEstimate(t, root, "Eight", 0)
	if c.Estimate.ID != 8 || c.RoomCreated {
		t.Fatalf("created = %+v", c)
	}
}

func TestNewTitleIsOneLine(t *testing.T) {
	root := newWorkspace(t)
	c := newEstimate(t, root, " Portal\r\n<!-- daiku:answer -->\n\tv2 ", 0)
	if c.Estimate.Title != "Portal <!-- daiku:answer --> v2" {
		t.Fatalf("title = %q", c.Estimate.Title)
	}
	if _, _, err := findBlocks("v1.md", []byte(readFile(t, root, c.Estimate.Dir+"/v1.md"))); err != nil {
		t.Error(err)
	}
}

func TestNewRefusalsWriteNothing(t *testing.T) {
	root := newWorkspace(t)
	dropped := newIdea(t, root, "Gone")
	if _, err := idea.Drop(root, dropped.ID, "no", today); err != nil {
		t.Fatal(err)
	}
	odd := newIdea(t, root, "Odd")
	write(t, root, odd.Dir+"/summary.md", "---\nstatus: shelved\n---\n")
	before := tree(t, root)
	for _, tc := range []struct {
		title, date, kind, has string
		idea                   int
	}{
		{title: " \n ", date: today, kind: "EstimateTitle", has: "title"},
		{title: "X", date: today, idea: 99, kind: "EstimateIdea", has: "idea 99 not found; "},
		{title: "X", date: today, idea: -1, kind: "EstimateIdea", has: "-1"},
		{title: "X", date: today, idea: dropped.ID, kind: "EstimateIdea", has: "`daiku idea reopen " + strconv.Itoa(dropped.ID)},
		{title: "X", date: today, idea: odd.ID, kind: "EstimateIdea", has: "shelved"},
		{title: "X", date: "soon", kind: "EstimateDate", has: "soon"},
	} {
		_, err := New(root, tc.title, tc.idea, tc.date)
		wantRefusal(t, err, tc.kind, tc.has, "; ")
		if !maps.Equal(tree(t, root), before) {
			t.Fatalf("%q idea %d changed the workspace", tc.title, tc.idea)
		}
	}
}

func TestNewAcceptsIdeasAndNamesEarlierEstimates(t *testing.T) {
	root := newWorkspace(t)
	open, parked, promoted := newIdea(t, root, "Open"), newIdea(t, root, "Parked"), newIdea(t, root, "Promoted")
	if _, err := idea.Park(root, parked.ID, "later", today); err != nil {
		t.Fatal(err)
	}
	if _, err := idea.MarkPromoted(root, promoted.ID, "1-change", today); err != nil {
		t.Fatal(err)
	}
	ideas := tree(t, filepath.Join(root, idea.Dir))
	for _, i := range []idea.Idea{open, parked, promoted} {
		if c := newEstimate(t, root, i.Title, i.ID); c.Estimate.Idea != i.ID || len(c.Earlier) != 0 {
			t.Fatalf("created = %+v", c)
		}
	}
	write(t, root, "estimates/9-broken/estimate.json", "{")
	c := newEstimate(t, root, "Again", open.ID)
	if len(c.Earlier) != 1 || c.Earlier[0].ID != 1 || len(c.Warnings) != 1 || !strings.Contains(c.Warnings[0].Message, "estimates/9-broken/estimate.json") {
		t.Fatalf("created = %+v", c)
	}
	if !maps.Equal(tree(t, filepath.Join(root, idea.Dir)), ideas) {
		t.Error("ideas/ changed")
	}
	if !strings.Contains(readFile(t, root, c.Estimate.Dir+"/estimate.json"), `"idea": 1,`) {
		t.Error("the record doesn't name the idea")
	}
}

func TestOutsideAWorkspace(t *testing.T) {
	root := t.TempDir()
	_, err := New(root, "X", 0, today)
	wantRefusal(t, err, "EstimateNoWorkspace", "is not a daiku workspace (run `daiku init`)")
	_, err = Load(root, 1)
	wantRefusal(t, err, "EstimateNoWorkspace")
	_, _, err = List(root)
	wantRefusal(t, err, "EstimateNoWorkspace")
	if len(tree(t, root)) != 1 {
		t.Error("something was written")
	}
}

func TestNewWithNoStateFile(t *testing.T) {
	root := newWorkspace(t)
	if err := os.Remove(filepath.Join(root, "STATE.json")); err != nil {
		t.Fatal(err)
	}
	newEstimate(t, root, "X", 0)
	if _, err := os.Stat(filepath.Join(root, "STATE.json")); !os.IsNotExist(err) {
		t.Errorf("STATE.json: %v", err)
	}
}

func TestLoadAndListReportUnreadableRecords(t *testing.T) {
	root := newWorkspace(t)
	newEstimate(t, root, "Good", 0)
	bad := []struct{ dir, content, kind, has string }{
		{"2-newer", `{"schema": 2, "id": 2, "versions": "changed"}`, "EstimateSchema", "upgrade daiku"},
		{"3-wrong-id", `{"schema": 1, "id": 4, "versions": [{}]}`, "EstimateInvalid", "id 4"},
		{"4-broken", "{", "EstimateInvalid", "JSON"},
		{"5-no-versions", `{"schema": 1, "id": 5, "versions": []}`, "EstimateInvalid", "no versions"},
		{"6-missing", "", "EstimateUnreadable", "cannot read"},
	}
	for i, b := range bad {
		if b.content == "" {
			write(t, root, "estimates/"+b.dir+"/v1.md", "x")
		} else {
			write(t, root, "estimates/"+b.dir+"/estimate.json", b.content)
		}
		_, err := Load(root, i+2)
		wantRefusal(t, err, b.kind, b.has, "estimates/"+b.dir+"/estimate.json", "; ")
	}
	all, warnings, err := List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Title != "Good" || len(warnings) != len(bad) {
		t.Fatalf("list = %+v, warnings = %v", all, warnings)
	}
	for i, b := range bad {
		if !strings.Contains(warnings[i].Message, b.dir) {
			t.Errorf("warning %d = %q", i, warnings[i])
		}
	}
	_, err = Load(root, 42)
	wantRefusal(t, err, "EstimateNotFound", "42")
	write(t, root, "estimates/1-twin/v1.md", "x")
	_, err = Load(root, 1)
	wantRefusal(t, err, "EstimateAmbiguous", "1-")
}

func TestListIsByIdAndEmptyWithNoRoom(t *testing.T) {
	root := newWorkspace(t)
	all, warnings, err := List(root)
	if err != nil || len(all) != 0 || len(warnings) != 0 {
		t.Fatalf("list = %v, %v, %v", all, warnings, err)
	}
	for range 10 {
		newEstimate(t, root, "X", 0)
	}
	all, _, err = List(root)
	if err != nil || len(all) != 10 || all[1].ID != 2 || all[9].ID != 10 {
		t.Fatalf("list = %+v, %v", all, err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skip("no symlinks here:", err)
	}
}

func TestSymlinkedFolderIsRefused(t *testing.T) {
	root := newWorkspace(t)
	newEstimate(t, root, "Good", 0)
	outside := t.TempDir()
	write(t, outside, "estimate.json", `{"schema": 1, "id": 2, "versions": [{}]}`)
	symlink(t, outside, filepath.Join(root, "estimates", "2-linked"))
	_, err := Load(root, 2)
	wantRefusal(t, err, "EstimatePath", "symlink")
	all, warnings, err := List(root)
	if err != nil || len(all) != 1 || len(warnings) != 1 {
		t.Fatalf("list = %v, %v, %v", all, warnings, err)
	}
	if c := newEstimate(t, root, "Next", 0); c.Estimate.ID != 3 {
		t.Errorf("id = %d, want 3", c.Estimate.ID)
	}
}

func TestSymlinkedRoomIsRefused(t *testing.T) {
	root := newWorkspace(t)
	outside := t.TempDir()
	symlink(t, outside, filepath.Join(root, Dir))
	_, err := New(root, "X", 0, today)
	wantRefusal(t, err, "EstimatePath", "symlink")
	_, _, err = List(root)
	wantRefusal(t, err, "EstimatePath")
	if len(tree(t, outside)) != 1 {
		t.Error("something was written through the link")
	}
}

// D18: a planned version without its tickets is damaged, and set used to panic
// on its pieces.
func TestAPlannedVersionWithNoTicketsIsRefused(t *testing.T) {
	root := plannedVersion(t)
	set(t, root, Change{Days: ptr(8), Range: &Range{3, 6, 9}, Reason: ptr("Designs are supplied"), Pieces: []Piece{signIn, pay}})
	e := loaded(t, root)
	e.Versions[1].Tickets = nil
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	before := tree(t, root)
	for name, run := range map[string]func() error{
		"set":    func() error { _, err := Set(root, 1, Change{}, time.UTC); return err },
		"show":   func() error { _, err := Load(root, 1); return err },
		"export": func() error { _, err := Export(root, 1, ""); return err },
	} {
		t.Run(name, func(t *testing.T) {
			wantRefusal(t, run(), "EstimateInvalid", recordPath, "version 2", "no tickets", "; restore the file")
		})
	}
	if !maps.Equal(tree(t, root), before) {
		t.Error("a refusal changed the workspace")
	}
}
