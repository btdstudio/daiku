import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { PLAN_PHASES, fail, ok, plan, planData } from "./fixtures";
import { makeQueryClient } from "@/data/queryClient";
import { PlanBoard } from "./PlanBoard";

function show(onSelect = vi.fn(), nextPlan?: string) {
  const client = makeQueryClient();
  const view = render(
    <QueryClientProvider client={client}>
      <PlanBoard root="/w" onSelect={onSelect} nextPlan={nextPlan} />
    </QueryClientProvider>,
  );
  return { client, onSelect, container: view.container };
}
/** `view` and `status` answer from the plans; a reply can be replaced. */
function serve(
  plans: Parameters<typeof planData>[0],
  over: { view?: (data: unknown) => unknown; status?: (data: unknown) => unknown } = {},
) {
  const d = planData(plans);
  vi.mocked(invoke).mockImplementation(async (cmd: string) =>
    cmd === "view" ? (over.view ?? ok)(d.view) : (over.status ?? ok)(d.status),
  );
}
const col = (name: string) => screen.getByRole("group", { name });
/** A success envelope carrying core's warnings. */
const warns = (data: unknown, warnings: string[]) => ({ schema: 1, data, warnings });

describe("PlanBoard", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("has one column per planPhases entry, each plan in its phase's column", async () => {
    serve([
      plan("1-a", { phase: "spec", gates: { spec: "draft" }, repos: ["daiku", "api"] }),
      plan("2-b", { phase: "" }),
      plan("3-c", { phase: "spec", gates: { spec: "approved" } }),
    ]);
    show();
    await screen.findByText("1-a");
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual(PLAN_PHASES);
    expect(within(col("spec")).getAllByRole("button").map((b) => b.textContent)).toEqual([
      "1-adaiku, apidraft2026-01-01T00:00:00.000Z",
      "3-capproved2026-01-01T00:00:00.000Z",
    ]);
    // An empty phase puts the plan in the first column, "not started".
    expect(within(col("intake")).getByText("2-b")).toBeTruthy();
    expect(within(col("intake")).getByText("not started")).toBeTruthy();
    expect(within(col("research")).queryAllByRole("button")).toHaveLength(0);
  });

  it("keeps each column at least 200px wide, scrolling sideways", async () => {
    serve([plan("1-a", { phase: "spec" })]);
    show();
    await screen.findByText("1-a");
    const grid = col("spec").parentElement as HTMLElement;
    expect(grid.style.gridTemplateColumns).toContain("minmax(200px, 1fr)");
    expect(grid.className).toContain("overflow-auto");
  });

  it("selects the plan by name on a click", async () => {
    serve([plan("1-a", { phase: "explore" })]);
    const { onSelect } = show();
    fireEvent.click(await screen.findByText("1-a"));
    expect(onSelect).toHaveBeenCalledWith("1-a");
  });

  it("says there are no open plans", async () => {
    serve([]);
    show();
    expect(await screen.findByText("No open plans")).toBeTruthy();
  });

  it("shows the view's and status's warnings with the cards, each text once", async () => {
    serve([plan("1-a", { phase: "spec" })], {
      view: (d) => warns(d, ["view warning", "shared warning"]),
      status: (d) => warns(d, ["status warning", "shared warning"]),
    });
    show();
    await screen.findByText("1-a");
    expect(screen.getByText("status warning")).toBeTruthy();
    expect(screen.getByText("view warning")).toBeTruthy();
    expect(screen.getAllByText("shared warning")).toHaveLength(1);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("keeps the last cards under a Kind: message error after a failed refetch", async () => {
    serve([plan("1-a")]);
    const { client } = show();
    await screen.findByText("1-a");
    serve([plan("1-a")], { view: () => fail("Io", "disk went away") });
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("1-a")).toBeTruthy();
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

describe("PlanBoard status colours", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("colours each card's gate icon, and keeps the gate text", async () => {
    const plans = GATES.map(([g], i) =>
      plan(`${i + 1}-p`, { phase: "intake", gates: g === undefined ? {} : { intake: g } }),
    );
    serve(plans);
    show();
    await screen.findByText("1-p");
    const cards = within(col("intake")).getAllByRole("button");
    expect(cards).toHaveLength(GATES.length);
    GATES.forEach(([g, cls], i) => {
      expect(cards[i].querySelector("svg")?.getAttribute("class")).toContain(cls);
      expect(cards[i].textContent).toContain(g ?? "not started");
    });
    expect(cards[5].querySelector("svg")?.getAttribute("class")).toContain("circle-slash");
  });

  it("badges the next card by name, with no amber edge", async () => {
    serve([plan("1-a"), plan("2-b")]);
    const { container } = show(vi.fn(), "2-b");
    await screen.findByText("2-b");
    const card = screen.getByRole("button", { name: /2-b.*next/i });
    expect(within(card).getByText("Next")).toBeTruthy();
    expect(card.className).toContain("bg-surface-raised");
    expect(screen.getAllByText("Next")).toHaveLength(1);
    expect(container.innerHTML).not.toMatch(/border-l-attention/);
  });
});
