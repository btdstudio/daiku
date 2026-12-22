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
