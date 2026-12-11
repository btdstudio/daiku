package fixtures

import (
	"fmt"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"
)

// unixNow is seconds since the Unix epoch, now.
func unixNow() int64 { return time.Now().Unix() }

func divEuclid(a, b int64) int64 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

func remEuclid(a, b int64) int64 {
	r := a % b
	if r < 0 {
		r += b
	}
	return r
}

// Civil turns Unix seconds into the UTC (YYYY-MM-DD, HH:MM:SS), with no date library.
func Civil(secs int64) (string, string) {
	days := divEuclid(secs, 86_400)
	sod := remEuclid(secs, 86_400)
	// Howard Hinnant's civil_from_days.
	z := days + 719_468
	era := divEuclid(z, 146_097)
	doe := remEuclid(z, 146_097)
	yoe := (doe - doe/1460 + doe/36_524 - doe/146_096) / 365
	doy := doe - (365*yoe + yoe/4 - yoe/100)
	mp := (5*doy + 2) / 153
	d := doy - (153*mp+2)/5 + 1
	m := mp - 9
	if mp < 10 {
		m = mp + 3
	}
	y := yoe + era*400
	if m <= 2 {
		y++
	}
	return fmt.Sprintf("%04d-%02d-%02d", y, m, d),
		fmt.Sprintf("%02d:%02d:%02d", sod/3600, sod%3600/60, sod%60)
}

// What a stored workspace gets in place of a run's timestamps and dates.
const (
	FixedTimestamp = "2026-01-15T00:00:00.000Z"
	FixedDate      = "2026-01-15"
)

type pathToken struct {
	text  string
	token string
}

// timestampRe is Rust's timestamp pattern; \d there is Unicode Nd, so it is here.
var timestampRe = regexp.MustCompile(`\p{Nd}{4}-\p{Nd}{2}-\p{Nd}{2}T\p{Nd}{2}:\p{Nd}{2}:\p{Nd}{2}(?:\.\p{Nd}+)?(?:Z|[+-]\p{Nd}{2}:\p{Nd}{2})`)

// tokenedPathRe is a token, then segments each led by a backslash, or by two when the
// text is JSON-escaped. The segment class is [^\s"'\\{}<>|] with \s spelled out as
// Unicode White_Space.
var tokenedPathRe = regexp.MustCompile(`\{(?:ROOT|HOME|CONFIG)\}(?:(?:\\\\|\\)[^\t\n\v\f\r \x{85}\x{A0}\x{1680}\x{2000}-\x{200A}\x{2028}\x{2029}\x{202F}\x{205F}\x{3000}"'\\{}<>|]+)+`)

// Normalizer replaces run-specific values with fixed tokens.
type Normalizer struct {
	// fixed writes fixed past values instead of {TIMESTAMP} and {TODAY}.
	fixed bool
	dates []string
	// paths are (text, token), longest text first.
	paths   []pathToken
	commits []string
	// unifySeparators writes a path after a token with /: Windows prints
	// {ROOT}\web, where the cases were captured on Unix.
	unifySeparators bool
}

func newNormalizer(sb *Sandbox, secs []int64, commits []string) *Normalizer {
	pairs := []struct {
		canon, given, token string
	}{
		{sb.Root, sb.Given[0], "{ROOT}"},
		{sb.Home, sb.Given[1], "{HOME}"},
		{sb.Config, sb.Given[2], "{CONFIG}"},
	}
	var paths []pathToken
	for _, p := range pairs {
		for _, path := range []string{p.canon, p.given} {
			for _, f := range pathForms(path) {
				paths = append(paths, pathToken{f, p.token})
			}
		}
	}
	dates := make([]string, len(secs))
	for i, s := range secs {
		dates[i], _ = Civil(s)
	}
	return normalizerFromParts(paths, dates, append([]string(nil), commits...))
}

// newFixedNormalizer is the mode for stored workspaces: timestamps and the run's dates
// become fixed past values; paths still become tokens; commit ids are left alone.
func newFixedNormalizer(sb *Sandbox, secs []int64) *Normalizer {
	n := newNormalizer(sb, secs, nil)
	n.fixed = true
	return n
}

func normalizerFromParts(paths []pathToken, dates []string, commits []string) *Normalizer {
	sort.SliceStable(paths, func(i, j int) bool {
		a, b := paths[i], paths[j]
		if len(a.text) != len(b.text) {
			return len(a.text) > len(b.text)
		}
		return a.text < b.text
	})
	// Consecutive duplicates only, as Vec::dedup.
	dedup := paths[:0:0]
	for i, p := range paths {
		if i == 0 || p != paths[i-1] {
			dedup = append(dedup, p)
		}
	}
	var dd []string
	for i, d := range dates {
		if i == 0 || d != dates[i-1] {
			dd = append(dd, d)
		}
	}
	return &Normalizer{
		dates:           dd,
		paths:           dedup,
		commits:         commits,
		unifySeparators: runtime.GOOS == "windows",
	}
}

// applyBytes is apply on bytes that may not be valid UTF-8: each valid run is
// normalised and every other byte kept. Exact, because every token (a date,
// timestamp, path or commit id) is ASCII and so lies inside one valid run.
func (n *Normalizer) applyBytes(b []byte) []byte {
	out := make([]byte, 0, len(b))
	for _, c := range utf8Chunks(b) {
		out = append(out, n.apply(string(c.valid))...)
		out = append(out, c.invalid...)
	}
	return out
}

func (n *Normalizer) apply(s string) string {
	stamp, today := "{TIMESTAMP}", "{TODAY}"
	if n.fixed {
		stamp, today = FixedTimestamp, FixedDate
	}
	s = timestampRe.ReplaceAllLiteralString(s, stamp)
	for _, d := range n.dates {
		s = strings.ReplaceAll(s, d, today)
	}
	for _, p := range n.paths {
		s = strings.ReplaceAll(s, p.text, p.token)
	}
	if n.unifySeparators {
		s = tokenedPathRe.ReplaceAllStringFunc(s, func(m string) string {
			i := strings.IndexByte(m, '}')
			token, rest := m[:i+1], m[i+1:]
			rest = strings.ReplaceAll(strings.ReplaceAll(rest, `\\`, "/"), `\`, "/")
			return token + rest
		})
	}
	if len(n.commits) == 0 {
		return s
	}
	return n.shortenCommits(s)
}

// isWordRune is Rust's Unicode \w: letters, letter numbers, marks, decimal digits,
// connector punctuation and the join controls.
func isWordRune(r rune) bool {
	return unicode.In(r, unicode.L, unicode.Nl, unicode.M, unicode.Nd, unicode.Pc) || r == 0x200C || r == 0x200D
}

// shortenCommits replaces a whole word run that is 7 to 40 lowercase hex digits and a
// prefix of a known commit id, as the pattern \b[0-9a-f]{7,40}\b did.
func (n *Normalizer) shortenCommits(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		start := i
		for i < len(s) {
			r, w := decodeRune(s[i:])
			if !isWordRune(r) {
				break
			}
			i += w
		}
		if i > start {
			run := s[start:i]
			if isShortHex(run) && n.knownCommit(run) {
				out.WriteString("{COMMIT}")
			} else {
				out.WriteString(run)
			}
			continue
		}
		_, w := decodeRune(s[i:])
		out.WriteString(s[i : i+w])
		i += w
	}
	return out.String()
}

func isShortHex(run string) bool {
	if len(run) < 7 || len(run) > 40 {
		return false
	}
	for j := 0; j < len(run); j++ {
		if c := run[j]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (n *Normalizer) knownCommit(m string) bool {
	for _, id := range n.commits {
		if strings.HasPrefix(id, m) {
			return true
		}
	}
	return false
}

// pathForms are the spellings of a path a binary may print: as is, with either slash,
// without a Windows verbatim prefix, and JSON-escaped.
func pathForms(raw string) []string {
	bases := []string{raw}
	if stripped, ok := strings.CutPrefix(raw, `\\?\`); ok {
		bases = append(bases, stripped)
	}
	var out []string
	for _, b := range bases {
		fwd := strings.ReplaceAll(b, `\`, "/")
		back := strings.ReplaceAll(b, "/", `\`)
		json := strings.ReplaceAll(back, `\`, `\\`)
		for _, f := range []string{b, fwd, back, json} {
			if !containsString(out, f) {
				out = append(out, f)
			}
		}
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
