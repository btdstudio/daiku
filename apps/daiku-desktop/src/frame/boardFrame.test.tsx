import { QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useEffect, useReducer, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));
vi.mock("@/terminal/controller", async (orig) => {
  const real = await orig<typeof import("@/terminal/controller")>();
  return { ...real, createController: vi.fn(real.createController) };
});

import { invoke } from "@tauri-apps/api/core";
import { PLAN_PHASES, makeView, ok, row, status, ticket } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { createController } from "@/terminal/controller";
import { Frame } from "./Frame";
import type { Focus } from "./fold";
import type { Panes } from "./panes";
import { type Action, defaultView, type FrameState, type Pane, reducer } from "./viewState";

const ROOT = "/w";

function serve() {
  vi.mocked(invoke).mockImplementation(async (cmd: string) => {
    switch (cmd) {
      case "status":
        return ok({ ...status([]), planPhases: PLAN_PHASES });
      case "tickets_list":
        return ok({ tickets: [ticket("S-1")], unreadable: [] });
      case "view":
        return ok(makeView({ columns: { draft: [row(ticket("S-1"), "draft")] } }));
      default:
        return ok(null);
    }
  });
}

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { value: w, configurable: true, writable: true });
}

const probe = {} as { state: FrameState; send: (a: Action) => void };

function Host({
  pane = "list",
  focus = "board",
  panes = defaultView.panes,
}: {
  pane?: Pane;
  focus?: Focus;
  panes?: Panes;
}) {
  const init: FrameState = {
    view: { ...defaultView, open: [ROOT], selected: ROOT, tab: "build", pane, focus, panes },
    refs: { [ROOT]: { root: ROOT, name: "ws", shown: "/w", isWorkspace: true } },
    notWorkspace: null,
    changes: 0,
  };
  const [state, dispatch] = useReducer(reducer, init);
  const [client] = useState(makeQueryClient);
  useEffect(() => {
    probe.state = state;
    probe.send = dispatch;
  });
  return (
    <QueryClientProvider client={client}>
      <Frame state={state} dispatch={dispatch} />
    </QueryClientProvider>
  );
}

const panelIds = () => Array.from(document.querySelectorAll("[data-panel]")).map((p) => p.id);
const stripBtn = () => screen.queryByRole("button", { name: "Show terminal" });
const card = () => screen.findByText("Title S-1");

beforeEach(() => {
  vi.mocked(invoke).mockReset();
  vi.mocked(createController).mockClear();
  serve();
});
afterEach(cleanup);

describe("Board focus with the terminal strip", () => {
  it.each([1500, 1200])("at %ipx: the strip and the board, no list rail", async (w) => {
    setWidth(w);
    render(<Host />);
    expect(stripBtn()).toBeTruthy();
    expect(panelIds()).toEqual(["terminal", "board"]);
    expect(screen.queryByRole("button", { name: "Open list" })).toBeNull();
    expect(screen.getByRole("region", { name: "Board" })).toBeTruthy();
    await card();
  });

  it("narrow: the full-window board, no strip and no panels", () => {
    setWidth(800);
    render(<Host />);
    expect(stripBtn()).toBeNull();
    expect(document.querySelector("[data-panel]")).toBeNull();
    expect(screen.getByRole("region", { name: "Board" })).toBeTruthy();
  });

  it("an open Board terminal shows the terminal in its panel", () => {
    setWidth(1500);
    render(<Host panes={{ ...defaultView.panes, board: { width: null, collapsed: false } }} />);
    expect(stripBtn()).toBeNull();
    expect(screen.getByTestId("terminal-slot")).toBeTruthy();
  });

  it("a card click in the wide fold returns to List with the item open", async () => {
    setWidth(1500);
    render(<Host />);
    fireEvent.click(await card());
    expect(probe.state.view.focus).toBe("split");
    expect(panelIds()).toEqual(["terminal", "viewer", "list"]);
    expect(screen.queryByText("Open a file from the list")).toBeNull();
    expect(await screen.findByText("S-1 · Title S-1")).toBeTruthy();
  });

  it("a card click in the narrow fold selects the Viewer tab, in List", async () => {
    setWidth(800);
    render(<Host />);
    fireEvent.click(await card());
    expect(probe.state.view.focus).toBe("split");
    expect(probe.state.view.pane).toBe("viewer");
    expect(screen.getByRole("tab", { name: "Viewer" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.queryByText("Open a file from the list")).toBeNull();
    expect(await screen.findByText("S-1 · Title S-1")).toBeTruthy();
  });

  it("opening the strip only changes panes.board", () => {
    setWidth(1500);
    render(<Host />);
    const before = probe.state.view.panes;
    act(() => probe.send({ type: "paneCollapsed", pane: "board", collapsed: false }));
    expect(probe.state.view.panes.board.collapsed).toBe(false);
    expect(probe.state.view.panes.terminal).toEqual(before.terminal);
    expect(probe.state.view.panes.list).toEqual(before.list);
    expect(probe.state.view.panes.viewer).toEqual(before.viewer);
    expect(stripBtn()).toBeNull();
  });

  it("a handle click opens the strip without touching panes.terminal", () => {
    setWidth(1500);
    render(<Host />);
    const before = probe.state.view.panes.terminal;
    fireEvent.click(stripBtn() as HTMLElement);
    expect(probe.state.view.panes.terminal).toEqual(before);
  });
});

describe("Cmd+` in Board", () => {
  const press = () =>
    act(() => {
      document.body.dispatchEvent(
        new KeyboardEvent("keydown", { key: "`", metaKey: true, bubbles: true, cancelable: true }),
      );
    });

  it("opens the collapsed strip in the wide fold, touching only panes.board", () => {
    setWidth(1500);
    render(<Host />);
    const before = probe.state.view.panes.terminal;
    press();
    expect(probe.state.view.panes.board.collapsed).toBe(false);
    expect(probe.state.view.panes.terminal).toEqual(before);
    expect(screen.getByTestId("terminal-slot")).toBeTruthy();
  });

  it("does nothing in the narrow fold", () => {
    setWidth(800);
    render(<Host />);
    press();
    expect(probe.state.view.panes.board.collapsed).toBe(true);
  });
});

describe("list rail Open board", () => {
  it("folded: the rail opens Board", () => {
    setWidth(1200);
    render(<Host focus="split" />);
    fireEvent.click(screen.getByRole("button", { name: "Open board" }));
    expect(probe.state.view.focus).toBe("board");
  });

  it("wide with the list collapsed: the rail opens Board", () => {
    setWidth(1500);
    const panes = { ...defaultView.panes, list: { ...defaultView.panes.list, collapsed: true } };
    render(<Host focus="split" panes={panes} />);
    expect(screen.getAllByRole("button", { name: "Open board" })).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Open board" }));
    expect(probe.state.view.focus).toBe("board");
  });
});

describe("Board header", () => {
  it("Show list returns to the list view; no Restore text button", () => {
    setWidth(1500);
    render(<Host />);
    expect(screen.queryByRole("button", { name: "Restore" })).toBeNull();
    const b = screen.getByRole("button", { name: "Show list" });
    expect(b.getAttribute("title")).toBe("Show list");
    fireEvent.click(b);
    expect(probe.state.view.focus).toBe("split");
  });

  it("narrow: the list header's Open board and Board's Show list go between the views", () => {
    setWidth(800);
    render(<Host focus="split" pane="list" />);
    fireEvent.click(screen.getByRole("button", { name: "Open board" }));
    expect(probe.state.view.focus).toBe("board");
    expect(screen.getByRole("region", { name: "Board" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show list" }));
    expect(probe.state.view.focus).toBe("split");
    expect(screen.getByRole("region", { name: "Build list" })).toBeTruthy();
  });
});

describe("fill states and List", () => {
  it("a saved viewer focus shows the filled viewer, and its Restore lands on the list view", () => {
    setWidth(1500);
    render(<Host focus="viewer" />);
    expect(document.querySelector("[data-panel]")).toBeNull();
    expect(screen.getByText("Open a file from the list")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));
    expect(probe.state.view.focus).toBe("split");
    expect(panelIds()).toEqual(["terminal", "viewer", "list"]);
  });

  it("List renders today's split", () => {
    setWidth(1500);
    render(<Host focus="split" />);
    expect(panelIds()).toEqual(["terminal", "viewer", "list"]);
    expect(screen.getByRole("button", { name: "Open board" })).toBeTruthy();
  });
});

describe("sessions across List and Board", () => {
  const nodes = () => document.querySelectorAll("[data-root-terminal]");

  it.each([false, true])("List to Board to List keeps one controller and node (strip collapsed: %s)", (collapsed) => {
    setWidth(1500);
    render(<Host focus="split" panes={{ ...defaultView.panes, board: { width: null, collapsed } }} />);
    const node = nodes()[0].parentElement;
    expect(createController).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: "Open board" }));
    expect(probe.state.view.focus).toBe("board");
    expect(nodes()[0].parentElement).toBe(node);
    fireEvent.click(screen.getByRole("button", { name: "Show list" }));
    expect(probe.state.view.focus).toBe("split");
    expect(nodes()[0].parentElement).toBe(node);
    expect(nodes()).toHaveLength(1);
    expect(createController).toHaveBeenCalledTimes(1);
    const slot = screen.getByTestId("terminal-slot");
    expect(node?.parentElement).toBe(slot);
  });
});
