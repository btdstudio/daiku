package shown

import (
	"charm.land/lipgloss/v2"
)

// Role is a meaning the screen colours. Styles use the 16 basic ANSI colours
// (lipgloss.BasicColor, which renders as SGR 30-37 and 90-97, not 38;5;n), bold,
// faint and reverse only, so the terminal's own theme decides the look.
type Role int

// The roles.
const (
	InBuild Role = iota
	Ready
	Draft
	Done
	Next
	Dim
	Header
	Selection
	Error
)

var styles = map[Role]lipgloss.Style{
	InBuild:   lipgloss.NewStyle().Foreground(lipgloss.Yellow),
	Ready:     lipgloss.NewStyle().Foreground(lipgloss.Blue),
	Draft:     lipgloss.NewStyle().Foreground(lipgloss.Magenta),
	Done:      lipgloss.NewStyle().Foreground(lipgloss.Green),
	Next:      lipgloss.NewStyle().Foreground(lipgloss.Cyan).Bold(true),
	Dim:       lipgloss.NewStyle().Faint(true),
	Header:    lipgloss.NewStyle().Bold(true),
	Selection: lipgloss.NewStyle().Reverse(true),
	Error:     lipgloss.NewStyle().Foreground(lipgloss.Red),
}

// Paint styles s as role. An unknown role leaves s plain.
func Paint(role Role, s Shown) Shown {
	st, ok := styles[role]
	if !ok || s.s == "" {
		return s
	}
	return Shown{st.Render(s.s)}
}

// Icon is the glyph for core's icon name. Each differs by shape, so statuses
// stay apart with colour off. An unknown name draws the dashed circle.
func Icon(name string) Shown {
	switch name {
	case "half":
		return Shown{"◐"}
	case "open":
		return Shown{"○"}
	case "check":
		return Shown{"●"}
	case "slashed":
		return Shown{"⊘"}
	}
	return Shown{"◌"}
}
