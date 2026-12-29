import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { adrRow, fail, ideaRow, ok, plan, planData } from "@/board/fixtures";
import { makeQueryClient } from "@/data/queryClient";
import type { Change } from "@/generated/Change";
import type { AdrRow, IdeaRow } from "@/generated/View";
import type { Selected } from "@/viewer/selected";
import { PlanList } from "./PlanList";
import { usePlanTab } from "./usePlanTab";

/** `view` answers with the plans, ideas and ADRs (in the order core sends them); `status`
 *  answers with the plans. Either reply can be replaced. */
function serve(
  plans: Change[],
  ideas: IdeaRow[],
  adrs: AdrRow[],
  over: { view?: (data: unknown) => unknown; status?: (data: unknown) => unknown } = {},
) {
  const d = planData(plans, { ideas, adrs });
  vi.mocked(invoke).mockImplementation(async (cmd: string) =>
    cmd === "view" ? (over.view ?? ok)(d.view) : (over.status ?? ok)(d.status),
  );
}

/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

function show(onSelect = vi.fn(), root = "/w", nextPlan?: string) {
  const client = makeQueryClient();
  const ui = (r: string, selected?: Selected) => (
    <QueryClientProvider client={client}>
      <PlanList
        root={r}
        onFill={() => {}}
        onSelect={onSelect}
        nextPlan={nextPlan}
        selected={selected}
        collapsed={[]}
        onToggleGroup={() => {}}
      />
    </QueryClientProvider>
  );
  const view = render(ui(root));
  return {
    ...view,
    client,
    rerootTo: (r: string) => view.rerender(ui(r)),
    open: (selected: Selected) => view.rerender(ui(root, selected)),
  };
}

const group = (name: string) => screen.getByRole("group", { name });
/** A group's buttons below its header. */
const rowsOf = (name: string) =>
  within(group(name))
    .getAllByRole("button")
    .filter((b) => !b.hasAttribute("aria-expanded"));
const st = (names: string[]): Change[] => names.map((n) => plan(n));

describe("PlanList", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows Plans, Ideas and ADRs in order with counts, and References as later", async () => {
    serve(st(["2-b", "1-a"]), [ideaRow(1), ideaRow(2, { status: "parked" })], [adrRow(3), adrRow(2), adrRow(1)]);
    show();
    await screen.findByText("1-a");
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual([
      "Plans",
      "Ideas",
      "ADRs",
    ]);
    // In the view's order: plans by name, ideas by id, ADRs newest first.
    expect(rowsOf("Plans").map((b) => b.textContent)).toEqual([
      "1-aintake · not started",
      "2-bintake · not started",
    ]);
    expect(within(group("Ideas")).getByText("Idea 1")).toBeTruthy();
    expect(
      rowsOf("ADRs").map((b) => b.textContent?.slice(0, 4)),
    ).toEqual(["0003", "0002", "0001"]);
    expect(screen.getByText("References · later")).toBeTruthy();
    expect(screen.queryByRole("group", { name: "References" })).toBeNull();
    expect(within(group("Ideas")).getByText("parked").className).toContain("text-ink-faint");
    expect(within(group("Ideas")).getByText("Idea 2").parentElement?.className).toContain(
      "text-ink-faint",
    );
  });

  it("folds a group at 8 rows, expands in place, and folds again on a new workspace", async () => {
    const many = Array.from({ length: 11 }, (_, i) => ideaRow(i + 1));
    serve(st([]), many, []);
    const { rerootTo } = show();
    await screen.findByText("Idea 1");
    expect(rowsOf("Ideas")).toHaveLength(9);
    expect(screen.queryByText("Idea 9")).toBeNull();
    fireEvent.click(screen.getByText("3 more"));
    expect(screen.getByText("Idea 11")).toBeTruthy();
    expect(screen.queryByText("3 more")).toBeNull();
    rerootTo("/other");
    await waitFor(() => expect(screen.getByText("3 more")).toBeTruthy());
  });

  it("scrolls to an open idea past the fold without status, and not again when it recovers", async () => {
    const nine = Array.from({ length: 9 }, (_, i) => ideaRow(i + 1));
    serve(st([]), nine, [], { status: () => fail("Io", "disk went away") });
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(() => {});
    try {
      const { client, open } = show();
      await screen.findByRole("alert");
      await screen.findByText("Idea 1");
      open({ kind: "idea", id: 9 });
      expect(scroll).toHaveBeenCalledTimes(1);
      serve(st([]), nine, []);
      await client.refetchQueries();
      await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
      expect(scroll).toHaveBeenCalledTimes(1);
    } finally {
      scroll.mockRestore();
    }
  });

  it("says an empty group is empty", async () => {
    serve(st([]), [], []);
    show();
    expect(await screen.findAllByText("Nothing here yet")).toHaveLength(3);
  });

  it("selects a plan, an idea and an ADR", async () => {
    serve(st(["1-a"]), [ideaRow(7)], [adrRow(9)]);
    const onSelect = vi.fn();
    show(onSelect);
    fireEvent.click(await screen.findByText("1-a"));
    fireEvent.click(screen.getByText("Idea 7"));
    fireEvent.click(screen.getByText("Decision 9"));
    expect(onSelect.mock.calls.map((c) => c[0])).toEqual([
      { kind: "plan", name: "1-a" },
      { kind: "idea", id: 7 },
      { kind: "adr", number: 9 },
    ]);
  });

  it("shows the view's warnings, then status's, each once, beside the lists", async () => {
    serve(st(["1-a"]), [ideaRow(1)], [adrRow(1)], {
      view: (d) => warns(d, ["ideas warning", "shared warning", "adrs warning"]),
      status: (d) => warns(d, ["status warning", "shared warning"]),
    });
    show();
    await screen.findByText("1-a");
    const list = screen.getByText("status warning").closest("ul") as HTMLElement;
    expect(within(list).getAllByRole("listitem").map((li) => li.textContent)).toEqual([
      "ideas warning",
      "shared warning",
      "adrs warning",
      "status warning",
    ]);
    expect(screen.getByText("1-a")).toBeTruthy();
    expect(screen.getByText("Idea 1")).toBeTruthy();
    expect(screen.getByText("Decision 1")).toBeTruthy();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows an error over the last data after a failed refetch", async () => {
    serve(st(["1-a"]), [ideaRow(1)], [adrRow(1)], { view: (d) => warns(d, ["kept warning"]) });
    const { client } = show();
    await screen.findByText("1-a");
    serve(st(["1-a"]), [ideaRow(1)], [adrRow(1)], { view: () => fail("Io", "disk went away") });
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("kept warning")).toBeTruthy();
    expect(screen.getByText("Idea 1")).toBeTruthy();
    expect(screen.getByText("1-a")).toBeTruthy();
  });
});

describe("usePlanTab counts", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("counts whole groups, keyed by the rail's group names, with References 0", async () => {
    serve(
      st(["1-a", "2-b"]),
      Array.from({ length: 10 }, (_, i) => ideaRow(i + 1)),
      [adrRow(1)],
    );
    let seen: Record<string, number> = {};
    function Probe() {
      seen = usePlanTab("/w").counts;
      return null;
    }
    render(
      <QueryClientProvider client={makeQueryClient()}>
        <Probe />
      </QueryClientProvider>,
    );
    await waitFor(() => expect(seen.Ideas).toBe(10));
    expect(seen).toEqual({ Plans: 2, Ideas: 10, ADRs: 1, References: 0 });
  });
});

const GATES: [string | undefined, string][] = [
  ["draft", "text-status-in-build"],
  ["in-progress", "text-status-in-build"],
  ["await-approval", "text-status-ready"],
  ["approved", "text-status-done"],
  ["complete", "text-status-done"],
  ["skipped", "text-status-done"],
  [undefined, "text-status-draft"],
];

describe("PlanList status colours", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("colours each plan row's icon by its current phase's gate, and keeps the gate text", async () => {
    const plans = GATES.map(([g], i) =>
      plan(`${i + 1}-p`, { phase: "intake", gates: g === undefined ? {} : { intake: g } }),
    );
    serve(plans, [], []);
    show();
    await screen.findByText("1-p");
    const rows = rowsOf("Plans");
    expect(rows).toHaveLength(GATES.length);
    GATES.forEach(([g, cls], i) => {
      const svg = rows[i].querySelector("svg");
      expect(svg?.getAttribute("class")).toContain(cls);
      expect(rows[i].textContent).toContain(`intake · ${g ?? "not started"}`);
    });
    expect(rows[5].querySelector("svg")?.getAttribute("class")).toContain("circle-slash");
  });

  it("badges the next plan by name, with no amber edge", async () => {
    serve(st(["1-a", "2-b"]), [], []);
    const { container } = show(vi.fn(), "/w", "2-b");
    await screen.findByText("2-b");
    const row = screen.getByRole("button", { name: /2-b.*next/i });
    expect(within(row).getByText("Next")).toBeTruthy();
    expect(screen.getAllByText("Next")).toHaveLength(1);
    expect(container.innerHTML).not.toMatch(/border-l-attention/);
  });

  it("the fill button is Open board, with a tooltip, and calls onFill", () => {
    vi.mocked(invoke).mockResolvedValue(ok({}));
    const onFill = vi.fn();
    render(
      <QueryClientProvider client={makeQueryClient()}>
        <PlanList root="/w" onFill={onFill} onSelect={vi.fn()} collapsed={[]} onToggleGroup={() => {}} />
      </QueryClientProvider>,
    );
    const b = screen.getByRole("button", { name: "Open board" });
    expect(b.getAttribute("title")).toBe("Open board");
    fireEvent.click(b);
    expect(onFill).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: /Fill window with/ })).toBeNull();
  });
});
