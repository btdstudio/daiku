package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
)

type layoutMode int

const (
	layoutLeft layoutMode = iota
	layoutRight
	layoutTop
)

// loadSettings reads global ($XDG_CONFIG_HOME/daiku/tui.json or
// ~/.config/daiku/tui.json) and project (<root>/.daiku/tui.json) settings.
// Missing files are ignored; invalid JSON or unknown values fall back to
// layoutLeft with a status bar warning.
func (m *Model) loadSettings() (layoutMode, shown.Shown) {
	var paths []string
	cfg := m.env.Dirs.Config
	if cfg == "" && m.env.Dirs.Home != "" {
		cfg = filepath.Join(m.env.Dirs.Home, ".config")
	}
	if cfg != "" {
		paths = append(paths, filepath.Join(cfg, "daiku", "tui.json"))
	}
	if m.root != "" {
		paths = append(paths, filepath.Join(m.root, ".daiku", "tui.json"))
	}

	mode := layoutLeft
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return layoutLeft, noteJoin(shown.Lit("tui.json: "), shown.Show(err.Error()))
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
			return layoutLeft, shown.Lit("tui.json: invalid JSON")
		}
		v, ok := raw["layout"]
		if !ok || string(v) == "null" {
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return layoutLeft, shown.Lit("tui.json: layout must be a string")
		}
		switch s {
		case "left":
			mode = layoutLeft
		case "right":
			mode = layoutRight
		case "top":
			mode = layoutTop
		default:
			return layoutLeft, noteJoin(shown.Lit("tui.json: unknown layout "), shown.Show(s))
		}
	}
	return mode, shown.Lit("")
}

func (m *Model) cycleLayout() tea.Cmd {
	m.layout = (m.layout + 1) % 3
	ts := &m.tabs[m.tab]
	m.reveal(ts)
	m.relayout(ts)
	return m.refit()
}
