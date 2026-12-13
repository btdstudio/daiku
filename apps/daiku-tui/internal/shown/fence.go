package shown

import (
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2/lexers"
)

// retagFences gives every fence with no info word, or one Chroma has no lexer
// for, the info word `text` (Chroma's plain lexer). Glamour otherwise asks
// Chroma to guess a lexer from the code and may colour it. Mermaid is
// retagged even if Chroma gains a lexer for it. One linear pass; l is not
// modified. A fence form this misses only means Chroma may guess a colour:
// the SGR filter still holds.
func retagFences(l []string) []string {
	out := l
	var (
		open  bool
		ch    byte
		count int
	)
	for i, line := range l {
		p := fencePrefixEnd(line)
		run, c := fenceRun(line[p:])
		if open {
			if c == ch && run >= count && strings.Trim(line[p+run:], " \t") == "" {
				open = false
			}
			continue
		}
		if run < 3 {
			continue
		}
		info := line[p+run:]
		if c == '`' && strings.Contains(info, "`") {
			continue // inline code, not an opener
		}
		open, ch, count = true, c, run
		trimmed := strings.TrimLeft(info, " \t")
		word, rest, _ := strings.Cut(trimmed, " ")
		if word == "" || strings.EqualFold(word, "mermaid") || !knownLexer(word) {
			if &out[0] == &l[0] {
				out = append([]string(nil), l...)
			}
			tag := "text"
			if rest != "" {
				tag += " " + rest
			}
			out[i] = line[:p+run] + tag
		}
	}
	return out
}

var (
	lexerNamesOnce sync.Once
	lexerNames     map[string]bool
)

// knownLexer reports whether word is a Chroma lexer name or alias. It looks
// in a set built once: lexers.Get falls back to matching every lexer's file
// globs, which is slow for each unknown word.
func knownLexer(word string) bool {
	lexerNamesOnce.Do(func() {
		lexerNames = map[string]bool{}
		for _, l := range lexers.GlobalLexerRegistry.Lexers {
			c := l.Config()
			lexerNames[strings.ToLower(c.Name)] = true
			for _, a := range c.Aliases {
				lexerNames[strings.ToLower(a)] = true
			}
		}
	})
	return lexerNames[strings.ToLower(word)]
}

// fencePrefixEnd is the index after a line's leading spaces, quote marks and
// list markers. It is lenient: a miss only leaves a fence untagged.
func fencePrefixEnd(l string) int {
	i := 0
	for i < len(l) {
		switch c := l[i]; {
		case c == ' ' || c == '\t' || c == '>':
			i++
		case (c == '-' || c == '*' || c == '+') && i+1 < len(l) && l[i+1] == ' ':
			i += 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(l) && l[j] >= '0' && l[j] <= '9' {
				j++
			}
			if j+1 < len(l) && (l[j] == '.' || l[j] == ')') && l[j+1] == ' ' {
				i = j + 2
			} else {
				return i
			}
		default:
			return i
		}
	}
	return i
}

// fenceRun counts the leading run of backticks or tildes.
func fenceRun(s string) (n int, c byte) {
	if s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0
	}
	c = s[0]
	for n < len(s) && s[n] == c {
		n++
	}
	return n, c
}
