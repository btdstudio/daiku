package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/viewrules"
)

var sgrSeq = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// sgrAllowed is AC11's set: the 16 ANSI colours (30-37, 40-47, 90-97,
// 100-107), the default colours (39, 49), and 0, 1, 2, 7, 22, 27.
func sgrAllowed(p int) bool {
	switch {
	case p == 0, p == 1, p == 2, p == 7, p == 22, p == 27, p == 39, p == 49:
		return true
	case p >= 30 && p <= 37, p >= 40 && p <= 47, p >= 90 && p <= 97, p >= 100 && p <= 107:
		return true
	}
	return false
}

// checkSGR parses every CSI ... m in out and returns how many it saw. Lip Gloss
// writes full SGR whatever the terminal, so the raw frame has colour on.
func checkSGR(t *testing.T, name, out string) int {
	t.Helper()
	seqs := sgrSeq.FindAllStringSubmatch(out, -1)
	for _, m := range seqs {
		for _, f := range strings.Split(m[1], ";") {
			n := 0 // a bare "ESC[m" is a reset
			if f != "" {
				var err error
				if n, err = strconv.Atoi(f); err != nil {
					t.Errorf("%s: SGR parameter %q is not a number in %q", name, f, m[0])
					continue
				}
			}
			if !sgrAllowed(n) {
				t.Errorf("%s: SGR parameter %d outside the AC11 set in %q", name, n, m[0])
			}
		}
	}
	return len(seqs)
}

// TestColourStaysInTheAnsiSet renders unstripped frames and checks every SGR
// parameter (AC11, N6).
func TestColourStaysInTheAnsiSet(t *testing.T) {
	gates := []string{"draft", "in-progress", "await-approval", "approved", "complete", "skipped", "not started"}
	var gv viewrules.View
	for i, g := range gates {
		gv.Plan.Plans = append(gv.Plan.Plans, planRow(fmt.Sprintf("%d-plan", i), g))
	}
	total := 0
	for _, sz := range sizes {
		views := map[string]*Model{
			"next-mixed": open(t, copyFixture(t, "next-mixed"), sz.w, sz.h),
			"hostile":    open(t, hostileWorkspace(t), sz.w, sz.h),
			"gates":      synthetic(gv, sz.w, sz.h),
		}
		for name, m := range views {
			frames := map[string]string{"build": m.View().Content}
			press(m, "tab")
			frames["plan"] = m.View().Content
			press(m, "v")
			frames["plan-board"] = m.View().Content
			press(m, "v", "tab", "v")
			frames["build-board"] = m.View().Content
			press(m, "v", "?")
			frames["help"] = m.View().Content
			press(m, "?")
			for tab, out := range frames {
				label := fmt.Sprintf("%s %s %dx%d", name, tab, sz.w, sz.h)
				n := checkSGR(t, label, out)
				if n == 0 {
					t.Errorf("%s: no SGR sequence found, the check would pass vacuously", label)
				}
				total += n
			}
		}
	}
	t.Logf("checked %d SGR sequences", total)
}

func TestSGRCheckSeesBadParameters(t *testing.T) {
	for _, bad := range []string{"\x1b[38;5;3m", "\x1b[38;2;1;2;3m", "\x1b[48;5;9m", "\x1b[4m"} {
		seen := false
		for _, m := range sgrSeq.FindAllStringSubmatch(bad, -1) {
			for _, f := range strings.Split(m[1], ";") {
				n, _ := strconv.Atoi(f)
				if !sgrAllowed(n) {
					seen = true
				}
			}
		}
		if !seen {
			t.Errorf("%q should have a parameter outside the set", bad)
		}
	}
}

// TestDetailColourStaysInTheAnsiSet runs the SGR scan on detail frames: a
// strip, a file, a note and an error, at 40 and 100 columns (AC23).
func TestDetailColourStaysInTheAnsiSet(t *testing.T) {
	for _, sz := range []size{{40, 20}, {100, 30}} {
		root := hostileDetailWorkspace(t)
		m := open(t, root, sz.w, sz.h)
		press(m, "tab")
		frames := map[string]string{}
		openList(m, hostilePlan)
		frames["strip"] = m.View().Content
		feed(m, enter(m))
		frames["file"] = m.View().Content
		press(m, "esc", "esc")
		writeFile(t, root, "plan/specs/1-auth-flow/tickets/E-0001.md", strings.Repeat("a", 2<<20))
		openList(m, readyFile)
		frames["note"] = m.View().Content
		press(m, "esc")
		m.tabs[tabPlan].targets["1-auth-flow"] = target{path: "../outside.md"}
		openList(m, "1-auth-flow")
		frames["error"] = m.View().Content
		for name, out := range frames {
			label := fmt.Sprintf("detail %s %dx%d", name, sz.w, sz.h)
			if checkSGR(t, label, out) == 0 {
				t.Errorf("%s: no SGR sequence found, the check would pass vacuously", label)
			}
		}
	}
}
