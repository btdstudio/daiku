import { describe, expect, it } from "vitest";
import { ticket } from "@/board/fixtures";
import { filterTickets, planOptions, repoOptions } from "./groups";

describe("filters", () => {
  const tickets = [
    ticket("S-1", { change: "4-plan", repo: "daiku" }),
    ticket("S-2", { change: "5-old", changeClosed: true, repo: "" }),
    ticket("N-1", { change: "", inbox: true, repo: "api" }),
  ];
  const all = { kind: "all" } as const;
  const idsOf = (p: Parameters<typeof filterTickets>[1], r: Parameters<typeof filterTickets>[2]) =>
    filterTickets(tickets, p, r).map((t) => t.id);

  it("filters by plan, inbox and repo", () => {
    expect(idsOf(all, all)).toEqual(["S-1", "S-2", "N-1"]);
    expect(idsOf({ kind: "plan", name: "4-plan" }, all)).toEqual(["S-1"]);
    expect(idsOf({ kind: "inbox" }, all)).toEqual(["N-1"]);
    expect(idsOf(all, { kind: "repo", name: "api" })).toEqual(["N-1"]);
    expect(idsOf(all, { kind: "none" })).toEqual(["S-2"]);
    expect(idsOf({ kind: "plan", name: "4-plan" }, { kind: "repo", name: "api" })).toEqual([]);
  });

  it("lists the plans and repos seen, marking closed plans", () => {
    expect(planOptions(tickets)).toEqual([
      { name: "4-plan", closed: false },
      { name: "5-old", closed: true },
    ]);
    expect(repoOptions(tickets)).toEqual(["api", "daiku"]);
  });
});
