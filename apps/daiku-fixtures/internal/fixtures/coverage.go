package fixtures

import (
	"slices"
	"strings"
)

// UsageEntries are the command paths in daiku help output, in order and without
// repeats: for each line starting with "  daiku ", the lowercase words after daiku, up
// to the first flag, placeholder or bracket ("tickets mark-published", "init"). The
// synopsis ends at the first run of two spaces, where the summary starts.
func UsageEntries(usage string) []string {
	out := []string{}
	for _, line := range rustLines(usage) {
		rest, ok := strings.CutPrefix(line, "  daiku ")
		if !ok {
			continue
		}
		synopsis, _, _ := strings.Cut(rest, "  ")
		var words []string
		for _, w := range strings.Fields(synopsis) {
			if !isCommandWord(w) {
				break
			}
			words = append(words, w)
		}
		if len(words) == 0 {
			continue
		}
		path := strings.Join(words, " ")
		if !slices.Contains(out, path) {
			out = append(out, path)
		}
	}
	return out
}

func isCommandWord(w string) bool {
	if w == "" || w[0] < 'a' || w[0] > 'z' {
		return false
	}
	for i := 0; i < len(w); i++ {
		if c := w[i]; (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

// Uncovered are the usage entries no case's args start with.
func Uncovered(usage string, cases []Case) []string {
	out := []string{}
	for _, entry := range UsageEntries(usage) {
		words := strings.Split(entry, " ")
		covered := false
		for _, c := range cases {
			args := c.Spec.Args
			if len(args) >= len(words) && slices.Equal(args[:len(words)], words) {
				covered = true
				break
			}
		}
		if !covered {
			out = append(out, entry)
		}
	}
	return out
}
