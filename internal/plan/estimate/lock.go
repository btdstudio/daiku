package estimate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	buildlayout "github.com/btdstudio/daiku/internal/build/layout"
	"github.com/btdstudio/daiku/internal/core/errs"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/ticket"
	"github.com/btdstudio/daiku/internal/core/workspace"
	planlayout "github.com/btdstudio/daiku/internal/plan/layout"
	"github.com/btdstudio/daiku/internal/state"
	"github.com/btdstudio/daiku/internal/text"
)

// DocState is how a given version's document compares with what was locked.
type DocState string

const (
	Unchanged DocState = "unchanged"
	Edited    DocState = "edited"
	Missing   DocState = "missing"
)

// Document is the path of v's document, slash-separated, relative to the root.
func (e Estimate) Document(v Version) string {
	return fmt.Sprintf("%s/v%d.md", e.Dir, v.Version)
}

// hashOf is the lock on a document: SHA-256 in hex, with CRLF read as LF, so a
// line-ending conversion isn't an edit (D22).
func hashOf(doc []byte) string {
	sum := sha256.Sum256(bytes.ReplaceAll(doc, []byte("\r\n"), []byte("\n")))
	return hex.EncodeToString(sum[:])
}

// CheckDocument says whether the document of v, a given version of e, is still
// what was locked.
func CheckDocument(root string, e Estimate, v Version) (DocState, error) {
	doc, err := readDocument(root, e.Document(v))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return Missing, nil
	case err != nil:
		return "", err
	case hashOf(doc) != v.Hash:
		return Edited, nil
	}
	return Unchanged, nil
}

// readDocument reads rel, which mustn't be reached through a symlink.
func readDocument(root, rel string) ([]byte, error) {
	if workspace.ThroughSymlink(root, rel) != "" {
		return nil, errs.New("EstimatePath", "daiku: "+rel+": it is reached through a symlink; replace the link with a real folder or file")
	}
	data, err := workspace.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, errs.WrapMsg("EstimateDocument", fmt.Sprintf("daiku: cannot read %s: %s; restore it as a readable file", rel, text.ShownPathErrorText(err)), err)
	}
	return data, nil
}

// The kinds of Finding. The first three refuse the lock; FindingWord only warns.
const (
	FindingTicket = "ticket" // a ticket id
	FindingDaiku  = "daiku"  // the word daiku
	FindingSlot   = "slot"   // a slot nobody filled in
	FindingWord   = "word"   // a word of daiku's that a reader may not know
)

// Finding is a line of a document that Give objects to.
type Finding struct {
	Line int // from 1
	Kind string
	Text string // the line as written, without its ending
}

// GiveResult is what Give did. Refused is empty exactly when it locked.
type GiveResult struct {
	Estimate Estimate
	Refused  []Finding
	Warned   []Finding
	Warnings []outcome.Warning // how a planned version's plan has moved on (D8)
}

var (
	ticketRe = wordRe(`[SN]-\d{4,}`)
	daikuRe  = wordRe(`(?i:daiku)`)
	warnRe   = wordRe(`(?i:(?:gate|phase|intake|breakdown|ticket|room)s?)`)
)

// wordRe matches pattern where no letter or digit is on either side. "_" doesn't
// join words here, because markdown uses it for italics.
func wordRe(pattern string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\pL\pN])(?:` + pattern + `)(?:$|[^\pL\pN])`)
}

// Give locks the document of estimate id's last version, recording today and the
// document's hash, unless a line of it mustn't reach a reader. Only the record is
// written, and only on a lock.
func Give(root string, id int, today string) (GiveResult, error) {
	e, err := Load(root, id)
	if err != nil {
		return GiveResult{}, err
	}
	v := &e.Versions[len(e.Versions)-1]
	if v.GivenAt != "" {
		return GiveResult{}, errs.New("EstimateGiven", fmt.Sprintf(
			"daiku: estimate %d is already given: version %d was locked on %s; start a new version with `daiku estimate revise %d --reason <r>`", id, v.Version, v.GivenAt, id))
	}
	if _, err := time.Parse(time.DateOnly, today); err != nil {
		return GiveResult{}, errs.New("EstimateDate", fmt.Sprintf("daiku: today's date is %q; pass it as YYYY-MM-DD", today))
	}
	// Before the read, so that no range is reported ahead of an unreadable document.
	if _, err := reading(e, *v); err != nil {
		return GiveResult{}, err
	}
	doc, err := readDocument(root, e.Document(*v))
	if err != nil {
		return GiveResult{}, err
	}
	res := GiveResult{}
	res.Refused, res.Warned, err = checkDraft(root, e, *v, doc)
	if err != nil {
		return GiveResult{}, err
	}
	if v.Plan != "" {
		res.Warnings = planWarnings(root, id, *v)
	}
	if len(res.Refused) == 0 {
		v.GivenAt, v.Hash = today, hashOf(doc)
		if err := save(root, e); err != nil {
			return GiveResult{}, errs.WrapMsg("EstimateWrite", fmt.Sprintf("daiku: cannot write %s/%s: %s; make it writable",
				e.Dir, recordFile, text.ShownPathErrorText(err)), err)
		}
	}
	res.Estimate = e
	return res, nil
}

// reading is v's range, or an error that says to set one.
func reading(e Estimate, v Version) (Reading, error) {
	r, ok := v.Reading()
	if !ok {
		return Reading{}, errs.New("EstimateRange", fmt.Sprintf("daiku: estimate %d has no range yet; run `daiku estimate set %d` first", e.ID, e.ID))
	}
	return r, nil
}

// checkDraft checks doc, the bytes of v's document, as a draft of e: v has a
// range, daiku's blocks match it, a planned version has pieces, and no line holds
// what mustn't reach a reader.
func checkDraft(root string, e Estimate, v Version, doc []byte) (refused, warned []Finding, err error) {
	r, err := reading(e, v)
	if err != nil {
		return nil, nil, err
	}
	rel := e.Document(v)
	stale, err := staleBlocks(rel, doc, blockTexts(v, r)...)
	if err != nil {
		return nil, nil, err
	}
	if len(stale) > 0 {
		blocks := fmt.Sprintf("the block on line %d doesn't", stale[0])
		if n := len(stale) - 1; n > 0 {
			numbers := make([]string, n)
			for i, line := range stale[:n] {
				numbers[i] = strconv.Itoa(line)
			}
			blocks = fmt.Sprintf("the blocks on lines %s and %d don't", strings.Join(numbers, ", "), stale[n])
		}
		return nil, nil, errs.New("EstimateStale", fmt.Sprintf(
			"daiku: %s: %s match %s; run `daiku estimate set %d` again", rel, blocks, recordFile, e.ID))
	}
	if v.Plan != "" && len(v.Pieces) == 0 {
		return nil, nil, errs.New("EstimatePiece", fmt.Sprintf(
			"daiku: estimate %d: version %d has no pieces; name them all with `daiku estimate set %d --piece \"<name>=<ticket>,<ticket>\"...`", e.ID, v.Version, e.ID))
	}
	ids, err := ticketIDs(root)
	if err != nil {
		return nil, nil, err
	}
	return check(rel, doc, ids, v.Plan != "")
}

// check reads every line of doc but daiku's marker lines (D21), and returns what
// refuses the lock and what only warns, in line order. ids matches the
// workspace's ticket ids, and is nil when there are none. planned says the
// document has a road map.
func check(name string, doc []byte, ids *regexp.Regexp, planned bool) (refused, warned []Finding, err error) {
	lines, markerAt, err := findBlocks(name, doc, planned)
	if err != nil {
		return nil, nil, err
	}
	for i, l := range lines {
		if slices.Contains(markerAt, i) {
			continue
		}
		l = strings.TrimRight(l, "\r\n")
		found := func(kind string) Finding { return Finding{Line: i + 1, Kind: kind, Text: l} }
		if ticketRe.MatchString(l) || ids != nil && ids.MatchString(l) {
			refused = append(refused, found(FindingTicket))
		}
		if daikuRe.MatchString(l) {
			refused = append(refused, found(FindingDaiku))
		}
		if strings.Contains(l, "FILL IN") { // D20: half a slot still counts
			refused = append(refused, found(FindingSlot))
		}
		if warnRe.MatchString(l) {
			warned = append(warned, found(FindingWord))
		}
	}
	return refused, warned, nil
}

// ticketIDs matches any ticket id in the workspace: a planned or inbox ticket's
// file name, or a build in STATE.json. It is nil when there are none. Ticket files
// aren't parsed, so a broken one still counts.
func ticketIDs(root string) (*regexp.Regexp, error) {
	var ids []string
	add := func(id string) {
		if ticket.IDRe.MatchString(id) {
			ids = append(ids, regexp.QuoteMeta(id))
		}
	}
	read := func(dir string) ([]fs.DirEntry, error) {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, errs.WrapMsg("EstimateUnreadable", fmt.Sprintf("daiku: cannot read %s/: %s; make it a readable folder", dir, text.ShownPathErrorText(err)), err)
		}
		return entries, nil
	}
	changes, err := read(planlayout.SpecsDir)
	if err != nil {
		return nil, err
	}
	dirs := []string{buildlayout.TicketsDir}
	for _, c := range changes {
		if c.IsDir() {
			dirs = append(dirs, planlayout.SpecsDir+"/"+c.Name()+"/tickets")
		}
	}
	for _, dir := range dirs {
		entries, err := read(dir)
		if err != nil {
			return nil, err
		}
		for _, f := range entries {
			if id, ok := strings.CutSuffix(f.Name(), ".md"); ok {
				add(id)
			}
		}
	}
	recorded, err := state.ReadChanges(root)
	if err != nil {
		return nil, errs.WrapMsg("EstimateState", err.Error()+"; fix it, then run the command again", err)
	}
	for name, c := range recorded {
		if c != nil && c.Loop == state.BuildLoop {
			add(name)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return wordRe(strings.Join(ids, "|")), nil
}
