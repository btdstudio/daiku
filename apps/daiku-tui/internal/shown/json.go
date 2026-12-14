package shown

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"github.com/btdstudio/daiku/internal/text"
)

// minBudget is the least pretty-print budget, in bytes.
const minBudget = 1 << 20

// quoter doubles backslashes and quotes tabs and quotes before Display, so
// every backslash in the output starts exactly one escape.
var quoter = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\t", `\t`)

// printJSON is a var so a test can show it is not run for a guarded input.
var printJSON = printTokens

// JSON indents raw by two spaces per level. An empty input gives no lines.
// Text that is not valid JSON, or whose indented size would pass the guard
// (4 times the input, at least 1 MiB), comes back as Doc(raw) with a
// Fallback. Strings and keys are escaped, so no line holds a tab or a raw
// control character.
func JSON(raw []byte) (Text, Fallback) {
	if len(raw) == 0 {
		return Text{}, FbNone
	}
	if !json.Valid(raw) {
		return Doc(raw), FbNotJSON
	}
	budget := max(4*len(raw), minBudget)
	if jsonCost(raw, budget) > budget {
		return Doc(raw), FbJSONTooLarge
	}
	t, ok := printJSON(raw)
	if !ok {
		return Doc(raw), FbNotJSON
	}
	return t, FbNone
}

// jsonCost estimates the indented size of raw in one pass, skipping string
// contents, and returns as soon as it passes budget. It ports the desktop's
// prettyCost.
func jsonCost(raw []byte, budget int) int {
	cost, depth := 0, 0
	var prev byte
	inString := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if inString {
			cost++
			if c == '\\' {
				i++
			} else if c == '"' {
				inString = false
			}
		} else if c == ' ' || c == '\n' || c == '\r' || c == '\t' {
			continue
		} else {
			cost++
			if c == ']' || c == '}' {
				depth = max(0, depth-1)
				if prev != '[' && prev != '{' {
					cost += 2*depth + 1
				}
			} else if prev == '[' || prev == '{' || c == ',' {
				cost += 2*depth + 1
			}
			if c == '[' || c == '{' {
				depth++
			} else if c == '"' {
				inString = true
			}
			prev = c
		}
		if cost > budget {
			return cost
		}
	}
	return cost
}

// quoteJSON writes s in quotes, with every hidden character visible.
func quoteJSON(b *strings.Builder, s string) {
	b.WriteByte('"')
	b.WriteString(text.Display(quoter.Replace(s), text.Field))
	b.WriteByte('"')
}

type frame struct{ obj, wantKey bool }

// printTokens walks raw token by token, so key order, duplicates and number
// text are kept. It returns false on a decoder error.
func printTokens(raw []byte) (Text, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var (
		lines  []string
		stack  []frame
		key    string
		hasKey bool
	)
	emit := func(s string) {
		var b strings.Builder
		b.Grow(2*len(stack) + len(key) + len(s) + 3)
		for range len(stack) {
			b.WriteString("  ")
		}
		if hasKey {
			b.WriteString(key)
			b.WriteString(": ")
			hasKey = false
		}
		b.WriteString(s)
		lines = append(lines, b.String())
	}
	// done runs after a finished value: a comma if more follow, and the next
	// string in an object is a key again.
	done := func() {
		if len(stack) == 0 {
			return
		}
		if dec.More() {
			lines[len(lines)-1] += ","
		}
		if top := &stack[len(stack)-1]; top.obj {
			top.wantKey = true
		}
	}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return Text{lines}, true
		}
		if err != nil {
			return Text{}, false
		}
		if len(stack) > 0 {
			if top := &stack[len(stack)-1]; top.obj && top.wantKey {
				if s, isStr := tok.(string); isStr {
					var b strings.Builder
					quoteJSON(&b, s)
					key, hasKey = b.String(), true
					top.wantKey = false
					continue
				}
			}
		}
		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{', '[':
				closer := "}"
				if v == '[' {
					closer = "]"
				}
				if !dec.More() {
					if _, err := dec.Token(); err != nil {
						return Text{}, false
					}
					emit(string(v) + closer)
					done()
					continue
				}
				emit(string(v))
				stack = append(stack, frame{obj: v == '{', wantKey: v == '{'})
			default:
				if len(stack) == 0 {
					return Text{}, false
				}
				stack = stack[:len(stack)-1]
				emit(string(v))
				done()
			}
		case string:
			var b strings.Builder
			quoteJSON(&b, v)
			emit(b.String())
			done()
		case json.Number:
			emit(v.String())
			done()
		case bool:
			if v {
				emit("true")
			} else {
				emit("false")
			}
			done()
		case nil:
			emit("null")
			done()
		default:
			return Text{}, false
		}
	}
}
