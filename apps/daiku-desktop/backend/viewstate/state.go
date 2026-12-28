// Package viewstate keeps the desktop app's view-state.json: the open
// workspaces, recents, selection, tab, focus, window size, pane sizes and
// collapsed groups. The file format is the one the Tauri app wrote with serde,
// so files it saved still load.
package viewstate

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"strconv"
)

// Tab is the page's tab: "plan" or "build" (the default).
type Tab string

// Focus is the focused part of the page.
type Focus string

// Pane is the focused pane.
type Pane string

// Tab, Focus and Pane values.
const (
	TabPlan  Tab = "plan"
	TabBuild Tab = "build"

	FocusSplit    Focus = "split"
	FocusViewer   Focus = "viewer"
	FocusBoard    Focus = "board"
	FocusTerminal Focus = "terminal"

	PaneViewer   Pane = "viewer"
	PaneList     Pane = "list"
	PaneTerminal Pane = "terminal"
)

// Pane width bounds in logical pixels.
const (
	terminalMin = 360
	listMin     = 260
	widthMax    = 4000
)

// WidthPane is a pane with a saved width (nil is the fold's default) and a collapsed flag.
type WidthPane struct {
	Width     *int `json:"width"`
	Collapsed bool `json:"collapsed"`
}

// Collapsed is the viewer pane: it has no width, it is the remainder.
type Collapsed struct {
	Collapsed bool `json:"collapsed"`
}

// Panes holds the pane sizes. Board starts collapsed.
type Panes struct {
	Terminal WidthPane `json:"terminal"`
	List     WidthPane `json:"list"`
	Viewer   Collapsed `json:"viewer"`
	Board    WidthPane `json:"board"`
}

// Size is a window size in logical pixels.
type Size struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// ViewState is the saved state. Open and Recents hold raw roots.
type ViewState struct {
	Schema   int      `json:"schema"`
	Open     []string `json:"open"`
	Recents  []string `json:"recents"`
	Selected *string  `json:"selected"`
	Tab      Tab      `json:"tab"`
	Focus    Focus    `json:"focus"`
	Pane     Pane     `json:"pane"`
	Window   *Size    `json:"window"`
	Panes    Panes    `json:"panes"`
	// CollapsedGroups names the list groups the person closed. The page reads the names.
	CollapsedGroups []string `json:"collapsedGroups"`
}

// DefaultPanes is the state of a pane layout nobody has saved: board collapsed.
func DefaultPanes() Panes {
	return Panes{Board: WidthPane{Collapsed: true}}
}

// Default is the state of a fresh install.
func Default() ViewState {
	return ViewState{
		Schema:  1,
		Open:    []string{},
		Recents: []string{},
		Tab:     TabBuild,
		Focus:   FocusSplit,
		Pane:    PaneViewer,
		Panes:   DefaultPanes(),

		CollapsedGroups: []string{},
	}
}

// clone copies the state so callers can't alias the store's slices.
func (v ViewState) clone() ViewState {
	v.Open = append([]string{}, v.Open...)
	v.Recents = append([]string{}, v.Recents...)
	v.CollapsedGroups = append([]string{}, v.CollapsedGroups...)
	if v.Selected != nil {
		s := *v.Selected
		v.Selected = &s
	}
	if v.Window != nil {
		w := *v.Window
		v.Window = &w
	}
	v.Panes.Terminal = v.Panes.Terminal.clone()
	v.Panes.List = v.Panes.List.clone()
	v.Panes.Board = v.Panes.Board.clone()
	return v
}

func (p WidthPane) clone() WidthPane {
	if p.Width != nil {
		w := *p.Width
		p.Width = &w
	}
	return p
}

// MarshalJSON writes empty lists as [] and never as null.
func (v ViewState) MarshalJSON() ([]byte, error) {
	type plain ViewState
	if v.Open == nil {
		v.Open = []string{}
	}
	if v.Recents == nil {
		v.Recents = []string{}
	}
	if v.CollapsedGroups == nil {
		v.CollapsedGroups = []string{}
	}
	return encode(plain(v), "")
}

// encode marshals without HTML escaping, as serde does. A non-empty indent
// pretty-prints. The trailing newline is trimmed.
func encode(v any, indent string) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if indent != "" {
		e.SetIndent("", indent)
	}
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// UnmarshalJSON decodes as the Tauri app did, so its files load. schema, open,
// recents, selected and window are strict: a bad value fails the decode.
// tab, focus, pane, panes and collapsedGroups are lenient: a bad value gives
// that field's default. Absent fields take their defaults, and unknown keys are ignored.
func (v *ViewState) UnmarshalJSON(data []byte) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return err
	}
	if m == nil {
		return errors.New("view state is not an object")
	}
	out := Default()
	if raw, ok := m["schema"]; ok {
		n, err := strconv.ParseUint(string(bytes.TrimSpace(raw)), 10, 32)
		if err != nil {
			return errors.New("schema is not a u32")
		}
		out.Schema = int(n)
	}
	var err error
	if raw, ok := m["open"]; ok {
		if out.Open, err = strictStrings(raw); err != nil {
			return err
		}
	}
	if raw, ok := m["recents"]; ok {
		if out.Recents, err = strictStrings(raw); err != nil {
			return err
		}
	}
	if raw, ok := m["selected"]; ok && !isNull(raw) {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return errors.New("selected is not a string")
		}
		out.Selected = &s
	}
	if raw, ok := m["window"]; ok && !isNull(raw) {
		if out.Window, err = strictSize(raw); err != nil {
			return err
		}
	}
	if s, ok := lenientString(m["tab"]); ok && (s == string(TabPlan) || s == string(TabBuild)) {
		out.Tab = Tab(s)
	}
	if s, ok := lenientString(m["focus"]); ok {
		switch Focus(s) {
		case FocusSplit, FocusViewer, FocusBoard, FocusTerminal:
			out.Focus = Focus(s)
		}
	}
	if s, ok := lenientString(m["pane"]); ok {
		switch Pane(s) {
		case PaneViewer, PaneList, PaneTerminal:
			out.Pane = Pane(s)
		}
	}
	if raw, ok := m["panes"]; ok {
		out.Panes = decodePanes(raw)
	}
	if raw, ok := m["collapsedGroups"]; ok {
		if names, err := strictStrings(raw); err == nil {
			out.CollapsedGroups = names
		}
	}
	*v = out
	return nil
}

// UnmarshalJSON decodes each pane on its own: a part that isn't an object
// gives that part's default, and so does a panes value that isn't an object.
func (p *Panes) UnmarshalJSON(data []byte) error {
	*p = decodePanes(data)
	return nil
}

func decodePanes(raw json.RawMessage) Panes {
	out := DefaultPanes()
	m := object(raw)
	if m == nil {
		return out
	}
	if o := object(m["terminal"]); o != nil {
		out.Terminal = widthPane(o, terminalMin, false)
	}
	if o := object(m["list"]); o != nil {
		out.List = widthPane(o, listMin, false)
	}
	if o := object(m["viewer"]); o != nil {
		out.Viewer.Collapsed = boolOr(o["collapsed"], false)
	}
	if o := object(m["board"]); o != nil {
		out.Board = widthPane(o, terminalMin, true)
	}
	return out
}

func widthPane(o map[string]json.RawMessage, min int, collapsed bool) WidthPane {
	return WidthPane{Width: widthIn(o["width"], min), Collapsed: boolOr(o["collapsed"], collapsed)}
}

// widthIn is a finite number rounded to whole pixels when it is in min..4000, else nil.
func widthIn(raw json.RawMessage, min int) *int {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	f = math.Round(f)
	if f < float64(min) || f > widthMax {
		return nil
	}
	w := int(f)
	return &w
}

// boolOr is the bool in raw, else def.
func boolOr(raw json.RawMessage, def bool) bool {
	var b bool
	if len(raw) == 0 || json.Unmarshal(raw, &b) != nil || isNull(raw) {
		return def
	}
	return b
}

// object is raw as an object, or nil when it isn't one.
func object(raw json.RawMessage) map[string]json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

func lenientString(raw json.RawMessage) (string, bool) {
	var s string
	if len(raw) == 0 || isNull(raw) || json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

func isNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

// strictStrings decodes a list of strings: null, or a non-string element, is an error.
func strictStrings(raw json.RawMessage) ([]string, error) {
	var a []any
	if isNull(raw) || json.Unmarshal(raw, &a) != nil {
		return nil, errors.New("not a list of strings")
	}
	out := make([]string, 0, len(a))
	for _, e := range a {
		s, ok := e.(string)
		if !ok {
			return nil, errors.New("not a list of strings")
		}
		out = append(out, s)
	}
	return out, nil
}

// strictSize decodes a window size: both numbers must be present.
func strictSize(raw json.RawMessage) (*Size, error) {
	o := object(raw)
	var w, h float64
	if o == nil || json.Unmarshal(o["width"], &w) != nil || json.Unmarshal(o["height"], &h) != nil || isNull(o["width"]) || isNull(o["height"]) {
		return nil, errors.New("window is not a size")
	}
	return &Size{Width: w, Height: h}, nil
}
