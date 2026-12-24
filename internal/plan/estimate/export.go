package estimate

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/printhtml"
	"github.com/btdstudio/daiku/internal/core/workspace"
	"github.com/btdstudio/daiku/internal/text"
)

// The most words that fit on the printed page of a first estimate (S-0071 D17),
// and on the two of a planned version (D19). A page over its limit is still
// written.
const (
	WordLimit        = 350
	PlannedWordLimit = 800
)

// ExportResult is what Export did. A page was written exactly when Path isn't
// empty, and that is when Refused and Unsupported are.
type ExportResult struct {
	Estimate Estimate
	Given    bool // the version exported is locked
	// Path is the page written: out as passed, else the default path,
	// slash-separated and relative to the root.
	Path        string
	Refused     []Finding           // lines that mustn't reach a reader
	Warned      []Finding           // words a reader may not know
	Unsupported []printhtml.Problem // lines the page can't show as written
	Links       []printhtml.Problem // links that lost their address
	Words       int
	Limit       int // the most words for this kind of version
	Pages       int // the printed pages Limit stands for
}

// Export writes the page of estimate id's last version to out, or beside its
// document when out is "". A relative out is relative to the process's folder.
// Only the page is written, and only when no line is refused and the target is
// absent or an unchanged page (D19 to D22).
func Export(root string, id int, out string) (ExportResult, error) {
	e, err := Load(root, id)
	if err != nil {
		return ExportResult{}, err
	}
	v := e.Versions[len(e.Versions)-1]
	res := ExportResult{Estimate: e, Given: v.GivenAt != "", Limit: WordLimit, Pages: 1}
	if v.Plan != "" {
		res.Limit, res.Pages = PlannedWordLimit, 2
	}
	path, full := out, out
	if out == "" {
		path = fmt.Sprintf("%s/v%d-final.html", e.Dir, v.Version)
		full = filepath.Join(root, filepath.FromSlash(path))
	} else if ext := strings.ToLower(filepath.Ext(out)); ext != ".html" && ext != ".htm" {
		return ExportResult{}, errs.New("EstimateOutName", fmt.Sprintf(
			"daiku: --out %s isn't the name of a page; end it in .html or .htm", out))
	}

	rel := e.Document(v)
	var doc []byte
	if res.Given {
		// The hash is the only check of its text (D2).
		if doc, err = readDocument(root, rel); err != nil {
			return ExportResult{}, err
		}
		if hashOf(doc) != v.Hash {
			return ExportResult{}, errs.New("EstimateEdited", fmt.Sprintf(
				"daiku: %s has changed since it was given on %s; restore that text, or start a new version with `daiku estimate revise %d --reason <r>`", rel, v.GivenAt, e.ID))
		}
	} else {
		// Before the read, so errors come in give's order.
		if _, err := reading(e, v); err != nil {
			return ExportResult{}, err
		}
		if doc, err = readDocument(root, rel); err != nil {
			return ExportResult{}, err
		}
		if res.Refused, res.Warned, err = checkDraft(root, e, v, doc); err != nil {
			return ExportResult{}, err
		}
	}

	lines, at, err := findBlocks(rel, doc, v.Plan != "")
	if err != nil {
		return ExportResult{}, err
	}
	timeline, readable := readTimeline(lines[at[2]+1 : at[3]])
	page := printhtml.Render(printhtml.Page{Source: string(doc), Timeline: timeline, After: at[3] + 1})
	res.Unsupported = append(openComments(lines, at), page.Refused...)
	slices.SortStableFunc(res.Unsupported, func(a, b printhtml.Problem) int { return cmp.Compare(a.Line, b.Line) })
	res.Links, res.Words = page.Warned, page.Words
	if len(res.Refused) > 0 || len(res.Unsupported) > 0 {
		return res, nil
	}
	// After the refusals, which may be why the table can't be read.
	if !readable {
		remedy := fmt.Sprintf("run `daiku estimate set %d` again", e.ID)
		if res.Given {
			remedy = fmt.Sprintf("start a new version with `daiku estimate revise %d --reason <r>`", e.ID)
		}
		return ExportResult{}, errs.New("EstimateTimeline", fmt.Sprintf(
			"daiku: %s: the timeline table after line %d can't be read; %s", rel, at[2]+1, remedy))
	}

	exists, err := checkTarget(root, path, full, out == "")
	if err != nil {
		return ExportResult{}, err
	}
	open := func(flag int) (io.WriteCloser, error) {
		if out == "" {
			return workspace.OpenFile(root, full, flag, 0o644)
		}
		return os.OpenFile(full, flag, 0o644)
	}
	if err := writePage(open, exists, path, e.ID, page.HTML, func() error { return os.Remove(full) }); err != nil {
		return ExportResult{}, err
	}
	res.Path = path
	return res, nil
}

// openComments lists each comment that is still open where a marker line starts,
// by the line it opens on. Such a comment could hide one of daiku's blocks.
func openComments(lines []string, markerAt []int) []printhtml.Problem {
	doc := strings.Join(lines, "")
	starts := make([]int, len(lines))
	for i := 1; i < len(lines); i++ {
		starts[i] = starts[i-1] + len(lines[i-1])
	}
	var out []printhtml.Problem
	for from := 0; ; {
		n := strings.Index(doc[from:], "<!--")
		if n < 0 {
			return out
		}
		open := from + n
		before := doc[:open]
		if (len(before)-len(strings.TrimRight(before, `\`)))%2 == 1 { // escaped, so text
			from = open + 1
			continue
		}
		end := strings.Index(doc[open+2:], "-->") // "<!-->" is a whole comment
		if end < 0 {
			return out // printhtml refuses it
		}
		end += open + 2 + len("-->")
		for _, m := range markerAt {
			if open < starts[m] && starts[m] < end {
				line := strings.Count(before, "\n")
				out = append(out, printhtml.Problem{
					Line: line + 1,
					What: fmt.Sprintf("a comment that runs over the marker on line %d", m+1),
					Text: strings.TrimRight(lines[line], "\r\n"),
				})
				break
			}
		}
		from = end
	}
}

var lengthRe = regexp.MustCompile(`^([0-9]+) (working day|week|month)s?$`)

// readTimeline reads the table Timeline wrote, from the lines between the
// timeline markers, so the graphic states only what the document does (D9).
func readTimeline(block []string) (printhtml.Timeline, bool) {
	var names, lengths, finishes []string
	for _, l := range block {
		l = strings.TrimSpace(l)
		if len(l) < 2 || l[0] != '|' || l[len(l)-1] != '|' {
			continue
		}
		cells := strings.Split(l[1:len(l)-1], "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		row := map[string]*[]string{"": &names, "Start to finish": &lengths, "Finish": &finishes}[cells[0]]
		if row == nil {
			continue
		}
		if len(cells) != 4 || *row != nil || slices.Contains(cells[1:], "") {
			return printhtml.Timeline{}, false
		}
		*row = cells[1:]
	}
	if names == nil || lengths == nil {
		return printhtml.Timeline{}, false
	}
	var t printhtml.Timeline
	for i, length := range lengths {
		m := lengthRe.FindStringSubmatch(length)
		if m == nil || t.Unit != "" && t.Unit != m[2] {
			return printhtml.Timeline{}, false
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 {
			return printhtml.Timeline{}, false
		}
		t.Unit = m[2]
		if finishes != nil {
			length += ", " + finishes[i]
		}
		t.Bars = append(t.Bars, printhtml.Bar{Name: names[i], Length: n, Text: length})
	}
	return t, true
}

// pathRefusal refuses a path that workspace.CheckPath did. The advice about a
// link is left off where the message already says what to do.
func pathRefusal(err error) error {
	msg := err.Error()
	if !errors.Is(err, workspace.ErrNotRegular) {
		msg += "; replace the link with a real folder or file"
	}
	return errs.WrapMsg("EstimatePath", msg, err)
}

// checkTarget says whether the page's target is there, and refuses one that
// mustn't be replaced (D19 to D21). path is how messages name it, and inside is
// set for the default path.
func checkTarget(root, path, full string, inside bool) (exists bool, err error) {
	refuse := func(kind, format string, args ...any) (bool, error) {
		return false, errs.New(kind, "daiku: "+fmt.Sprintf(format, args...))
	}
	if inside {
		if err := workspace.CheckPath(root, full); err != nil {
			return false, pathRefusal(err)
		}
	} else {
		// Not filepath.Dir, which would tidy "a/b/.." past a link.
		dir, _ := filepath.Split(full)
		if info, err := os.Stat(cmp.Or(dir, ".")); err != nil || !info.IsDir() {
			return refuse("EstimateOutFolder", "--out %s: its folder doesn't exist; create the folder, or pass another --out", path)
		}
	}
	info, err := os.Lstat(full)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return refuse("EstimateTarget", "cannot check %s: %s; pass another --out", path, text.ShownPathErrorText(err))
	case info.Mode()&fs.ModeSymlink != 0:
		return refuse("EstimateTarget", "%s is a symlink; delete the link, or pass another --out", path)
	case info.IsDir():
		return refuse("EstimateTarget", "%s is a folder; move or delete it, or pass another --out", path)
	case !info.Mode().IsRegular():
		return refuse("EstimateTarget", "%s isn't a regular file; pass another --out", path)
	}
	old, err := os.ReadFile(full)
	if err != nil {
		return refuse("EstimateTarget", "cannot read %s: %s; make it readable, or pass another --out", path, text.ShownPathErrorText(err))
	}
	if !printhtml.Unchanged(old) {
		return refuse("EstimatePageEdited", "%s was edited or isn't a page from `daiku estimate export`; move or delete it, or pass another --out", path)
	}
	return true, nil
}

// writePage writes data to the target open opens. A new file is created
// exclusively, and removed if the write fails (D22).
func writePage(open func(flag int) (io.WriteCloser, error), exists bool, path string, id int, data []byte, remove func() error) error {
	flag, remedy := os.O_WRONLY|os.O_CREATE|os.O_EXCL, "make its folder writable"
	if exists {
		flag, remedy = os.O_WRONLY|os.O_TRUNC, "make it writable"
	}
	fail := func(err error, remedy string) error {
		return errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s: %s; %s", path, text.ShownPathErrorText(err), remedy), err)
	}
	f, err := open(flag)
	if err != nil {
		return fail(err, remedy)
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		return nil
	}
	again := fmt.Sprintf("run `daiku estimate export %d` again", id)
	if !exists && remove() == nil {
		return fail(err, remedy+", then "+again)
	}
	return fail(err, "delete the file and "+again)
}
