package fixtures

import (
	"strings"
	"testing"
)

func testNormalizer(commits ...string) *Normalizer {
	var paths []pathToken
	for _, p := range []pathToken{
		{"/private/var/T/fx-root-abc", "{ROOT}"},
		{"/var/T/fx-root-abc", "{ROOT}"},
		{"/var/T/fx-home-abc", "{HOME}"},
		{`C:\Temp\fx-config-abc`, "{CONFIG}"},
	} {
		for _, f := range pathForms(p.text) {
			paths = append(paths, pathToken{f, p.token})
		}
	}
	n := normalizerFromParts(paths, []string{"2026-11-18", "2026-11-19"}, commits)
	// These tests are about tokens, on every platform: the Windows separator rule has
	// its own test.
	n.unifySeparators = false
	return n
}

func checkApply(t *testing.T, n *Normalizer, in, want string) {
	t.Helper()
	if got := n.apply(in); got != want {
		t.Errorf("apply(%q) = %q, want %q", in, got, want)
	}
}

// On Windows a path after a token is written with /, plain or JSON-escaped, and
// nothing else changes.
func TestSeparatorsAfterATokenAreUnifiedWhenAsked(t *testing.T) {
	n := testNormalizer()
	n.unifySeparators = true
	checkApply(t, n, `cloned self to {HOME}\clones\self`, "cloned self to {HOME}/clones/self")
	checkApply(t, n, `  "web": "{ROOT}\\web\\sub"`, `  "web": "{ROOT}/web/sub"`)
	checkApply(t, n, `api: {ROOT}\elsewhere ok C:\keep`, `api: {ROOT}/elsewhere ok C:\keep`)
	checkApply(t, n, "{ROOT} alone", "{ROOT} alone")
	checkApply(t, n, `no token a\b`, `no token a\b`)
	// Off: untouched, on every platform.
	checkApply(t, testNormalizer(), `{ROOT}\x`, `{ROOT}\x`)
}

// Tokens next to bytes that aren't valid UTF-8 are normalised, and the bytes are kept.
func TestBytesKeepInvalidRuns(t *testing.T) {
	n := testNormalizer()
	got := n.applyBytes([]byte("\xff2026-11-19\xfe /var/T/fx-root-abc/x\xe9\n"))
	if want := "\xff{TODAY}\xfe {ROOT}/x\xe9\n"; string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := n.applyBytes([]byte("plain 2026-11-18")); string(got) != "plain {TODAY}" {
		t.Errorf("got %q", got)
	}
}

func TestCivilDates(t *testing.T) {
	for _, c := range []struct {
		secs       int64
		date, time string
	}{
		{0, "1970-01-01", "00:00:00"},
		{1_767_225_600, "2026-01-01", "00:00:00"},
		{951_782_400, "2000-02-29", "00:00:00"},
		{1_763_464_000, "2025-11-18", "11:06:40"},
	} {
		date, clock := Civil(c.secs)
		if date != c.date || clock != c.time {
			t.Errorf("Civil(%d) = %s %s, want %s %s", c.secs, date, clock, c.date, c.time)
		}
	}
}

func TestTimestampsAndDates(t *testing.T) {
	n := testNormalizer()
	checkApply(t, n,
		"at 2026-11-18T10:00:00.123Z and 2025-01-02T03:04:05+02:00 and 2026-11-18T10:00:00Z",
		"at {TIMESTAMP} and {TIMESTAMP} and {TIMESTAMP}")
	checkApply(t, n, "on 2026-11-18, 2026-11-19, not 2026-11-17", "on {TODAY}, {TODAY}, not 2026-11-17")
}

func TestPathsInBothForms(t *testing.T) {
	n := testNormalizer()
	checkApply(t, n, "/private/var/T/fx-root-abc/x", "{ROOT}/x")
	checkApply(t, n, "/var/T/fx-root-abc/x", "{ROOT}/x")
	checkApply(t, n, `\var\T\fx-home-abc\x`, `{HOME}\x`)
	checkApply(t, n, `C:\Temp\fx-config-abc\y`, `{CONFIG}\y`)
	checkApply(t, n, "C:/Temp/fx-config-abc/y", "{CONFIG}/y")
	checkApply(t, n, `"C:\\Temp\\fx-config-abc"`, `"{CONFIG}"`)
}

func TestCommitsByExactMatchOnly(t *testing.T) {
	id := "0123456789abcdef0123456789abcdef01234567"
	n := testNormalizer(id)
	hash := strings.Repeat("a", 64)
	checkApply(t, n, id+" x", "{COMMIT} x")
	checkApply(t, n, "[main 0123456] msg", "[main {COMMIT}] msg")
	checkApply(t, n, "hash "+hash, "hash "+hash)
	checkApply(t, n, "deadbeef1", "deadbeef1")
}

func TestFixedModeWritesPastValues(t *testing.T) {
	n := testNormalizer("0123456789abcdef0123456789abcdef01234567")
	n.fixed = true
	checkApply(t, n,
		"at 2026-11-18T10:00:00.123Z on 2026-11-19 in /var/T/fx-root-abc/x",
		"at 2026-01-15T00:00:00.000Z on 2026-01-15 in {ROOT}/x")
	checkApply(t, n, "not 2026-11-17", "not 2026-11-17")
	n.commits = nil
	checkApply(t, n, "0123456", "0123456")
}

func TestNoCommitsNoChange(t *testing.T) {
	checkApply(t, testNormalizer(), "0123456", "0123456")
}

// ---- Unicode edges (Rust's \b, \d and \s are Unicode; Go's are ASCII) ----

func TestHexRunsBesideNonASCIIWordCharactersAreNotShortened(t *testing.T) {
	n := testNormalizer("deadbeef0123456789abcdef0123456789abcdef")
	checkApply(t, n, "deadbeef\u00e9", "deadbeef\u00e9")
	checkApply(t, n, "\u00e9deadbeef", "\u00e9deadbeef")
	checkApply(t, n, "deadbeef\u0301", "deadbeef\u0301")
	checkApply(t, n, "deadbeef\u0663", "deadbeef\u0663")
	checkApply(t, n, "deadbeef_x", "deadbeef_x")
}

func TestHexRunsBesideNonWordCharactersAreShortened(t *testing.T) {
	n := testNormalizer("deadbeef0123456789abcdef0123456789abcdef")
	checkApply(t, n, "deadbeef-x", "{COMMIT}-x")
	checkApply(t, n, "(deadbeef)", "({COMMIT})")
	checkApply(t, n, "a deadbeef\u00a0b", "a {COMMIT}\u00a0b")
	checkApply(t, n, "deadbeef", "{COMMIT}")
}

func TestTimestampsWithNonASCIIDigitsAreNormalised(t *testing.T) {
	n := testNormalizer()
	checkApply(t, n, "at \u0662\u0660\u0662\u0666-\u0661\u0661-\u0661\u0668T\u0661\u0660:\u0660\u0660:\u0660\u0660Z end", "at {TIMESTAMP} end")
}

func TestTokenedPathsStopAtUnicodeWhiteSpace(t *testing.T) {
	n := testNormalizer()
	n.unifySeparators = true
	for _, sp := range []string{"\u00a0", "\u3000", "\u2003", "\u0085", " "} {
		checkApply(t, n, `{ROOT}\a\b`+sp+`c\d`, "{ROOT}/a/b"+sp+`c\d`)
	}
}
