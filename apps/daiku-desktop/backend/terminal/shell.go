package terminal

import (
	"path/filepath"
	"strings"

	"github.com/btdstudio/daiku/apps/daiku-desktop/backend/ptyx"
)

// PickShell returns envShell if it is an absolute path listed in etcShells
// (comments and blanks skipped, entries trimmed), else /bin/zsh if it exists,
// else /bin/sh.
func PickShell(envShell, etcShells string, exists func(string) bool) string {
	if sh := strings.TrimSpace(envShell); strings.HasPrefix(sh, "/") {
		for _, l := range strings.Split(etcShells, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") && l == sh {
				return sh
			}
		}
	}
	if exists("/bin/zsh") {
		return "/bin/zsh"
	}
	return "/bin/sh"
}

// ShellEnv returns environ without the variables the app owns (SHELL, TERM,
// COLORTERM, TERM_PROGRAM, DAIKU_BIN, FRONTEND_DEVSERVER_URL, DAIKU_APP_*),
// in order, then the terminal variables. It is never nil.
func ShellEnv(environ []string, shell string) []string {
	out := make([]string, 0, len(environ)+4)
	for _, kv := range environ {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "SHELL", "TERM", "COLORTERM", "TERM_PROGRAM", "DAIKU_BIN", "FRONTEND_DEVSERVER_URL":
			continue
		}
		if strings.HasPrefix(k, "DAIKU_APP_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out, "SHELL="+shell, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=daiku")
}

// ShellSpec builds the login shell for root. Program, Argv0 and Env derive
// only from the arguments, never from the page or the workspace.
func ShellSpec(root string, cols, rows uint16, environ []string, etcShells string, exists func(string) bool) ptyx.Spec {
	var envShell string
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, "SHELL="); ok {
			envShell = v
		}
	}
	sh := PickShell(envShell, etcShells, exists)
	return ptyx.Spec{
		Program: sh,
		Argv0:   "-" + filepath.Base(sh),
		Dir:     root,
		Env:     ShellEnv(environ, sh),
		Cols:    Clamp(cols, 80),
		Rows:    Clamp(rows, 24),
	}
}
