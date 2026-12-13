// Package ui is daiku-tui's Bubble Tea model.
package ui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/internal/core/env"
	"github.com/btdstudio/daiku/internal/core/outcome"
	"github.com/btdstudio/daiku/internal/core/viewrules"
)

type loaded struct {
	view  viewrules.View
	warns []outcome.Warning
	err   error
}

// Model is the first slice: a tab line and the Build group labels.
type Model struct {
	root string
	env  env.Env
	done bool
	view viewrules.View
	err  error
}

// New returns the model for the workspace at root.
func New(root string, e env.Env) *Model {
	return &Model{root: root, env: e}
}

// Init starts the read.
func (m *Model) Init() tea.Cmd {
	return func() tea.Msg {
		v, w, err := viewrules.Compute(m.root, m.env)
		return loaded{view: v, warns: w, err: err}
	}
}

// Update handles the read result and the quit keys.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case loaded:
		m.done, m.view, m.err = true, msg.view, msg.err
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}
	}
	return m, nil
}

// View draws the tab line, then Loading or the group labels.
func (m *Model) View() tea.View {
	var b strings.Builder
	b.WriteString("Build | Plan\n")
	switch {
	case !m.done:
		b.WriteString("Loading")
	case m.err != nil:
		b.WriteString("error")
	default:
		for _, g := range m.view.Build.ListOrder {
			b.WriteString(g + "\n")
		}
	}
	v := tea.NewView(b.String())
	v.AltScreen = true
	return v
}
