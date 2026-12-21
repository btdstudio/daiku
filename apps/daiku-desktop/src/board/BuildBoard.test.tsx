import { QueryClientProvider } from "@tanstack/react-query";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/bridge", async () => (await import("@/test/bridgeMock")).bridgeMock());

import { invoke } from "@/lib/bridge";
import { makeQueryClient } from "@/data/queryClient";
import { BuildBoard } from "./BuildBoard";
import { building, fail, makeView, ok, row, ticket } from "./fixtures";

const all = [
  ticket("S-1", { status: "draft", repo: "daiku" }),
  ticket("S-2", { status: "ready", repo: "daiku", drifted: true }),
  ticket("S-3", { status: "published", repo: "api", frozen: true, dependsOn: ["S-1"] }),
  ticket("S-4", { repo: "daiku" }),
  ticket("S-5", { repo: "daiku" }),
  ticket("S-6", { repo: "daiku" }),
  ticket("N-1", { change: "", inbox: true, repo: "", status: "draft", type: "task" }),
  ticket("O-1", { change: "1-old", changeClosed: true, status: "draft" }),
];
const [s1, s2, s3, s4, s5, s6, n1, o1] = all as [
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
  (typeof all)[number],
];
const viewData = makeView({
  columns: {
    draft: [row(n1, "draft"), row(o1, "draft"), row(s1, "draft")],
    ready: [row(s2, "ready"), row(s3, "ready")],
    inBuild: [row(s4, "inBuild", building("implement", "in-progress"))],
    done: [row(s5, "done", building("ship", "complete"))],
    closed: [row(s6, "closed")],
  },
});

function show(root = "/w", onSelect = vi.fn(), replies: { view?: unknown; nextPath?: string } = {}) {
  const viewReply = replies.view ?? ok(viewData);
  vi.mocked(invoke).mockImplementation(async (cmd: string) =>
    cmd === "view" ? viewReply : ok({ tickets: all, unreadable: [] }),
  );
  const client = makeQueryClient();
  const ui = (r: string) => (
    <QueryClientProvider client={client}>
      <BuildBoard root={r} onSelect={onSelect} nextPath={replies.nextPath} />
    </QueryClientProvider>
  );
  const view = render(ui(root));
  return { client, container: view.container, rerootTo: (r: string) => view.rerender(ui(r)) };
}

const col = (name: string) => screen.getByRole("group", { name });
const ids = (name: string) =>
  within(col(name))
    .queryAllByRole("button")
    .map((b) => b.querySelector("span.font-mono")?.textContent);
const planSel = () => screen.getByLabelText("Plan") as HTMLSelectElement;
const repoSel = () => screen.getByLabelText("Repo") as HTMLSelectElement;

describe("BuildBoard", () => {
  beforeEach(() => vi.mocked(invoke).mockReset());
  afterEach(cleanup);

  it("shows five columns with every ticket in the column `view` gives it", async () => {
    show();
    await screen.findByText("Title S-1");
    expect(screen.getAllByRole("group").map((g) => g.getAttribute("aria-label"))).toEqual([
      "Draft",
      "Ready",
      "In build",
      "Done",
      "Closed",
    ]);
    expect(ids("Draft")).toEqual(["N-1", "O-1", "S-1"]);
    expect(ids("Ready")).toEqual(["S-2", "S-3"]);
    expect(ids("In build")).toEqual(["S-4"]);
    expect(ids("Done")).toEqual(["S-5"]);
    expect(ids("Closed")).toEqual(["S-6"]);
  });

  it("shows badges, dependencies and the build's phase and status on a card", async () => {
    show();
    await screen.findByText("Title S-1");
    expect(within(col("Ready")).getByText("drifted")).toBeTruthy();
    expect(within(col("Ready")).getByText("published")).toBeTruthy();
    expect(within(col("Ready")).getByText("frozen")).toBeTruthy();
    expect(within(col("Ready")).getByText("after S-1")).toBeTruthy();
    expect(within(col("In build")).getByText("implement · in-progress")).toBeTruthy();
  });

  it("filters by plan, inbox and repo, and resets on a new workspace", async () => {
    const { rerootTo } = show();
    await screen.findByText("Title S-1");
    expect(within(planSel()).getByText("1-old (closed)")).toBeTruthy();

    fireEvent.change(planSel(), { target: { value: "inbox" } });
    expect(ids("Draft")).toEqual(["N-1"]);
    expect(ids("Ready")).toEqual([]);

    fireEvent.change(planSel(), { target: { value: "plan:4-plan" } });
    fireEvent.change(repoSel(), { target: { value: "repo:api" } });
    expect(ids("Ready")).toEqual(["S-3"]);
    expect(ids("Draft")).toEqual([]);

    fireEvent.change(planSel(), { target: { value: "all" } });
    fireEvent.change(repoSel(), { target: { value: "none" } });
    expect(ids("Draft")).toEqual(["N-1"]);

    rerootTo("/other");
    await waitFor(() => expect(planSel().value).toBe("all"));
    expect(repoSel().value).toBe("all");
  });

  it("selects a ticket by its path when its card is clicked", async () => {
    const onSelect = vi.fn();
    show("/w", onSelect);
    fireEvent.click(await screen.findByText("Title S-4"));
    expect(onSelect).toHaveBeenCalledWith("plan/specs/4-plan/tickets/S-4.md");
  });

  it("keeps each column at least 200px wide, scrolling sideways", async () => {
    show();
    await screen.findByText("Title S-1");
    const grid = col("Draft").parentElement as HTMLElement;
    expect(grid.className).toContain("grid-cols-[repeat(5,minmax(200px,1fr))]");
    expect(grid.className).toContain("overflow-auto");
  });

  it("shows warnings with the cards, then keeps them and the cards after a failed refetch", async () => {
    const { client } = show("/w", vi.fn(), {
      view: { schema: 1, data: viewData, warnings: ["view warning"] },
    });
    await screen.findByText("Title S-1");
    expect(screen.getByText("view warning")).toBeTruthy();

    vi.mocked(invoke).mockImplementation(async (cmd: string) =>
      cmd === "view" ? fail("Io", "disk went away") : ok({ tickets: all, unreadable: [] }),
    );
    await client.refetchQueries();
    expect((await screen.findByRole("alert")).textContent).toBe("Io: disk went away");
    expect(screen.getByText("Title S-1")).toBeTruthy();
    expect(screen.getByText("view warning")).toBeTruthy();
  });

  describe("status colours", () => {
    const cols: [string, string][] = [
      ["Draft", "text-status-draft"],
      ["Ready", "text-status-ready"],
      ["In build", "text-status-in-build"],
      ["Done", "text-status-done"],
      ["Closed", "text-status-done"],
    ];

    it("colours each column header and every card icon by its column", async () => {
      show();
      await screen.findByText("Title S-1");
      for (const [name, cls] of cols) {
        const head = within(col(name)).getByRole("heading");
        expect(head.className).toContain(cls);
        expect(head.querySelector("svg")?.getAttribute("class")).toContain(cls);
        for (const card of within(col(name)).getAllByRole("button")) {
          expect(card.querySelector("svg")?.getAttribute("class")).toContain(cls);
        }
      }
    });

    it("draws Closed with the check icon of Done", async () => {
      show();
      await screen.findByText("Title S-1");
      const icon = (n: string) => within(col(n)).getByRole("heading").querySelector("svg");
      expect(icon("Closed")?.getAttribute("class")).toBe(icon("Done")?.getAttribute("class"));
      expect(icon("Closed")?.innerHTML).toBe(icon("Done")?.innerHTML);
    });

    it("still names each status in text with the colour classes stripped", async () => {
      const { container } = show();
      await screen.findByText("Title S-1");
      for (const el of container.querySelectorAll("[class*='text-status-']")) {
        el.className = el.className.replace(/text-status-[\w-]+/g, "");
      }
      expect(container.innerHTML).not.toContain("text-status-");
      for (const [name] of cols) {
        expect(within(col(name)).getByRole("heading").textContent).toContain(name);
      }
    });

    it("badges the next card and keeps its status icon", async () => {
      const { container } = show("/w", vi.fn(), { nextPath: "plan/specs/4-plan/tickets/S-4.md" });
      await screen.findByText("Title S-4");
      const card = screen.getByRole("button", { name: /S-4.*next/i });
      expect(within(card).getByText("Next")).toBeTruthy();
      expect(card.querySelector("svg")?.getAttribute("class")).toContain("text-status-in-build");
      expect(card.className).toContain("bg-surface-raised");
      expect(screen.getAllByText("Next")).toHaveLength(1);
      expect(container.innerHTML).not.toMatch(/border-l-attention/);
    });
  });
});
