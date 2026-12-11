package fixtures

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Difference is one part of a case that didn't match.
type Difference struct {
	// Part is "expect", "exit", "stdout", "stderr", "changes", "expect/<path>" or
	// "git-log".
	Part string
	// Detail is what differs: a line diff, or a short description.
	Detail string
}

// Compare compares the observation with the case's [expect] and expect/, collecting
// every difference.
func Compare(c Case, obs Observation) []Difference {
	want := c.Spec.Expect
	if want == nil {
		return []Difference{{"expect", "case.toml has no [expect] table; run capture"}}
	}
	var out []Difference
	if int(want.Exit) != obs.Exit {
		out = append(out, Difference{"exit", fmt.Sprintf("expected %d, got %d", want.Exit, obs.Exit)})
	}
	// Load refuses a case whose stored forms don't decode, so these hold.
	wantOut, _ := want.StdoutBytesValue()
	stdout, got := lfBytes(wantOut), lfBytes(obs.Stdout)
	if c.Spec.UnorderedStdout {
		stdout = sortedByteLines(stdout)
		got = sortedByteLines(got)
	}
	bytesDiff("stdout", stdout, got, &out)
	wantErr, _ := want.StderrBytesValue()
	bytesDiff("stderr", lfBytes(wantErr), lfBytes(obs.Stderr), &out)
	compareChanges(c.ExpectDir(), want.Changes, obs, &out)
	if c.Spec.Git {
		gotLog := ""
		if obs.GitLog != nil {
			gotLog = *obs.GitLog
		}
		textDiff("git-log", lf(want.GitLog), lf(gotLog), &out)
	}
	return out
}

func compareChanges(dir string, want []string, obs Observation, out *[]Difference) {
	lines := func(v []string) string {
		var b strings.Builder
		for _, l := range v {
			b.WriteString(l + "\n")
		}
		return b.String()
	}
	textDiff("changes", lines(want), lines(obs.Changes), out)
	for _, entry := range want {
		path, ok := writtenFile(entry)
		if !ok {
			continue
		}
		if !containsString(obs.Changes, entry) {
			continue
		}
		part := "expect/" + path
		expected, found, err := readInside(dir, storedPath(path))
		if err != "" {
			*out = append(*out, Difference{part, err})
			continue
		}
		if !found {
			*out = append(*out, Difference{part, fmt.Sprintf("expect/%s is missing", path)})
			continue
		}
		compareFile(part, path, expected, obs.Files[path], out)
	}
}

// writtenFile is the path of a file the run added or changed, from a change entry.
func writtenFile(entry string) (string, bool) {
	if rest, ok := strings.CutPrefix(entry, "+ f "); ok {
		return rest, true
	}
	return strings.CutPrefix(entry, "~ f ")
}

func compareFile(part, path string, want, got []byte, out *[]Difference) {
	if strings.HasSuffix(path, ".json") {
		w, okW := parseJSON(want)
		g, okG := parseJSON(got)
		if okW && okG {
			if !jsonEqual(w, g) {
				textDiff(part, prettyJSON(w), prettyJSON(g), out)
			}
			return
		}
	}
	if utf8.Valid(want) && utf8.Valid(got) {
		textDiff(part, lf(string(want)), lf(string(got)), out)
		return
	}
	bytesDiff(part, lfBytes(want), lfBytes(got), out)
}

// parseJSON reads one JSON document, as serde_json::from_slice does.
func parseJSON(b []byte) (any, bool) {
	if !utf8.Valid(b) {
		return nil, false
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return v, true
}

// jsonEqual compares two documents by value. An integer never equals a float, as in
// serde_json.
func jsonEqual(a, b any) bool {
	switch x := a.(type) {
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k, xv := range x {
			yv, ok := y[k]
			if !ok || !jsonEqual(xv, yv) {
				return false
			}
		}
		return true
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !jsonEqual(x[i], y[i]) {
				return false
			}
		}
		return true
	case json.Number:
		y, ok := b.(json.Number)
		if !ok {
			return false
		}
		xi, yi := isIntegerLiteral(string(x)), isIntegerLiteral(string(y))
		if xi != yi {
			return false
		}
		if xi {
			return normalizeInt(string(x)) == normalizeInt(string(y))
		}
		xf, _ := strconv.ParseFloat(string(x), 64)
		yf, _ := strconv.ParseFloat(string(y), 64)
		return xf == yf || (math.IsNaN(xf) && math.IsNaN(yf))
	default:
		return a == b
	}
}

func isIntegerLiteral(s string) bool { return !strings.ContainsAny(s, ".eE") }

// normalizeInt makes -0 equal 0.
func normalizeInt(s string) string {
	if s == "-0" {
		return "0"
	}
	return s
}

// prettyJSON is serde_json::to_string_pretty: two-space indent, sorted keys.
func prettyJSON(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return ""
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// bytesDiff is a line diff of two outputs or files that may not be valid UTF-8: as
// text when both are, else of their escaped forms (\xNN), so one changed byte shows.
func bytesDiff(part string, want, got []byte, out *[]Difference) {
	if bytes.Equal(want, got) {
		return
	}
	if utf8.Valid(want) && utf8.Valid(got) {
		textDiff(part, string(want), string(got), out)
		return
	}
	textDiff(part, Escape(want), Escape(got), out)
}

func lfBytes(b []byte) []byte {
	return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))
}

func sortedByteLines(b []byte) []byte {
	lines := bytes.Split(b, []byte("\n"))
	if n := len(lines); n > 0 && len(lines[n-1]) == 0 {
		lines = lines[:n-1]
	}
	sort.SliceStable(lines, func(i, j int) bool { return bytes.Compare(lines[i], lines[j]) < 0 })
	var out []byte
	for _, l := range lines {
		out = append(out, l...)
		out = append(out, '\n')
	}
	return out
}

func textDiff(part, want, got string, out *[]Difference) {
	if want == got {
		return
	}
	*out = append(*out, Difference{part, unifiedDiff(want, got, "expected", "actual", 3)})
}

// readInside reads rel (slash-separated) under base, refusing a symlink at the file or
// any folder on the way, so expect/ can't point the comparison at an outside file. The
// bool is false when it doesn't exist; the string is an error message, or "".
func readInside(base, rel string) ([]byte, bool, string) {
	path := base
	for _, part := range strings.Split(rel, "/") {
		path = pjoin(path, part)
		info, err := os.Lstat(path)
		switch {
		case err == nil && info.Mode()&os.ModeSymlink != 0:
			return nil, false, fmt.Sprintf("%s is a symlink; a case may not link outside itself", path)
		case err == nil:
		case os.IsNotExist(err):
			return nil, false, ""
		default:
			return nil, false, fmt.Sprintf("%s: %s", path, ioErr(err))
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Sprintf("%s: %s", path, ioErr(err))
	}
	return data, true, ""
}

func lf(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

// WriteExpect writes the case's expectation from the observation: case.toml's [expect]
// table (the inputs above it are kept as written) and a fresh expect/ holding the files
// the run added or changed. It fails, writing nothing, if the new case.toml wouldn't
// read back as the same inputs and expectation.
func WriteExpect(c Case, obs Observation) error {
	// Valid UTF-8 is stored as text; anything else in the escaped form.
	stored := func(b []byte) (string, string) {
		if utf8.Valid(b) {
			return string(b), ""
		}
		return "", Escape(b)
	}
	stdout, stdoutBytes := stored(obs.Stdout)
	stderr, stderrBytes := stored(obs.Stderr)
	expect := Expect{
		Exit:        int32(obs.Exit),
		Stdout:      stdout,
		Stderr:      stderr,
		StdoutBytes: stdoutBytes,
		StderrBytes: stderrBytes,
		Changes:     append([]string(nil), obs.Changes...),
	}
	if c.Spec.Git && obs.GitLog != nil {
		expect.GitLog = *obs.GitLog
	}
	file := pjoin(c.Dir, "case.toml")
	text := strings.TrimRightFunc(c.Inputs, unicode.IsSpace) + "\n\n" + expectTable(expect)
	wantSpec := c.Spec
	wantSpec.Expect = &expect
	spec, err := ParseSpec(text)
	switch {
	case err != nil:
		return errAt(file, "the rewritten case.toml doesn't parse: "+err.Error())
	case !specEqual(spec, wantSpec):
		return errAt(file, "the rewritten case.toml reads back differently; keep [expect] as the last table")
	}

	dir := c.ExpectDir()
	if exists(dir) {
		if err := os.RemoveAll(dir); err != nil {
			return errAt(dir, ioErr(err))
		}
	}
	for _, entry := range obs.Changes {
		path, ok := writtenFile(entry)
		if !ok {
			continue
		}
		dst := pjoin(dir, storedPath(path))
		if p := filepath.Dir(dst); p != "" {
			if err := os.MkdirAll(p, 0o777); err != nil {
				return errAt(p, ioErr(err))
			}
		}
		if err := os.WriteFile(dst, obs.Files[path], 0o666); err != nil {
			return errAt(dst, ioErr(err))
		}
	}
	if err := os.WriteFile(file, []byte(text), 0o666); err != nil {
		return errAt(file, ioErr(err))
	}
	return nil
}

// specEqual compares two specs, an absent list or table equal to an empty one.
func specEqual(a, b CaseSpec) bool {
	eqStr := func(x, y []string) bool { return len(x) == len(y) && (len(x) == 0 || stringsEqual(x, y)) }
	if !eqStr(a.Args, b.Args) || !eqStr(a.Tools, b.Tools) || len(a.SkipOn) != len(b.SkipOn) {
		return false
	}
	for i := range a.SkipOn {
		if a.SkipOn[i] != b.SkipOn[i] {
			return false
		}
	}
	if len(a.Env) != len(b.Env) {
		return false
	}
	for k, v := range a.Env {
		if w, ok := b.Env[k]; !ok || w != v {
			return false
		}
	}
	if a.UnorderedStdout != b.UnorderedStdout || a.Git != b.Git ||
		!ptrEqual(a.Origin, b.Origin) || !ptrEqual(a.Workspace, b.Workspace) {
		return false
	}
	if (a.Expect == nil) != (b.Expect == nil) {
		return false
	}
	if a.Expect == nil {
		return true
	}
	x, y := a.Expect, b.Expect
	return x.Exit == y.Exit && x.Stdout == y.Stdout && x.Stderr == y.Stderr &&
		x.StdoutBytes == y.StdoutBytes && x.StderrBytes == y.StderrBytes &&
		x.GitLog == y.GitLog && eqStr(x.Changes, y.Changes)
}

func stringsEqual(a, b []string) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func ptrEqual(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// expectTable is the [expect] table as TOML, with empty parts left out.
func expectTable(e Expect) string {
	var t strings.Builder
	fmt.Fprintf(&t, "%s\nexit = %d\n", ExpectHeader, e.Exit)
	for _, kv := range []struct{ key, value string }{
		{"stdout", e.Stdout},
		{"stderr", e.Stderr},
		{"stdout_bytes", e.StdoutBytes},
		{"stderr_bytes", e.StderrBytes},
		{"git_log", e.GitLog},
	} {
		if kv.value != "" {
			fmt.Fprintf(&t, "%s = %s\n", kv.key, tomlString(kv.value))
		}
	}
	if len(e.Changes) > 0 {
		t.WriteString("changes = [\n")
		for _, c := range e.Changes {
			fmt.Fprintf(&t, "  %s,\n", basicString(c))
		}
		t.WriteString("]\n")
	}
	return t.String()
}

// tomlString is a TOML string for s: a multi-line literal string when s has more than
// one line and can be one (no triple quote, no control characters but tab and newline), else a
// basic string.
func tomlString(s string) string {
	literalOK := !strings.Contains(s, "'''") && !strings.HasSuffix(s, "'")
	if literalOK {
		for _, c := range s {
			if c != '\n' && c != '\t' && unicode.IsControl(c) {
				literalOK = false
				break
			}
		}
	}
	oneLine := len(rustLines(strings.TrimRight(s, "\n"))) <= 1 && !strings.HasSuffix(s, "\n\n")
	if !oneLine && literalOK {
		return "'''\n" + s + "'''"
	}
	return basicString(s)
}

// basicString is a TOML basic string, with escapes.
func basicString(s string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, c := range s {
		switch {
		case c == '"':
			out.WriteString(`\"`)
		case c == '\\':
			out.WriteString(`\\`)
		case c == '\n':
			out.WriteString(`\n`)
		case c == '\t':
			out.WriteString(`\t`)
		case c == '\r':
			out.WriteString(`\r`)
		case unicode.IsControl(c):
			fmt.Fprintf(&out, `\u%04X`, c)
		default:
			out.WriteRune(c)
		}
	}
	out.WriteByte('"')
	return out.String()
}
