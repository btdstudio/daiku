package repos

import (
	"fmt"
	"github.com/btdstudio/daiku/internal/core/errs"
	"regexp"
	"strings"
	"unicode"
)

var helperRe = regexp.MustCompile(`^[A-Za-z0-9+.-]+::`)

// checkRemote refuses remotes that shouldn't be committed or handed to git. The
// registry comes from a shared repo, so a remote can reach `git clone` on another
// person's machine. Rules run in order: empty, a leading '-', a remote helper,
// credentials, control bytes (so a readable http(s) userinfo still gets the
// credentials message), then credentials behind a scheme that can't be read.
// Errors never show a credential.
func checkRemote(tool, remote string) error {
	switch {
	case remote == "":
		return errs.New("RemoteRequired", fmt.Sprintf("%s: a remote is required", tool))
	case strings.HasPrefix(remote, "-"):
		return errs.New("InvalidRemote", fmt.Sprintf("%s: invalid remote %q", tool, maskUserinfo(remote)))
	case helperRe.MatchString(remote):
		return errs.New("RemoteHelper", fmt.Sprintf("%s: remote helpers aren't allowed: %q", tool, maskUserinfo(remote)))
	}
	creds := errs.New("RemoteCredentials", fmt.Sprintf("%s: remote has credentials in it, and REPOS.json is committed; remove them", tool))
	// The same predicate RedactRemote masks by, from the raw scan, so it holds
	// when no URL parser would accept the remote.
	if u, ok := splitUserinfo(remote); ok && (isHTTP(u.scheme) || strings.Contains(u.userinfo, ":")) {
		return creds
	}
	for i := 0; i < len(remote); i++ {
		if b := remote[i]; b < 0x20 || b == 0x7f {
			return errs.New("InvalidRemote", fmt.Sprintf("%s: invalid remote %q", tool, maskUserinfo(remote)))
		}
	}
	if hiddenCredentials(remote) {
		return creds
	}
	return nil
}

// hiddenCredentials finds credentials behind a scheme splitUserinfo can't read,
// such as a URL still in its quotes or in <>. With no scheme at all, a user name
// can't be told from a token, so any userinfo counts.
func hiddenCredentials(remote string) bool {
	scheme, rest, ok := strings.Cut(remote, "://")
	// Only leading space is trimmed here, as splitUserinfo does.
	if !ok || validScheme(strings.TrimLeftFunc(scheme, unicode.IsSpace)) {
		return false
	}
	scheme = strings.TrimSpace(scheme)
	authority, _, _ := strings.Cut(rest[extraSlashes(scheme, rest):], "/")
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return false
	}
	noScheme := scheme == "" || !validScheme("a"+scheme[len(scheme)-1:])
	return noScheme || isHTTP(scheme) || strings.Contains(authority[:at], ":")
}

// isHTTP reports whether scheme ends in http or https, so git+https counts too.
func isHTTP(scheme string) bool {
	s := strings.ToLower(scheme)
	return strings.HasSuffix(s, "http") || strings.HasSuffix(s, "https")
}

// extraSlashes counts the slashes to skip before an http(s) authority: git takes
// https:///user@host too, so they can't hide the '@'. Other schemes have none,
// because file:///srv/a@b is a path.
func extraSlashes(scheme, rest string) int {
	if !isHTTP(strings.TrimSpace(scheme)) {
		return 0
	}
	return len(rest) - len(strings.TrimLeft(rest, "/"))
}

// maskUserinfo replaces the userinfo of every "://" authority with "***",
// whatever comes before it: for a remote that can't be judged (a '-', "helper::"
// or control-character prefix hides its scheme). The authority runs to the next
// '/' or the end, and its userinfo to its last '@'. Remotes without "://" come
// back as they were.
func maskUserinfo(remote string) string {
	var out strings.Builder
	rest := remote
	for {
		i := strings.Index(rest, "://")
		if i < 0 {
			break
		}
		start := i + 3
		start += extraSlashes(rest[:i], rest[start:])
		out.WriteString(rest[:start])
		tail := rest[start:]
		end := strings.IndexByte(tail, '/')
		if end < 0 {
			end = len(tail)
		}
		authority := tail[:end]
		if at := strings.LastIndexByte(authority, '@'); at >= 0 {
			out.WriteString("***")
			out.WriteString(tail[at:end])
		} else {
			out.WriteString(authority)
		}
		rest = tail[end:]
	}
	out.WriteString(rest)
	return out.String()
}

// RedactRemote is remote for display: a scheme:// URL's userinfo becomes "***"
// when the scheme ends in http or https, or when the userinfo holds a password.
// Everything else, including scp-style remotes, comes back as it was. A raw scan,
// not a URL parser, which gives up on exactly the inputs that must still be
// masked. When the scheme can't be read, maskUserinfo masks any userinfo after a
// "://".
func RedactRemote(remote string) string {
	u, ok := splitUserinfo(remote)
	if !ok {
		return maskUserinfo(remote)
	}
	if !isHTTP(u.scheme) && !strings.Contains(u.userinfo, ":") {
		return remote
	}
	return u.lead + u.scheme + "://" + u.slashes + "***" + u.rest
}

// userinfo is the pieces of a scheme://userinfo@host remote, as splitUserinfo
// finds them.
type userinfo struct {
	lead     string // leading whitespace, kept as it was
	scheme   string
	slashes  string // extra ones after the "://" of an http(s) remote
	userinfo string // everything before the authority's last '@'
	rest     string // the rest of the remote, starting at that '@'
}

// splitUserinfo is the raw scan shared by RedactRemote and checkRemote, so what
// is masked when printed and what is refused when stored can't drift apart. False
// when there is no "://", the scheme is invalid, or the authority has no '@'.
// Only '/' ends the authority, so a '?' or '#' can't hide the '@'.
func splitUserinfo(remote string) (userinfo, bool) {
	body := strings.TrimLeftFunc(remote, unicode.IsSpace)
	lead := remote[:len(remote)-len(body)]
	sep := strings.Index(body, "://")
	if sep < 0 {
		return userinfo{}, false
	}
	scheme := body[:sep]
	if !validScheme(scheme) {
		return userinfo{}, false
	}
	after := body[sep+3:]
	slashes := after[:extraSlashes(scheme, after)]
	after = after[len(slashes):]
	end := strings.IndexByte(after, '/')
	if end < 0 {
		end = len(after)
	}
	authority := after[:end]
	at := strings.LastIndexByte(authority, '@')
	if at < 0 {
		return userinfo{}, false
	}
	return userinfo{lead, scheme, slashes, authority[:at], after[at:]}, true
}

func validScheme(s string) bool {
	if s == "" || !(s[0] >= 'a' && s[0] <= 'z' || s[0] >= 'A' && s[0] <= 'Z') {
		return false
	}
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '+' || b == '.' || b == '-') {
			return false
		}
	}
	return true
}
