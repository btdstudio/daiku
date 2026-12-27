import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import App from "@/App";
import { PLAN_PHASES, makeView, ok, status } from "@/board/fixtures";
import { queryClient } from "@/data/queryClient";
import { defaultView, type ViewState } from "@/frame/viewState";
import { invoke, openFolder } from "@/lib/bridge";

// The app's own wiring: what the rail shows, and what is sent to be saved. The
// reducer's cases are in frame/viewState.test.ts.

const A = "/w/a";
const B = "/w/b";
const C = "/w/c";
const PLAIN = "/w/plain";

/** Each saved state, recorded when it's sent. */
let saved: ViewState[] = [];

const ref = (root: string) => {
  const name = root.slice("/w/".length);
  return { root, name, shown: root, isWorkspace: root !== PLAIN };
};
const chip = (name: string) => screen.queryByRole("button", { name });
const isCurrent = (name: string) => chip(name)?.getAttribute("aria-current") === "true";

function pick(root: string) {
  vi.mocked(openFolder).mockResolvedValue(root);
  fireEvent.click(screen.getByRole("button", { name: "Open workspace" }));
}

/** The app with A and B open and B selected, once both are in the rail. */
async function renderRestored() {
  render(<App />);
  await waitFor(() => expect(chip("a")).not.toBeNull());
  expect(chip("b")).not.toBeNull();
}

beforeEach(() => {
  saved = [];
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: Record<string, unknown>) => {
    switch (cmd) {
      case "measure_root":
        return null;
      case "view_state_load":
        return { state: { ...defaultView, open: [A, B], selected: B }, refs: [ref(A), ref(B)] };
      case "view_state_save":
        saved.push(args?.state as ViewState);
        return undefined;
      case "probe_workspace":
        return ref(args?.root as string);
      case "status":
        return ok({ ...status([]), planPhases: PLAN_PHASES });
      case "tickets_list":
        return ok({ tickets: [], unreadable: [] });
      case "view":
        return ok(makeView());
      default:
        return ok(null);
    }
  });
});
afterEach(() => {
  cleanup();
  queryClient.clear();
});

it("restores the saved workspaces without saving, and selects and saves the one clicked", async () => {
  await renderRestored();
  expect(isCurrent("b")).toBe(true);
  expect(saved).toEqual([]);

  fireEvent.click(chip("a")!);
  expect(isCurrent("a")).toBe(true);
  expect(isCurrent("b")).toBe(false);
  expect(saved.at(-1)?.selected).toBe(A);
});

it("opens a picked workspace and closes it, saving each time", async () => {
  await renderRestored();
  pick(C);
  await waitFor(() => expect(isCurrent("c")).toBe(true));
  expect(chip("a")).not.toBeNull();
  expect(chip("b")).not.toBeNull();
  expect(saved.at(-1)?.open).toEqual([A, B, C]);

  fireEvent.click(screen.getByRole("button", { name: "Close c" }));
  expect(chip("c")).toBeNull();
  expect(chip("a")).not.toBeNull();
  expect(chip("b")).not.toBeNull();
  expect(saved.at(-1)?.open).toEqual([A, B]);
});

it("says a plain folder isn't a workspace, and neither adds nor saves it", async () => {
  await renderRestored();
  pick(PLAIN);
  await screen.findByRole("heading", { name: "This folder isn't a daiku workspace" });
  expect(chip("a")).not.toBeNull();
  expect(chip("plain")).toBeNull();
  expect(saved).toEqual([]);
});
