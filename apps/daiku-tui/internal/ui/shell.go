package ui

// Dir is a working folder for a program. "" means the current folder.
type Dir string

// method is how a shell is opened.
type method int

const (
	viaSuspend method = iota
	viaTmux
	viaZellij
	viaRex
	viaWezTerm
)

// tool is the program name a note shows for a split method.
type tool string

const (
	toolTmux    tool = "tmux"
	toolZellij  tool = "zellij"
	toolRex     tool = "rex"
	toolWezTerm tool = "wezterm"
)

// toolOf names the program behind a split method, "" for suspend.
func toolOf(m method) tool {
	switch m {
	case viaTmux:
		return toolTmux
	case viaZellij:
		return toolZellij
	case viaRex:
		return toolRex
	case viaWezTerm:
		return toolWezTerm
	}
	return ""
}

// shellMethod is the first multiplexer the host names, else suspend. Nvim is
// not consulted.
func shellMethod(h Host) method {
	switch {
	case h.Tmux != "":
		return viaTmux
	case h.Zellij != "":
		return viaZellij
	case h.RexBlock != "":
		return viaRex
	case h.WezTermPane != "":
		return viaWezTerm
	}
	return viaSuspend
}

// splitArgv is the call that opens a pane to the right in d. The folder and
// the Rex block are one element each. Suspend has no split.
func splitArgv(m method, h Host, d Dir) Argv {
	dir := string(d)
	switch m {
	case viaTmux:
		return Argv{"tmux", "split-window", "-h", "-c", dir}
	case viaZellij:
		return Argv{"zellij", "action", "new-pane", "--direction", "right", "--cwd", dir}
	case viaRex:
		return Argv{"rex", "split", "-b", h.RexBlock, "--split", "right", "-c", dir}
	case viaWezTerm:
		return Argv{"wezterm", "cli", "split-pane", "--right", "--cwd", dir}
	}
	return nil
}

// shellArgv is the person's shell, started with no arguments.
func shellArgv(h Host) Argv {
	if h.GOOS == "windows" {
		if h.Comspec != "" {
			return Argv{h.Comspec}
		}
		return Argv{"cmd.exe"}
	}
	if h.Shell != "" {
		return Argv{h.Shell}
	}
	return Argv{"/bin/sh"}
}
