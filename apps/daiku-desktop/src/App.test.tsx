import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import App from "@/App";
import {
  PLAN_PHASES,
  adr,
  adrRow,
  buildList,
  idea,
  ideaRow,
  makeView,
  ok,
  plan,
  planRow,
  row,
  status,
  ticket,
} from "@/board/fixtures";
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
/** What the next load reads: the last save, as after a restart. */
let stored: ViewState;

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
  stored = { ...defaultView, open: [A, B], selected: B };
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: Record<string, unknown>) => {
    switch (cmd) {
      case "measure_root":
        return null;
      case "view_state_load":
        return { state: stored, refs: [ref(A), ref(B)] };
      case "view_state_save":
        stored = args?.state as ViewState;
        saved.push(stored);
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

  // Faded, never display none, or WebKit drops the focus as Tab reaches it.
  expect(chip("Close c")!.classList).not.toContain("hidden");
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

const BUILD_GROUPS = ["In build", "Ready", "Draft", "Done"];
const PLAN_GROUPS = ["Plans", "Ideas", "ADRs"];

/** A group's header: the button in its heading, named by the group and its count. */
function header(group: string) {
  const heading = within(screen.getByRole("group", { name: group })).getByRole("heading");
  return within(heading).getByRole("button", { name: new RegExp(`^${group} \\d+$`) });
}
const openness = (groups: string[]) => groups.map((g) => header(g).getAttribute("aria-expanded"));
const toTab = (name: string) => fireEvent.click(screen.getByRole("radio", { name }));

it("collapses every group, and keeps it across tabs, workspaces, new work and a restart", async () => {
  const width = window.innerWidth;
  // Wide, so the list is a pane rather than a rail.
  window.innerWidth = 1500;
  const tickets = [ticket("S-1", { status: "draft" })];
  const base = vi.mocked(invoke).getMockImplementation()!;
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: Record<string, unknown>) => {
    if (cmd === "view") return ok(makeView({ columns: { draft: tickets.map((t) => row(t, "draft")) } }));
    if (cmd === "tickets_list") return ok({ tickets, unreadable: [] });
    return base(cmd, args);
  });
  // A saved name no group has closes nothing.
  stored = { ...stored, collapsedGroups: ["nope"] };

  const closeEach = (groups: string[]) => {
    for (const g of groups) {
      for (const expanded of ["false", "true", "false"]) {
        fireEvent.click(header(g));
        expect(header(g).getAttribute("aria-expanded")).toBe(expanded);
      }
    }
  };
  const closed = async (tab: "Build" | "Plan") => {
    const groups = tab === "Build" ? BUILD_GROUPS : PLAN_GROUPS;
    toTab(tab);
    await screen.findByRole("group", { name: groups[0] });
    expect(openness(groups)).toEqual(groups.map(() => "false"));
    expect(screen.queryByText("Title S-1")).toBeNull();
    expect(screen.queryByText("Nothing here yet")).toBeNull();
  };

  render(<App />);
  await screen.findByText("Title S-1");
  expect(openness(BUILD_GROUPS)).toEqual(["true", "true", "true", "true"]);
  closeEach(BUILD_GROUPS);
  // Saved by the toggles alone: any later change would save the whole view anyway.
  expect(stored.collapsedGroups).toEqual(["nope", "inBuild", "ready", "draft", "done"]);
  expect(header("In build").textContent).toBe("In build 0");
  expect(header("Draft").textContent).toBe("Draft 1");

  toTab("Plan");
  await waitFor(() => expect(screen.getAllByText("Nothing here yet")).toHaveLength(3));
  closeEach(PLAN_GROUPS);
  await closed("Plan");
  await closed("Build");

  fireEvent.click(chip("a")!);
  await closed("Plan");
  await closed("Build");

  tickets.push(ticket("S-2", { status: "draft" }));
  await queryClient.invalidateQueries();
  await waitFor(() => expect(header("Draft").textContent).toBe("Draft 2"));
  await closed("Build");
  expect(screen.queryByText("Title S-2")).toBeNull();

  cleanup();
  queryClient.clear();
  render(<App />);
  await screen.findByRole("group", { name: "Draft" });
  await closed("Build");
  await closed("Plan");
  expect(stored.collapsedGroups).toEqual(["nope", "inBuild", "ready", "draft", "done", ...PLAN_GROUPS]);
  window.innerWidth = width;
});

it("marks only the open item, in the lists and on the board, until it's closed", async () => {
  const width = window.innerWidth;
  window.innerWidth = 1500;
  const tickets = ["S-1", "S-2"].map((id) => ticket(id, { status: "draft" }));
  const [s1, s2] = tickets as [(typeof tickets)[0], (typeof tickets)[0]];
  // Ten, so the last is behind the fold.
  const ids = Array.from({ length: 10 }, (_, i) => i + 1);
  let columns = { draft: [row(s1, "draft"), row(s2, "draft")], closed: [] as ReturnType<typeof row>[] };
  const base = vi.mocked(invoke).getMockImplementation()!;
  vi.mocked(invoke).mockImplementation(async (cmd: string, args?: Record<string, unknown>) => {
    switch (cmd) {
      case "view":
        return ok(makeView({ columns, plans: [planRow("4-plan")], ideas: ids.map((i) => ideaRow(i)), adrs: [adrRow(1)] }));
      case "status":
        return ok({ ...status([]), plans: [plan("4-plan")], planPhases: PLAN_PHASES });
      case "tickets_list":
        return ok({ tickets, unreadable: [] });
      case "read_ticket":
        return ok("Text");
      case "artifacts":
        return ok(buildList("4-plan"));
      case "idea_list":
        return ok(ids.map((i) => idea(i)));
      case "adr_list":
        return ok([adr(1)]);
      default:
        return base(cmd, args);
    }
  });

  /** The text of each marked row or card in a pane. */
  const marked = (pane: "Build list" | "Plan list" | "Board") =>
    [...screen.getByRole("region", { name: pane }).querySelectorAll("[aria-current]")].map((el) => el.textContent);
  const find = (name: RegExp) => screen.findByRole("button", { name });
  const press = async (name: RegExp) => fireEvent.click(await find(name));
  const toBoard = () => press(/^Open board$/);
  const toList = () => press(/^Show list$/);
  const scroll = vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(() => {});
  /** The text of each row asked to scroll since the last call. */
  const asked = () => {
    const rows = scroll.mock.contexts.map((el) => (el as Element).textContent);
    scroll.mockClear();
    return rows;
  };
  const tenth = [expect.stringContaining("Idea 10")];

  try {
    render(<App />);
    await find(/S-1/);
    expect(marked("Build list")).toEqual([]);
    await press(/S-2/);
    expect(marked("Build list")).toEqual([expect.stringContaining("S-2")]);

    await toBoard();
    expect(marked("Board")).toEqual([expect.stringContaining("S-2")]);
    // A card opens its item too.
    await press(/S-1/);
    expect(marked("Build list")).toEqual([expect.stringContaining("S-1")]);

    toTab("Plan");
    await find(/4-plan/);
    expect(marked("Plan list")).toEqual([]);
    // The idea and the ADR share a number.
    await press(/Idea 1/);
    expect(marked("Plan list")).toEqual([expect.stringContaining("Idea 1")]);
    await press(/Decision 1/);
    expect(marked("Plan list")).toEqual([expect.stringContaining("Decision 1")]);
    // The open row scrolls into view, also when the list comes back folded.
    await press(/^2 more$/);
    asked();
    await press(/Idea 10/);
    expect(asked()).toEqual(tenth);
    toTab("Build");
    toTab("Plan");
    expect(asked()).toEqual(tenth);
    await toBoard();
    await toList();
    expect(asked()).toEqual(tenth);
    await press(/4-plan/);
    expect(marked("Plan list")).toEqual([expect.stringContaining("4-plan")]);
    await toBoard();
    expect(marked("Board")).toEqual([expect.stringContaining("4-plan")]);
    await toList();

    toTab("Build");
    await find(/S-1/);
    expect(marked("Build list")).toEqual([]);
    await press(/S-1/);
    toTab("Plan");
    toTab("Build");
    expect(marked("Build list")).toEqual([expect.stringContaining("S-1")]);

    // Closed has no list group, only a column.
    columns = { draft: [row(s2, "draft")], closed: [row(s1, "closed")] };
    await queryClient.invalidateQueries();
    await waitFor(() => expect(marked("Build list")).toEqual([]));
    await toBoard();
    expect(marked("Board")).toEqual([expect.stringContaining("S-1")]);
    await toList();

    await press(/S-2/);
    await press(/^Close file$/);
    expect(marked("Build list")).toEqual([]);

    await press(/S-2/);
    expect(marked("Build list")).toHaveLength(1);
    for (const name of ["a", "b"]) {
      fireEvent.click(chip(name)!);
      await find(/S-2/);
      expect(marked("Build list")).toEqual([]);
    }
  } finally {
    scroll.mockRestore();
    window.innerWidth = width;
  }
});
