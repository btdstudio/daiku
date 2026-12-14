package ui

import "strings"

// Argv is a program and its arguments, each its own element: never a shell line.
type Argv []string

// absPath is an absolute file path, osName a runtime.GOOS value, envValue the
// text of an environment variable, vimExpr a Vim expression, and refusal why
// the OS opener won't take a path. Named so no plain string crosses a func
// signature (lint rule 2).
type (
	absPath  string
	osName   string
	envValue string
	vimExpr  string
	server   string
	refusal  string
)

const (
	refuseNone    refusal = ""
	refuseChars   refusal = "path has characters cmd would read"
	refuseUnknown refusal = "no opener for this system"
)

// hasControl reports a C0 control or DEL in s.
func hasControl(p absPath) bool {
	s := string(p)
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] == 0x7f {
			return true
		}
	}
	return false
}

// nvimExpr builds the Vim expression that opens abs in the window beside the
// terminal, or in a split when the terminal is alone (D2). The path is a
// single-quoted Vim literal with quotes doubled, inside fnameescape (D3). ok is
// false for a path with a control character.
func nvimExpr(abs absPath) (expr vimExpr, ok bool) {
	p := string(abs)
	if hasControl(abs) {
		return "", false
	}
	lit := "'" + strings.ReplaceAll(p, "'", "''") + "'"
	return vimExpr("execute((winnr('#') == 0 ? 'belowright split' : 'wincmd p | drop') .. ' ' .. fnameescape(" + lit + "))"), true
}

// nvimArgv is the remote call that runs expr in the Neovim at srv.
func nvimArgv(srv server, expr vimExpr) Argv {
	return Argv{"nvim", "--server", string(srv), "--remote-expr", string(expr)}
}

// words splits an editor variable into argv words (D6): spaces and tabs
// separate, '...' and "..." group with the quotes removed, backslash is
// literal, nothing is expanded. An unclosed quote gives ok=false.
func words(v envValue) (Argv, bool) {
	out := Argv{}
	var cur strings.Builder
	in := false // a word has started (so "" makes an empty word)
	var quote byte
	s := string(v)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
			in = true
		case c == ' ' || c == '\t':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if in {
		out = append(out, cur.String())
	}
	return out, true
}

// openerArgv is the OS opener for abs (D7). On Windows it refuses a path cmd
// would read as syntax; elsewhere a path is one argument and safe as is.
func openerArgv(goos osName, abs absPath) (Argv, refusal) {
	p := string(abs)
	switch goos {
	case "darwin":
		return Argv{"open", p}, refuseNone
	case "linux", "freebsd", "openbsd", "netbsd":
		return Argv{"xdg-open", p}, refuseNone
	case "windows":
		if hasControl(abs) || strings.ContainsAny(p, "%^&|<>") {
			return nil, refuseChars
		}
		return Argv{"cmd", "/c", "start", "", p}, refuseNone
	}
	return nil, refuseUnknown
}
