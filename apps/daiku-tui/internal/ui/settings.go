package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	tea "charm.land/bubbletea/v2"

	"github.com/btdstudio/daiku/apps/daiku-tui/internal/shown"
	"github.com/btdstudio/daiku/internal/core/workspace"
)

type layoutMode int

const (
	layoutLeft layoutMode = iota
	layoutRight
	layoutTop
)

// A file's width limit in columns: the default, and the least one accepted
// besides 0 (no limit).
const (
	defaultMaxWidth = 100
	leastMaxWidth   = 20
)

// Settings warnings (lint rule 1: Lit takes consts).
const (
	noteSettings        = "tui.json: "
	noteSettingsJSON    = "tui.json: invalid JSON"
	noteLayoutType      = "tui.json: layout must be a string"
	noteLayoutUnknown   = "tui.json: unknown layout "
	noteMaxWidth        = "tui.json: maxWidth must be 0 or a whole number from 20"
	noteEditorType      = "tui.json: editor must be a string"
	noteEditorWords     = "tui.json: editor must be a command string"
	noteEditorWorkspace = "tui.json: editor is read only from the global tui.json"
)

// loadSettings reads the global tui.json ($XDG_CONFIG_HOME/daiku/tui.json or
// ~/.config/daiku/tui.json), then the workspace's .daiku/tui.json, which
// overrides it. A missing file is skipped. An unreadable file or a bad value
// is skipped with a warning, and the value from before it stays; the first
// warning is the one shown. editor comes only from the global file: a
// workspace may be someone else's repo, and must not pick the program e runs.
func (m *Model) loadSettings() (layoutMode, envValue, int, shown.Shown) {
	type file struct {
		path   string
		global bool
	}
	var files []file
	cfg := m.env.Dirs.Config
	if cfg == "" && m.env.Dirs.Home != "" {
		cfg = filepath.Join(m.env.Dirs.Home, ".config")
	}
	if cfg != "" {
		files = append(files, file{filepath.Join(cfg, "daiku", "tui.json"), true})
	}
	if m.root != "" {
		files = append(files, file{filepath.Join(m.root, ".daiku", "tui.json"), false})
	}

	mode, editor, maxW, note := layoutLeft, envValue(""), defaultMaxWidth, shown.Lit("")
	warn := func(n shown.Shown) {
		if shown.Width(note) == 0 {
			note = n
		}
	}
	for _, f := range files {
		data, err := workspace.ReadFile(f.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			warn(noteJoin(shown.Lit(noteSettings), shown.Show(err.Error())))
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
			warn(shown.Lit(noteSettingsJSON))
			continue
		}
		if v, ok := raw["layout"]; ok && string(v) != "null" {
			var s string
			switch {
			case json.Unmarshal(v, &s) != nil:
				warn(shown.Lit(noteLayoutType))
			case s == "left":
				mode = layoutLeft
			case s == "right":
				mode = layoutRight
			case s == "top":
				mode = layoutTop
			default:
				warn(noteJoin(shown.Lit(noteLayoutUnknown), shown.Show(s)))
			}
		}
		if v, ok := raw["maxWidth"]; ok && string(v) != "null" {
			var n int
			if json.Unmarshal(v, &n) != nil || n != 0 && n < leastMaxWidth {
				warn(shown.Lit(noteMaxWidth))
			} else {
				maxW = n
			}
		}
		if v, ok := raw["editor"]; ok && string(v) != "null" {
			var s string
			switch {
			case !f.global:
				warn(shown.Lit(noteEditorWorkspace))
			case json.Unmarshal(v, &s) != nil:
				warn(shown.Lit(noteEditorType))
			default:
				if argv, ok := words(envValue(s)); ok && len(argv) > 0 {
					editor = envValue(s)
				} else {
					warn(shown.Lit(noteEditorWords))
				}
			}
		}
	}
	return mode, editor, maxW, note
}

func (m *Model) cycleLayout() tea.Cmd {
	m.layout = (m.layout + 1) % 3
	return m.fitPanes()
}
