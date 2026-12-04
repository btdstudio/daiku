import { QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useReducer, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));

import { invoke } from "@tauri-apps/api/core";
import { PLAN_PHASES, ok, status } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { Frame } from "./Frame";
import type { Focus } from "./fold";
import { defaultView, type FrameState, type Pane, reducer } from "./viewState";

const ROOT = "/w";

function serve() {
  vi.mocked(invoke).mockImplementation(async (cmd: string) => {
    switch (cmd) {
      case "status":
        return ok({ ...status([]), planPhases: PLAN_PHASES });
      case "tickets_list":
        return ok({ tickets: [], unreadable: [] });
      case "next":
        return ok({ items: [] });
      default:
        return ok(null);
    }
  });
}

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { value: w, configurable: true, writable: true });
}

function Host({ pane = "viewer", focus = "split" }: { pane?: Pane; focus?: Focus }) {
  const init: FrameState = {
    view: { ...defaultView, open: [ROOT], selected: ROOT, tab: "build", pane, focus },
    refs: { [ROOT]: { root: ROOT, name: "ws", shown: "/w", isWorkspace: true } },
    notWorkspace: null,
    changes: 0,
  };
  const [state, dispatch] = useReducer(reducer, init);
  const [client] = useState(makeQueryClient);
  return (
    <QueryClientProvider client={client}>
      <Frame state={state} dispatch={dispatch} />
      <output data-testid="view">{`${state.view.pane}/${state.view.focus}`}</output>
    </QueryClientProvider>
  );
}

const view = () => screen.getByTestId("view").textContent;
const terminal = () => screen.getByRole("region", { name: "Terminal" });
const columns = () => (terminal().parentElement as HTMLElement).style.gridTemplateColumns;
const stableNode = () => document.querySelector("[data-root-terminal]")?.parentElement;
const rootTerminals = () => document.querySelectorAll("[data-root-terminal]").length;

beforeEach(() => {
  vi.mocked(invoke).mockReset();
  serve();
});
afterEach(cleanup);

describe("the terminal pane in the frame", () => {
  it("wide: sits between the rail and the viewer, 560px, on Build and Plan", () => {
    setWidth(1500);
    render(<Host />);
    expect(columns()).toBe("52px 560px minmax(0,1fr) 340px");
    expect(terminal().previousElementSibling?.getAttribute("aria-label")).toBe("Workspaces");
    expect(terminal().nextElementSibling?.getAttribute("data-pane")).toBe("viewer");
    const node = stableNode();
    expect(rootTerminals()).toBe(1);
    fireEvent.click(screen.getByRole("radio", { name: "Plan" }));
    expect(columns()).toBe("52px 560px minmax(0,1fr) 340px");
    expect(terminal().nextElementSibling?.getAttribute("data-pane")).toBe("viewer");
    expect(stableNode()).toBe(node);
    expect(rootTerminals()).toBe(1);
    expect(node?.parentElement).toBe(screen.getByTestId("terminal-slot"));
  });

  it("folded: terminal 45fr, viewer 55fr, list rail, same node across tabs", () => {
    setWidth(1200);
    render(<Host />);
    expect(columns()).toBe("52px minmax(0,45fr) minmax(0,55fr) 52px");
    expect(terminal().nextElementSibling?.getAttribute("data-pane")).toBe("viewer");
    expect(screen.getByRole("button", { name: "Open list" })).toBeTruthy();
    const node = stableNode();
    fireEvent.click(screen.getByRole("radio", { name: "Plan" }));
    expect(stableNode()).toBe(node);
    expect(rootTerminals()).toBe(1);
  });

  it("narrow: a Terminal tab shows the pane and sets pane terminal", () => {
    setWidth(800);
    render(<Host pane="list" />);
    expect(screen.queryByRole("region", { name: "Terminal" })).toBeNull();
    fireEvent.mouseDown(screen.getByRole("tab", { name: "Terminal" }));
    expect(view()).toBe("terminal/split");
    expect(terminal()).toBeTruthy();
    expect(screen.getAllByRole("tab").map((t) => t.textContent)).toEqual([
      "Terminal",
      "Viewer",
      "List",
    ]);
  });

  it("the fill button sets focus terminal, and Restore returns to split", () => {
    setWidth(1500);
    render(<Host />);
    fireEvent.click(screen.getByRole("button", { name: "Fill window with Terminal" }));
    expect(view()).toBe("viewer/terminal");
    expect((terminal().parentElement as HTMLElement).style.gridTemplateColumns).toBe("52px 1fr");
    expect(screen.getByTestId("terminal-slot")).toBeTruthy();
    expect(screen.queryByText("Open a file from the list")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));
    expect(view()).toBe("viewer/split");
    expect(screen.getByText("Open a file from the list")).toBeTruthy();
  });

  it("a saved terminal focus shows the pane alone", () => {
    setWidth(1500);
    render(<Host focus="terminal" />);
    expect(terminal()).toBeTruthy();
    expect(screen.queryByText("Open a file from the list")).toBeNull();
  });

  it("is hidden in Board focus: no slot, the node rests in the holder", () => {
    setWidth(1500);
    render(<Host focus="board" />);
    expect(screen.queryByTestId("terminal-slot")).toBeNull();
    expect(stableNode()?.parentElement?.hasAttribute("hidden")).toBe(true);
  });

  it("viewer and list wrappers mark focus on their pane header", async () => {
    setWidth(1440);
    render(<Host />);
    for (const name of ["viewer", "list"]) {
      const wrapper = document.querySelector<HTMLElement>(`[data-pane="${name}"]`);
      expect(wrapper?.classList.contains("group/pane")).toBe(true);
      const header = wrapper?.querySelector("h2")?.parentElement;
      expect(header?.className).toContain("group-focus/pane:border-b-prompt");
    }
  });

  it("is inert in the frame tests: no backend calls for sessions", () => {
    setWidth(1500);
    render(<Host />);
    act(() => {});
    const cmds = vi.mocked(invoke).mock.calls.map((c) => c[0]);
    expect(cmds.some((c) => String(c).startsWith("term_") || c === "sync_sessions")).toBe(false);
  });
});
