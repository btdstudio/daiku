package shown

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const bs = string(rune(92)) // one backslash

func ch(n int) string { return string(rune(n)) }

func jsonLines(t *testing.T, raw string) (string, Fallback) {
	t.Helper()
	tx, fb := JSON([]byte(raw))
	return strings.Join(tx.lines, "\n"), fb
}

func wantJSON(t *testing.T, raw, want string) {
	t.Helper()
	got, fb := jsonLines(t, raw)
	if fb != FbNone {
		t.Fatalf("JSON(%q) fallback = %d", raw, fb)
	}
	if got != want {
		t.Errorf("JSON(%q)\n got: %q\nwant: %q", raw, got, want)
	}
}

func TestJSONLayout(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"nested", `{"a":[1,{"b":null}],"c":true,"d":{},"e":[]}`,
			"{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": true,\n  \"d\": {},\n  \"e\": []\n}"},
		{"empty object", `{}`, `{}`},
		{"empty array", `[ ]`, `[]`},
		{"number", `42`, `42`},
		{"string", `"x"`, `"x"`},
		{"null", `null`, `null`},
		{"false", ` false `, `false`},
		{"array of empties", `[{},[]]`, "[\n  {},\n  []\n]"},
		{"spaced", "{ \"a\" :\n 1 ,\t\"b\" : [ 2 ] }", "{\n  \"a\": 1,\n  \"b\": [\n    2\n  ]\n}"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantJSON(t, c.in, c.want) })
	}
}

func TestJSONOrderAndNumbers(t *testing.T) {
	wantJSON(t, `{"b":1,"a":2,"b":3}`, "{\n  \"b\": 1,\n  \"a\": 2,\n  \"b\": 3\n}")
	wantJSON(t, `{"2":1,"1":2}`, "{\n  \"2\": 1,\n  \"1\": 2\n}")
	for _, n := range []string{"1.0", "1E+2", "-0", "12345678901234567890", "0.1000000000000000055511151231257827"} {
		wantJSON(t, "["+n+"]", "[\n  "+n+"\n]")
	}
}

func TestJSONQuoting(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"quote", `"a` + bs + `"b"`, `"a` + bs + `"b"`},
		{"backslash", `"a` + bs + bs + `b"`, `"a` + bs + bs + `b"`},
		{"tab", `"a` + bs + `tb"`, `"a` + bs + `tb"`},
		{"newline", `"a` + bs + `nb"`, `"a` + bs + `nb"`},
		{"cr", `"a` + bs + `rb"`, `"a` + bs + `rb"`},
		{"literal backslash n", `"a` + bs + bs + `nb"`, `"a` + bs + bs + `nb"`},
		{"as themselves", `"` + ch(0xe9) + ch(0x1f600) + ch(0x200d) + `"`, `"` + ch(0xe9) + ch(0x1f600) + ch(0x200d) + `"`},
		{"escaped slash", `"a` + bs + `/b"`, `"a/b"`},
		{"backspace", `"` + bs + `u0008"`, `"` + bs + `b"`},
		{"formfeed", `"` + bs + `u000c"`, `"` + bs + `f"`},
		{"bell", `"` + bs + `u0007"`, `"` + bs + `a"`},
		{"vtab", `"` + bs + `u000b"`, `"` + bs + `v"`},
		{"lone surrogate", `"` + bs + `ud800"`, `"` + ch(0xfffd) + `"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			wantJSON(t, c.in, c.want)
			// the same rules apply to a key
			wantJSON(t, `{`+c.in+`:1}`, "{\n  "+c.want+": 1\n}")
		})
	}
}

func TestJSONHostile(t *testing.T) {
	type h struct {
		name string
		raw  string // as the file holds it (raw where JSON allows)
		vis  string // the ADR-0008 visible form
	}
	cases := []h{
		{"ESC escaped", bs + "u001b", bs + "x1b"},
		{"RLO escaped", bs + "u202e", bs + "u202e"},
		{"RLO", ch(0x202e), bs + "u202e"},
		{"U+2028", ch(0x2028), bs + "u2028"},
		{"DEL", ch(0x7f), bs + "x7f"},
		{"C1", ch(0x85), bs + "u0085"},
		{"ZWSP", ch(0x200b), bs + "u200b"},
		{"BOM", ch(0xfeff), bs + "ufeff"},
		{"tag", ch(0xe0041), bs + "U000e0041"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := `{"k` + c.raw + `":"v` + c.raw + `"}`
			want := "{\n  \"k" + c.vis + "\": \"v" + c.vis + "\"\n}"
			wantJSON(t, in, want)
			got, _ := jsonLines(t, in)
			for _, r := range got {
				if r < 0x20 && r != '\n' || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x202e ||
					r == 0x200b || r == 0xfeff || r >= 0xe0000 && r <= 0xe007f {
					t.Errorf("raw rune %U in output", r)
				}
			}
		})
	}
}

func TestJSONDifferential(t *testing.T) {
	in := `{"name":"daiku","n":[1,2.5,-3e2,true,false,null],"o":{"x":{},"y":[],"z":[[1],[2,[3]]]},` +
		`"s":"a ` + bs + `"q` + bs + `" ` + bs + bs + ` ` + bs + `n ` + bs + `t","e":"` + ch(0xe9) + `","":0}`
	var ind bytes.Buffer
	if err := json.Indent(&ind, []byte(in), "", "  "); err != nil {
		t.Fatal(err)
	}
	got, fb := jsonLines(t, in)
	if fb != FbNone || got != ind.String() {
		t.Errorf("differs from json.Indent (fb %d)\n got: %q\nwant: %q", fb, got, ind.String())
	}
}

func TestJSONCost(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{``, 0},
		{`[1]`, 7},
		{`[ ]`, 2},
		{`{}`, 2},
		{`[1,2]`, 12},
		{`"ab"`, 4},
		{`{"a":1}`, 11},
		{`"` + bs + `""`, 3},
		{`["[[[` + bs + `"]]]"]`, 15},
	}
	for _, c := range cases {
		if got := jsonCost([]byte(c.in), 1<<30); got != c.want {
			t.Errorf("jsonCost(%q) = %d, want %d", c.in, got, c.want)
		}
	}
	// stops once past the budget
	if got := jsonCost([]byte(`[1,2]`), 6); got <= 6 || got > 12 {
		t.Errorf("early return = %d", got)
	}
	if got := jsonCost([]byte(`[1]`), 7); got != 7 {
		t.Errorf("at budget = %d", got)
	}
}

func failIfPrinted(t *testing.T) {
	t.Helper()
	old := printJSON
	printJSON = func([]byte) (Text, bool) {
		t.Error("printer ran for a guarded input")
		return Text{}, false
	}
	t.Cleanup(func() { printJSON = old })
}

func nest(k int) string { return strings.Repeat("[", k) + strings.Repeat("]", k) }

func TestJSONGuard(t *testing.T) {
	t.Run("deep", func(t *testing.T) {
		failIfPrinted(t)
		raw := nest(5000)
		tx, fb := JSON([]byte(raw))
		if fb != FbJSONTooLarge || strings.Join(tx.lines, "\n") != raw {
			t.Errorf("fb = %d, text kept = %v", fb, strings.Join(tx.lines, "\n") == raw)
		}
	})
	t.Run("many siblings", func(t *testing.T) {
		failIfPrinted(t)
		raw := "[" + strings.Join(repeat(nest(500), 200), ",") + "]"
		tx, fb := JSON([]byte(raw))
		if fb != FbJSONTooLarge || strings.Join(tx.lines, "\n") != raw {
			t.Errorf("fb = %d", fb)
		}
	})
	t.Run("brackets in strings", func(t *testing.T) {
		wantJSON(t, `{"a": "[[[`+bs+`"]]]", "b": {"c": [1, 2]}}`,
			"{\n  \"a\": \"[[["+bs+"\"]]]\",\n  \"b\": {\n    \"c\": [\n      1,\n      2\n    ]\n  }\n}")
	})
	t.Run("edge", func(t *testing.T) {
		// the deepest nest within the 1 MiB floor prints, one more falls back
		k := deepestNest()
		if _, fb := JSON([]byte(nest(k))); fb != FbNone {
			t.Errorf("nest %d: fb = %d", k, fb)
		}
		if _, fb := JSON([]byte(nest(k + 1))); fb != FbJSONTooLarge {
			t.Errorf("nest %d: fb = %d", k+1, fb)
		}
	})
}

func repeat(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

// deepestNest is the largest k whose nest costs at most the 1 MiB floor.
func deepestNest() int {
	lo, hi := 1, 5000
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if jsonCost([]byte(nest(mid)), minBudget) <= minBudget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return lo
}

func TestJSONInvalid(t *testing.T) {
	cases := map[string]string{
		"bare":            `{not json`,
		"trailing comma":  `[1,2,]`,
		"single quotes":   `{'a':1}`,
		"comment":         `{"a":1} // c`,
		"NaN":             `[NaN]`,
		"two values":      `{} {}`,
		"leading BOM":     ch(0xfeff) + `{}`,
		"trailing text":   `{}x`,
		"whitespace only": " \n\t ",
		"hostile":         `{"a":` + ch(0x1b) + `]`,
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			tx, fb := JSON([]byte(in))
			if fb != FbNotJSON {
				t.Fatalf("fb = %d", fb)
			}
			if got, want := strings.Join(tx.lines, "\n"), strings.Join(Doc([]byte(in)).lines, "\n"); got != want {
				t.Errorf("text %q, want Doc %q", got, want)
			}
		})
	}
	t.Run("invalid beats guard", func(t *testing.T) {
		failIfPrinted(t)
		if _, fb := JSON([]byte(nest(5000) + "x")); fb != FbNotJSON {
			t.Errorf("fb = %d", fb)
		}
	})
	t.Run("empty", func(t *testing.T) {
		tx, fb := JSON(nil)
		if fb != FbNone || tx.Lines() != 0 {
			t.Errorf("fb = %d, lines = %d", fb, tx.Lines())
		}
	})
	t.Run("printer failure", func(t *testing.T) {
		old := printJSON
		printJSON = func([]byte) (Text, bool) { return Text{}, false }
		defer func() { printJSON = old }()
		tx, fb := JSON([]byte(`{"a":1}`))
		if fb != FbNotJSON || tx.Lines() != 1 {
			t.Errorf("fb = %d, lines = %d", fb, tx.Lines())
		}
	})
}

func TestJSONBounds(t *testing.T) {
	const cap = 8 << 20
	cases := []struct{ name, raw string }{
		{"deepest nest", nest(deepestNest())},
		{"1 MiB of DEL", `["` + strings.Repeat(ch(0x7f), 1<<20) + `"]`},
		{"1 MiB of tag chars", `["` + strings.Repeat(ch(0xe0041), 1<<20/4) + `"]`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw := []byte(c.raw)
			t0 := time.Now()
			cost := jsonCost(raw, max(4*len(raw), minBudget))
			tc := time.Since(t0)
			t0 = time.Now()
			tx, fb := JSON(raw)
			tj := time.Since(t0)
			if fb != FbNone {
				t.Fatalf("fb = %d, cost %d", fb, cost)
			}
			n := 0
			for _, l := range tx.lines {
				n += len(l) + 1
				if !utf8.ValidString(l) || strings.ContainsAny(l, "\t") {
					t.Fatal("bad line")
				}
			}
			t.Logf("input %d B, cost %d, output %d B, jsonCost %v, JSON %v", len(raw), cost, n, tc, tj)
			if n >= cap {
				t.Errorf("output %d B, want under %d", n, cap)
			}
			if !raceOn && tj > 2*time.Second {
				t.Errorf("JSON took %v", tj)
			}
		})
	}
}

// TestJSONGuardSameLength builds two inputs of the same length, about 1 MiB,
// where only the cost decides: whitespace after the last bracket costs 0.
func TestJSONGuardSameLength(t *testing.T) {
	const L = 1 << 20
	budget := max(4*L, minBudget)
	cost := func(k int) int { return jsonCost([]byte(nest(k)), 1<<40) }
	lo, hi := 1, L/2-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if cost(mid) <= budget {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	d := lo
	pad := func(k int) []byte {
		n := nest(k)
		return []byte(n + strings.Repeat(" ", L-len(n)))
	}
	under, over := pad(d), pad(d+1)
	if len(under) != L || len(over) != L {
		t.Fatalf("lengths %d, %d, want %d", len(under), len(over), L)
	}
	cu, co := cost(d), cost(d+1)
	t.Logf("d = %d, budget %d, cost(d) = %d, cost(d+1) = %d", d, budget, cu, co)
	if cu > budget || co <= budget {
		t.Fatalf("costs %d, %d do not straddle budget %d", cu, co, budget)
	}
	if tx, fb := JSON(under); fb != FbNone || tx.Lines() == 0 {
		t.Errorf("under: fb = %d, lines = %d", fb, tx.Lines())
	}
	failIfPrinted(t)
	if _, fb := JSON(over); fb != FbJSONTooLarge {
		t.Errorf("over: fb = %d", fb)
	}
}
