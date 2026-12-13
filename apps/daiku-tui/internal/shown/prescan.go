package shown

// maxNest is the deepest quote and list nesting Markdown renders.
const maxNest = 32

// nestDepth reports whether any line of the escaped body nests deeper than
// maxNest. It counts `>` marks, list markers and leading indent / 2 (a tab is
// 4), so it overcounts (an indented code line) but never undercounts. One
// linear pass, no allocation per line.
func nestDepth(t Text) bool {
	for _, l := range t.lines {
		if lineDepth(l) > maxNest {
			return true
		}
	}
	return false
}

func lineDepth(l string) int {
	marks, indent := 0, 0
	for i := 0; i < len(l); {
		switch c := l[i]; {
		case c == ' ':
			indent++
			i++
		case c == '\t':
			indent += 4
			i++
		case c == '>':
			marks++
			i++
			if i < len(l) && (l[i] == ' ' || l[i] == '\t') {
				i++
			}
		case c == '-' || c == '*' || c == '+':
			if i+1 >= len(l) || (l[i+1] != ' ' && l[i+1] != '\t') {
				return marks + indent/2
			}
			marks++
			i += 2
		case c >= '0' && c <= '9':
			j := i
			for j < len(l) && l[j] >= '0' && l[j] <= '9' && j-i < 10 {
				j++
			}
			if j-i > 9 || j+1 >= len(l) || (l[j] != '.' && l[j] != ')') ||
				(l[j+1] != ' ' && l[j+1] != '\t') {
				return marks + indent/2
			}
			marks++
			i = j + 2
		default:
			return marks + indent/2
		}
		if marks+indent/2 > maxNest {
			return marks + indent/2
		}
	}
	return marks + indent/2
}
