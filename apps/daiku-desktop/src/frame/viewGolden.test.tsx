// The frame over the real `daiku view --json` goldens for next-mixed (AC2): the marks,
// the status bar text in both forms, the age, and the click.
import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useReducer, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@tauri-apps/api/core", () => ({ invoke: vi.fn() }));
vi.mock("@tauri-apps/plugin-opener", () => ({ openUrl: vi.fn() }));

import { invoke } from "@tauri-apps/api/core";
import { PLAN_PHASES, ok, plan, planStatus, withStrip } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { loadGolden, ticketsOf } from "@/test/viewGolden";
import { Frame } from "./Frame";
import type { Focus } from "./fold";
import { type FrameState, type Pane, type Tab, defaultView, reducer } from "./viewState";

const ROOT = "/w";

function serve(name: string) {
  const g = loadGolden(name);
  const changes = g.data.plan.plans.map((p) =>
    plan(p.name, { phase: p.phase, gates: p.gate === "not started" ? {} : { [p.phase]: p.gate } }),
  );
  const artifacts = withStrip({
    change: plan("3-billing", { phase: "intake" }),
    phases: PLAN_PHASES,
    artifacts: [{ phase: "research", path: "plan/01_research/3/r.md" }],
    other: [],
  });
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
    switch (cmd) {
      case "view":
        return { ...g };
      case "status":
        return ok(planStatus(changes));
      case "tickets_list":
        return ok(ticketsOf(g.data));
      case "artifacts":
        return ok(artifacts);
      case "read_artifact":
        return ok(`# Text of ${(args as { path: string }).path}`);
      default:
        return ok(null);
    }
  });
}

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { value: w, configurable: true, writable: true });
}

function Host({ tab, pane, focus = "split" }: { tab: Tab; pane: Pane; focus?: Focus }) {
  const init: FrameState = {
    view: { ...defaultView, open: [ROOT], selected: ROOT, tab, pane, focus },
    refs: { [ROOT]: { root: ROOT, name: "ws", shown: "/w", isWorkspace: true } },
    notWorkspace: null,
    changes: 0,
  };
  const [state, dispatch] = useReducer(reducer, init);
  const [client] = useState(makeQueryClient);
  return (
    <QueryClientProvider client={client}>
      <Frame state={state} dispatch={dispatch} />
      <output data-testid="view">{`${state.view.tab}/${state.view.pane}/${state.view.focus}`}</output>
    </QueryClientProvider>
  );
}

const marked = () =>
  [...document.querySelectorAll("span")]
    .filter((e) => e.textContent === "Next")
    .map((e) => e.closest("button") as HTMLElement);

beforeEach(() => {
  vi.mocked(invoke).mockReset();
  setWidth(1500);
});
afterEach(cleanup);

describe("next-mixed through Frame", () => {
  it("badges N-0001 in the Build list and board, and 3-billing in the Plan list and board", async () => {
    serve("json-view-next-mixed");
    const build = render(<Host tab="build" pane="viewer" />);
    await waitFor(() => expect(marked()).toHaveLength(1));
    expect(marked()[0]?.textContent).toContain("N-0001");
    build.unmount();

    const board = render(<Host tab="build" pane="viewer" focus="board" />);
    await waitFor(() => expect(marked()).toHaveLength(1));
    expect(marked()[0]?.textContent).toContain("N-0001");
    board.unmount();

    const planList = render(<Host tab="plan" pane="viewer" />);
    await waitFor(() => expect(marked()).toHaveLength(1));
    expect(marked()[0]?.textContent).toContain("3-billing");
    planList.unmount();

    render(<Host tab="plan" pane="viewer" focus="board" />);
    await waitFor(() => expect(marked()).toHaveLength(1));
    expect(marked()[0]?.textContent).toContain("3-billing");
  });

  it("shows the long text, with no age at the fixed clock", async () => {
    serve("json-view-next-mixed");
    render(<Host tab="build" pane="viewer" />);
    expect(await screen.findByRole("button", { name: "Next: start research for 3-billing" })).toBeTruthy();
  });

  it("shows the short text at the narrow fold", async () => {
    setWidth(800);
    serve("json-view-next-mixed");
    render(<Host tab="build" pane="list" />);
    expect(await screen.findByRole("button", { name: "Next: 3-billing · start research" })).toBeTruthy();
  });

  it("adds the age to both forms when it is aged", async () => {
    serve("json-view-next-mixed-aged");
    const wide = render(<Host tab="build" pane="viewer" />);
    expect(
      await screen.findByRole("button", { name: "Next: start research for 3-billing · 3d" }),
    ).toBeTruthy();
    wide.unmount();
    setWidth(800);
    render(<Host tab="build" pane="list" />);
    expect(
      await screen.findByRole("button", { name: "Next: 3-billing · start research · 3d" }),
    ).toBeTruthy();
  });

  it("opens 3-billing on its research phase when the nudge is clicked", async () => {
    serve("json-view-next-mixed");
    render(<Host tab="build" pane="viewer" />);
    fireEvent.click(await screen.findByRole("button", { name: "Next: start research for 3-billing" }));
    expect(screen.getByTestId("view").textContent).toBe("plan/viewer/split");
    expect(await screen.findByText("Text of plan/01_research/3/r.md")).toBeTruthy();
    expect(screen.getByRole("button", { name: /^research/ }).getAttribute("aria-pressed")).toBe("true");
  });
});
