package fixtures

import (
	"strings"
	"testing"
)

// twenty is 20 lines, linea to linet, with the numbered ones in capitals (LINEb).
func twenty(changed ...int) string {
	var b strings.Builder
	for i := 1; i <= 20; i++ {
		word := "line"
		for _, c := range changed {
			if c == i {
				word = "LINE"
			}
		}
		b.WriteString(word + string(rune('a'+i-1)) + "\n")
	}
	return b.String()
}

func TestUnifiedDiff(t *testing.T) {
	for _, c := range []struct {
		name, old, new, want string
	}{
		{"same", "a\nb\n", "a\nb\n", ""},
		{
			"one line changed",
			"a\nb\nc\n", "a\nB\nc\n",
			"--- expected\n+++ actual\n@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n",
		},
		{
			// similar ends a line at a lone CR too, so "x\ry" is two lines.
			"lone CR ends a line",
			"a\nx y\n", "a\nx\ry\n",
			"--- expected\n+++ actual\n@@ -1,2 +1,3 @@\n a\n-x y\n+x\r+y\n",
		},
		{
			"missing newline hint",
			"a\n", "b",
			"--- expected\n+++ actual\n@@ -1 +1 @@\n-a\n+b\n\\ No newline at end of file\n",
		},
		{
			"both lack the newline",
			"a", "b",
			"--- expected\n+++ actual\n@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+b\n\\ No newline at end of file\n",
		},
		{
			"insert into empty",
			"", "x\n",
			"--- expected\n+++ actual\n@@ -0,0 +1 @@\n+x\n",
		},
		{
			"delete everything",
			"x\ny\n", "",
			"--- expected\n+++ actual\n@@ -1,2 +0,0 @@\n-x\n-y\n",
		},
		{
			"added lines in the middle",
			"a\nb\nc\n", "a\nb\nx\ny\nc\n",
			"--- expected\n+++ actual\n@@ -1,3 +1,5 @@\n a\n b\n+x\n+y\n c\n",
		},
		{
			"hunks split when the gap is more than six lines",
			twenty(2, 19), twenty(),
			"--- expected\n+++ actual\n" +
				"@@ -1,5 +1,5 @@\n linea\n-LINEb\n+lineb\n linec\n lined\n linee\n" +
				"@@ -16,5 +16,5 @@\n linep\n lineq\n liner\n-LINEs\n+lines\n linet\n",
		},
		{
			"hunks merge when the gap is six lines or less",
			twenty(2, 9), twenty(),
			"--- expected\n+++ actual\n" +
				"@@ -1,12 +1,12 @@\n linea\n-LINEb\n+lineb\n linec\n lined\n linee\n linef\n lineg\n lineh\n" +
				"-LINEi\n+linei\n linej\n linek\n linel\n",
		},
	} {
		if got := unifiedDiff(c.old, c.new, "expected", "actual", 3); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
