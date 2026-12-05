import { describe, expect, it } from "vitest";
import { defaultPanes } from "./panes";
import { type Action, type FrameState, initialState, reducer, type ViewState, type WorkspaceRef } from "./viewState";

const ref = (name: string): WorkspaceRef => ({
  root: `/w/${name}`,
  name,
  shown: `/w/${name}`,
  isWorkspace: true,
});

const run = (actions: Action[], from: FrameState = initialState) => actions.reduce(reducer, from);
const opened = (name: string): Action => ({ type: "opened", ref: ref(name) });

describe("reducer", () => {
  it("opened adds a chip, selects it and puts it first in recents", () => {
    const s = run([opened("a"), opened("b")]);
    expect(s.view.open).toEqual(["/w/a", "/w/b"]);
    expect(s.view.selected).toBe("/w/b");
    expect(s.view.recents).toEqual(["/w/b", "/w/a"]);
    expect(s.refs["/w/b"].name).toBe("b");
  });

  it("opened on an open root selects it without duplicating", () => {
    const s = run([opened("a"), opened("b"), opened("a")]);
    expect(s.view.open).toEqual(["/w/a", "/w/b"]);
    expect(s.view.selected).toBe("/w/a");
    expect(s.view.recents).toEqual(["/w/b", "/w/a"]);
  });

  it("caps recents at 10, most recent first", () => {
    const names = Array.from({ length: 12 }, (_, i) => `w${i}`);
    const s = run(names.map(opened));
    expect(s.view.recents).toHaveLength(10);
    expect(s.view.recents[0]).toBe("/w/w11");
    expect(s.view.recents[9]).toBe("/w/w2");
  });

  it("closed selects the right neighbour, else the left, else none; recents stay", () => {
    let s = run([opened("a"), opened("b"), opened("c"), { type: "selected", root: "/w/b" }]);
    s = reducer(s, { type: "closed", root: "/w/b" });
    expect(s.view.open).toEqual(["/w/a", "/w/c"]);
    expect(s.view.selected).toBe("/w/c");
    s = reducer(s, { type: "closed", root: "/w/c" });
    expect(s.view.selected).toBe("/w/a");
    s = reducer(s, { type: "closed", root: "/w/a" });
    expect(s.view.open).toEqual([]);
    expect(s.view.selected).toBeNull();
    expect(s.view.recents).toHaveLength(3);
  });

  it("closing an unselected chip keeps the selection", () => {
    const s = run([opened("a"), opened("b"), { type: "closed", root: "/w/a" }]);
    expect(s.view.selected).toBe("/w/b");
  });

  it("notAWorkspace adds no chip and no change to save", () => {
    const s = run([opened("a"), { type: "notAWorkspace", ref: { ...ref("x"), isWorkspace: false } }]);
    expect(s.view.open).toEqual(["/w/a"]);
    expect(s.notWorkspace?.name).toBe("x");
    expect(s.changes).toBe(1);
  });

  it("selecting or opening clears the message", () => {
    const bad: Action = { type: "notAWorkspace", ref: { ...ref("x"), isWorkspace: false } };
    expect(run([opened("a"), bad, { type: "selected", root: "/w/a" }]).notWorkspace).toBeNull();
    expect(run([bad, opened("a")]).notWorkspace).toBeNull();
  });

  it("tab, focus and pane set their field", () => {
    const s = run([
      { type: "tab", tab: "plan" },
      { type: "focus", focus: "board" },
      { type: "pane", pane: "list" },
    ]);
    expect(s.view.tab).toBe("plan");
    expect(s.view.focus).toBe("board");
    expect(s.view.pane).toBe("list");
  });

  it("loaded replaces the view without counting as a change", () => {
    const s = reducer(initialState, {
      type: "loaded",
      state: { ...initialState.view, open: ["/w/a"], selected: "/w/a" },
      refs: [ref("a")],
    });
    expect(s.view.selected).toBe("/w/a");
    expect(s.refs["/w/a"].name).toBe("a");
    expect(s.changes).toBe(0);
  });

  it("loaded keeps terminal focus and pane", () => {
    const s = reducer(initialState, {
      type: "loaded",
      state: { ...initialState.view, focus: "terminal", pane: "terminal" },
      refs: [],
    });
    expect(s.view.focus).toBe("terminal");
    expect(s.view.pane).toBe("terminal");
  });

  it("loaded drops unknown tab, focus and pane values to their defaults", () => {
    const bad = { ...initialState.view, tab: "x", focus: "y", pane: "z" } as unknown as ViewState;
    const s = reducer(initialState, { type: "loaded", state: bad, refs: [] });
    expect([s.view.tab, s.view.focus, s.view.pane]).toEqual(["build", "split", "viewer"]);
  });

  it("loaded with missing or bad panes uses the defaults per field", () => {
    const missing = { ...initialState.view } as Partial<ViewState>;
    delete missing.panes;
    const a = reducer(initialState, { type: "loaded", state: missing as ViewState, refs: [] });
    expect(a.view.panes).toEqual(defaultPanes);
    const bad = {
      ...initialState.view,
      panes: { terminal: { width: 5, collapsed: true }, list: { width: 300, collapsed: "x" } },
    } as unknown as ViewState;
    const b = reducer(initialState, { type: "loaded", state: bad, refs: [] });
    expect(b.view.panes.terminal).toEqual({ width: null, collapsed: true });
    expect(b.view.panes.list).toEqual({ width: 300, collapsed: false });
  });

  it("paneWidth sets one width and counts a change", () => {
    const s = reducer(initialState, { type: "paneWidth", pane: "terminal", width: 620 });
    expect(s.view.panes.terminal).toEqual({ width: 620, collapsed: false });
    expect(s.view.panes.list).toEqual(defaultPanes.list);
    expect(s.changes).toBe(1);
  });

  it("paneWidth with the same width is a no-op", () => {
    const a = reducer(initialState, { type: "paneWidth", pane: "list", width: 300 });
    const b = reducer(a, { type: "paneWidth", pane: "list", width: 300 });
    expect(b).toBe(a);
  });

  it("paneCollapsed sets a flag and keeps the width", () => {
    const a = reducer(initialState, { type: "paneWidth", pane: "terminal", width: 620 });
    const b = reducer(a, { type: "paneCollapsed", pane: "terminal", collapsed: true });
    expect(b.view.panes.terminal).toEqual({ width: 620, collapsed: true });
    const c = reducer(b, { type: "paneCollapsed", pane: "viewer", collapsed: true });
    expect(c.view.panes.viewer.collapsed).toBe(true);
    expect(c.changes).toBe(3);
  });

  it("paneCollapsed with the same flag is a no-op", () => {
    const s = reducer(initialState, { type: "paneCollapsed", pane: "list", collapsed: false });
    expect(s).toBe(initialState);
  });

  it("focus terminal expands a collapsed terminal, focus viewer a collapsed viewer", () => {
    const t = reducer(initialState, { type: "paneCollapsed", pane: "terminal", collapsed: true });
    const t2 = reducer(t, { type: "focus", focus: "terminal" });
    expect(t2.view.panes.terminal.collapsed).toBe(false);
    const v = reducer(initialState, { type: "paneCollapsed", pane: "viewer", collapsed: true });
    expect(reducer(v, { type: "focus", focus: "board" }).view.panes.viewer.collapsed).toBe(true);
    expect(reducer(v, { type: "focus", focus: "viewer" }).view.panes.viewer.collapsed).toBe(false);
  });

  it("filling the terminal from Board leaves a collapsed panes.terminal collapsed", () => {
    const t = reducer(initialState, { type: "paneCollapsed", pane: "terminal", collapsed: true });
    const board = reducer(t, { type: "focus", focus: "board" });
    const filled = reducer(board, { type: "focus", focus: "terminal" });
    expect(filled.view.focus).toBe("terminal");
    expect(filled.view.panes.terminal).toEqual(t.view.panes.terminal);
    const back = reducer(filled, { type: "focus", focus: "split" });
    expect(back.view.panes.terminal.collapsed).toBe(true);
  });

  it("board pane actions change only panes.board", () => {
    const a = reducer(initialState, { type: "paneCollapsed", pane: "board", collapsed: false });
    const b = reducer(a, { type: "paneWidth", pane: "board", width: 700 });
    expect(b.view.panes.board).toEqual({ width: 700, collapsed: false });
    expect(b.view.panes.terminal).toEqual(initialState.view.panes.terminal);
    expect(b.view.panes.list).toEqual(initialState.view.panes.list);
    expect(b.view.panes.viewer).toEqual(initialState.view.panes.viewer);
    expect(b.changes).toBe(2);
  });

  it("loaded keeps focus viewer and fills a missing panes.board as collapsed", () => {
    const state = { ...initialState.view, focus: "viewer", panes: { terminal: { collapsed: false } } };
    const s = reducer(initialState, { type: "loaded", state: state as unknown as ViewState, refs: [] });
    expect(s.view.focus).toBe("viewer");
    expect(s.view.panes.board).toEqual({ width: null, collapsed: true });
  });
});
