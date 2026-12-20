package sidecar

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/btdstudio/daiku/internal/jsonout"
)

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("not json: %v: %s", err, raw)
	}
	return v
}

// Ports escape_covers_strings_and_keys.
func TestEscapeCoversStringsAndKeys(t *testing.T) {
	v := jsonout.Escaped(map[string]any{
		"esc":   "a\x1bb",
		"lines": "line1\nline2",
		"tab":   "x\ty",
		"k\x1b": []any{"v\x1b", 1},
	}).(map[string]any)
	if v["esc"] != "a\\x1bb" {
		t.Errorf("esc = %q", v["esc"])
	}
	if v["lines"] != "line1\nline2" {
		t.Errorf("lines = %q", v["lines"])
	}
	if v["tab"] != "x\ty" {
		t.Errorf("tab = %q", v["tab"])
	}
	arr, ok := v["k\\x1b"].([]any)
	if !ok {
		t.Fatalf("escaped key missing: %v", v)
	}
	if arr[0] != "v\\x1b" {
		t.Errorf("arr[0] = %q", arr[0])
	}
	if arr[1] != 1 {
		t.Errorf("arr[1] = %v", arr[1])
	}
	if _, ok := v["k\x1b"]; ok {
		t.Error("raw key survived")
	}
}

// Ports internal_escapes_the_message.
func TestInternalEscapesTheMessage(t *testing.T) {
	raw := Internal("bad\x1b[31m input")
	v := decode(t, raw)
	if v["schema"] != float64(1) {
		t.Errorf("schema = %v", v["schema"])
	}
	e := v["error"].(map[string]any)
	if e["kind"] != "Internal" {
		t.Errorf("kind = %v", e["kind"])
	}
	msg := e["message"].(string)
	if !strings.Contains(msg, "\\x1b[31m") || strings.Contains(msg, "\x1b") {
		t.Errorf("message = %q", msg)
	}
	if _, ok := v["data"]; ok {
		t.Error("has a data key")
	}
}

// Ports not_open_names_the_root_escaped.
func TestNotOpenNamesTheRootEscaped(t *testing.T) {
	raw := NotOpen("/tmp/a\x1bb")
	v := decode(t, raw)
	e := v["error"].(map[string]any)
	if e["kind"] != "NotOpen" {
		t.Errorf("kind = %v", e["kind"])
	}
	msg := e["message"].(string)
	if !strings.Contains(msg, "/tmp/a\\x1bb") || strings.Contains(msg, "\x1b") {
		t.Errorf("message = %q", msg)
	}
	if want := `daiku-desktop: won't read /tmp/a\x1bb: it isn't an open workspace`; msg != want {
		t.Errorf("message = %q, want %q", msg, want)
	}
	if _, ok := v["data"]; ok {
		t.Error("has a data key")
	}
	if strings.HasSuffix(string(raw), "\n") || strings.Contains(string(raw), `\u0027`) {
		t.Errorf("raw = %q", raw)
	}
}
