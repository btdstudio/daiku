package estimate

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/btdstudio/daiku/internal/core/forecast"
	"github.com/btdstudio/daiku/internal/core/printhtml"
	"github.com/btdstudio/daiku/internal/scaffold"
)

const pagePath = "estimates/1-portal/v1-final.html"

// export runs Export, and checks that it changed nothing but a page: the default
// one or out. A refusal or an error changes nothing at all.
func export(t *testing.T, root, out string) (ExportResult, error) {
	t.Helper()
	before := tree(t, root)
	res, err := Export(root, 1, out)
	after := tree(t, root)
	if err == nil && res.Path != "" {
		page := filepath.Join(root, filepath.FromSlash(pagePath))
		if out != "" {
			page = out
		}
		delete(before, page)
		delete(after, page)
	}
	if !maps.Equal(before, after) {
		t.Error("export changed something else in the workspace")
	}
	return res, err
}

// exported is the result and page of an export that must succeed.
func exported(t *testing.T, root, out string) (ExportResult, string) {
	t.Helper()
	res, err := export(t, root, out)
	if err != nil {
		t.Fatal(err)
	}
	if res.Refused != nil || res.Unsupported != nil || res.Path == "" {
		t.Fatalf("result = %+v", res)
	}
	path := res.Path
	if out == "" {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	page, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !printhtml.Unchanged(page) {
		t.Error("the page doesn't carry its own hash")
	}
	return res, string(page)
}

// cannotExport checks that Export fails with kind.
func cannotExport(t *testing.T, root, out, kind string, has ...string) {
	t.Helper()
	res, err := export(t, root, out)
	wantRefusal(t, err, kind, append(has, "; ")...)
	if res.Path != "" {
		t.Errorf("result = %+v", res)
	}
}

// insert puts lines before the first line that starts with at, and returns the
// number of the first one.
func insert(t *testing.T, root, at string, lines ...string) int {
	t.Helper()
	doc := readFile(t, root, docPath)
	i := strings.Index(doc, "\n"+at)
	if i < 0 {
		t.Fatalf("v1.md has no line %q", at)
	}
	i++
	write(t, root, docPath, doc[:i]+strings.Join(lines, "\n")+"\n"+doc[i:])
	return strings.Count(doc[:i], "\n") + 1
}

func TestReadTimeline(t *testing.T) {
	tmpl, err := fs.ReadFile(scaffold.EstimatesFS, templatePath)
	if err != nil {
		t.Fatal(err)
	}
	doc := slotRe.ReplaceAll(tmpl, []byte("A booking page for members of the club"))
	start := time.Date(2027, time.January, 4, 0, 0, 0, 0, time.UTC)
	finish := forecast.Dates{
		Low:    start.AddDate(0, 0, 4),
		Likely: start.AddDate(0, 1, 14),
		High:   start.AddDate(0, 6, 0),
	}
	for name, c := range map[string]struct {
		length forecast.Range
		unit   string
		want   [3]string
		dates  [3]string
	}{
		"one day": {forecast.Range{Low: 1, Likely: 1, High: 1}, "working day",
			[3]string{"1 working day", "1 working day", "1 working day"},
			[3]string{"8 January 2027", "18 February 2027", "4 July 2027"}},
		"days": {forecast.Range{Low: 1, Likely: 3, High: 9}, "working day",
			[3]string{"1 working day", "3 working days", "9 working days"},
			[3]string{"8 January 2027", "18 February 2027", "4 July 2027"}},
		"weeks": {forecast.Range{Low: 5, Likely: 10, High: 20}, "week",
			[3]string{"1 week", "2 weeks", "4 weeks"},
			[3]string{"the week of 4 January 2027", "the week of 15 February 2027", "the week of 28 June 2027"}},
		"months": {forecast.Range{Low: 22, Likely: 44, High: 130}, "month",
			[3]string{"1 month", "2 months", "6 months"},
			[3]string{"January 2027", "February 2027", "July 2027"}},
	} {
		for _, dated := range []bool{false, true} {
			r := Reading{Work: forecast.Range{Low: 1, Likely: 2, High: 3}, Weekdays: c.length, Basis: forecast.BasisJudgment}
			if dated {
				r.Start, r.Finish = start, finish
			}
			filled, err := replaceBlocks("v1.md", doc, Answer(r), Timeline(r))
			if err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{string(filled), crlf(string(filled))} {
				lines, at, err := findBlocks("v1.md", []byte(source))
				if err != nil {
					t.Fatal(err)
				}
				want := printhtml.Timeline{Unit: c.unit}
				for i, bar := range []string{"Shortest", "Most likely", "Longest"} {
					text := c.want[i]
					if dated {
						text += ", " + c.dates[i]
					}
					n := []int{spanOf(c.length).low, spanOf(c.length).likely, spanOf(c.length).high}[i]
					want.Bars = append(want.Bars, printhtml.Bar{Name: bar, Length: n, Text: text})
				}
				got, ok := readTimeline(lines[at[2]+1 : at[3]])
				if !ok || !reflect.DeepEqual(got, want) {
					t.Errorf("%s, dated %t: got %+v %t, want %+v", name, dated, got, ok, want)
				}
				res := printhtml.Render(printhtml.Page{Source: source, Timeline: got, After: at[3] + 1})
				if res.Refused != nil || res.Warned != nil || res.Words > WordLimit {
					t.Errorf("%s, dated %t: %+v, %+v, %d words", name, dated, res.Refused, res.Warned, res.Words)
				}
			}
		}
	}
}

func TestReadTimelineRefusesWhatItCannotRead(t *testing.T) {
	good := Timeline(Reading{Weekdays: forecast.Range{Low: 5, Likely: 10, High: 20},
		Start:  standIn,
		Finish: forecast.Dates{Low: standIn, Likely: standIn, High: standIn}})
	if _, ok := readTimeline(strings.SplitAfter(good, "\n")); !ok {
		t.Fatalf("cannot read %q", good)
	}
	for name, table := range map[string]string{
		"nothing":          "",
		"not calculated":   "Not calculated yet.\n",
		"no lengths":       strings.Replace(good, "Start to finish", "Start", 1),
		"another unit":     strings.Replace(good, "1 week ", "1 year ", 1),
		"mixed units":      strings.Replace(good, "1 week ", "1 month ", 1),
		"no number":        strings.Replace(good, "1 week ", "one week ", 1),
		"zero":             strings.Replace(good, "1 week ", "0 weeks ", 1),
		"huge":             strings.Replace(good, "1 week ", "99999999999999999999 weeks ", 1),
		"a missing cell":   strings.Replace(good, " 1 week |", "", 1),
		"no column name":   strings.Replace(good, "Shortest", "", 1),
		"an empty finish":  strings.Replace(good, "| Finish | the week of 1 January 2001 ", "| Finish |  ", 1),
		"a short finish":   strings.Replace(good, "| Finish | the week of 1 January 2001 |", "| Finish |", 1),
		"no header at all": good[strings.Index(good, "| Start"):],
	} {
		if table == good {
			t.Fatalf("%s: the table wasn't changed", name)
		}
		if got, ok := readTimeline(strings.SplitAfter(table, "\n")); ok {
			t.Errorf("%s: read %+v", name, got)
		}
	}
}

func TestExportADraft(t *testing.T) {
	root := filled(t)
	res, page := exported(t, root, "")
	if res.Path != pagePath || res.Given || res.Warned != nil || res.Links != nil || res.Estimate.ID != 1 {
		t.Errorf("result = %+v", res)
	}
	if res.Words == 0 || res.Words > WordLimit {
		t.Errorf("words = %d", res.Words)
	}
	for _, s := range []string{"<title>Portal</title>", "Shortest: 1 week, the week of ", "Weeks from the start", "A booking page"} {
		if !strings.Contains(page, s) {
			t.Errorf("the page lacks %q", s)
		}
	}
	// The graphic follows the timeline block.
	table, svg, next := strings.Index(page, "Days of work"), strings.Index(page, "<svg"), strings.Index(page, "Assumptions")
	if !(0 < table && table < svg && svg < next) {
		t.Errorf("table %d, graphic %d, next heading %d", table, svg, next)
	}
	for _, s := range []string{"daiku", "<!-- /"} {
		if strings.Contains(page, s) {
			t.Errorf("the page holds %q", s)
		}
	}
	write(t, root, docPath, crlf(readFile(t, root, docPath)))
	if _, again := exported(t, root, ""); again != page {
		t.Error("line endings changed the page")
	}
}

func TestExportWarns(t *testing.T) {
	root := filled(t)
	n := add(t, root, "The next gate.", "", "[Notes](notes.md)", "", strings.Repeat("word ", WordLimit))
	res, _ := exported(t, root, "")
	if want := []Finding{{n, FindingWord, "The next gate."}}; !reflect.DeepEqual(res.Warned, want) {
		t.Errorf("warned = %+v", res.Warned)
	}
	if len(res.Links) != 1 || res.Links[0].Line != n+2 || res.Links[0].What == "" || res.Links[0].Text != "[Notes](notes.md)" {
		t.Errorf("links = %+v", res.Links)
	}
	if res.Words <= WordLimit || WordLimit != 350 {
		t.Errorf("words = %d, limit = %d", res.Words, WordLimit)
	}
}

// refusedLines checks that export lists these lines and writes nothing, leaving
// an earlier page as it is.
func refusedLines(t *testing.T, root string, refused []Finding, unsupported []int) ExportResult {
	t.Helper()
	res, err := export(t, root, "")
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "" || !reflect.DeepEqual(res.Refused, refused) {
		t.Errorf("path = %q, refused = %+v, want %+v", res.Path, res.Refused, refused)
	}
	var got []int
	for _, p := range res.Unsupported {
		if p.What == "" {
			t.Errorf("no reason: %+v", p)
		}
		got = append(got, p.Line)
	}
	if !slices.Equal(slices.Compact(got), unsupported) {
		t.Errorf("unsupported = %+v, want lines %v", res.Unsupported, unsupported)
	}
	return res
}

func TestExportRefusesLines(t *testing.T) {
	for _, c := range []struct{ line, kind string }{
		{"See S-9001.", FindingTicket},
		{"Made with daiku.", FindingDaiku},
		{"[FILL IN: the date]", FindingSlot},
	} {
		root := filled(t)
		exported(t, root, "")
		n := add(t, root, c.line)
		refusedLines(t, root, []Finding{{n, c.kind, c.line}}, nil)
	}
	root := filled(t)
	exported(t, root, "")
	n := add(t, root, "See S-9001 at the gate.", "", "![a plan](plan.png)", "", "> a quote")
	res := refusedLines(t, root, []Finding{{n, FindingTicket, "See S-9001 at the gate."}}, []int{n + 2, n + 4})
	if len(res.Warned) != 1 || res.Warned[0].Line != n {
		t.Errorf("warned = %+v", res.Warned)
	}
}

func TestExportRefusesACommentOverAMarker(t *testing.T) {
	// Only an opening marker can be tested whole: an opener inside a block
	// means the block no longer matches.
	for _, at := range []string{"<!-- daiku:answer", "<!-- daiku:timeline"} {
		for _, given := range []bool{false, true} {
			root := filled(t)
			n := insert(t, root, at, "<!-- private")
			if given {
				if res := give(t, root); res.Refused != nil {
					t.Fatalf("refused = %+v", res.Refused)
				}
			}
			res, err := export(t, root, "")
			if err != nil {
				t.Fatalf("%s, given %t: %v", at, given, err)
			}
			named := slices.ContainsFunc(res.Unsupported, func(p printhtml.Problem) bool {
				return p.Line == n && p.Text == "<!-- private" && strings.Contains(p.What, "marker")
			})
			if res.Path != "" || !named {
				t.Errorf("%s, given %t: line %d not named in %+v", at, given, n, res)
			}
		}
	}
	lines, at, err := findBlocks("v1.md", []byte("<!-- daiku:answer -->\n<!-- a\n<!-- /daiku:answer -->\n"+
		"<!-- daiku:timeline -->\nb <!--\n<!-- /daiku:timeline -->\n"))
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, p := range openComments(lines, at) {
		got = append(got, p.Line)
	}
	if !slices.Equal(got, []int{2, 5}) {
		t.Errorf("open comments on lines %v", got)
	}
	// A comment closed first, and an escaped opener, hide nothing.
	root := filled(t)
	insert(t, root, "<!-- daiku:timeline", "<!-- private", "note -->", "", `Write \<!-- to start one. <!-->`, "")
	_, page := exported(t, root, "")
	if strings.Contains(page, "private") || !strings.Contains(page, "Write &lt;!--") {
		t.Errorf("page:\n%s", page)
	}
}

func TestExportDraftErrors(t *testing.T) {
	// No range is reported before an unreadable document, as give does.
	root := setUp(t)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
		t.Fatal(err)
	}
	cannotExport(t, root, "", "EstimateRange", "`daiku estimate set 1`")
	cannotExport(t, setUp(t), "", "EstimateRange")

	root = filled(t)
	exported(t, root, "")
	doc := readFile(t, root, docPath)
	write(t, root, docPath, strings.Replace(doc, "| Days of work | 4 |", "| Days of work | 3 |", 1))
	cannotExport(t, root, "", "EstimateStale", docPath, "`daiku estimate set 1` again")
	write(t, root, docPath, strings.Replace(doc, "<!-- /daiku:answer -->", "", 1))
	cannotExport(t, root, "", "EstimateMarkers")
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
		t.Fatal(err)
	}
	cannotExport(t, root, "", "EstimateDocument", docPath)

	before := tree(t, root)
	_, err := Export(root, 9, "")
	wantRefusal(t, err, "EstimateNotFound")
	outside := t.TempDir()
	out := filepath.Join(outside, "page.html")
	_, err = Export(outside, 1, out)
	wantRefusal(t, err, "EstimateNoWorkspace")
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) || !maps.Equal(tree(t, root), before) {
		t.Errorf("something was written: %v", err)
	}
}

func TestExportGiven(t *testing.T) {
	root := filled(t)
	// Not an id until a ticket has that name.
	add(t, root, "Covers T-9002 at the gate.")
	_, draft := exported(t, root, "")
	give(t, root)
	ids(t, root)
	res, page := exported(t, root, "")
	if !res.Given || res.Warned != nil || page != draft {
		t.Errorf("result = %+v, same page %t", res, page == draft)
	}

	record := readFile(t, root, recordPath)
	edited := strings.Replace(record, `"likely": 8`, `"likely": 30`, 1)
	if edited == record {
		t.Fatalf("record:\n%s", record)
	}
	write(t, root, recordPath, edited)
	if _, got := exported(t, root, ""); got != page {
		t.Error("a hand-edited record changed the page")
	}

	doc := readFile(t, root, docPath)
	write(t, root, docPath, crlf(doc))
	if _, got := exported(t, root, ""); got != page {
		t.Error("line endings changed the page")
	}
	write(t, root, docPath, doc+"One more line.\n")
	cannotExport(t, root, "", "EstimateEdited", docPath, today, "`daiku estimate revise 1 --reason <r>`")
	if readFile(t, root, pagePath) != page {
		t.Error("the earlier page changed")
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(docPath))); err != nil {
		t.Fatal(err)
	}
	cannotExport(t, root, "", "EstimateDocument", docPath)
}

func TestExportGivenWithUnsupportedMarkdown(t *testing.T) {
	root := filled(t)
	n := add(t, root, "Some *italic* words.")
	give(t, root)
	res := refusedLines(t, root, nil, []int{n})
	if !res.Given {
		t.Errorf("result = %+v", res)
	}
}

func TestExportTheLastVersion(t *testing.T) {
	root := filled(t)
	write(t, root, "estimates/1-portal/v2.md", readFile(t, root, docPath))
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	next := e.Versions[0]
	next.Version = 2
	e.Versions = append(e.Versions, next)
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	res, err := Export(root, 1, "")
	if err != nil || res.Path != "estimates/1-portal/v2-final.html" {
		t.Errorf("got %+v, %v", res, err)
	}
}

func TestExportTarget(t *testing.T) {
	for _, custom := range []bool{false, true} {
		name := "default"
		if custom {
			name = "out"
		}
		t.Run(name, func(t *testing.T) {
			root := filled(t)
			out, full := "", filepath.Join(root, filepath.FromSlash(pagePath))
			if custom {
				full = filepath.Join(t.TempDir(), "Page.HTM")
				out = full
			}
			put := func(data string) {
				t.Helper()
				if err := os.WriteFile(full, []byte(data), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			get := func() string {
				t.Helper()
				data, err := os.ReadFile(full)
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			refusedTarget := func(kind, data string, has ...string) {
				t.Helper()
				put(data)
				cannotExport(t, root, out, kind, has...)
				if get() != data {
					t.Error("a refusal changed the target")
				}
			}

			res, page := exported(t, root, out)
			want := pagePath
			if custom {
				want = out
				if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(pagePath))); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("a default page was made: %v", err)
				}
			}
			if res.Path != want {
				t.Errorf("path = %q", res.Path)
			}

			add(t, root, "One more line.")
			_, next := exported(t, root, out)
			if next == page || get() != next {
				t.Error("an unchanged page wasn't replaced")
			}
			put(crlf(page))
			if _, got := exported(t, root, out); got != next {
				t.Error("a CRLF copy wasn't replaced")
			}

			for _, data := range []string{next + "\n", strings.Replace(next, "One more", "One less", 1), "<p>mine</p>\n", ""} {
				refusedTarget("EstimatePageEdited", data, "edited", "move or delete", "--out")
			}

			if err := os.Remove(full); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(full, 0o755); err != nil {
				t.Fatal(err)
			}
			cannotExport(t, root, out, "EstimateTarget", "folder")
			if err := os.Remove(full); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestExportRefusesASymlinkTarget(t *testing.T) {
	for _, custom := range []bool{false, true} {
		root := filled(t)
		_, page := exported(t, root, "")
		elsewhere := filepath.Join(t.TempDir(), "kept.html")
		if err := os.WriteFile(elsewhere, []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
		out, link := "", filepath.Join(root, filepath.FromSlash(pagePath))
		kind := "EstimatePath"
		if custom {
			link = filepath.Join(t.TempDir(), "link.html")
			out, kind = link, "EstimateTarget"
		} else if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		add(t, root, "One more line.")
		for _, target := range []string{elsewhere, filepath.Join(t.TempDir(), "gone.html")} {
			os.Remove(link)
			symlink(t, target, link)
			cannotExport(t, root, out, kind, "symlink")
			if _, err := os.Lstat(filepath.Join(filepath.Dir(target), "gone.html")); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the link was followed: %v", err)
			}
		}
		if data, err := os.ReadFile(elsewhere); err != nil || string(data) != page {
			t.Errorf("the link's target changed: %v", err)
		}
	}
}

func TestExportThroughASymlinkedOutFolder(t *testing.T) {
	root := filled(t)
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "linked")
	symlink(t, dir, link)
	exported(t, root, filepath.Join(link, "page.html"))
}

func TestExportOutName(t *testing.T) {
	root := filled(t)
	write(t, root, "estimates/1-portal/v1-final.md", "the finished copy\n")
	dir := filepath.Join(root, "estimates", "1-portal")
	for _, name := range []string{"v1.md", "v1-final.md", "estimate.json", "page", "page.html.txt", "page.html" + string(filepath.Separator)} {
		cannotExport(t, root, dir+string(filepath.Separator)+name, "EstimateOutName", ".html")
	}
	missing := filepath.Join(t.TempDir(), "no", "page.html")
	cannotExport(t, root, missing, "EstimateOutFolder", "folder")
	if _, err := os.Lstat(filepath.Dir(missing)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder was made: %v", err)
	}
	// A file where the folder should be.
	cannotExport(t, root, filepath.Join(dir, "v1.md", "page.html"), "EstimateOutFolder")
}

func TestExportOutIsRelativeToTheProcess(t *testing.T) {
	root := filled(t)
	dir := t.TempDir()
	t.Chdir(dir)
	res, err := Export(root, 1, "page.html")
	if err != nil || res.Path != "page.html" {
		t.Fatalf("got %+v, %v", res, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "page.html")); err != nil {
		t.Error(err)
	}
}

// failing takes some bytes and then fails.
type failing struct{ *os.File }

func (f failing) Write(data []byte) (int, error) {
	n, _ := f.File.Write(data[:len(data)/2])
	return n, errors.New("disk full")
}

func TestWritePageWhenTheWriteFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.html")
	open := func(flag int) (io.WriteCloser, error) {
		f, err := os.OpenFile(path, flag, 0o644)
		if err != nil {
			return nil, err
		}
		return failing{f}, nil
	}
	err := writePage(open, false, "page.html", 1, []byte("a page"), func() error { return os.Remove(path) })
	wantRefusal(t, err, "EstimateWrite", "page.html", "disk full", "; ")
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the new file was left: %v", err)
	}

	if err := os.WriteFile(path, []byte("an old page"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = writePage(open, true, "page.html", 1, []byte("a page"), func() error { return os.Remove(path) })
	wantRefusal(t, err, "EstimateWrite", "delete", "`daiku estimate export 1` again", "; ")
	if _, err := os.Lstat(path); err != nil {
		t.Errorf("the replaced file was removed: %v", err)
	}
}

// A lock made by a daiku with another wording has a table this one can't read.
func TestExportGivenWithAnUnreadableTable(t *testing.T) {
	root := filled(t)
	give(t, root)
	doc := strings.Replace(readFile(t, root, docPath), "Start to finish", "Elapsed", 1)
	write(t, root, docPath, doc)
	e, err := Load(root, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.Versions[0].Hash = hashOf([]byte(doc))
	if err := save(root, e); err != nil {
		t.Fatal(err)
	}
	cannotExport(t, root, "", "EstimateTimeline", docPath, "`daiku estimate revise 1 --reason <r>`")
}

// S-0071 AC16 with no start date: the template, filled in, exports with no refusal,
// and the page states no date.
func TestExportUndatedTemplate(t *testing.T) {
	root := setUp(t)
	set(t, root, Change{Days: ptr(8)})
	write(t, root, docPath, slotRe.ReplaceAllString(readFile(t, root, docPath), "A booking page for members of the club"))
	res, page := exported(t, root, "")
	if res.Given || res.Words == 0 || res.Words > WordLimit {
		t.Errorf("result = %+v", res)
	}
	if strings.Contains(page, "Starting") || strings.Contains(page, "the week of") {
		t.Error("an undated page states a date")
	}
	if !strings.Contains(page, "Weeks from the start") {
		t.Error("the axis doesn't run from the start")
	}
}

// S-0071 AC19: two readings with different weekdays and the same words draw the same
// page, since the graphic is drawn from the table and the table holds the words.
func TestExportGraphicFollowsTheWords(t *testing.T) {
	tmpl, err := fs.ReadFile(scaffold.EstimatesFS, templatePath)
	if err != nil {
		t.Fatal(err)
	}
	work := forecast.Range{Low: 1, Likely: 2, High: 3}
	readings := []Reading{
		{Work: work, Weekdays: forecast.Range{Low: 5, Likely: 10, High: 20}, Basis: forecast.BasisJudgment},
		{Work: work, Weekdays: forecast.Range{Low: 9, Likely: 11, High: 19}, Basis: forecast.BasisJudgment},
	}
	var pages [2]string
	for i, r := range readings {
		doc, err := replaceBlocks("v1.md", slotRe.ReplaceAll(tmpl, []byte("A booking page")), Answer(r), Timeline(r))
		if err != nil {
			t.Fatal(err)
		}
		lines, at, err := findBlocks("v1.md", doc)
		if err != nil {
			t.Fatal(err)
		}
		tl, ok := readTimeline(lines[at[2]+1 : at[3]])
		if !ok {
			t.Fatalf("reading %d: the table can't be read", i)
		}
		res := printhtml.Render(printhtml.Page{Source: string(doc), Timeline: tl, After: at[3] + 1})
		if res.HTML == nil {
			t.Fatalf("reading %d refused: %v", i, res.Refused)
		}
		pages[i] = string(res.HTML)
	}
	if pages[0] != pages[1] {
		t.Error("the same words gave different pages")
	}
	if !strings.Contains(pages[0], "Shortest: 1 week") || !strings.Contains(pages[0], "Longest: 4 weeks") {
		t.Errorf("the page doesn't show the words:\n%s", pages[0])
	}
}

// S-0071 AC17: the page's text is the document's words and the graphic's labels. It
// holds no ticket id, no daiku term and no path of the workspace.
func TestExportPageHoldsNoWorkspaceText(t *testing.T) {
	root := filled(t)
	_, page := exported(t, root, "")
	if id := regexp.MustCompile(`\b[A-Z]-[0-9]{4}\b`).FindString(page); id != "" {
		t.Errorf("the page holds the id %q", id)
	}
	for _, s := range []string{filepath.ToSlash(root), filepath.ToSlash(filepath.Dir(root)), "estimates/", ".daiku", "daiku"} {
		if strings.Contains(page, s) {
			t.Errorf("the page holds %q", s)
		}
	}
}

// typical is what a person might write in each slot of the shipped templates, by
// a part of the slot's own words.
var typical = map[string]string{
	"what has changed":     "We have now broken the work into pieces, so this range comes from a closer look at each one.",
	"what will be built":   "An online booking page where members of the club reserve courts and pay for them.",
	"is included":          "Signing in, booking a court and paying by card.",
	"working days a week":  "Four working days a week go into this.",
	"we wait on":           "We expect to wait three working days for the legal review.",
	"spare working days":   "Two spare working days are added.",
	"left unanswered":      "We have assumed one kind of membership.",
	"our own judgment":     "We judged the work at eight days.",
	"is not included":      "A mobile app.",
	"could move the dates": "Code we haven't worked in before could move the dates later.",
}

func typicalText(t *testing.T, doc string) string {
	t.Helper()
	return slotRe.ReplaceAllStringFunc(doc, func(slot string) string {
		for has, text := range typical {
			if strings.Contains(slot, has) {
				return text
			}
		}
		t.Fatalf("no typical text for %s", slot)
		return slot
	})
}

// R26, R28, AC24, D19: the shipped template, filled in, exports with no line
// refused in all four cases, and leaves the earlier page as it was.
func TestExportTheRefinedTemplate(t *testing.T) {
	for name, c := range map[string]struct{ start, changed bool }{
		"dated, changed":   {true, true},
		"dated, new":       {true, false},
		"undated, changed": {false, true},
		"undated, new":     {false, false},
	} {
		t.Run(name, func(t *testing.T) {
			root := planned(t)
			first := Change{Days: ptr(8)}
			if c.start {
				first.Start = ptr("2027-01-04")
			}
			set(t, root, first)
			write(t, root, docPath, typicalText(t, readFile(t, root, docPath)))
			res, earlier := exported(t, root, "")
			if res.Limit != WordLimit || res.Pages != 1 {
				t.Errorf("first: limit = %d, pages = %d", res.Limit, res.Pages)
			}
			if c.changed {
				give(t, root)
			}
			revise(t, root, portal)
			set(t, root, Change{Days: ptr(8), Pieces: []Piece{signIn, pay}, Buffer: ptr(2)})
			doc := typicalText(t, readFile(t, root, planDoc))
			write(t, root, planDoc, doc)
			if strings.Contains(doc, "## What changed and why") != c.changed {
				t.Fatalf("v2.md:\n%s", doc)
			}
			res, err := Export(root, 1, "")
			if err != nil || res.Refused != nil || res.Unsupported != nil || res.Warned != nil || res.Links != nil || res.Path != "estimates/1-portal/v2-final.html" {
				t.Fatalf("export = %+v, %v", res, err)
			}
			if res.Limit != PlannedWordLimit || res.Pages != 2 || res.Words == 0 || res.Words > res.Limit {
				t.Errorf("limit = %d, pages = %d, words = %d", res.Limit, res.Pages, res.Words)
			}
			page := readFile(t, root, res.Path)
			for _, s := range []string{"Road map", "Sign in", "Pay", "from when we start"} {
				if s == "from when we start" && c.start {
					s = "the week of"
				}
				if !strings.Contains(page, s) {
					t.Errorf("the page lacks %q", s)
				}
			}
			if readFile(t, root, pagePath) != earlier {
				t.Error("the earlier page changed")
			}
		})
	}
}

func TestExportPlannedWordLimit(t *testing.T) {
	if PlannedWordLimit != 800 || WordLimit != 350 {
		t.Fatalf("limits = %d, %d", WordLimit, PlannedWordLimit)
	}
	root := plannedDraft(t, signIn, pay)
	write(t, root, planDoc, readFile(t, root, planDoc)+"\n"+strings.Repeat("word ", PlannedWordLimit)+"\n")
	res, err := Export(root, 1, "")
	if err != nil || res.Path == "" || res.Words <= res.Limit || res.Limit != PlannedWordLimit {
		t.Errorf("export = %+v, %v", res, err)
	}
}
