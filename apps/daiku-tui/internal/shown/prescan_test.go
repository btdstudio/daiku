package shown

import (
	"strconv"
	"strings"
	"testing"
	"time"
)

func deep(n int, unit string) string { return strings.Repeat(unit, n) + "x" }

func rep(n int, unit string) string { return strings.Repeat(unit, n) }

func TestNestDepth(t *testing.T) {
	list := func(n int) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(strings.Repeat("  ", i) + "- item\n")
		}
		return b.String()
	}
	ordered := func(n int, closer string) string {
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(strings.Repeat("  ", i) + "1" + closer + " item\n")
		}
		return b.String()
	}
	cases := []struct {
		name, in string
		over     bool
	}{
		{"quote 32", deep(32, ">"), false},
		{"quote 33", deep(33, ">"), true},
		{"quote spaced 32", deep(32, "> "), false},
		{"quote spaced 33", deep(33, "> "), true},
		{"list 32", list(32), false},
		{"list 33", list(33), true},
		{"mix 32", rep(16, "> - ") + "x", false},
		{"mix 33", rep(16, "> - ") + "> x", true},
		{"ordered dot 32", ordered(32, "."), false},
		{"ordered dot 33", ordered(33, "."), true},
		{"ordered paren 33", ordered(33, ")"), true},
		{"star and plus", rep(16, "* ") + rep(17, "+ ") + "x", true},
		{"indented code", strings.Repeat(" ", 80) + "code", true},
		{"indent 64", strings.Repeat(" ", 64) + "x", false},
		{"tab counts 4", strings.Repeat("\t", 17) + "x", true},
		{"plain", "just text\n- a\n  - b\n> q\n", false},
		{"dash no space", deep(40, "-"), false},
		{"number no space", "1.item", false},
		{"empty", "", false},
	}
	for _, c := range cases {
		if got := nestDepth(Doc([]byte(c.in))); got != c.over {
			t.Errorf("%s: got %v, want %v", c.name, got, c.over)
		}
	}
}

func TestNestDepthIsFast(t *testing.T) {
	in := []byte(strings.Repeat(">", 20000))
	start := time.Now()
	over := nestDepth(Doc(in))
	d := time.Since(start)
	t.Logf("20000 > on one line: %v", d)
	if !over {
		t.Error("not over")
	}
	if d > time.Second {
		t.Errorf("took %v", d)
	}
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString("line " + strconv.Itoa(i) + "\n")
	}
	start = time.Now()
	nestDepth(Doc([]byte(b.String())))
	t.Logf("5000 plain lines: %v", time.Since(start))
}
