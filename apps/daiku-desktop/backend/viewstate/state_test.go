package viewstate

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

// panesOf decodes {"panes": raw} the way a saved file or a page save is.
func panesOf(t *testing.T, raw string) Panes {
	t.Helper()
	var v ViewState
	if err := json.Unmarshal([]byte(`{"panes":`+raw+`}`), &v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return v.Panes
}

func boardDefault() WidthPane { return WidthPane{Collapsed: true} }

func TestMissingBoardLoadsCollapsed(t *testing.T) {
	p := panesOf(t, `{"terminal":{"collapsed":false}}`)
	if !reflect.DeepEqual(p.Board, boardDefault()) {
		t.Fatalf("board = %+v", p.Board)
	}
	if p.Terminal.Collapsed {
		t.Fatal("terminal collapsed")
	}
}

func TestBoardRoundTripsOpen(t *testing.T) {
	p := panesOf(t, `{"board":{"collapsed":false,"width":700}}`)
	if p.Board.Width == nil || *p.Board.Width != 700 {
		t.Fatalf("width = %v", p.Board.Width)
	}
	if p.Board.Collapsed {
		t.Fatal("board collapsed")
	}
}

func TestBadBoardCostsOnlyBoard(t *testing.T) {
	p := panesOf(t, `{
		"terminal": {"width": 500, "collapsed": true},
		"list": {"width": 300},
		"board": {"collapsed": "x", "width": 10}
	}`)
	if !reflect.DeepEqual(p.Board, boardDefault()) {
		t.Fatalf("board = %+v", p.Board)
	}
	if p.Terminal.Width == nil || *p.Terminal.Width != 500 || !p.Terminal.Collapsed {
		t.Fatalf("terminal = %+v", p.Terminal)
	}
	if p.List.Width == nil || *p.List.Width != 300 {
		t.Fatalf("list = %+v", p.List)
	}
	if p := panesOf(t, `{"board":"x"}`); !reflect.DeepEqual(p.Board, boardDefault()) {
		t.Fatalf("board x = %+v", p.Board)
	}
	if p := panesOf(t, `{"board":{}}`); !p.Board.Collapsed {
		t.Fatal(`board {} not collapsed`)
	}
}

func TestOutOfRangeWidthsDropPerField(t *testing.T) {
	p := panesOf(t, `{
		"terminal": {"width": 359, "collapsed": true},
		"list": {"width": 4001},
		"viewer": {"collapsed": true}
	}`)
	if p.Terminal.Width != nil || !p.Terminal.Collapsed {
		t.Fatalf("terminal = %+v", p.Terminal)
	}
	if p.List.Width != nil {
		t.Fatalf("list = %+v", p.List)
	}
	if !p.Viewer.Collapsed {
		t.Fatal("viewer not collapsed")
	}
	p = panesOf(t, `{"terminal":{"width":360},"list":{"width":259}}`)
	if p.Terminal.Width == nil || *p.Terminal.Width != 360 {
		t.Fatalf("terminal = %+v", p.Terminal)
	}
	if p.List.Width != nil {
		t.Fatalf("list = %+v", p.List)
	}
	if p = panesOf(t, `{"list":{"width":260}}`); p.List.Width == nil || *p.List.Width != 260 {
		t.Fatalf("list 260 = %+v", p.List)
	}
	if p = panesOf(t, `{"list":{"width":4000}}`); p.List.Width == nil || *p.List.Width != 4000 {
		t.Fatalf("list 4000 = %+v", p.List)
	}
}

func TestNegativeStringAndFloatWidths(t *testing.T) {
	p := panesOf(t, `{"terminal":{"width":-500},"list":{"width":"340"}}`)
	if p.Terminal.Width != nil || p.List.Width != nil {
		t.Fatalf("got %+v %+v", p.Terminal, p.List)
	}
	p = panesOf(t, `{"terminal":{"width":620.6},"list":{"width":300.2}}`)
	if p.Terminal.Width == nil || *p.Terminal.Width != 621 {
		t.Fatalf("terminal = %+v", p.Terminal)
	}
	if p.List.Width == nil || *p.List.Width != 300 {
		t.Fatalf("list = %+v", p.List)
	}
	if p = panesOf(t, `{"terminal":{"width":null}}`); p.Terminal.Width != nil {
		t.Fatalf("null width = %v", *p.Terminal.Width)
	}
}

func TestNonBoolCollapsedDropsToFalse(t *testing.T) {
	p := panesOf(t, `{
		"terminal": {"width": 500, "collapsed": "yes"},
		"list": {"collapsed": 1},
		"viewer": {"collapsed": null}
	}`)
	if p.Terminal.Collapsed || p.List.Collapsed || p.Viewer.Collapsed {
		t.Fatalf("got %+v", p)
	}
	if p.Terminal.Width == nil || *p.Terminal.Width != 500 {
		t.Fatalf("terminal = %+v", p.Terminal)
	}
}

func TestWrongShapePanesCostOnlyPanes(t *testing.T) {
	for _, bad := range []string{`"x"`, `7`, `[1]`, `null`, `{"terminal":5,"list":"x","viewer":[]}`} {
		var v ViewState
		if err := json.Unmarshal([]byte(`{"tab":"plan","panes":`+bad+`}`), &v); err != nil {
			t.Fatalf("%s: %v", bad, err)
		}
		if !reflect.DeepEqual(v.Panes, DefaultPanes()) {
			t.Fatalf("%s: panes = %+v", bad, v.Panes)
		}
		if v.Tab != TabPlan {
			t.Fatalf("%s: tab = %q", bad, v.Tab)
		}
	}
}

// Added: the strict fields fail the whole decode (design D8).
func TestStrictFieldsFailTheDecode(t *testing.T) {
	for _, bad := range []string{
		`{"schema":"1"}`, `{"schema":1.0}`, `{"schema":-1}`, `{"schema":null}`,
		`{"open":null}`, `{"open":"a"}`, `{"open":[1]}`, `{"open":[null]}`,
		`{"recents":{}}`, `{"selected":5}`,
		`{"window":5}`, `{"window":{"width":1}}`, `{"window":{"width":"1","height":2}}`,
		`null`, `[]`, `7`,
	} {
		var v ViewState
		if err := json.Unmarshal([]byte(bad), &v); err == nil {
			t.Errorf("%s decoded to %+v", bad, v)
		}
	}
}

// Added: absent keys take defaults, nulls for selected and window are fine.
func TestAbsentKeysTakeDefaults(t *testing.T) {
	var v ViewState
	if err := json.Unmarshal([]byte(`{"selected":null,"window":null,"extra":1}`), &v); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(v, Default()) {
		t.Fatalf("got %+v", v)
	}
	if err := json.Unmarshal([]byte(`{}`), &v); err != nil || !reflect.DeepEqual(v, Default()) {
		t.Fatalf("empty object: %+v, %v", v, err)
	}
	for _, bad := range []string{`"draft"`, `null`, `{}`, `[null]`, `["draft",1]`} {
		if err := json.Unmarshal([]byte(`{"collapsedGroups":`+bad+`}`), &v); err != nil || !reflect.DeepEqual(v, Default()) {
			t.Fatalf("collapsedGroups %s: %+v, %v", bad, v, err)
		}
	}
}

// Added: key order, nulls and [] match what serde wrote.
func TestMarshalKeepsRustOrderAndNulls(t *testing.T) {
	b, err := json.Marshal(ViewState{Schema: 1, Tab: TabBuild, Focus: FocusSplit, Pane: PaneViewer})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"schema":1,"open":[],"recents":[],"selected":null,"tab":"build","focus":"split","pane":"viewer","window":null,` +
		`"panes":{"terminal":{"width":null,"collapsed":false},"list":{"width":null,"collapsed":false},"viewer":{"collapsed":false},"board":{"width":null,"collapsed":false}},"collapsedGroups":[]}`
	if string(b) != want {
		t.Fatalf("got  %s\nwant %s", b, want)
	}
	b, _ = encode(map[string]string{"a": "<&>"}, "")
	if strings.Contains(string(b), `\u00`) {
		t.Fatalf("html escaped: %s", b)
	}
}
