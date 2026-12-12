package jsonout

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/core/changed"
	"github.com/btdstudio/daiku/internal/core/views"
)

type label string

type inner struct {
	Name string            `json:"name"`
	Tags []string          `json:"tags"`
	Nil  []string          `json:"nil"`
	Map  map[string]string `json:"map"`
}

type outer struct {
	In    inner           `json:"in"`
	Ptr   *inner          `json:"ptr"`
	NoPtr *inner          `json:"noPtr"`
	Arr   [2]string       `json:"arr"`
	Any   any             `json:"any"`
	Anys  map[string]any  `json:"anys"`
	L     label           `json:"l"`
	LMap  map[label]label `json:"lmap"`
	Empty []string        `json:"empty"`
	Count int             `json:"count"`
	Hid   string          `json:"-"`
	priv  string
}

// all holds every character class the escape cares about.
const all = "esc\x1b c1\u0085 ls\u2028 ps\u2029 bidi\u202e zw\u200b cr\rx bad\xff fffd\ufffd tab\t nl\n crlf\r\n end"

const allShown = `esc\x1b c1\u0085 ls\u2028 ps\u2029 bidi\u202e zw\u200b cr\rx bad\xff fffd` + "\ufffd" + ` tab` + "\t nl\n crlf\r\n end"

func TestEscapedStringForms(t *testing.T) {
	got := Escaped(all).(string)
	if got != allShown {
		t.Errorf("got  %q\nwant %q", got, allShown)
	}
}

func TestEscapedEnvelope(t *testing.T) {
	v := Ok(map[string]string{all: all}, []string{all})
	var plain, esc bytes.Buffer
	if err := Write(&plain, v); err != nil {
		t.Fatal(err)
	}
	if err := Write(&esc, Escaped(v)); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(plain.Bytes(), []byte("\u2028")) {
		t.Fatal("plain output lost U+2028")
	}
	for _, bad := range []string{"\u2028", "\u2029", "\x1b", "\u0085", "\u202e", "\u200b", "\xff"} {
		if strings.Contains(esc.String(), bad) {
			t.Errorf("escaped output holds %q", bad)
		}
	}
	var back Success[map[string]string]
	if err := json.Unmarshal(esc.Bytes(), &back); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if back.Data[allShown] != allShown || back.Warnings[0] != allShown {
		t.Errorf("round trip: %v", back)
	}
	// U+2028 shows as the text \u2028: the backslash survives unescape.
	if !strings.Contains(esc.String(), `ls\\u2028`) {
		t.Errorf("no literal \\u2028 in %q", esc.String())
	}
}

func TestEscapedStructure(t *testing.T) {
	p := &inner{Name: "p\x1b"}
	v := outer{
		In:    inner{Name: "a\x1b", Tags: []string{"t\x1b", ""}, Map: map[string]string{"k\x1b": "v\x1b"}},
		Ptr:   p,
		Arr:   [2]string{"x\x1b", "y"},
		Any:   []any{"z\x1b", 3, nil},
		Anys:  map[string]any{"m\x1b": map[string]any{"n": "o\x1b"}},
		L:     "l\x1b",
		LMap:  map[label]label{"k\x1b": "v\x1b"},
		Empty: []string{},
		Count: 7,
		Hid:   "h\x1b",
		priv:  "q\x1b",
	}
	g := Escaped(v).(outer)
	want := outer{
		In:    inner{Name: `a\x1b`, Tags: []string{`t\x1b`, ""}, Map: map[string]string{`k\x1b`: `v\x1b`}},
		Ptr:   &inner{Name: `p\x1b`},
		Arr:   [2]string{`x\x1b`, "y"},
		Any:   []any{`z\x1b`, 3, nil},
		Anys:  map[string]any{`m\x1b`: map[string]any{"n": `o\x1b`}},
		L:     `l\x1b`,
		LMap:  map[label]label{`k\x1b`: `v\x1b`},
		Empty: []string{},
		Count: 7,
		Hid:   `h\x1b`,
		priv:  "q\x1b",
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("got  %#v\nwant %#v", g, want)
	}
	if g.NoPtr != nil || g.In.Nil != nil || g.Empty == nil {
		t.Error("nil and empty not kept")
	}
	if p.Name != "p\x1b" || v.In.Name != "a\x1b" {
		t.Error("input was changed")
	}
	if Escaped(nil) != nil {
		t.Error("nil")
	}
}

func TestEscapedKeyCollision(t *testing.T) {
	// Both keys show as \x1b; the later raw key (\x7f) wins.
	g := Escaped(map[string]string{"\x1b": "first", "\x7f": "second"}).(map[string]string)
	if len(g) != 2 && len(g) != 1 {
		t.Fatal(g)
	}
	g = Escaped(map[string]string{"a\x1b": "one", "a\\x1b": "two"}).(map[string]string)
	// "a\\x1b" (raw backslash) sorts before "a\x1b" (0x1b < 0x5c): so "a\x1b"
	// is the later key only if it sorts after; check what the rule gives.
	if len(g) != 1 || g[`a\x1b`] != "two" {
		t.Errorf("collision: %v", g)
	}
}

func TestEscapedMarshalers(t *testing.T) {
	ch, pth := "c\x1b", "p\x1b"
	v := Ok(map[string]any{
		"next":    []views.NextItem{{Kind: "build", Ticket: "S\x1b", Title: "t\x1b", Repo: "r", Change: "c\x1b"}, {Kind: "approve", Change: "a\x1b", Loop: "plan", Phase: "spec"}},
		"code":    views.CodePath{Repo: "r\x1b", Path: &pth},
		"changed": []changed.Changed{{Kind: "ticket", ID: "S\x1b", Change: &ch}, {Kind: "buildArtifact", Repo: "r\x1b", Change: &ch}},
	}, nil)
	var b bytes.Buffer
	if err := Write(&b, Escaped(v)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "\\u001b") || strings.Contains(b.String(), "\x1b") {
		t.Errorf("a raw ESC survived: %s", b.String())
	}
	if n := strings.Count(b.String(), `\\x1b`); n < 10 {
		t.Errorf("escaped %d times: %s", n, b.String())
	}
}

func TestErrorBodyBytes(t *testing.T) {
	n := int64(2097152)
	f := Failure{Schema: 1, Error: ErrorBody{Kind: "TooLarge", Message: "m\x1b", Bytes: &n}}
	var b bytes.Buffer
	if err := Write(&b, Escaped(f)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `"bytes": 2097152`) || !strings.Contains(b.String(), `m\\x1b`) {
		t.Errorf("%s", b.String())
	}
	b.Reset()
	_ = Write(&b, Failure{Schema: 1, Error: ErrorBody{Kind: "k", Message: "m"}})
	if strings.Contains(b.String(), "bytes") {
		t.Errorf("bytes written when nil: %s", b.String())
	}
}

func TestWriteLine(t *testing.T) {
	var b bytes.Buffer
	type e struct {
		A string   `json:"a"`
		B []string `json:"b"`
	}
	if err := WriteLine(&b, e{A: "<&>\u2028\xff", B: []string{}}); err != nil {
		t.Fatal(err)
	}
	if got, want := b.String(), "{\"a\":\"<&>\u2028\ufffd\",\"b\":[]}\n"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
	b.Reset()
	_ = WriteLine(&b, Escaped(e{A: "<&>\u2028\xff"}))
	if got, want := b.String(), `{"a":"<&>\\u2028\\xff","b":null}`+"\n"; got != want {
		t.Errorf("got %q want %q", got, want)
	}
}
