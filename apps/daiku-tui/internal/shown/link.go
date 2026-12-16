package shown

import (
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// maxTarget caps a link target in bytes.
const maxTarget = 2048

// Target is a validated link target. The zero value means "no link". Only
// webTarget and FileTarget build one, so a Target is always safe to write
// into an OSC 8 sequence.
type Target struct{ s string }

// validBytes reports whether raw holds only the bytes a target may hold:
// printable ASCII without space, quote, angle brackets, backslash, braces,
// bar, caret or backtick, and at most maxTarget long.
func validBytes(raw string) bool {
	if raw == "" || len(raw) > maxTarget {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c <= 0x20 || c >= 0x7f {
			return false
		}
		switch c {
		case '"', '<', '>', '\\', '{', '}', '|', '^', '`':
			return false
		}
	}
	return true
}

// webTarget accepts an https URL with a host whose bytes pass validBytes and
// whose host url.Parse reads the same way.
func webTarget(raw string) (Target, bool) {
	const pre = "https://"
	if !validBytes(raw) || len(raw) < len(pre) || !strings.EqualFold(raw[:len(pre)], pre) {
		return Target{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return Target{}, false
	}
	auth := raw[len(pre):]
	if i := strings.IndexAny(auth, "/?#"); i >= 0 {
		auth = auth[:i]
	}
	if strings.Contains(auth, "@") || u.User != nil || auth != u.Host {
		return Target{}, false
	}
	return Target{raw}, true
}

// FileTarget builds a file:// target from an absolute path, percent-encoded
// as net/url encodes a path. A path that is not absolute, or whose encoding
// fails the byte rules, gives the zero Target.
func FileTarget(abs string) Target {
	p := filepath.ToSlash(abs)
	if len(p) >= 2 && p[1] == ':' && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') {
		p = "/" + p
	}
	if !strings.HasPrefix(p, "/") {
		return Target{}
	}
	s := (&url.URL{Scheme: "file", Path: p}).String()
	if !validBytes(s) {
		return Target{}
	}
	if u, err := url.Parse(s); err != nil || u.Scheme != "file" || u.Host != "" {
		return Target{}
	}
	return Target{s}
}

// osc8Open is the one writer of an OSC 8 open: ST-terminated, id digits.
func osc8Open(id int, t Target) string {
	return "\x1b]8;id=" + strconv.Itoa(id) + ";" + t.s + "\x1b\\"
}

// osc8Close is the one writer of an OSC 8 close.
func osc8Close() string { return "\x1b]8;;\x1b\\" }

// Linked wraps label in a link to t. A zero t returns label unchanged.
func Linked(t Target, label Shown) Shown {
	if t.s == "" {
		return label
	}
	return Shown{osc8Open(0, t) + label.s + osc8Close()}
}
