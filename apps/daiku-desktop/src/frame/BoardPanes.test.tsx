import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, type Mock, vi } from "vitest";

// The library is faked, as in SplitPanesWiring.test.tsx: happy-dom has no layout to drive.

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
      return React.createElement(
        "div",
        {
          "data-group": "",
          id,
          ref: (el: HTMLDivElement | null) => {
            lib.group.el = el;
            if (typeof elementRef === "object" && elementRef) (elementRef as { current: unknown }).current = el;
            if (groupRef) (groupRef as { current: unknown }).current = lib.group.api;
          },
        },
        children as never,
      );
    },
    Panel: ({ id, panelRef, onResize, children, ...rest }: Record<string, unknown>) => {
      lib.props[id as string] = { ...rest, onResize };
      if (panelRef) (panelRef as { current: unknown }).current = lib.panels[id as string];
      return React.createElement("div", { "data-panel": "", id }, children as never);
    },
    Separator: ({ id, elementRef, ...rest }: Record<string, unknown>) =>
      React.createElement("div", { role: "separator", id, ref: elementRef as never, "aria-label": rest["aria-label"] as string }),
  };
});

import { BoardPanes } from "./BoardPanes";
import { defaultPanes, type Panes } from "./panes";

const W = 1448;
let layout: Record<string, number>;
let fake: FakePanel;
let setLayout: Mock<(layout: Record<string, number>) => unknown>;

type Board = Panes["board"];

function ui(board: Board, dispatch: Mock, fold: "wide" | "folded") {
  return (
    <BoardPanes
      fold={fold}
      board={board}
      dispatch={dispatch}
      terminal={<div data-testid="terminal-content" />}
      content={<div data-testid="board-content" />}
    />
  );
}

function setup(board: Board = defaultPanes.board, fold: "wide" | "folded" = "wide") {
  fake = { collapsed: board.collapsed, resize: vi.fn() };
  layout = { terminal: (560 / W) * 100, board: (888 / W) * 100 };
  setLayout = vi.fn();
  lib.panels.terminal = {
    isCollapsed: () => fake.collapsed,
    resize: (px: number) => {
      fake.resize(px);
      layout.terminal = (px / W) * 100;
      layout.board = 100 - layout.terminal;
    },
  };
  lib.group.api = { getLayout: () => ({ ...layout }), setLayout };
  const dispatch = vi.fn();
  const r = render(ui(board, dispatch, fold));
  Object.defineProperty(lib.group.el as HTMLElement, "offsetWidth", { value: W, configurable: true });
  return { dispatch, ...r, again: (b: Board) => r.rerender(ui(b, dispatch, fold)) };
}

const layoutChanged = (l: Record<string, number>, user: boolean) =>
  (lib.group.onLayoutChanged as (l: Record<string, number>, m: { isUserInteraction: boolean }) => void)(
    l,
    { isUserInteraction: user },
  );

beforeEach(() => {
  Object.defineProperty(window, "innerWidth", { value: 1500, configurable: true, writable: true });
});
afterEach(cleanup);

describe("BoardPanes", () => {
  it("collapsed: the Show terminal handle and the board, no terminal", () => {
    setup();
    expect(screen.getByRole("button", { name: "Show terminal" })).toBeTruthy();
    expect(screen.queryByTestId("terminal-content")).toBeNull();
    expect(screen.getByTestId("board-content")).toBeTruthy();
    expect(screen.getByRole("separator", { name: "Resize terminal and board" })).toBeTruthy();
  });

  it("open: the terminal node and the board", () => {
    setup({ width: 600, collapsed: false });
    expect(screen.getByTestId("terminal-content")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Show terminal" })).toBeNull();
    const d = lib.group.defaultLayout as Record<string, number>;
    expect((d.terminal / 100) * (1500 - 52)).toBeCloseTo(600, 3);
  });

  it("folded: the strip and the board, and no list rail", () => {
    setup(defaultPanes.board, "folded");
    expect(screen.getByRole("button", { name: "Show terminal" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Open list" })).toBeNull();
    expect(document.getElementById("list")).toBeNull();
  });

  it("panels get pixel minimums and the terminal collapses", () => {
    setup();
    expect(lib.props.terminal).toMatchObject({ minSize: 360, collapsible: true, collapsedSize: 16, collapsedThreshold: 0 });
    expect(lib.props.board).toMatchObject({ minSize: 360 });
  });

  it("a handle click restores the layout and a library expand dispatches only pane board", () => {
    const { dispatch } = setup();
    fireEvent.click(screen.getByRole("button", { name: "Show terminal" }));
    expect(setLayout).toHaveBeenCalledTimes(1);
    const l = setLayout.mock.calls[0][0];
    expect((l.terminal / 100) * W).toBeCloseTo(560, 3);
    fake.collapsed = false;
    act(() => (lib.props.terminal.onResize as () => void)());
    expect(dispatch).toHaveBeenCalledTimes(1);
    expect(dispatch).toHaveBeenCalledWith({ type: "paneCollapsed", pane: "board", collapsed: false });
  });

  it("saves the width on a user layout change only, as pane board", () => {
    const { dispatch } = setup({ width: null, collapsed: false });
    layoutChanged(layout, false);
    expect(dispatch).not.toHaveBeenCalled();
    layoutChanged({ terminal: (620 / W) * 100, board: (828 / W) * 100 }, true);
    expect(dispatch).toHaveBeenCalledTimes(1);
    expect(dispatch).toHaveBeenCalledWith({ type: "paneWidth", pane: "board", width: 620 });
  });

  it("does not save a collapsed width or one that starves the board", () => {
    const { dispatch } = setup({ width: null, collapsed: false });
    layoutChanged({ ...layout }, false);
    layoutChanged({ terminal: (16 / W) * 100, board: (1432 / W) * 100 }, true);
    layoutChanged({ terminal: (1200 / W) * 100, board: (248 / W) * 100 }, true);
    expect(dispatch).not.toHaveBeenCalled();
  });

  it("an arrow key on the seam moves the terminal 16px, Shift 64px", () => {
    const { dispatch } = setup({ width: null, collapsed: false });
    const seam = document.getElementById("seam-board") as HTMLElement;
    const press = (init: KeyboardEventInit) => {
      const e = new KeyboardEvent("keydown", { bubbles: true, cancelable: true, ...init });
      act(() => void seam.dispatchEvent(e));
      return e;
    };
    expect(press({ key: "ArrowRight" }).defaultPrevented).toBe(true);
    expect(fake.resize).toHaveBeenLastCalledWith(576);
    expect(dispatch).toHaveBeenLastCalledWith({ type: "paneWidth", pane: "board", width: 576 });
    press({ key: "ArrowLeft", shiftKey: true });
    expect(fake.resize).toHaveBeenLastCalledWith(512);
    expect(press({ key: "Enter" }).defaultPrevented).toBe(false);
  });

  it("never dispatches a terminal or list pane action", () => {
    const { dispatch } = setup();
    fireEvent.click(screen.getByRole("button", { name: "Show terminal" }));
    fake.collapsed = false;
    act(() => (lib.props.terminal.onResize as () => void)());
    layoutChanged({ terminal: (620 / W) * 100, board: (828 / W) * 100 }, true);
    for (const [a] of dispatch.mock.calls) expect(a.pane).toBe("board");
  });

  it("opened from outside, the collapsed panel expands, with no dispatch", () => {
    const { dispatch, again } = setup();
    again({ width: null, collapsed: false });
    expect(setLayout).toHaveBeenCalledTimes(1);
    expect(dispatch).not.toHaveBeenCalled();
  });

  it("an outside change when the panel is already open does nothing", () => {
    const { again } = setup({ width: null, collapsed: false });
    again({ width: null, collapsed: false });
    expect(setLayout).not.toHaveBeenCalled();
  });
});
