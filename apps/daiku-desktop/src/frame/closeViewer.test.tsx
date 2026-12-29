import { QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useReducer, useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { PLAN_PHASES, makeView, ok, row as viewRow, status, ticket } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { Frame } from "./Frame";
import type { Focus } from "./fold";
import { type FrameState, type Pane, defaultView, reducer } from "./viewState";

const ROOT = "/w";
const tickets = [
  ticket("N-0020", { status: "draft", change: "", inbox: true, path: "build/tickets/N-0020.md" }),
];

function serve() {
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: unknown) => {
    switch (cmd) {
      case "status":
        return ok({ ...status([]), planPhases: PLAN_PHASES });
      case "tickets_list":
        return ok({ tickets, unreadable: [] });
      case "read_ticket":
        return ok(`# Text of ${(args as { path: string }).path}`);
      case "view":
        return ok(makeView({ columns: { draft: [viewRow(tickets[0] as (typeof tickets)[0], "draft")] } }));
      default:
        return ok(null);
    }
  });
}

function setWidth(w: number) {
  Object.defineProperty(window, "innerWidth", { value: w, configurable: true, writable: true });
}

function Host({ pane, focus = "split" }: { pane: Pane; focus?: Focus }) {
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
const row = () => screen.findByRole("button", { name: /N-0020/ });
const CLOSE = { name: "Close file" };
const EMPTY = "Open a file from the list";
const selected = (name: string) =>
  screen.getByRole("tab", { name }).getAttribute("aria-selected") === "true";

/** Click the ticket's list row; the folded rail's overlay opens first. */
async function openTicket() {
  const rail = screen.queryByRole("button", { name: "Open list" });
  if (rail) fireEvent.click(rail);
  fireEvent.click(await row());
}
/** Open the ticket, then fill the window with the viewer. */
async function openFilled() {
  await openTicket();
  await screen.findByRole("button", CLOSE);
  fireEvent.click(screen.getByRole("button", { name: /^Fill window with N-0020/ }));
}
const close = () => fireEvent.click(screen.getByRole("button", { name: "Close file" }));

beforeEach(() => {
  vi.mocked(invoke).mockReset();
  serve();
  setWidth(1500);
});
afterEach(cleanup);

describe("closing the viewer's file", () => {
  it.each([1500, 1200])("%ipx, viewer focus: back to split with the list shown (AC1)", async (w) => {
    setWidth(w);
    render(<Host pane="viewer" />);
    await openFilled();
    expect(view()).toBe("viewer/viewer");
    expect(screen.queryByRole("button", { name: /^N-0020/ })).toBeNull();
    close();
    expect(view()).toBe("list/split");
    if (w === 1200) expect(screen.getByRole("button", { name: "Open list" })).toBeTruthy();
    else expect(await row()).toBeTruthy();
    expect(screen.getByText(EMPTY)).toBeTruthy();
  });

  it("narrow, split focus, viewer pane: back to the List tab (AC2)", async () => {
    setWidth(800);
    render(<Host pane="list" />);
    await openTicket();
    await screen.findByRole("button", CLOSE);
    expect(view()).toBe("viewer/split");
    close();
    expect(view()).toBe("list/split");
    expect(selected("List")).toBe(true);
  });

  it("narrow, viewer focus: back to split on the List tab (AC2)", async () => {
    setWidth(800);
    render(<Host pane="list" />);
    await openTicket();
    await screen.findByRole("button", CLOSE);
    fireEvent.click(screen.getByRole("button", { name: /^Fill window with N-0020/ }));
    expect(view()).toBe("viewer/viewer");
    close();
    expect(view()).toBe("list/split");
    expect(selected("List")).toBe(true);
  });

  it("closed in viewer focus when wide, then shrunk: opens on the List tab (AC2b)", async () => {
    render(<Host pane="viewer" />);
    await openFilled();
    close();
    expect(view()).toBe("list/split");
    setWidth(800);
    act(() => {
      window.dispatchEvent(new Event("resize"));
    });
    await waitFor(() => expect(screen.getByRole("tab", { name: "List" })).toBeTruthy());
    expect(selected("List")).toBe(true);
    expect(await row()).toBeTruthy();
  });

  it.each([1500, 1200])("%ipx, split focus: focus stays, viewer empties (AC3)", async (w) => {
    setWidth(w);
    render(<Host pane="viewer" />);
    await openTicket();
    await screen.findByRole("button", CLOSE);
    // Folded, the overlay stays open over the viewer, its row marked.
    if (w === 1200) {
      expect(screen.getByRole("button", { name: "Close list" })).toBeTruthy();
      expect(screen.getByRole("button", { name: /^N-0020/ }).getAttribute("aria-current")).toBe("true");
    }
    close();
    expect(view()).toBe("list/split");
    expect(screen.getByText(EMPTY)).toBeTruthy();
  });

  it("fill still toggles viewer and split, and the ticket stays open (AC4)", async () => {
    render(<Host pane="viewer" />);
    await openTicket();
    await screen.findByRole("button", CLOSE);
    fireEvent.click(screen.getByRole("button", { name: /^Fill window with N-0020/ }));
    expect(view()).toBe("viewer/viewer");
    expect(screen.getByRole("button", CLOSE)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Restore" }));
    expect(view()).toBe("viewer/split");
    expect(screen.getByRole("button", CLOSE)).toBeTruthy();
  });
});
