import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";

// The library is faked here, to drive SplitPanes' handlers: collapse mirroring, saved
// widths, arrow keys, restore and the group re-layout. happy-dom has no layout to drive.

interface FakePanel {
  collapsed: boolean;
  resize: Mock<(px: number) => void>;
}
const lib = vi.hoisted(() => ({
  panels: {} as Record<string, unknown>,
  props: {} as Record<string, Record<string, unknown>>,
  group: {} as Record<string, unknown>,
}));

vi.mock("react-resizable-panels", async () => {
  const React = await import("react");
  return {
    useGroupRef: () => React.useRef(null),
    usePanelRef: () => React.useRef(null),
    Group: ({ children, groupRef, elementRef, onLayoutChanged, defaultLayout, id }: Record<string, unknown>) => {
      lib.group.onLayoutChanged = onLayoutChanged;
      lib.group.defaultLayout = defaultLayout;
      return React.createElement("div", {
        "data-group": "",
        id,
        ref: (el: HTMLDivElement | null) => {
          lib.group.el = el;
          if (typeof elementRef === "object" && elementRef) (elementRef as { current: unknown }).current = el;
          if (groupRef) (groupRef as { current: unknown }).current = lib.group.api;
        },
      }, children as never);
    },
    Panel: ({ id, panelRef, onResize, children, ...rest }: Record<string, unknown>) => {
      lib.props[id as string] = { ...rest, onResize };
      (panelRef as { current: unknown }).current = lib.panels[id as string];
      return React.createElement("div", { "data-panel": "", id }, children as never);
    },
    Separator: ({ id, elementRef }: Record<string, unknown>) =>
      React.createElement("div", { role: "separator", id, ref: elementRef as never }),
  };
});

import { defaultPanes, type Panes } from "./panes";
import { SplitPanes } from "./SplitPanes";

const W = 1448;
let layout: Record<string, number>;
const fake = (): FakePanel => ({ collapsed: false, resize: vi.fn() });
let fakes: Record<string, FakePanel>;
let setLayout: Mock<(layout: Record<string, number>) => unknown>;

function setup(panes: Panes = defaultPanes, fold: "wide" | "folded" = "wide") {
  fakes = { terminal: fake(), viewer: fake(), list: fake() };
  layout = { terminal: (560 / W) * 100, viewer: (548 / W) * 100, list: (340 / W) * 100 };
  setLayout = vi.fn();
  for (const id of Object.keys(fakes)) {
    const f = fakes[id];
    lib.panels[id] = {
      isCollapsed: () => f.collapsed,
      resize: (px: number) => {
        f.resize(px);
        layout[id] = (px / W) * 100;
      },
    };
  }
  lib.group.api = { getLayout: () => ({ ...layout }), setLayout };
  const dispatch = vi.fn();
  const r = render(
    <SplitPanes
      fold={fold}
      panes={panes}
      dispatch={dispatch}
      terminal={<div data-testid="terminal-content" />}
      viewer={<div data-pane="viewer" />}
      list={<div data-pane="list" />}
      tab="build"
    />,
  );
  Object.defineProperty(lib.group.el as HTMLElement, "offsetWidth", { value: W, configurable: true });
  return { dispatch, ...r };
}

const onResize = (id: string) => (lib.props[id].onResize as () => void)();
const layoutChanged = (l: Record<string, number>, user: boolean) =>
  (lib.group.onLayoutChanged as (l: Record<string, number>, m: { isUserInteraction: boolean }) => void)(
    l,
    { isUserInteraction: user },
  );
const key = (id: string, init: KeyboardEventInit) => {
  const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
  act(() => void (document.getElementById(id) as HTMLElement).dispatchEvent(e));
  return e;
};
const px = (id: string) => (layout[id] / 100) * W;

beforeEach(() => {
  Object.defineProperty(window, "innerWidth", { value: 1500, configurable: true, writable: true });
});
afterEach(cleanup);

describe("SplitPanes wiring", () => {
  it("panels get pixel minimums, collapse and a zero threshold", () => {
    setup();
    expect(lib.props.terminal).toMatchObject({ minSize: 360, collapsible: true, collapsedSize: 16, collapsedThreshold: 0 });
    expect(lib.props.viewer).toMatchObject({ minSize: 360, collapsible: true, collapsedSize: 16 });
    expect(lib.props.list).toMatchObject({ minSize: 260, collapsible: true, collapsedSize: 52 });
  });

  it("the terminal and the viewer are not both collapsible", () => {
    setup({ ...defaultPanes, viewer: { collapsed: true } });
    expect(lib.props.terminal.collapsible).toBe(false);
    expect(lib.props.viewer.collapsible).toBe(true);
    cleanup();
    setup({ ...defaultPanes, terminal: { width: null, collapsed: true } });
    expect(lib.props.viewer.collapsible).toBe(false);
    expect(lib.props.terminal.collapsible).toBe(true);
  });

  it("defaultLayout is the clamped panes layout as percent", () => {
    setup();
    const d = lib.group.defaultLayout as Record<string, number>;
    expect((d.terminal / 100) * W).toBeCloseTo(560, 5);
    expect((d.list / 100) * W).toBeCloseTo(340, 5);
    expect(d.terminal + d.viewer + d.list).toBeCloseTo(100, 5);
  });

  it("folded has no list panel", () => {
    setup(defaultPanes, "folded");
    expect(document.getElementById("list")).toBeNull();
    expect(document.getElementById("seam-list")).toBeNull();
  });

  it("mirrors a collapse into view state, once", () => {
    const { dispatch } = setup();
    fakes.terminal.collapsed = true;
    act(() => onResize("terminal"));
    expect(dispatch).toHaveBeenCalledWith({ type: "paneCollapsed", pane: "terminal", collapsed: true });
    expect(dispatch).toHaveBeenCalledTimes(1);
  });

  it("mirrors an expand, and ignores a resize with no change", () => {
    const { dispatch } = setup({ ...defaultPanes, list: { width: 340, collapsed: true } });
    act(() => onResize("viewer"));
    expect(dispatch).not.toHaveBeenCalled();
    fakes.list.collapsed = false;
    act(() => onResize("list"));
    expect(dispatch).toHaveBeenCalledWith({ type: "paneCollapsed", pane: "list", collapsed: false });
  });

  it("saves widths only on a user layout change, and only for expanded panes that moved", () => {
    const { dispatch } = setup();
    layoutChanged(layout, false);
    expect(dispatch).not.toHaveBeenCalled();
    layoutChanged({ terminal: (620 / W) * 100, viewer: (488 / W) * 100, list: (340 / W) * 100 }, true);
    expect(dispatch).toHaveBeenCalledTimes(1);
    expect(dispatch).toHaveBeenCalledWith({ type: "paneWidth", pane: "terminal", width: 620 });
  });

  it("does not save a collapsed pane's width", () => {
    const { dispatch } = setup();
    layoutChanged({ ...layout }, false);
    layoutChanged({ terminal: (560 / W) * 100, viewer: (836 / W) * 100, list: (52 / W) * 100 }, true);
    expect(dispatch).not.toHaveBeenCalled();
  });

  it("saves no terminal width when the viewer is below its minimum", () => {
    const { dispatch } = setup();
    layoutChanged({ terminal: (1008 / W) * 100, viewer: (16 / W) * 100, list: (372 / W) * 100 }, true);
    expect(dispatch).not.toHaveBeenCalledWith(expect.objectContaining({ pane: "terminal" }));
  });

  it("an arrow key on the terminal seam moves the terminal 16px, Shift 64px", () => {
    const { dispatch } = setup();
    const e = key("seam-terminal", { key: "ArrowRight" });
    expect(e.defaultPrevented).toBe(true);
    expect(fakes.terminal.resize).toHaveBeenLastCalledWith(576);
    expect(dispatch).toHaveBeenLastCalledWith({ type: "paneWidth", pane: "terminal", width: 576 });
    key("seam-terminal", { key: "ArrowLeft", shiftKey: true });
    expect(fakes.terminal.resize).toHaveBeenLastCalledWith(512);
    expect(dispatch).toHaveBeenLastCalledWith({ type: "paneWidth", pane: "terminal", width: 512 });
  });

  it("an arrow key on the list seam moves the list the other way", () => {
    const { dispatch } = setup();
    key("seam-list", { key: "ArrowLeft" });
    expect(fakes.list.resize).toHaveBeenLastCalledWith(356);
    expect(dispatch).toHaveBeenLastCalledWith({ type: "paneWidth", pane: "list", width: 356 });
    key("seam-list", { key: "ArrowRight", shiftKey: true });
    expect(px("list")).toBeCloseTo(292, 5);
  });

  it("other keys, and a collapsed pane, are left to the library", () => {
    const { dispatch } = setup();
    expect(key("seam-terminal", { key: "Enter" }).defaultPrevented).toBe(false);
    expect(key("seam-terminal", { key: "ArrowRight", metaKey: true }).defaultPrevented).toBe(false);
    fakes.terminal.collapsed = true;
    expect(key("seam-terminal", { key: "ArrowRight" }).defaultPrevented).toBe(false);
    expect(fakes.terminal.resize).not.toHaveBeenCalled();
    expect(dispatch).not.toHaveBeenCalled();
  });

  it("a key below the minimum saves nothing", () => {
    const { dispatch } = setup({ ...defaultPanes, terminal: { width: 370, collapsed: false } });
    layout.terminal = (370 / W) * 100;
    // The library collapses the panel: the layout lands at the collapsed size.
    lib.panels.terminal = {
      isCollapsed: () => fakes.terminal.collapsed,
      resize: () => {
        layout.terminal = (16 / W) * 100;
      },
    };
    key("seam-terminal", { key: "ArrowLeft", shiftKey: true });
    expect(dispatch).not.toHaveBeenCalled();
  });

  it("a handle click restores the pane at its stored width through the whole layout", () => {
    setup({ ...defaultPanes, terminal: { width: 620, collapsed: true } });
    fireEvent.click(screen.getByRole("button", { name: "Show terminal" }));
    expect(setLayout).toHaveBeenCalledTimes(1);
    const l = setLayout.mock.calls[0][0] as Record<string, number>;
    expect((l.terminal / 100) * W).toBeCloseTo(620, 5);
    expect((l.list / 100) * W).toBeCloseTo(340, 5);
  });

  it("the list strip restores the list", () => {
    setup({ ...defaultPanes, list: { width: 300, collapsed: true } });
    fireEvent.click(screen.getByRole("button", { name: "Expand list" }));
    const l = setLayout.mock.calls[0][0] as Record<string, number>;
    expect((l.list / 100) * W).toBeCloseTo(300, 5);
  });

  it("a viewer handle click restores the viewer as the remainder", () => {
    setup({ ...defaultPanes, viewer: { collapsed: true } });
    fireEvent.click(screen.getByRole("button", { name: "Show viewer" }));
    const l = setLayout.mock.calls[0][0] as Record<string, number>;
    expect((l.viewer / 100) * W).toBeCloseTo(W - 560 - 340, 5);
  });
});

describe("the group's width changing", () => {
  let frames: (() => void)[];
  let observer: () => void;
  beforeEach(() => {
    frames = [];
    vi.stubGlobal("requestAnimationFrame", (f: () => void) => frames.push(f));
    vi.stubGlobal("cancelAnimationFrame", () => {});
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(cb: () => void) {
          observer = cb;
        }
        observe() {}
        disconnect() {}
      },
    );
  });
  afterEach(() => vi.unstubAllGlobals());

  const width = (w: number) =>
    Object.defineProperty(lib.group.el as HTMLElement, "offsetWidth", { value: w, configurable: true });
  const run = () => frames.splice(0).forEach((f) => f());

  it("lays out again from the saved widths, once per frame", () => {
    setup({ ...defaultPanes, terminal: { width: 800, collapsed: false } });
    width(1100);
    observer();
    observer();
    expect(frames).toHaveLength(1);
    run();
    expect(setLayout).toHaveBeenCalledTimes(1);
    const l = setLayout.mock.calls[0][0] as Record<string, number>;
    // 1100 - 360 = 740 for the terminal and list: the list stops at 260, the terminal at 480... clamped.
    expect((l.list / 100) * 1100).toBeGreaterThanOrEqual(260);
    expect((l.viewer / 100) * 1100).toBeGreaterThanOrEqual(360 - 1e-6);
    // Wider again: the saved width comes back.
    width(1900);
    observer();
    run();
    const back = setLayout.mock.calls[1][0] as Record<string, number>;
    expect((back.terminal / 100) * 1900).toBeCloseTo(800, 5);
  });

  it("waits out a drag, and never saves a layout it set itself", () => {
    const { dispatch } = setup();
    (lib.group.el as HTMLElement).setAttribute("data-resizing", "true");
    width(1100);
    observer();
    run();
    expect(setLayout).not.toHaveBeenCalled();
    expect(frames).toHaveLength(1);
    (lib.group.el as HTMLElement).removeAttribute("data-resizing");
    run();
    expect(setLayout).toHaveBeenCalledTimes(1);
    layoutChanged(setLayout.mock.calls[0][0], false);
    expect(dispatch).not.toHaveBeenCalled();
  });
});
