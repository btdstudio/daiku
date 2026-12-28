import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { BuildBoard } from "@/board/BuildBoard";
import { PlanBoard } from "@/board/PlanBoard";
import { makeView, ok, plan, planData, row, ticket } from "@/board/fixtures";
import { BuildList } from "@/build/BuildList";
import { makeQueryClient } from "@/data/queryClient";
import { PlanList } from "@/plan/PlanList";
import { ListRail } from "@/frame/ListRail";
import { iconFor } from "@/status/status";

const tickets = [ticket("S-1", { status: "draft" }), ticket("S-2", { status: "ready" })];
const plans = [plan("1-a", { phase: "spec" }), plan("2-b", { phase: "intake" })];

function serve() {
  const d = planData(plans);
  const view = makeView({
    plans: d.view.plan.plans,
    columns: { draft: [row(tickets[0] as (typeof tickets)[0], "draft")], ready: [row(tickets[1] as (typeof tickets)[0], "ready")] },
  });
  vi.mocked(invoke).mockImplementation(async (cmd: string) => {
    if (cmd === "view") return ok(view);
    if (cmd === "status") return ok(d.status);
    return ok({ tickets, unreadable: [] });
  });
}
const open = { collapsed: [], onToggleGroup: () => {} };
const wrap = (ui: ReactNode) => (
  <QueryClientProvider client={makeQueryClient()}>{ui}</QueryClientProvider>
);
/** Rows and cards carrying the Next badge. */
const marked = (c: HTMLElement) =>
  [...c.querySelectorAll("span")]
    .filter((e) => e.textContent === "Next")
    .map((e) => e.closest("button") as HTMLElement);
const stale = (c: HTMLElement) => c.querySelectorAll(".border-l-attention");

describe("Next badge", () => {
  beforeEach(() => {
    vi.mocked(invoke).mockReset();
    serve();
  });
  afterEach(cleanup);

  it("Build list: one row badged for nextPath, none without", async () => {
    const { container, rerender } = render(
      wrap(<BuildList {...open} root="/w" onFill={() => {}} onSelect={() => {}} nextPath="plan/specs/4-plan/tickets/S-2.md" />),
    );
    await screen.findByText("S-2");
    expect(marked(container).length).toBe(1);
    expect(marked(container)[0].textContent).toContain("S-2");
    rerender(wrap(<BuildList {...open} root="/w" onFill={() => {}} onSelect={() => {}} />));
    expect(marked(container).length).toBe(0);
    expect(stale(container).length).toBe(0);
  });

  it("Build board: one card badged for nextPath, none without", async () => {
    const { container, rerender } = render(
      wrap(<BuildBoard root="/w" onSelect={() => {}} nextPath="plan/specs/4-plan/tickets/S-1.md" />),
    );
    await screen.findByText("S-1");
    expect(marked(container).length).toBe(1);
    expect(marked(container)[0].textContent).toContain("S-1");
    rerender(wrap(<BuildBoard root="/w" onSelect={() => {}} />));
    expect(marked(container).length).toBe(0);
    expect(stale(container).length).toBe(0);
  });

  it("Plan list: one row badged for nextPlan, none without", async () => {
    const { container, rerender } = render(
      wrap(<PlanList {...open} root="/w" onFill={() => {}} onSelect={() => {}} nextPlan="2-b" />),
    );
    await screen.findByText("2-b");
    expect(marked(container).length).toBe(1);
    expect(marked(container)[0].textContent).toContain("2-b");
    rerender(wrap(<PlanList {...open} root="/w" onFill={() => {}} onSelect={() => {}} />));
    expect(marked(container).length).toBe(0);
    expect(stale(container).length).toBe(0);
  });

  it("Plan board: one card badged for nextPlan, none without", async () => {
    const { container, rerender } = render(
      wrap(<PlanBoard root="/w" onSelect={() => {}} nextPlan="1-a" />),
    );
    await screen.findByText("1-a");
    expect(marked(container).length).toBe(1);
    expect(marked(container)[0].textContent).toContain("1-a");
    rerender(wrap(<PlanBoard root="/w" onSelect={() => {}} />));
    expect(marked(container).length).toBe(0);
    expect(stale(container).length).toBe(0);
  });
});

describe("ListRail amber count", () => {
  afterEach(cleanup);
  const counts = { inBuild: 1, ready: 2, draft: 3, done: 4 };
  const groups = [
    { key: "inBuild", label: "In build", icon: iconFor("half") },
    { key: "ready", label: "Ready", icon: iconFor("open") },
    { key: "draft", label: "Draft", icon: iconFor("dashed") },
    { key: "done", label: "Done", icon: iconFor("check") },
  ];
  const amber = (c: HTMLElement) =>
    [...c.querySelectorAll(".text-attention-ink")].map((e) => e.textContent);

  it("colours only nextGroup's count", () => {
    const { container } = render(
      <ListRail tab="build" counts={counts} buildGroups={groups} nextGroup="ready">
        <p />
      </ListRail>,
    );
    expect(amber(container)).toEqual(["2"]);
  });

  it("colours none without a nextGroup, or for an unknown one", () => {
    const { container, rerender } = render(
      <ListRail tab="build" counts={counts} buildGroups={groups}>
        <p />
      </ListRail>,
    );
    expect(amber(container)).toEqual([]);
    rerender(
      <ListRail tab="plan" counts={{ Plans: 5 }} nextGroup="Plans">
        <p />
      </ListRail>,
    );
    expect(amber(container)).toEqual(["5"]);
  });
});
