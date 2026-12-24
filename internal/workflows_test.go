package internal_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// usesKey finds a `uses` key: at the start of a line or inside `{...}`, quoted or not.
var usesKey = regexp.MustCompile(`(^\s*(-\s+)?|[\[{,]\s*)["']?uses["']?\s*:`)

// pinnedUses is the one accepted form. The version ends the line, so Dependabot
// updates it with the commit.
var pinnedUses = regexp.MustCompile(`^\s*(-\s+)?uses:\s+[A-Za-z0-9][\w-]*(/[\w.-]+)+@[0-9a-f]{40}\s+#\s+v\d+\.\d+\.\d+\s*$`)

// unpinnedUses returns the numbers of the lines that use an action without a pin.
func unpinnedUses(text string) []int {
	var bad []int
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if usesKey.MatchString(line) && !pinnedUses.MatchString(line) {
			bad = append(bad, i+1)
		}
	}
	return bad
}

// TestWorkflowActionsArePinned fails on an action named by a tag or a branch,
// which can be moved to other code.
func TestWorkflowActionsArePinned(t *testing.T) {
	var files []string
	for _, pattern := range []string{"*.yml", "*.yaml"} {
		found, err := filepath.Glob("../.github/workflows/" + pattern)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	if len(files) == 0 {
		t.Fatal("no workflow found; fix the path in this test")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range unpinnedUses(string(data)) {
			t.Errorf("%s:%d: action not pinned; write `uses: owner/action@<full commit SHA> # v1.2.3`",
				strings.TrimPrefix(filepath.ToSlash(file), "../"), line)
		}
	}
}

func TestUnpinnedUses(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	const pin = "a/b@" + sha + " # v1.2.3"
	for src, want := range map[string]string{
		"- uses: " + pin: "[]",
		"  uses: " + pin: "[]",
		"- uses: a/b/sub/dir@" + sha + " # v1.2.3":  "[]",
		"- uses: " + pin + "\r\n- run: x\r\n":       "[]",
		"# - uses: a/b@v1":                          "[]",
		"- run: echo refuses: a":                    "[]",
		"- uses: a/b@v1":                            "[1]",
		"- uses: a/b@main # v1.2.3":                 "[1]",
		"- uses: a/b@0123456 # v1.2.3":              "[1]",
		"- uses: a/b@" + sha:                        "[1]",
		"- uses: a/b@" + sha + " # v1":              "[1]",
		"- uses: a/b@" + sha + " # v1.2":            "[1]",
		"- uses: 'a/b@" + sha + "' # v1.2.3":        "[1]",
		`- "uses": a/b@v1`:                          "[1]",
		"- 'uses' : a/b@v1":                         "[1]",
		"- { name: x, uses: a/b@v1 }":               "[1]",
		"- {uses: a/b@v1}":                          "[1]",
		"- { uses: a/b@" + sha + " } # v1.2.3":      "[1]",
		"- uses: ./.github/actions/x":               "[1]",
		"- uses: ./x@" + sha + " # v1.2.3":          "[1]",
		"- uses: docker://alpine:3.20":              "[1]",
		"- uses: " + pin + "\r\n- uses: a/b@v1\r\n": "[2]",
		"steps:\n  - name: x\n    uses: a/b@v1\n":   "[3]",
	} {
		if got := fmt.Sprint(unpinnedUses(src)); got != want {
			t.Errorf("%q: %s, want %s", src, got, want)
		}
	}
}
