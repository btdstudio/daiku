package estimate

import (
	"slices"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/errs"
)

const sample = "# Portal\n\n" +
	"<!-- daiku:answer (don't edit) -->\nold answer\n<!-- /daiku:answer -->\n\n" +
	"## Scope\n\nMy words  \n\n" +
	"<!-- daiku:timeline -->\n<!-- /daiku:timeline -->\n\n" +
	"## Assumptions\n\nno newline at the end"

const replaced = "# Portal\n\n" +
	"<!-- daiku:answer (don't edit) -->\nnew\n\nanswer\n<!-- /daiku:answer -->\n\n" +
	"## Scope\n\nMy words  \n\n" +
	"<!-- daiku:timeline -->\n| table |\n<!-- /daiku:timeline -->\n\n" +
	"## Assumptions\n\nno newline at the end"

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

func TestReplaceBlocks(t *testing.T) {
	mixed := func(s string) string {
		// Only the answer marker's line ends in CRLF.
		return strings.Replace(s, "edit) -->\n", "edit) -->\r\n", 1)
	}
	for name, c := range map[string]struct{ in, want string }{
		"LF":    {sample, replaced},
		"CRLF":  {crlf(sample), crlf(replaced)},
		"mixed": {mixed(sample), mixed(strings.Replace(replaced, "new\n\nanswer\n", "new\r\n\r\nanswer\r\n", 1))},
	} {
		got, err := replaceBlocks("v1.md", []byte(c.in), "new\n\nanswer\n", "| table |\n")
		if err != nil || string(got) != c.want {
			t.Errorf("%s: got %q %v, want %q", name, got, err, c.want)
		}
	}
}

func TestStaleBlocks(t *testing.T) {
	cases := []struct {
		name, doc, answer, timeline string
		want                        []int
	}{
		{"match", replaced, "new\n\nanswer\n", "| table |\n", nil},
		{"CRLF", crlf(replaced), "new\n\nanswer\n", "| table |\n", nil},
		{"answer", replaced, "other\n", "| table |\n", []int{3}},
		{"both", sample, "other\n", "| table |\n", []int{3, 11}},
	}
	for _, c := range cases {
		got, err := staleBlocks("v1.md", []byte(c.doc), c.answer, c.timeline)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v %v, want %v", c.name, got, err, c.want)
		}
	}
}

func TestDamagedMarkers(t *testing.T) {
	const (
		a  = "<!-- daiku:answer -->\n"
		ac = "<!-- /daiku:answer -->\n"
		tl = "<!-- daiku:timeline -->\n"
		tc = "<!-- /daiku:timeline -->\n"
	)
	cases := []struct {
		name, doc string
		says      []string
	}{
		{"no answer", ac + tl + tc, []string{"missing", "<!-- daiku:answer -->"}},
		{"no answer end", a + tl + tc, []string{"missing", "<!-- /daiku:answer -->"}},
		{"no timeline", a + ac + tc, []string{"missing", "<!-- daiku:timeline -->"}},
		{"no timeline end", a + ac + tl, []string{"missing", "<!-- /daiku:timeline -->"}},
		{"indented", " " + a + ac + tl + tc, []string{"missing", "<!-- daiku:answer -->"}},
		{"repeated", a + ac + a + tl + tc, []string{"repeated", "<!-- daiku:answer -->", "lines 1 and 3"}},
		{"unclosed comment", "<!-- daiku:answer\n" + ac + tl + tc, []string{"unclosed", "<!-- daiku:answer -->", "line 1"}},
		{"text after", a + "<!-- /daiku:answer --> S-9001\n" + tl + tc, []string{"unclosed", "<!-- /daiku:answer -->", "line 2"}},
		{"end first", ac + a + tl + tc, []string{"out of order", "<!-- /daiku:answer -->"}},
		{"timeline first", tl + tc + a + ac, []string{"out of order", "<!-- daiku:timeline -->"}},
		{"nested", a + tl + ac + tc, []string{"out of order", "<!-- daiku:timeline -->"}},
	}
	for _, c := range cases {
		_, err := replaceBlocks("v1.md", []byte(c.doc), "x\n", "y\n")
		if kind, _ := errs.KindOf(err); kind != "EstimateMarkers" {
			t.Errorf("%s: got %v", c.name, err)
			continue
		}
		for _, want := range append(c.says, "v1.md", "; ") {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q doesn't say %q", c.name, err, want)
			}
		}
		if _, err := staleBlocks("v1.md", []byte(c.doc), "x\n", "y\n"); err == nil {
			t.Errorf("%s: compared damaged blocks", c.name)
		}
	}
}

const (
	answerBlock   = "<!-- daiku:answer -->\nA\n<!-- /daiku:answer -->\n"
	timelineBlock = "<!-- daiku:timeline -->\nT\n<!-- /daiku:timeline -->\n"
	roadmapBlock  = "<!-- daiku:roadmap (don't edit) -->\nR\n<!-- /daiku:roadmap -->\n"
)

func TestPlannedBlocks(t *testing.T) {
	const doc = "# T\n" + answerBlock + "mine\n" + timelineBlock + "## Road map\n" + roadmapBlock + "end"
	want := strings.NewReplacer("\nA\n", "\na\n", "\nT\n", "\nt\n", "\nR\n", "\nr\n").Replace(doc)
	for name, ending := range map[string]func(string) string{"LF": func(s string) string { return s }, "CRLF": crlf} {
		got, err := replaceBlocks("v2.md", []byte(ending(doc)), "a\n", "t\n", "r\n")
		if err != nil || string(got) != ending(want) {
			t.Errorf("%s: got %q %v", name, got, err)
		}
		stale, err := staleBlocks("v2.md", []byte(ending(doc)), "A\n", "T\n", "other\n")
		if err != nil || !slices.Equal(stale, []int{10}) {
			t.Errorf("%s: stale = %v %v", name, stale, err)
		}
		if stale, err := staleBlocks("v2.md", []byte(ending(doc)), "A\n", "T\n", "R\n"); err != nil || stale != nil {
			t.Errorf("%s: stale = %v %v", name, stale, err)
		}
	}
	// A first estimate has two blocks, so a third one is only text.
	got, err := replaceBlocks("v1.md", []byte(doc), "a\n", "t\n")
	if err != nil || !strings.Contains(string(got), "\nR\n") {
		t.Errorf("got %q %v", got, err)
	}
	if _, _, err := findBlocks("v1.md", []byte(answerBlock+timelineBlock)); err != nil {
		t.Error(err)
	}
}

func TestDamagedPlannedMarkers(t *testing.T) {
	const (
		open  = "<!-- daiku:roadmap (don't edit) -->\n"
		close = "<!-- /daiku:roadmap -->\n"
		two   = answerBlock + timelineBlock
	)
	cases := []struct {
		name, doc string
		says      []string
	}{
		{"none", two, []string{"missing", "<!-- daiku:roadmap"}},
		{"no end", two + open, []string{"missing", "<!-- /daiku:roadmap"}},
		{"no start", two + close, []string{"missing", "<!-- daiku:roadmap"}},
		{"repeated", two + open + close + open, []string{"repeated", "<!-- daiku:roadmap", "lines 7 and 9"}},
		{"unclosed", two + "<!-- daiku:roadmap\n" + close, []string{"unclosed", "line 7"}},
		{"end first", two + close + open, []string{"out of order", "<!-- /daiku:roadmap"}},
		{"before the timeline", answerBlock + open + close + timelineBlock, []string{"out of order", "<!-- daiku:roadmap", "road map block"}},
	}
	for _, c := range cases {
		for _, doc := range []string{c.doc, crlf(c.doc)} {
			_, err := replaceBlocks("v2.md", []byte(doc), "x\n", "y\n", "z\n")
			if kind, _ := errs.KindOf(err); kind != "EstimateMarkers" {
				t.Errorf("%s: got %v", c.name, err)
				continue
			}
			for _, want := range append(c.says, "v2.md", "; ") {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%s: %q doesn't say %q", c.name, err, want)
				}
			}
			if _, err := staleBlocks("v2.md", []byte(doc), "x\n", "y\n", "z\n"); err == nil {
				t.Errorf("%s: compared damaged blocks", c.name)
			}
		}
	}
}

// set, give and export handle the road map of a planned version.
func TestPlannedVersionKeepsItsRoadMap(t *testing.T) {
	root := planned(t)
	revise(t, root, portal)
	const rel = "estimates/1-portal/v2.md"
	e := loaded(t, root)
	e.Versions[1].Pieces = []Piece{{Name: "Sign in", Tickets: []string{"S-9001"}, Weekdays: Window{4, 9}}}
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	set(t, root, Change{Days: ptr(8)})
	doc := slotRe.ReplaceAllString(readFile(t, root, rel), "A booking page")
	row := "| Sign in | about 1 to 2 weeks from when we start |"
	if !strings.Contains(doc, row) {
		t.Fatalf("v2.md lacks %q:\n%s", row, doc)
	}

	write(t, root, rel, strings.Replace(doc, "Sign in", "Sign up", 1))
	_, err := Give(root, 1, today)
	wantRefusal(t, err, "EstimateStale", rel, "the block on line", "; ")
	_, err = Export(root, 1, "")
	wantRefusal(t, err, "EstimateStale", rel, "; ")

	write(t, root, rel, doc)
	res, err := Export(root, 1, "")
	if err != nil || res.Path == "" {
		t.Fatalf("export = %+v %v", res, err)
	}
	page := readFile(t, root, res.Path)
	graphic, table := strings.Index(page, "<svg"), strings.Index(page, "<td>Sign in</td>")
	if graphic < 0 || table < graphic {
		t.Errorf("the road map isn't after the graphic: %d %d", graphic, table)
	}
	if got := give(t, root); got.Refused != nil {
		t.Errorf("refused = %+v", got.Refused)
	}
	if _, err := Export(root, 1, ""); err != nil {
		t.Errorf("export of the given version: %v", err)
	}

	// Each stale block is named.
	root = planned(t)
	revise(t, root, portal)
	set(t, root, Change{Days: ptr(8)})
	doc = readFile(t, root, rel)
	write(t, root, rel, strings.ReplaceAll(doc, "Not calculated yet.", "Soon."))
	set(t, root, Change{Days: ptr(40)})
	write(t, root, rel, strings.Replace(doc, "Not calculated yet.", "Soon.", 1))
	_, err = Give(root, 1, today)
	wantRefusal(t, err, "EstimateStale", "the blocks on lines 8, 22 and 33 don't")
}
