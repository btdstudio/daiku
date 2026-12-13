package shown

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var sgrRE = regexp.MustCompile("\x1b\\[([0-9;:]*)m")

// allowed reports whether an SGR parameter is in AC11's set: the 16 ANSI
// colours, bold, faint, reverse and their resets.
func allowed(p int) bool {
	switch {
	case p == 0, p == 1, p == 2, p == 7, p == 22, p == 27, p == 39, p == 49:
		return true
	case p >= 30 && p <= 37, p >= 40 && p <= 47, p >= 90 && p <= 97, p >= 100 && p <= 107:
		return true
	}
	return false
}

func TestRolesUseOnlyAnsiSixteen(t *testing.T) {
	roles := []Role{InBuild, Ready, Draft, Done, Next, Dim, Header, Selection, Error}
	for _, r := range roles {
		out := Paint(r, Lit("text")).s
		m := sgrRE.FindAllStringSubmatch(out, -1)
		if len(m) == 0 {
			t.Errorf("role %d: no SGR in %q", r, out)
		}
		for _, g := range m {
			for _, f := range strings.Split(g[1], ";") {
				n, err := strconv.Atoi(f)
				if f == "" {
					n, err = 0, nil // a bare \x1b[m is a reset
				}
				if err != nil || !allowed(n) {
					t.Errorf("role %d: SGR param %q not allowed in %q", r, f, out)
				}
			}
		}
		if !strings.Contains(out, "text") {
			t.Errorf("role %d lost the text: %q", r, out)
		}
	}
}

func TestSelectionIsReverse(t *testing.T) {
	if out := Paint(Selection, Lit("x")).s; !strings.Contains(out, "\x1b[7m") {
		t.Errorf("selection is not reverse: %q", out)
	}
}

func TestPaintKeepsWidth(t *testing.T) {
	if got := Width(Paint(Next, Lit("abc"))); got != 3 {
		t.Errorf("width %d", got)
	}
	if got := Paint(Header, Shown{}); got != (Shown{}) {
		t.Errorf("empty painted: %q", got.s)
	}
}

func TestIconsDistinct(t *testing.T) {
	seen := map[string]string{}
	for _, n := range []string{"half", "open", "dashed", "check", "slashed"} {
		g := Icon(n).s
		if g == "" {
			t.Errorf("%s: empty", n)
		}
		if prev, ok := seen[g]; ok {
			t.Errorf("%s and %s share %q", prev, n, g)
		}
		seen[g] = n
	}
	if Icon("nope") != Icon("dashed") {
		t.Errorf("unknown name should draw dashed")
	}
}
